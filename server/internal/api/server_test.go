package api

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"

	"clouddrive/server/internal/db"
	"clouddrive/server/internal/storage"
	"clouddrive/shared/contract"
	"golang.org/x/crypto/bcrypt"
)

func sha256Hex(b []byte) string {
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])
}

func setupTestAPI(t *testing.T, loginLimit int) (*httptest.Server, *db.Store) {
	t.Helper()
	tmp := t.TempDir()
	database, err := db.Open(filepath.Join(tmp, "cd.db"))
	if err != nil {
		t.Fatalf("db.Open: %v", err)
	}
	t.Cleanup(func() { _ = database.Close() })

	blobs := storage.NewLocalStore(filepath.Join(tmp, "storage"))
	if err := blobs.EnsureDirs(); err != nil {
		t.Fatalf("EnsureDirs: %v", err)
	}

	pwHash, err := bcrypt.GenerateFromPassword([]byte("secret123"), bcrypt.MinCost)
	if err != nil {
		t.Fatalf("bcrypt: %v", err)
	}
	if _, err := database.CreateUser(context.Background(), "admin", string(pwHash)); err != nil {
		t.Fatalf("CreateUser: %v", err)
	}

	cfg := DefaultConfig()
	cfg.DefaultChunkBytes = 10
	cfg.MaxChunkBytes = 10
	cfg.LoginRatePerMinute = loginLimit

	srv := NewServer(database, blobs, cfg)
	ts := httptest.NewServer(srv.Handler())
	t.Cleanup(ts.Close)
	return ts, database
}

func TestEndToEndLifecycle(t *testing.T) {
	ts, _ := setupTestAPI(t, 20)
	client := ts.Client()

	// 1. Readyz
	resp, err := client.Get(ts.URL + "/readyz")
	if err != nil || resp.StatusCode != http.StatusOK {
		t.Fatalf("readyz failed: resp=%v err=%v", resp, err)
	}
	_ = resp.Body.Close()

	// 2. Login
	loginBody := []byte(`{"username":"admin","password":"secret123","client_id":"pc-1","device_name":"Win11"}`)
	resp, err = client.Post(ts.URL+"/api/v1/auth/login", "application/json", bytes.NewReader(loginBody))
	if err != nil || resp.StatusCode != http.StatusOK {
		t.Fatalf("login failed: resp=%v err=%v", resp, err)
	}
	var loginRes struct {
		AccessToken string `json:"access_token"`
	}
	_ = json.NewDecoder(resp.Body).Decode(&loginRes)
	_ = resp.Body.Close()
	if loginRes.AccessToken == "" {
		t.Fatal("empty access_token")
	}

	doReq := func(method, path string, body io.Reader, headers map[string]string) *http.Response {
		t.Helper()
		req, _ := http.NewRequest(method, ts.URL+path, body)
		req.Header.Set("Authorization", "Bearer "+loginRes.AccessToken)
		req.Header.Set("X-Client-ID", "pc-1")
		for k, v := range headers {
			req.Header.Set(k, v)
		}
		r, err := client.Do(req)
		if err != nil {
			t.Fatalf("%s %s: %v", method, path, err)
		}
		return r
	}

	// 3. Upload init (3 chunks of 10/10/5 bytes = 25 bytes)
	payload := []byte("0123456789abcdefghijHELLO")
	initReq, _ := json.Marshal(contract.UploadInitRequest{
		RelPath:        "docs/sample.txt",
		ExpectedSize:   int64(len(payload)),
		ExpectedSHA256: sha256Hex(payload),
		BaseVersion:    0,
		ChunkSize:      10,
	})
	resp = doReq(http.MethodPost, "/api/v1/upload/init", bytes.NewReader(initReq), map[string]string{
		"Content-Type":    "application/json",
		"Idempotency-Key": "idem-upload-1",
	})
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("upload init status=%d", resp.StatusCode)
	}
	var initRes contract.UploadInitResponse
	_ = json.NewDecoder(resp.Body).Decode(&initRes)
	_ = resp.Body.Close()
	if initRes.TotalChunks != 3 {
		t.Fatalf("expected 3 chunks, got %d", initRes.TotalChunks)
	}

	// 4. Reject bad chunk checksum, then upload valid chunks
	bad := doReq(http.MethodPut, fmt.Sprintf("/api/v1/upload/chunk/%s?index=0", initRes.UploadID),
		bytes.NewReader(payload[:10]), map[string]string{"X-Chunk-SHA256": "deadbeef"})
	if bad.StatusCode != http.StatusBadRequest {
		t.Fatalf("expected 400 on bad checksum, got %d", bad.StatusCode)
	}
	_ = bad.Body.Close()

	parts := [][]byte{payload[:10], payload[10:20], payload[20:]}
	for i, part := range parts {
		cr := doReq(http.MethodPut, fmt.Sprintf("/api/v1/upload/chunk/%s?index=%d", initRes.UploadID, i),
			bytes.NewReader(part), map[string]string{"X-Chunk-SHA256": sha256Hex(part)})
		if cr.StatusCode != http.StatusOK {
			t.Fatalf("chunk %d status=%d", i, cr.StatusCode)
		}
		_ = cr.Body.Close()
	}

	// 5. Status check before complete
	sr := doReq(http.MethodGet, "/api/v1/upload/status/"+initRes.UploadID, nil, nil)
	var stRes contract.UploadStatusResponse
	_ = json.NewDecoder(sr.Body).Decode(&stRes)
	_ = sr.Body.Close()
	if len(stRes.ReceivedChunks) != 3 {
		t.Fatalf("expected 3 received chunks, got %v", stRes.ReceivedChunks)
	}

	// 6. Complete upload
	compReq, _ := json.Marshal(contract.UploadCompleteRequest{UploadID: initRes.UploadID})
	compResp := doReq(http.MethodPost, "/api/v1/upload/complete", bytes.NewReader(compReq), map[string]string{"Content-Type": "application/json"})
	if compResp.StatusCode != http.StatusOK {
		t.Fatalf("complete status=%d", compResp.StatusCode)
	}
	var compRes contract.UploadCompleteResponse
	_ = json.NewDecoder(compResp.Body).Decode(&compRes)
	_ = compResp.Body.Close()
	if compRes.Version != 1 || compRes.SHA256Hash != sha256Hex(payload) {
		t.Fatalf("unexpected complete response: %+v", compRes)
	}

	// 7. Instant dedup on same hash & path
	dedupResp := doReq(http.MethodPost, "/api/v1/upload/init", bytes.NewReader(initReq), map[string]string{"Content-Type": "application/json"})
	var dedupRes contract.UploadInitResponse
	_ = json.NewDecoder(dedupResp.Body).Decode(&dedupRes)
	_ = dedupResp.Body.Close()
	if dedupRes.Status != "already_exists" {
		t.Fatalf("expected already_exists, got %+v", dedupRes)
	}

	// 8. Range download (206 Partial Content)
	dlResp := doReq(http.MethodGet, "/api/v1/files/download?file_id="+compRes.FileID, nil, map[string]string{"Range": "bytes=20-24"})
	if dlResp.StatusCode != http.StatusPartialContent {
		t.Fatalf("expected 206, got %d", dlResp.StatusCode)
	}
	rangeData, _ := io.ReadAll(dlResp.Body)
	_ = dlResp.Body.Close()
	if string(rangeData) != "HELLO" {
		t.Fatalf("unexpected range data: %q", rangeData)
	}

	// 9. Rename + conflict check
	renReq, _ := json.Marshal(contract.RenameRequest{FileID: compRes.FileID, NewRelPath: "archive/sample.txt", BaseVersion: 1})
	renResp := doReq(http.MethodPost, "/api/v1/files/rename", bytes.NewReader(renReq), map[string]string{"Content-Type": "application/json"})
	if renResp.StatusCode != http.StatusOK {
		t.Fatalf("rename status=%d", renResp.StatusCode)
	}
	_ = renResp.Body.Close()

	// Stale rename -> 409
	renStale := doReq(http.MethodPost, "/api/v1/files/rename", bytes.NewReader(renReq), map[string]string{"Content-Type": "application/json"})
	if renStale.StatusCode != http.StatusConflict {
		t.Fatalf("expected 409 conflict, got %d", renStale.StatusCode)
	}
	_ = renStale.Body.Close()

	// 10. Soft delete & restore
	delResp := doReq(http.MethodDelete, "/api/v1/files/"+compRes.FileID+"?base_version=2", nil, nil)
	if delResp.StatusCode != http.StatusOK {
		t.Fatalf("delete status=%d", delResp.StatusCode)
	}
	_ = delResp.Body.Close()

	resResp := doReq(http.MethodPost, "/api/v1/files/"+compRes.FileID+"/restore", nil, nil)
	if resResp.StatusCode != http.StatusOK {
		t.Fatalf("restore status=%d", resResp.StatusCode)
	}
	_ = resResp.Body.Close()

	// 11. Manifest cursor contains all 4 events (upsert, rename, delete, restore)
	manResp := doReq(http.MethodGet, "/api/v1/sync/manifest?cursor=0&limit=10", nil, nil)
	var man contract.ManifestResponse
	_ = json.NewDecoder(manResp.Body).Decode(&man)
	_ = manResp.Body.Close()
	if len(man.Events) != 4 || man.NextCursor != 4 {
		t.Fatalf("unexpected manifest: %+v", man)
	}

	// 12. Logout revokes device token
	outResp := doReq(http.MethodPost, "/api/v1/auth/logout", nil, nil)
	if outResp.StatusCode != http.StatusNoContent {
		t.Fatalf("logout status=%d", outResp.StatusCode)
	}
	_ = outResp.Body.Close()

	afterRevoke := doReq(http.MethodGet, "/api/v1/sync/manifest?cursor=0", nil, nil)
	if afterRevoke.StatusCode != http.StatusUnauthorized {
		t.Fatalf("expected 401 after logout, got %d", afterRevoke.StatusCode)
	}
	_ = afterRevoke.Body.Close()
}

func TestLoginRateLimit(t *testing.T) {
	ts, _ := setupTestAPI(t, 2)
	body := []byte(`{"username":"admin","password":"wrong","client_id":"pc-x"}`)
	for i := 0; i < 2; i++ {
		r, err := ts.Client().Post(ts.URL+"/api/v1/auth/login", "application/json", bytes.NewReader(body))
		if err != nil {
			t.Fatal(err)
		}
		_ = r.Body.Close()
		if r.StatusCode != http.StatusUnauthorized {
			t.Fatalf("attempt %d: expected 401, got %d", i+1, r.StatusCode)
		}
	}
	r, err := ts.Client().Post(ts.URL+"/api/v1/auth/login", "application/json", bytes.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	_ = r.Body.Close()
	if r.StatusCode != http.StatusTooManyRequests {
		t.Fatalf("expected 429 rate limit, got %d", r.StatusCode)
	}
}
