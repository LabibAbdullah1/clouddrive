package api

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestPhase1CopyMoveFolderAndEmptyTrash(t *testing.T) {
	srv, _, adminTok := newMultiUserTestServer(t)

	// Create two files inside folder "proj".
	rec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, authedReq(http.MethodPost, "/api/v1/files/create", adminTok, map[string]string{
		"rel_path": "proj/a.txt",
		"content":  "hello a",
	}))
	if rec.Code != http.StatusCreated {
		t.Fatalf("create a.txt: %d %s", rec.Code, rec.Body.String())
	}
	var fileA struct {
		FileID string `json:"file_id"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &fileA)

	// Copy file into root -> should create "a.txt".
	rec = httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, authedReq(http.MethodPost, "/api/v1/files/copy", adminTok, map[string]string{
		"file_id":     fileA.FileID,
		"dest_folder": "",
	}))
	if rec.Code != http.StatusCreated {
		t.Fatalf("copy file: %d %s", rec.Code, rec.Body.String())
	}

	// Copy folder "proj" into "backup".
	rec = httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, authedReq(http.MethodPost, "/api/v1/folders/copy", adminTok, map[string]string{
		"folder_path": "proj",
		"dest_folder": "backup",
	}))
	if rec.Code != http.StatusCreated {
		t.Fatalf("copy folder: %d %s", rec.Code, rec.Body.String())
	}

	// Anti-loop: moving "proj" inside "proj/sub" must be rejected with 400.
	rec = httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, authedReq(http.MethodPost, "/api/v1/folders/move", adminTok, map[string]string{
		"folder_path": "proj",
		"dest_folder": "proj/sub",
	}))
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("anti-loop move = %d, want 400", rec.Code)
	}

	// Move folder "proj" into "archive".
	rec = httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, authedReq(http.MethodPost, "/api/v1/folders/move", adminTok, map[string]string{
		"folder_path": "proj",
		"dest_folder": "archive",
	}))
	if rec.Code != http.StatusOK {
		t.Fatalf("move folder: %d %s", rec.Code, rec.Body.String())
	}

	// Delete fileA and then Empty Trash.
	rec = httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, authedReq(http.MethodDelete, "/api/v1/files/"+fileA.FileID, adminTok, nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("delete fileA: %d %s", rec.Code, rec.Body.String())
	}
	rec = httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, authedReq(http.MethodDelete, "/api/v1/files/trash", adminTok, nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("empty trash: %d %s", rec.Code, rec.Body.String())
	}
	var emptied struct {
		Purged int `json:"purged"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &emptied)
	if emptied.Purged != 1 {
		t.Fatalf("empty trash purged = %d, want 1", emptied.Purged)
	}
}
