package api

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestBatch4SuspendBackupOverviewAndComments(t *testing.T) {
	srv, _, adminTok := newMultiUserTestServer(t)

	// Create user "budi".
	rec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, authedReq(http.MethodPost, "/api/v1/admin/users", adminTok, map[string]any{
		"username":    "budi",
		"password":    "budipassword123",
		"quota_bytes": 1024 * 1024,
	}))
	if rec.Code != http.StatusCreated {
		t.Fatalf("create budi = %d %s", rec.Code, rec.Body.String())
	}
	var budi struct {
		UserID string `json:"user_id"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &budi)
	budiTok := doLogin(t, srv, "budi", "budipassword123", "budi-web")

	// Admin overview succeeds; regular user gets 403.
	rec = httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, authedReq(http.MethodGet, "/api/v1/admin/overview", adminTok, nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("overview = %d %s", rec.Code, rec.Body.String())
	}
	rec = httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, authedReq(http.MethodGet, "/api/v1/admin/overview", budiTok, nil))
	if rec.Code != http.StatusForbidden {
		t.Fatalf("budi overview = %d, want 403", rec.Code)
	}

	// Backup DB returns valid SQLite header.
	rec = httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, authedReq(http.MethodGet, "/api/v1/admin/backup-db", adminTok, nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("backup-db = %d %s", rec.Code, rec.Body.String())
	}
	if !bytes.HasPrefix(rec.Body.Bytes(), []byte("SQLite format 3\x00")) {
		t.Fatalf("backup-db did not return valid SQLite header")
	}

	// Suspend budi -> old token rejected, new login rejected 403.
	rec = httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, authedReq(http.MethodPatch, "/api/v1/admin/users/"+budi.UserID+"/suspend", adminTok, map[string]bool{
		"suspended": true,
	}))
	if rec.Code != http.StatusNoContent {
		t.Fatalf("suspend budi = %d %s", rec.Code, rec.Body.String())
	}
	rec = httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, authedReq(http.MethodGet, "/api/v1/files", budiTok, nil))
	if rec.Code != http.StatusUnauthorized && rec.Code != http.StatusForbidden {
		t.Fatalf("suspended token = %d, want 401/403", rec.Code)
	}
	body, _ := json.Marshal(map[string]string{
		"username":  "budi",
		"password":  "budipassword123",
		"client_id": "budi-web-2",
	})
	rec = httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/v1/auth/login", bytes.NewReader(body)))
	if rec.Code != http.StatusForbidden {
		t.Fatalf("suspended login = %d, want 403", rec.Code)
	}

	// Unsuspend budi -> login works again.
	rec = httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, authedReq(http.MethodPatch, "/api/v1/admin/users/"+budi.UserID+"/suspend", adminTok, map[string]bool{
		"suspended": false,
	}))
	if rec.Code != http.StatusNoContent {
		t.Fatalf("unsuspend budi = %d %s", rec.Code, rec.Body.String())
	}
	budiTok2 := doLogin(t, srv, "budi", "budipassword123", "budi-web-2")

	// Comments CRUD + isolation.
	rec = httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, authedReq(http.MethodPost, "/api/v1/files/create", budiTok2, map[string]string{
		"rel_path": "tugas.txt",
		"content":  "isi tugas",
	}))
	if rec.Code != http.StatusCreated {
		t.Fatalf("create tugas.txt = %d %s", rec.Code, rec.Body.String())
	}
	var f struct {
		FileID string `json:"file_id"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &f)

	rec = httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, authedReq(http.MethodPost, "/api/v1/files/"+f.FileID+"/comments", budiTok2, map[string]string{
		"body": "Perlu revisi halaman 2",
	}))
	if rec.Code != http.StatusCreated {
		t.Fatalf("add comment = %d %s", rec.Code, rec.Body.String())
	}
	var cmt struct {
		CommentID string `json:"comment_id"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &cmt)

	// Admin cannot read budi's private file comments (strict isolation).
	rec = httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, authedReq(http.MethodGet, "/api/v1/files/"+f.FileID+"/comments", adminTok, nil))
	if rec.Code != http.StatusNotFound {
		t.Fatalf("admin read budi comment = %d, want 404", rec.Code)
	}

	// Budi lists and deletes his comment.
	rec = httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, authedReq(http.MethodGet, "/api/v1/files/"+f.FileID+"/comments", budiTok2, nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("list comments = %d %s", rec.Code, rec.Body.String())
	}
	rec = httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, authedReq(http.MethodDelete, "/api/v1/files/"+f.FileID+"/comments/"+cmt.CommentID, budiTok2, nil))
	if rec.Code != http.StatusNoContent {
		t.Fatalf("delete comment = %d %s", rec.Code, rec.Body.String())
	}
}
