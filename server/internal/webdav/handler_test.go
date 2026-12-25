package webdav

import (
	"bytes"
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"clouddrive/server/internal/db"
	"clouddrive/shared/contract"
	"golang.org/x/crypto/bcrypt"
)

func TestWebDAVSyncedMetadataLifecycle(t *testing.T) {
	tmp := t.TempDir()
	store, err := db.Open(filepath.Join(tmp, "cd.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = store.Close() }()

	pwHash, err := bcrypt.GenerateFromPassword([]byte("pw123"), bcrypt.MinCost)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := store.CreateUser(context.Background(), "admin", string(pwHash)); err != nil {
		t.Fatal(err)
	}

	h := NewHandler(store, tmp, 30)
	ts := httptest.NewServer(h)
	defer ts.Close()

	// 1. Unauthenticated -> 401
	req, _ := http.NewRequest(http.MethodGet, ts.URL+"/webdav/hello.txt", nil)
	resp, err := ts.Client().Do(req)
	if err != nil || resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("expected 401, got %v err=%v", resp, err)
	}
	_ = resp.Body.Close()

	doDAV := func(method, path string, body []byte, hdr map[string]string) *http.Response {
		t.Helper()
		var r io.Reader
		if body != nil {
			r = bytes.NewReader(body)
		}
		rq, _ := http.NewRequest(method, ts.URL+path, r)
		rq.SetBasicAuth("admin", "pw123")
		for k, v := range hdr {
			rq.Header.Set(k, v)
		}
		rs, err := ts.Client().Do(rq)
		if err != nil {
			t.Fatalf("%s %s: %v", method, path, err)
		}
		return rs
	}

	// 2. PUT file via WebDAV -> updates files & change_log
	put := doDAV(http.MethodPut, "/webdav/note.txt", []byte("from webdav"), nil)
	if put.StatusCode != http.StatusCreated && put.StatusCode != http.StatusNoContent {
		t.Fatalf("PUT status=%d", put.StatusCode)
	}
	_ = put.Body.Close()

	// 3. GET file back
	get := doDAV(http.MethodGet, "/webdav/note.txt", nil, nil)
	data, _ := io.ReadAll(get.Body)
	_ = get.Body.Close()
	if string(data) != "from webdav" {
		t.Fatalf("unexpected GET data: %q", data)
	}

	// 4. MOVE (rename) via WebDAV
	mv := doDAV("MOVE", "/webdav/note.txt", nil, map[string]string{
		"Destination": ts.URL + "/webdav/renamed.txt",
		"Overwrite":   "T",
	})
	if mv.StatusCode != http.StatusCreated && mv.StatusCode != http.StatusNoContent {
		t.Fatalf("MOVE status=%d", mv.StatusCode)
	}
	_ = mv.Body.Close()

	// 5. DELETE (soft delete) via WebDAV
	del := doDAV(http.MethodDelete, "/webdav/renamed.txt", nil, nil)
	if del.StatusCode != http.StatusNoContent && del.StatusCode != http.StatusOK {
		t.Fatalf("DELETE status=%d", del.StatusCode)
	}
	_ = del.Body.Close()

	// 6. Verify change_log contains all 3 synced events originated from "webdav"
	man, err := store.ListManifest(context.Background(), 0, 10)
	if err != nil {
		t.Fatal(err)
	}
	if len(man.Events) != 3 {
		t.Fatalf("expected 3 change_log events, got %d: %+v", len(man.Events), man.Events)
	}
	wantTypes := []contract.EventType{contract.EventUpsert, contract.EventRename, contract.EventDelete}
	for i, wt := range wantTypes {
		if man.Events[i].EventType != wt || man.Events[i].OriginClientID != OriginWebDAV {
			t.Fatalf("event %d mismatch: got %+v want type=%s origin=%s", i, man.Events[i], wt, OriginWebDAV)
		}
	}

	// 7. PROPFIND quota returns real server disk bytes (RFC 4331)
	propBody := []byte(`<?xml version="1.0"?><D:propfind xmlns:D="DAV:"><D:prop><D:quota-available-bytes/><D:quota-used-bytes/></D:prop></D:propfind>`)
	pf := doDAV("PROPFIND", "/webdav/", propBody, map[string]string{"Depth": "0", "Content-Type": "application/xml"})
	pfData, _ := io.ReadAll(pf.Body)
	_ = pf.Body.Close()
	if pf.StatusCode != http.StatusMultiStatus {
		t.Fatalf("PROPFIND status=%d body=%s", pf.StatusCode, pfData)
	}
	if !bytes.Contains(pfData, []byte("<D:quota-available-bytes>")) || !bytes.Contains(pfData, []byte("<D:quota-used-bytes>")) {
		t.Fatalf("expected RFC 4331 quota tags in PROPFIND response: %s", pfData)
	}

	// 8. Deleted file must return 404 (no ghost file) and live safely in .trash/
	getDeleted := doDAV(http.MethodGet, "/webdav/renamed.txt", nil, nil)
	_ = getDeleted.Body.Close()
	if getDeleted.StatusCode != http.StatusNotFound {
		t.Fatalf("expected 404 for deleted file, got %d", getDeleted.StatusCode)
	}
	trashEntries, _ := os.ReadDir(filepath.Join(tmp, ".trash"))
	if len(trashEntries) == 0 {
		t.Fatal("expected soft-deleted blob to be preserved inside .trash/")
	}

	// 9. Atomic save overwrite (PUT target -> PUT tmp -> MOVE tmp -> target) must succeed
	p1 := doDAV(http.MethodPut, "/webdav/doc.txt", []byte("old content"), nil)
	_ = p1.Body.Close()
	p2 := doDAV(http.MethodPut, "/webdav/doc.txt.tmp", []byte("new content"), nil)
	_ = p2.Body.Close()
	mvOv := doDAV("MOVE", "/webdav/doc.txt.tmp", nil, map[string]string{
		"Destination": ts.URL + "/webdav/doc.txt",
		"Overwrite":   "T",
	})
	if mvOv.StatusCode != http.StatusCreated && mvOv.StatusCode != http.StatusNoContent {
		t.Fatalf("atomic save MOVE overwrite failed: status=%d", mvOv.StatusCode)
	}
	_ = mvOv.Body.Close()
	getNew := doDAV(http.MethodGet, "/webdav/doc.txt", nil, nil)
	newData, _ := io.ReadAll(getNew.Body)
	_ = getNew.Body.Close()
	if string(newData) != "new content" {
		t.Fatalf("expected overwritten content 'new content', got %q", newData)
	}

	// 10. Reverse-proxy MOVE with mismatched public Destination host must NOT return 502
	px1 := doDAV(http.MethodPut, "/webdav/proxy.tmp", []byte("halo"), nil)
	_ = px1.Body.Close()
	pxMove := doDAV("MOVE", "/webdav/proxy.tmp", nil, map[string]string{
		"Destination": "https://public.example.com/webdav/proxy-final.txt",
		"Overwrite":   "T",
	})
	if pxMove.StatusCode == http.StatusBadGateway || (pxMove.StatusCode != http.StatusCreated && pxMove.StatusCode != http.StatusNoContent) {
		t.Fatalf("reverse-proxy MOVE failed with status=%d (expected 201/204, not 502)", pxMove.StatusCode)
	}
	_ = pxMove.Body.Close()
}
