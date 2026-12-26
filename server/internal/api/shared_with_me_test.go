package api

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
)

func TestSharedWithMeFlow(t *testing.T) {
	srv, _, adminTok := newMultiUserTestServer(t)

	// Create friend user "budi".
	rec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, authedReq(http.MethodPost, "/api/v1/admin/users", adminTok, map[string]any{
		"username":    "budi",
		"password":    "budipass123",
		"role":        "user",
		"quota_bytes": 1024 * 1024,
	}))
	if rec.Code != http.StatusCreated {
		t.Fatalf("create budi: %d %s", rec.Code, rec.Body.String())
	}
	budiTok := doLogin(t, srv, "budi", "budipass123", "budi-pc")

	// Admin creates a file & shares it.
	rec = httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, authedReq(http.MethodPost, "/api/v1/files/create", adminTok, map[string]string{
		"rel_path": "collab.txt",
		"content":  "halo budi",
	}))
	var f struct {
		FileID string `json:"file_id"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &f)

	rec = httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, authedReq(http.MethodPost, "/api/v1/shares", adminTok, map[string]any{
		"file_id":    f.FileID,
		"permission": "viewer",
	}))
	if rec.Code != http.StatusCreated {
		t.Fatalf("create share: %d %s", rec.Code, rec.Body.String())
	}
	var sh struct {
		ShareID   string `json:"share_id"`
		SharePath string `json:"share_path"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &sh)

	u, _ := url.Parse(sh.SharePath)
	token := strings.TrimPrefix(u.Path, "/s/")
	claimPayload := map[string]string{
		"token": token,
		"exp":   u.Query().Get("exp"),
		"sig":   u.Query().Get("sig"),
	}

	// Owner claiming own share returns saved=false.
	rec = httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, authedReq(http.MethodPost, "/api/v1/shares/claim", adminTok, claimPayload))
	if rec.Code != http.StatusOK || !bytes.Contains(rec.Body.Bytes(), []byte(`"saved":false`)) {
		t.Fatalf("owner claim = %d %s", rec.Code, rec.Body.String())
	}

	// Budi claims share -> appears in Budi's received list.
	rec = httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, authedReq(http.MethodPost, "/api/v1/shares/claim", budiTok, claimPayload))
	if rec.Code != http.StatusOK || !bytes.Contains(rec.Body.Bytes(), []byte(`"saved":true`)) {
		t.Fatalf("budi claim = %d %s", rec.Code, rec.Body.String())
	}

	rec = httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, authedReq(http.MethodGet, "/api/v1/shares/received", budiTok, nil))
	if rec.Code != http.StatusOK || !bytes.Contains(rec.Body.Bytes(), []byte("collab.txt")) || !bytes.Contains(rec.Body.Bytes(), []byte("admin")) {
		t.Fatalf("budi received shares = %d %s", rec.Code, rec.Body.String())
	}

	// Owner revokes share -> automatically disappears from Budi's received list.
	rec = httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, authedReq(http.MethodDelete, "/api/v1/shares/"+sh.ShareID, adminTok, nil))
	if rec.Code != http.StatusNoContent {
		t.Fatalf("revoke share = %d", rec.Code)
	}
	rec = httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, authedReq(http.MethodGet, "/api/v1/shares/received", budiTok, nil))
	if rec.Code != http.StatusOK || bytes.Contains(rec.Body.Bytes(), []byte("collab.txt")) {
		t.Fatalf("revoked share still visible to budi: %s", rec.Body.String())
	}
}
