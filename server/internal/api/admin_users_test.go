package api

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"

	"clouddrive/server/internal/db"
	"clouddrive/server/internal/storage"
	"golang.org/x/crypto/bcrypt"
)

func newMultiUserTestServer(t *testing.T) (*Server, *db.Store, string) {
	t.Helper()
	dir := t.TempDir()
	store, err := db.Open(filepath.Join(dir, "clouddrive.db"))
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	t.Cleanup(func() { _ = store.Close() })
	blobs := storage.NewLocalStore(filepath.Join(dir, "blobs"))
	if err := blobs.EnsureDirs(); err != nil {
		t.Fatalf("EnsureDirs: %v", err)
	}
	hash, _ := bcrypt.GenerateFromPassword([]byte("adminpass123"), 4)
	if _, err := store.CreateUser(context.Background(), "admin", string(hash)); err != nil {
		t.Fatalf("create admin: %v", err)
	}
	srv := NewServer(store, blobs, DefaultConfig())
	token := doLogin(t, srv, "admin", "adminpass123", "admin-pc")
	return srv, store, token
}

func doLogin(t *testing.T, srv *Server, username, password, clientID string) string {
	t.Helper()
	body, _ := json.Marshal(map[string]string{
		"username":  username,
		"password":  password,
		"client_id": clientID,
	})
	req := httptest.NewRequest(http.MethodPost, "/api/v1/auth/login", bytes.NewReader(body))
	rec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("login %s failed: %d %s", username, rec.Code, rec.Body.String())
	}
	var resp struct {
		AccessToken string `json:"access_token"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &resp)
	return resp.AccessToken
}

func authedReq(method, path, token string, payload any) *http.Request {
	var body []byte
	if payload != nil {
		body, _ = json.Marshal(payload)
	}
	req := httptest.NewRequest(method, path, bytes.NewReader(body))
	req.Header.Set("Authorization", "Bearer "+token)
	if payload != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	return req
}

func TestMultiUserStrictIsolationAndQuota(t *testing.T) {
	srv, _, adminTok := newMultiUserTestServer(t)

	// Admin creates a personal file.
	rec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, authedReq(http.MethodPost, "/api/v1/files/create", adminTok, map[string]string{
		"rel_path": "rahasia-admin.txt",
		"content":  "milik admin",
	}))
	if rec.Code != http.StatusCreated {
		t.Fatalf("admin create file: %d %s", rec.Code, rec.Body.String())
	}
	var adminFile struct {
		FileID string `json:"file_id"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &adminFile)

	// Admin creates user "budi" with a 100-byte quota.
	rec = httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, authedReq(http.MethodPost, "/api/v1/admin/users", adminTok, map[string]any{
		"username":    "budi",
		"password":    "budipass123",
		"role":        "user",
		"quota_bytes": 100,
	}))
	if rec.Code != http.StatusCreated {
		t.Fatalf("create budi: %d %s", rec.Code, rec.Body.String())
	}
	var budi struct {
		UserID string `json:"user_id"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &budi)

	// Budi logs in and must be blocked from admin endpoints.
	budiTok := doLogin(t, srv, "budi", "budipass123", "budi-laptop")
	rec = httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, authedReq(http.MethodGet, "/api/v1/admin/users", budiTok, nil))
	if rec.Code != http.StatusForbidden {
		t.Fatalf("budi GET /admin/users = %d, want 403", rec.Code)
	}

	// Budi's quota endpoint returns his 100-byte quota, never the host disk size.
	rec = httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, authedReq(http.MethodGet, "/api/v1/storage/quota", budiTok, nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("budi quota = %d %s", rec.Code, rec.Body.String())
	}
	var q struct {
		TotalBytes uint64 `json:"total_bytes"`
		UsedBytes  uint64 `json:"used_bytes"`
		FreeBytes  uint64 `json:"free_bytes"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &q)
	if q.TotalBytes != 100 || q.FreeBytes != 100 {
		t.Fatalf("budi quota mismatch: %+v", q)
	}

	// Budi cannot see or download admin's file.
	rec = httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, authedReq(http.MethodGet, "/api/v1/files/download?file_id="+adminFile.FileID, budiTok, nil))
	if rec.Code != http.StatusNotFound {
		t.Fatalf("budi download admin file = %d, want 404", rec.Code)
	}

	// Budi creates a 40-byte file (allowed).
	rec = httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, authedReq(http.MethodPost, "/api/v1/files/create", budiTok, map[string]string{
		"rel_path": "catatan.txt",
		"content":  "0123456789012345678901234567890123456789",
	}))
	if rec.Code != http.StatusCreated {
		t.Fatalf("budi create within quota = %d %s", rec.Code, rec.Body.String())
	}

	// Budi tries to exceed 100-byte quota (must return 507).
	rec = httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, authedReq(http.MethodPost, "/api/v1/files/create", budiTok, map[string]string{
		"rel_path": "besar.txt",
		"content":  "0123456789012345678901234567890123456789012345678901234567890123456789",
	}))
	if rec.Code != http.StatusInsufficientStorage {
		t.Fatalf("budi exceed quota = %d, want 507", rec.Code)
	}

	// Strict isolation: admin's file listing must NOT include budi's users/budi/catatan.txt.
	rec = httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, authedReq(http.MethodGet, "/api/v1/files", adminTok, nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("admin list files = %d", rec.Code)
	}
	if bytes.Contains(rec.Body.Bytes(), []byte("users/budi")) || bytes.Contains(rec.Body.Bytes(), []byte("catatan.txt")) {
		t.Fatalf("strict isolation violated: admin saw budi's files: %s", rec.Body.String())
	}

	// Admin increases budi's quota to 500 bytes, now besar.txt succeeds.
	rec = httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, authedReq(http.MethodPatch, "/api/v1/admin/users/"+budi.UserID+"/quota", adminTok, map[string]int64{
		"quota_bytes": 500,
	}))
	if rec.Code != http.StatusNoContent {
		t.Fatalf("update budi quota = %d %s", rec.Code, rec.Body.String())
	}
	rec = httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, authedReq(http.MethodPost, "/api/v1/files/create", budiTok, map[string]string{
		"rel_path": "besar.txt",
		"content":  "0123456789012345678901234567890123456789012345678901234567890123456789",
	}))
	if rec.Code != http.StatusCreated {
		t.Fatalf("budi create after quota bump = %d %s", rec.Code, rec.Body.String())
	}

	// Admin resets budi's password -> old token must be revoked (401).
	rec = httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, authedReq(http.MethodPatch, "/api/v1/admin/users/"+budi.UserID+"/password", adminTok, map[string]string{
		"password": "newbudipass999",
	}))
	if rec.Code != http.StatusNoContent {
		t.Fatalf("reset budi password = %d %s", rec.Code, rec.Body.String())
	}
	rec = httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, authedReq(http.MethodGet, "/api/v1/files", budiTok, nil))
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("revoked token after password reset = %d, want 401", rec.Code)
	}
	_ = doLogin(t, srv, "budi", "newbudipass999", "budi-laptop-2")

	// Bulk download-zip must only include files within the caller's scope.
	budiTok2 := doLogin(t, srv, "budi", "newbudipass999", "budi-laptop-3")
	rec = httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, authedReq(http.MethodPost, "/api/v1/files/download-zip", budiTok2, map[string]any{
		"file_ids": []string{adminFile.FileID},
	}))
	if rec.Code != http.StatusNotFound {
		t.Fatalf("budi download-zip admin file = %d, want 404", rec.Code)
	}
}

func TestMultiDeviceWebLoginAndIsolation(t *testing.T) {
	srv, _, _ := newMultiUserTestServer(t)

	// Same user logs in from two distinct web browsers (plus admin-pc from helper).
	tokA := doLogin(t, srv, "admin", "adminpass123", "web-aaa111")
	tokB := doLogin(t, srv, "admin", "adminpass123", "web-bbb222")

	// All 3 devices must stay active and appear in GET /api/v1/devices.
	rec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, authedReq(http.MethodGet, "/api/v1/devices", tokB, nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("list devices = %d %s", rec.Code, rec.Body.String())
	}
	var devResp struct {
		Devices []struct {
			ClientID  string `json:"client_id"`
			IsCurrent bool   `json:"is_current"`
		} `json:"devices"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &devResp); err != nil {
		t.Fatalf("decode devices: %v", err)
	}
	if len(devResp.Devices) != 3 {
		t.Fatalf("want 3 active devices, got %d: %s", len(devResp.Devices), rec.Body.String())
	}

	// Revoking web-aaa111 must only invalidate tokA, leaving tokB active.
	rec = httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, authedReq(http.MethodDelete, "/api/v1/devices/web-aaa111", tokB, nil))
	if rec.Code != http.StatusNoContent {
		t.Fatalf("revoke device = %d %s", rec.Code, rec.Body.String())
	}
	rec = httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, authedReq(http.MethodGet, "/api/v1/files", tokA, nil))
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("revoked tokA = %d, want 401", rec.Code)
	}
	rec = httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, authedReq(http.MethodGet, "/api/v1/files", tokB, nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("active tokB = %d, want 200", rec.Code)
	}

	// Two different users sending legacy client_id "web-ui" must not overwrite each other.
	rec = httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, authedReq(http.MethodPost, "/api/v1/admin/users", tokB, map[string]any{
		"username":    "sari",
		"password":    "saripassword123",
		"quota_bytes": 1024,
	}))
	if rec.Code != http.StatusCreated {
		t.Fatalf("create sari = %d %s", rec.Code, rec.Body.String())
	}
	adminLegacy := doLogin(t, srv, "admin", "adminpass123", "web-ui")
	sariLegacy := doLogin(t, srv, "sari", "saripassword123", "web-ui")

	rec = httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, authedReq(http.MethodGet, "/api/v1/files", adminLegacy, nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("adminLegacy = %d, want 200", rec.Code)
	}
	rec = httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, authedReq(http.MethodGet, "/api/v1/files", sariLegacy, nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("sariLegacy = %d, want 200", rec.Code)
	}
}

func TestAdminUpdateUsernameKeepsRootPrefix(t *testing.T) {
	srv, _, adminTok := newMultiUserTestServer(t)

	// Create user "rina" and store a file in her private space.
	rec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, authedReq(http.MethodPost, "/api/v1/admin/users", adminTok, map[string]any{
		"username":    "rina",
		"password":    "rinapassword123",
		"quota_bytes": 1024 * 1024,
	}))
	if rec.Code != http.StatusCreated {
		t.Fatalf("create rina = %d %s", rec.Code, rec.Body.String())
	}
	var rina struct {
		UserID string `json:"user_id"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &rina)
	rinaTok := doLogin(t, srv, "rina", "rinapassword123", "rina-web")

	rec = httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, authedReq(http.MethodPost, "/api/v1/files/create", rinaTok, map[string]string{
		"rel_path": "catatan.txt",
		"content":  "tetap aman",
	}))
	if rec.Code != http.StatusCreated {
		t.Fatalf("rina create file = %d %s", rec.Code, rec.Body.String())
	}

	// Rename "rina" -> "rinabaru".
	rec = httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, authedReq(http.MethodPatch, "/api/v1/admin/users/"+rina.UserID+"/username", adminTok, map[string]string{
		"username": "rinabaru",
	}))
	if rec.Code != http.StatusNoContent {
		t.Fatalf("rename username = %d %s", rec.Code, rec.Body.String())
	}

	// Old username login must fail (401).
	oldBody, _ := json.Marshal(map[string]string{
		"username":  "rina",
		"password":  "rinapassword123",
		"client_id": "rina-old",
	})
	rec = httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/v1/auth/login", bytes.NewReader(oldBody)))
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("old username login = %d, want 401", rec.Code)
	}

	// New username login succeeds and sees the original file intact.
	newTok := doLogin(t, srv, "rinabaru", "rinapassword123", "rina-new")
	rec = httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, authedReq(http.MethodGet, "/api/v1/files", newTok, nil))
	if rec.Code != http.StatusOK || !bytes.Contains(rec.Body.Bytes(), []byte("catatan.txt")) {
		t.Fatalf("expected original file under renamed user, got %d %s", rec.Code, rec.Body.String())
	}

	// Renaming to existing username "admin" must be rejected.
	rec = httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, authedReq(http.MethodPatch, "/api/v1/admin/users/"+rina.UserID+"/username", adminTok, map[string]string{
		"username": "admin",
	}))
	if rec.Code != http.StatusBadRequest && rec.Code != http.StatusConflict {
		t.Fatalf("rename to reserved/existing = %d, want 400/409", rec.Code)
	}
}
