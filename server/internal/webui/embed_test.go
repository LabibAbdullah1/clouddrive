package webui

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestEmbeddedStaticAssetsServed(t *testing.T) {
	h := Handler()
	checks := []struct {
		path string
		want string
	}{
		{"/", "text/html"},
		{"/static/styles.css", "text/css"},
		{"/static/icons.js", "javascript"},
		{"/static/api.js", "javascript"},
		{"/static/modals.js", "javascript"},
		{"/static/app.js", "javascript"},
	}

	for _, tc := range checks {
		req := httptest.NewRequest(http.MethodGet, tc.path, nil)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Errorf("%s status = %d, want 200", tc.path, rec.Code)
		}
		ct := rec.Header().Get("Content-Type")
		if !strings.Contains(strings.ToLower(ct), tc.want) {
			t.Errorf("%s Content-Type = %q, want substring %q", tc.path, ct, tc.want)
		}
	}

	// Unknown route returns 404
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/unknown", nil))
	if rec.Code != http.StatusNotFound {
		t.Errorf("/unknown status = %d, want 404", rec.Code)
	}
}
