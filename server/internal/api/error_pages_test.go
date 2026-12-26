package api

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
)

func TestShareUnlockWrongPasswordAndErrorPages(t *testing.T) {
	srv, _, adminTok := newMultiUserTestServer(t)

	// Create a file and a password-protected share link.
	rec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, authedReq(http.MethodPost, "/api/v1/files/create", adminTok, map[string]string{
		"rel_path": "rahasia.txt",
		"content":  "isi rahasia",
	}))
	if rec.Code != http.StatusCreated {
		t.Fatalf("create file = %d %s", rec.Code, rec.Body.String())
	}
	var created struct {
		FileID string `json:"file_id"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &created); err != nil {
		t.Fatalf("decode created: %v", err)
	}

	rec = httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, authedReq(http.MethodPost, "/api/v1/shares", adminTok, map[string]any{
		"file_id":          created.FileID,
		"password":         "benar123",
		"expires_in_hours": 24,
	}))
	if rec.Code != http.StatusCreated {
		t.Fatalf("create share = %d %s", rec.Code, rec.Body.String())
	}
	var sh struct {
		SharePath string `json:"share_path"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &sh); err != nil {
		t.Fatalf("decode share: %v", err)
	}
	parsed, err := url.Parse(sh.SharePath)
	if err != nil {
		t.Fatalf("parse share_path: %v", err)
	}
	unlockURL := parsed.Path + "/unlock?" + parsed.RawQuery

	// Wrong password must return styled HTML with the form intact (not blank plain text).
	form := url.Values{"password": {"salah"}}
	req := httptest.NewRequest(http.MethodPost, unlockURL, strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.RemoteAddr = "198.51.100.10:1234"
	rec = httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, req)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("wrong pw status = %d, want 401", rec.Code)
	}
	if ct := rec.Header().Get("Content-Type"); !strings.Contains(ct, "text/html") {
		t.Fatalf("wrong pw Content-Type = %q, want text/html", ct)
	}
	body := rec.Body.String()
	if !strings.Contains(body, `method="POST"`) || !strings.Contains(body, "Password salah") {
		t.Fatalf("expected inline password form + error, got: %s", body)
	}

	// Exhaust remaining attempts to trigger rate limit 429 inline HTML.
	var lastCode int
	var lastRec *httptest.ResponseRecorder
	for i := 0; i < 6; i++ {
		r2 := httptest.NewRequest(http.MethodPost, unlockURL, strings.NewReader(form.Encode()))
		r2.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		r2.RemoteAddr = "198.51.100.10:1234"
		w2 := httptest.NewRecorder()
		srv.Handler().ServeHTTP(w2, r2)
		lastCode = w2.Code
		lastRec = w2
		if lastCode == http.StatusTooManyRequests {
			break
		}
	}
	if lastCode != http.StatusTooManyRequests {
		t.Fatalf("expected 429 after repeated failures, got %d", lastCode)
	}
	if lastRec.Header().Get("Retry-After") == "" {
		t.Fatalf("expected Retry-After header on 429")
	}
	if !strings.Contains(lastRec.Body.String(), "Terlalu banyak percobaan password") {
		t.Fatalf("expected inline rate-limit message, got: %s", lastRec.Body.String())
	}

	// Tampered share URL as browser navigation returns styled HTML 403.
	rec = httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/s/faketoken?exp=9999999999&sig=bad", nil))
	if rec.Code != http.StatusForbidden {
		t.Fatalf("bad sig status = %d, want 403", rec.Code)
	}
	if ct := rec.Header().Get("Content-Type"); !strings.Contains(ct, "text/html") {
		t.Fatalf("bad sig nav Content-Type = %q, want text/html", ct)
	}

	// Tampered share /data AJAX request returns JSON 403.
	rec = httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/s/faketoken/data?exp=9999999999&sig=bad", nil))
	if rec.Code != http.StatusForbidden {
		t.Fatalf("bad sig data status = %d, want 403", rec.Code)
	}
	if ct := rec.Header().Get("Content-Type"); !strings.Contains(ct, "application/json") {
		t.Fatalf("bad sig data Content-Type = %q, want application/json", ct)
	}
}
