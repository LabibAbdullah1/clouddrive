package api

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestMediaStreamTokenAndRangeSupport(t *testing.T) {
	srv, _, adminTok := newMultiUserTestServer(t)

	rec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, authedReq(http.MethodPost, "/api/v1/files/create", adminTok, map[string]string{
		"rel_path": "clip.mp4",
		"content":  "0123456789ABCDEF",
	}))
	if rec.Code != http.StatusCreated {
		t.Fatalf("create clip.mp4 = %d %s", rec.Code, rec.Body.String())
	}
	var created struct {
		FileID string `json:"file_id"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &created)

	// Mint signed media URL.
	rec = httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, authedReq(http.MethodPost, "/api/v1/files/"+created.FileID+"/media-token", adminTok, nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("media-token = %d %s", rec.Code, rec.Body.String())
	}
	var tok struct {
		URL string `json:"url"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &tok)
	if !strings.HasPrefix(tok.URL, "/api/v1/files/stream?") {
		t.Fatalf("unexpected stream url: %q", tok.URL)
	}

	// Range request must return 206 Partial Content with private cache headers.
	req := httptest.NewRequest(http.MethodGet, tok.URL, nil)
	req.Header.Set("Range", "bytes=0-5")
	rec = httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, req)
	if rec.Code != http.StatusPartialContent {
		t.Fatalf("range stream = %d %s, want 206", rec.Code, rec.Body.String())
	}
	if rec.Body.String() != "012345" {
		t.Fatalf("range body = %q, want 012345", rec.Body.String())
	}
	if cc := rec.Header().Get("Cache-Control"); !strings.Contains(cc, "max-age=3600") {
		t.Fatalf("Cache-Control = %q, want private max-age=3600", cc)
	}

	// Tampered signature must return 403.
	rec = httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, httptest.NewRequest(http.MethodGet, strings.Replace(tok.URL, "sig=", "sig=X", 1), nil))
	if rec.Code != http.StatusForbidden {
		t.Fatalf("tampered stream = %d, want 403", rec.Code)
	}

	// Strict isolation: another user cannot mint token for admin's file.
	rec = httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, authedReq(http.MethodPost, "/api/v1/admin/users", adminTok, map[string]any{
		"username":    "ani",
		"password":    "anipassword123",
		"quota_bytes": 1024 * 1024,
	}))
	if rec.Code != http.StatusCreated {
		t.Fatalf("create ani = %d %s", rec.Code, rec.Body.String())
	}
	aniTok := doLogin(t, srv, "ani", "anipassword123", "ani-web")
	rec = httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, authedReq(http.MethodPost, "/api/v1/files/"+created.FileID+"/media-token", aniTok, nil))
	if rec.Code != http.StatusNotFound {
		t.Fatalf("ani media-token admin file = %d, want 404", rec.Code)
	}
}
