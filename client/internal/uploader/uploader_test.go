package uploader

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"sync"
	"testing"

	"clouddrive/client/internal/api"
	"clouddrive/shared/contract"
)

func TestUploadResumeAndRetry(t *testing.T) {
	tmp := t.TempDir()
	localFile := filepath.Join(tmp, "demo.bin")
	payload := []byte("0123456789abcdefghij")
	if err := os.WriteFile(localFile, payload, 0o644); err != nil {
		t.Fatal(err)
	}

	var mu sync.Mutex
	received := map[int][]byte{0: payload[:10]} // chunk 0 already on server
	failOnce := true
	uploadedChunks := []int{}

	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/api/v1/upload/status/up_resume":
			_ = json.NewEncoder(w).Encode(contract.UploadStatusResponse{
				UploadID:       "up_resume",
				Status:         "in_progress",
				ReceivedChunks: []int{0},
				TotalChunks:    2,
			})
		case r.Method == http.MethodPut && r.URL.Path == "/api/v1/upload/chunk/up_resume":
			idx, _ := strconv.Atoi(r.URL.Query().Get("index"))
			if failOnce {
				failOnce = false
				w.WriteHeader(http.StatusServiceUnavailable)
				_ = json.NewEncoder(w).Encode(contract.ErrorResponse{
					Error: contract.APIError{Code: "STORAGE_UNAVAILABLE", Message: "temp", Retryable: true},
				})
				return
			}
			b, _ := io.ReadAll(r.Body)
			received[idx] = b
			uploadedChunks = append(uploadedChunks, idx)
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte(`{}`))
		case r.Method == http.MethodPost && r.URL.Path == "/api/v1/upload/complete":
			_ = json.NewEncoder(w).Encode(contract.UploadCompleteResponse{
				FileID:     "f_1",
				RelPath:    "demo.bin",
				Version:    1,
				Seq:        1,
				SizeBytes:  int64(len(payload)),
				SHA256Hash: "ok",
			})
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer ts.Close()

	c := api.NewClient(ts.URL, "tok", "c1")
	res, err := UploadFile(context.Background(), c, localFile, "demo.bin", 0, 10, "up_resume")
	if err != nil {
		t.Fatalf("UploadFile: %v", err)
	}
	if res.FileID != "f_1" {
		t.Fatalf("unexpected result: %+v", res)
	}
	if len(uploadedChunks) != 1 || uploadedChunks[0] != 1 {
		t.Fatalf("expected only chunk 1 uploaded, got %v", uploadedChunks)
	}
}
