package api

import (
	"bytes"
	"encoding/json"
	"image"
	"image/color"
	"image/png"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"testing"
)

func makeTestPNG(t *testing.T, w, h int) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			img.SetRGBA(x, y, color.RGBA{R: uint8(x % 256), G: uint8(y % 256), B: 180, A: 255})
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func uploadMultipart(t *testing.T, srv *Server, token, folder, name string, data []byte) string {
	t.Helper()
	var body bytes.Buffer
	mw := multipart.NewWriter(&body)
	_ = mw.WriteField("folder", folder)
	fw, err := mw.CreateFormFile("file", name)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := fw.Write(data); err != nil {
		t.Fatal(err)
	}
	_ = mw.Close()

	req := httptest.NewRequest(http.MethodPost, "/api/v1/files/upload", &body)
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Content-Type", mw.FormDataContentType())
	rec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, req)
	if rec.Code != http.StatusOK && rec.Code != http.StatusCreated {
		t.Fatalf("upload %s failed: %d %s", name, rec.Code, rec.Body.String())
	}
	var resp struct {
		FileID string `json:"file_id"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatal(err)
	}
	return resp.FileID
}

func TestThumbAndStorageInsights(t *testing.T) {
	srv, _, adminTok := newMultiUserTestServer(t)

	pngBytes := makeTestPNG(t, 800, 600)
	fileID1 := uploadMultipart(t, srv, adminTok, "foto", "a.png", pngBytes)
	_ = uploadMultipart(t, srv, adminTok, "salinan", "a-copy.png", pngBytes)

	// Thumbnail returns smaller JPEG <= 320px without touching original.
	rec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, authedReq(http.MethodGet, "/api/v1/files/"+fileID1+"/thumb", adminTok, nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("thumb status = %d %s", rec.Code, rec.Body.String())
	}
	if ct := rec.Header().Get("Content-Type"); ct != "image/jpeg" {
		t.Fatalf("thumb content-type = %q, want image/jpeg", ct)
	}
	thumbImg, _, err := image.Decode(bytes.NewReader(rec.Body.Bytes()))
	if err != nil {
		t.Fatalf("decode thumb: %v", err)
	}
	if thumbImg.Bounds().Dx() > 320 || thumbImg.Bounds().Dy() > 320 {
		t.Fatalf("thumb too large: %dx%d", thumbImg.Bounds().Dx(), thumbImg.Bounds().Dy())
	}

	// Storage insights detects the duplicate pair and reports image breakdown.
	rec2 := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec2, authedReq(http.MethodGet, "/api/v1/storage/insights", adminTok, nil))
	if rec2.Code != http.StatusOK {
		t.Fatalf("insights status = %d %s", rec2.Code, rec2.Body.String())
	}
	var ins storageInsightsDTO
	if err := json.Unmarshal(rec2.Body.Bytes(), &ins); err != nil {
		t.Fatal(err)
	}
	if ins.TotalFiles < 2 {
		t.Fatalf("expected >=2 files, got %d", ins.TotalFiles)
	}
	if len(ins.Duplicates) != 1 || len(ins.Duplicates[0].Files) != 2 {
		t.Fatalf("expected 1 duplicate group with 2 files, got %+v", ins.Duplicates)
	}
	if ins.TotalWastedBytes != int64(len(pngBytes)) {
		t.Fatalf("wasted = %d, want %d", ins.TotalWastedBytes, len(pngBytes))
	}
}
