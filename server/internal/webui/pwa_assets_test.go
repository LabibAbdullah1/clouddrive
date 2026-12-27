package webui

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestPWAAssetsServed(t *testing.T) {
	h := Handler()
	cases := []struct {
		path string
		ct   string
	}{
		{"/manifest.webmanifest", "application/manifest+json"},
		{"/sw.js", "application/javascript; charset=utf-8"},
		{"/icon.svg", "image/svg+xml"},
		{"/icon-maskable.svg", "image/svg+xml"},
		{"/icon-192.png", "image/png"},
		{"/icon-512.png", "image/png"},
		{"/icon-maskable-512.png", "image/png"},
	}
	for _, tc := range cases {
		rec := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodGet, tc.path, nil)
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("%s: expected 200, got %d", tc.path, rec.Code)
		}
		if got := rec.Header().Get("Content-Type"); got != tc.ct {
			t.Fatalf("%s: expected Content-Type %q, got %q", tc.path, tc.ct, got)
		}
		if rec.Body.Len() == 0 {
			t.Fatalf("%s: empty body", tc.path)
		}
	}
}
