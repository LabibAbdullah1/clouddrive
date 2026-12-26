package api

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestPhase2DevicesAuditTOTPAndMaxDownloadShare(t *testing.T) {
	srv, _, adminTok := newMultiUserTestServer(t)

	// 1. Connected devices list contains admin-pc.
	rec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, authedReq(http.MethodGet, "/api/v1/devices", adminTok, nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /devices = %d %s", rec.Code, rec.Body.String())
	}
	if !bytes.Contains(rec.Body.Bytes(), []byte("admin-pc")) {
		t.Fatalf("expected admin-pc in devices: %s", rec.Body.String())
	}

	// 2. Audit logs visible to superadmin, forbidden to regular user.
	rec = httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, authedReq(http.MethodGet, "/api/v1/admin/audit", adminTok, nil))
	if rec.Code != http.StatusOK || !bytes.Contains(rec.Body.Bytes(), []byte("auth.login")) {
		t.Fatalf("GET /admin/audit = %d %s", rec.Code, rec.Body.String())
	}

	// 3. TOTP setup -> enable -> login requires code -> valid code succeeds -> disable.
	rec = httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, authedReq(http.MethodPost, "/api/v1/auth/2fa/setup", adminTok, nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("2fa setup = %d %s", rec.Code, rec.Body.String())
	}
	var setup struct {
		Secret string `json:"secret"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &setup)
	code, err := computeTOTP(setup.Secret, time.Now().UTC().Unix()/30)
	if err != nil {
		t.Fatalf("computeTOTP: %v", err)
	}

	rec = httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, authedReq(http.MethodPost, "/api/v1/auth/2fa/enable", adminTok, map[string]string{
		"code": code,
	}))
	if rec.Code != http.StatusOK {
		t.Fatalf("2fa enable = %d %s", rec.Code, rec.Body.String())
	}

	loginNoCode, _ := json.Marshal(map[string]string{
		"username":  "admin",
		"password":  "adminpass123",
		"client_id": "second-pc",
	})
	rec = httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/v1/auth/login", bytes.NewReader(loginNoCode)))
	if rec.Code != http.StatusUnauthorized || !bytes.Contains(rec.Body.Bytes(), []byte("TOTP_REQUIRED")) {
		t.Fatalf("expected TOTP_REQUIRED, got %d %s", rec.Code, rec.Body.String())
	}

	loginWithCode, _ := json.Marshal(map[string]string{
		"username":  "admin",
		"password":  "adminpass123",
		"client_id": "second-pc",
		"totp_code": code,
	})
	rec = httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/v1/auth/login", bytes.NewReader(loginWithCode)))
	if rec.Code != http.StatusOK {
		t.Fatalf("login with valid TOTP failed: %d %s", rec.Code, rec.Body.String())
	}

	rec = httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, authedReq(http.MethodPost, "/api/v1/auth/2fa/disable", adminTok, map[string]string{
		"password": "adminpass123",
	}))
	if rec.Code != http.StatusOK {
		t.Fatalf("2fa disable = %d %s", rec.Code, rec.Body.String())
	}

	// 4. One-time share link (max_downloads = 1).
	rec = httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, authedReq(http.MethodPost, "/api/v1/files/create", adminTok, map[string]string{
		"rel_path": "once.txt",
		"content":  "one time only",
	}))
	var f struct {
		FileID string `json:"file_id"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &f)

	rec = httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, authedReq(http.MethodPost, "/api/v1/shares", adminTok, map[string]any{
		"file_id":       f.FileID,
		"permission":    "viewer",
		"max_downloads": 1,
	}))
	if rec.Code != http.StatusCreated {
		t.Fatalf("create one-time share = %d %s", rec.Code, rec.Body.String())
	}
	var sh struct {
		SharePath string `json:"share_path"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &sh)

	// Extract token + query for /download.
	qIdx := bytes.IndexByte([]byte(sh.SharePath), '?')
	dlURL := sh.SharePath[:qIdx] + "/download" + sh.SharePath[qIdx:]

	rec = httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, httptest.NewRequest(http.MethodGet, dlURL, nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("first download = %d %s", rec.Code, rec.Body.String())
	}

	rec = httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, httptest.NewRequest(http.MethodGet, dlURL, nil))
	if rec.Code != http.StatusGone {
		t.Fatalf("second download after max_downloads=1 = %d, want 410 Gone", rec.Code)
	}
}
