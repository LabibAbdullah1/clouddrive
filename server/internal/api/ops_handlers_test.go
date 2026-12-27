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

func TestRenameAndDeleteFolderEndpoints(t *testing.T) {
	srv, _, adminTok := newMultiUserTestServer(t)

	// Create folder "lama" with a .keep marker and a file.
	for _, item := range []map[string]string{
		{"rel_path": "lama/.keep", "content": ""},
		{"rel_path": "lama/note.txt", "content": "catatan"},
	} {
		rec := httptest.NewRecorder()
		srv.Handler().ServeHTTP(rec, authedReq(http.MethodPost, "/api/v1/files/create", adminTok, item))
		if rec.Code != http.StatusCreated {
			t.Fatalf("create %s: %d %s", item["rel_path"], rec.Code, rec.Body.String())
		}
	}

	// Invalid rename (contains slash) must return 400.
	rec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, authedReq(http.MethodPost, "/api/v1/folders/rename", adminTok, map[string]string{
		"folder_path": "lama",
		"new_name":    "sub/baru",
	}))
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("invalid rename = %d, want 400", rec.Code)
	}

	// Rename "lama" -> "baru".
	rec = httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, authedReq(http.MethodPost, "/api/v1/folders/rename", adminTok, map[string]string{
		"folder_path": "lama",
		"new_name":    "baru",
	}))
	if rec.Code != http.StatusOK {
		t.Fatalf("rename folder = %d %s", rec.Code, rec.Body.String())
	}
	var renResp struct {
		Renamed    int    `json:"renamed"`
		FolderPath string `json:"folder_path"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &renResp)
	if renResp.Renamed != 2 || renResp.FolderPath != "baru" {
		t.Fatalf("unexpected rename response: %+v", renResp)
	}

	// Create user "budi" and ensure budi cannot delete admin's "baru".
	rec = httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, authedReq(http.MethodPost, "/api/v1/admin/users", adminTok, map[string]any{
		"username":    "budi",
		"password":    "budipassword123",
		"quota_bytes": 1024,
	}))
	if rec.Code != http.StatusCreated {
		t.Fatalf("create budi = %d %s", rec.Code, rec.Body.String())
	}
	budiTok := doLogin(t, srv, "budi", "budipassword123", "budi-web")
	rec = httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, authedReq(http.MethodDelete, "/api/v1/folders?path=baru", budiTok, nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("budi delete non-existent in scope = %d %s", rec.Code, rec.Body.String())
	}
	var budiDel struct {
		Deleted int `json:"deleted"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &budiDel)
	if budiDel.Deleted != 0 {
		t.Fatalf("isolation violated: budi deleted %d of admin's files", budiDel.Deleted)
	}

	// Admin deletes "baru" atomically -> both files moved to trash.
	rec = httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, authedReq(http.MethodDelete, "/api/v1/folders?path=baru", adminTok, nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("delete folder = %d %s", rec.Code, rec.Body.String())
	}
	var delResp struct {
		Deleted int `json:"deleted"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &delResp)
	if delResp.Deleted != 2 {
		t.Fatalf("delete folder deleted = %d, want 2", delResp.Deleted)
	}

	// Active listing must now be empty.
	rec = httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, authedReq(http.MethodGet, "/api/v1/files", adminTok, nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("list files = %d", rec.Code)
	}
	var listResp struct {
		Files []any `json:"files"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &listResp)
	if len(listResp.Files) != 0 {
		t.Fatalf("expected 0 active files after folder delete, got %d", len(listResp.Files))
	}
}

func TestSaveUnchangedContentDoesNotBumpVersion(t *testing.T) {
	srv, _, adminTok := newMultiUserTestServer(t)

	rec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, authedReq(http.MethodPost, "/api/v1/files/create", adminTok, map[string]string{
		"rel_path": "catatan.md",
		"content":  "# Judul\nisi awal",
	}))
	if rec.Code != http.StatusCreated {
		t.Fatalf("create catatan.md = %d %s", rec.Code, rec.Body.String())
	}
	var created struct {
		FileID  string `json:"file_id"`
		Version int64  `json:"version"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &created)

	// Saving identical content must NOT bump version.
	rec = httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, authedReq(http.MethodPut, "/api/v1/files/"+created.FileID+"/content", adminTok, map[string]any{
		"content":      "# Judul\nisi awal",
		"base_version": created.Version,
	}))
	if rec.Code != http.StatusOK {
		t.Fatalf("save unchanged = %d %s", rec.Code, rec.Body.String())
	}
	var same struct {
		Version   int64 `json:"version"`
		Unchanged bool  `json:"unchanged"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &same)
	if !same.Unchanged || same.Version != created.Version {
		t.Fatalf("expected unchanged version %d, got %+v", created.Version, same)
	}

	// Saving actually modified content MUST bump version once.
	rec = httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, authedReq(http.MethodPut, "/api/v1/files/"+created.FileID+"/content", adminTok, map[string]any{
		"content":      "# Judul\nisi baru",
		"base_version": created.Version,
	}))
	if rec.Code != http.StatusOK {
		t.Fatalf("save changed = %d %s", rec.Code, rec.Body.String())
	}
	var updated struct {
		Version int64 `json:"version"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &updated)
	if updated.Version != created.Version+1 {
		t.Fatalf("expected bumped version %d, got %d", created.Version+1, updated.Version)
	}
}
