package webdav

import (
	"bytes"
	"context"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"clouddrive/server/internal/db"
	"golang.org/x/crypto/bcrypt"
)

func TestWebDAVUserIsolationAndPrivateQuota(t *testing.T) {
	dir := t.TempDir()
	store, err := db.Open(filepath.Join(dir, "clouddrive.db"))
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	defer store.Close()

	adminHash, _ := bcrypt.GenerateFromPassword([]byte("adminpass"), 4)
	if _, err := store.CreateUser(context.Background(), "admin", string(adminHash)); err != nil {
		t.Fatalf("create admin: %v", err)
	}
	budiHash, _ := bcrypt.GenerateFromPassword([]byte("budipass"), 4)
	if _, err := store.CreateUserWithOptions(context.Background(), "budi", string(budiHash), "user", "users/budi", 1024); err != nil {
		t.Fatalf("create budi: %v", err)
	}

	h := NewHandler(store, dir, 30)

	// Budi uploads a 10-byte file via WebDAV PUT.
	putReq := httptest.NewRequest(http.MethodPut, "/webdav/halo.txt", bytes.NewReader([]byte("0123456789")))
	putReq.SetBasicAuth("budi", "budipass")
	putRec := httptest.NewRecorder()
	h.ServeHTTP(putRec, putReq)
	if putRec.Code != http.StatusCreated && putRec.Code != http.StatusNoContent {
		t.Fatalf("budi PUT = %d %s", putRec.Code, putRec.Body.String())
	}

	// Recorded in SQLite under users/budi/halo.txt.
	if _, err := store.GetActiveFileByPath(context.Background(), "users/budi/halo.txt"); err != nil {
		t.Fatalf("expected users/budi/halo.txt in DB: %v", err)
	}

	// Budi's PROPFIND quota must report his private 1024-byte quota (10 used, 1014 available).
	propBody := `<?xml version="1.0"?><propfind xmlns="DAV:"><prop><quota-available-bytes/><quota-used-bytes/></prop></propfind>`
	pfReq := httptest.NewRequest("PROPFIND", "/webdav/", strings.NewReader(propBody))
	pfReq.Header.Set("Depth", "0")
	pfReq.SetBasicAuth("budi", "budipass")
	pfRec := httptest.NewRecorder()
	h.ServeHTTP(pfRec, pfReq)
	if pfRec.Code != http.StatusMultiStatus {
		t.Fatalf("budi PROPFIND = %d %s", pfRec.Code, pfRec.Body.String())
	}
	if !strings.Contains(pfRec.Body.String(), "<D:quota-available-bytes>1014</D:quota-available-bytes>") ||
		!strings.Contains(pfRec.Body.String(), "<D:quota-used-bytes>10</D:quota-used-bytes>") {
		t.Fatalf("expected private quota XML, got: %s", pfRec.Body.String())
	}

	// Strict isolation: admin listing /webdav/ must NOT see "users".
	adminPF := httptest.NewRequest("PROPFIND", "/webdav/", nil)
	adminPF.Header.Set("Depth", "1")
	adminPF.SetBasicAuth("admin", "adminpass")
	adminRec := httptest.NewRecorder()
	h.ServeHTTP(adminRec, adminPF)
	if strings.Contains(strings.ToLower(adminRec.Body.String()), "/webdav/users") {
		t.Fatalf("admin WebDAV leaked users/ directory: %s", adminRec.Body.String())
	}
}
