package api

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestHandleClientLatest(t *testing.T) {
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{
			"tag_name": "v5.1.0",
			"html_url": "https://github.com/example/clouddrive/releases/tag/v5.1.0",
			"assets": []map[string]any{
				{
					"name":                 "CloudDrive-Setup.exe",
					"size":                 1234567,
					"browser_download_url": "https://github.com/example/clouddrive/releases/download/v5.1.0/CloudDrive-Setup.exe",
				},
			},
		})
	}))
	defer ts.Close()

	prevURL := githubReleaseAPIURL
	githubReleaseAPIURL = ts.URL
	clientReleaseMu.Lock()
	clientReleaseFetched = time.Time{}
	clientReleaseMu.Unlock()
	defer func() {
		githubReleaseAPIURL = prevURL
		clientReleaseMu.Lock()
		clientReleaseFetched = time.Time{}
		clientReleaseMu.Unlock()
	}()

	srv, _, token := newMultiUserTestServer(t)
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/api/v1/client/latest", nil)
	req.Header.Set("Authorization", "Bearer "+token)
	srv.Handler().ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	var got clientReleaseInfo
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	if got.Version != "v5.1.0" || got.InstallerName != "CloudDrive-Setup.exe" || got.InstallerSize != 1234567 {
		t.Fatalf("unexpected release info: %+v", got)
	}
}
