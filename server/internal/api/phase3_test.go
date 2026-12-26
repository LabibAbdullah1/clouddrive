package api

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestPhase3StarsAndFileVersioning(t *testing.T) {
	srv, _, adminTok := newMultiUserTestServer(t)

	// Create initial file (v1).
	rec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, authedReq(http.MethodPost, "/api/v1/files/create", adminTok, map[string]string{
		"rel_path": "notes.md",
		"content":  "version 1",
	}))
	if rec.Code != http.StatusCreated {
		t.Fatalf("create notes.md: %d %s", rec.Code, rec.Body.String())
	}
	var f struct {
		FileID string `json:"file_id"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &f)

	// Star -> list -> unstar.
	rec = httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, authedReq(http.MethodPost, "/api/v1/files/"+f.FileID+"/star", adminTok, nil))
	if rec.Code != http.StatusNoContent {
		t.Fatalf("star = %d", rec.Code)
	}
	rec = httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, authedReq(http.MethodGet, "/api/v1/files/stars", adminTok, nil))
	if rec.Code != http.StatusOK || !bytes.Contains(rec.Body.Bytes(), []byte(f.FileID)) {
		t.Fatalf("list stars = %d %s", rec.Code, rec.Body.String())
	}
	rec = httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, authedReq(http.MethodDelete, "/api/v1/files/"+f.FileID+"/star", adminTok, nil))
	if rec.Code != http.StatusNoContent {
		t.Fatalf("unstar = %d", rec.Code)
	}

	// Save 6 updates -> max 5 snapshots retained.
	for i := 2; i <= 7; i++ {
		rec = httptest.NewRecorder()
		srv.Handler().ServeHTTP(rec, authedReq(http.MethodPut, "/api/v1/files/"+f.FileID+"/content", adminTok, map[string]any{
			"content": fmt.Sprintf("version %d", i),
		}))
		if rec.Code != http.StatusOK {
			t.Fatalf("save v%d = %d %s", i, rec.Code, rec.Body.String())
		}
	}

	rec = httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, authedReq(http.MethodGet, "/api/v1/files/"+f.FileID+"/versions", adminTok, nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("list versions = %d %s", rec.Code, rec.Body.String())
	}
	var vers struct {
		Versions []struct {
			Version int64 `json:"version"`
		} `json:"versions"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &vers)
	if len(vers.Versions) != 5 {
		t.Fatalf("expected 5 pruned versions, got %d", len(vers.Versions))
	}

	// Restore oldest kept version (v2).
	oldest := vers.Versions[len(vers.Versions)-1].Version
	rec = httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, authedReq(http.MethodPost, fmt.Sprintf("/api/v1/files/%s/versions/%d/restore", f.FileID, oldest), adminTok, nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("restore v%d = %d %s", oldest, rec.Code, rec.Body.String())
	}

	rec = httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, authedReq(http.MethodGet, "/api/v1/files/download?file_id="+f.FileID, adminTok, nil))
	if rec.Code != http.StatusOK || rec.Body.String() != fmt.Sprintf("version %d", oldest) {
		t.Fatalf("restored content = %q, want %q", rec.Body.String(), fmt.Sprintf("version %d", oldest))
	}
}
