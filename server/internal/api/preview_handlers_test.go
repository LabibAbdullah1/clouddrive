package api

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"testing"
)

func uploadTestBytes(t *testing.T, srv *Server, token, folder, name string, data []byte) string {
	t.Helper()
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	_ = mw.WriteField("folder", folder)
	fw, err := mw.CreateFormFile("file", name)
	if err != nil {
		t.Fatalf("create form file: %v", err)
	}
	_, _ = fw.Write(data)
	_ = mw.Close()

	req := httptest.NewRequest(http.MethodPost, "/api/v1/files/upload", &buf)
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Content-Type", mw.FormDataContentType())
	rec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("upload %s = %d %s", name, rec.Code, rec.Body.String())
	}
	var resp struct {
		FileID string `json:"file_id"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &resp)
	return resp.FileID
}

func TestPreviewAndExtractZip(t *testing.T) {
	srv, _, adminTok := newMultiUserTestServer(t)

	var zbuf bytes.Buffer
	zw := zip.NewWriter(&zbuf)
	f1, _ := zw.Create("docs/halo.txt")
	_, _ = f1.Write([]byte("isi halo"))
	f2, _ := zw.Create("../evil.txt")
	_, _ = f2.Write([]byte("zip slip"))
	_ = zw.Close()

	zipID := uploadTestBytes(t, srv, adminTok, "arsip", "paket.zip", zbuf.Bytes())

	// Preview ZIP
	rec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, authedReq(http.MethodGet, "/api/v1/files/"+zipID+"/preview-zip", adminTok, nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("preview-zip = %d %s", rec.Code, rec.Body.String())
	}
	var prev struct {
		Entries []zipEntryDTO `json:"entries"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &prev)
	if len(prev.Entries) != 2 {
		t.Fatalf("preview entries = %d, want 2", len(prev.Entries))
	}

	// Extract ZIP must extract valid entry and skip "../evil.txt".
	rec = httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, authedReq(http.MethodPost, "/api/v1/files/"+zipID+"/extract-zip", adminTok, map[string]string{}))
	if rec.Code != http.StatusOK {
		t.Fatalf("extract-zip = %d %s", rec.Code, rec.Body.String())
	}
	var ext struct {
		Extracted int `json:"extracted"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &ext)
	if ext.Extracted != 1 {
		t.Fatalf("extracted = %d, want 1 (zip slip skipped)", ext.Extracted)
	}
}

func TestPreviewXlsx(t *testing.T) {
	srv, _, adminTok := newMultiUserTestServer(t)

	var xbuf bytes.Buffer
	zw := zip.NewWriter(&xbuf)
	sst, _ := zw.Create("xl/sharedStrings.xml")
	_, _ = sst.Write([]byte(`<?xml version="1.0" encoding="UTF-8"?><sst><si><t>Nama</t></si><si><t>Nilai</t></si><si><t>Budi</t></si></sst>`))
	sh, _ := zw.Create("xl/worksheets/sheet1.xml")
	_, _ = sh.Write([]byte(`<?xml version="1.0" encoding="UTF-8"?><worksheet><sheetData><row r="1"><c r="A1" t="s"><v>0</v></c><c r="B1" t="s"><v>1</v></c></row><row r="2"><c r="A2" t="s"><v>2</v></c><c r="B2"><v>95</v></c></row></sheetData></worksheet>`))
	_ = zw.Close()

	xlsxID := uploadTestBytes(t, srv, adminTok, "", "nilai.xlsx", xbuf.Bytes())

	rec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, authedReq(http.MethodGet, "/api/v1/files/"+xlsxID+"/preview-xlsx", adminTok, nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("preview-xlsx = %d %s", rec.Code, rec.Body.String())
	}
	var resp struct {
		Rows [][]string `json:"rows"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &resp)
	if len(resp.Rows) != 2 || resp.Rows[0][0] != "Nama" || resp.Rows[1][1] != "95" {
		t.Fatalf("unexpected xlsx rows: %+v", resp.Rows)
	}
}
