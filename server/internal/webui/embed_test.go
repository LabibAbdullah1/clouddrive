package webui

import (
	"io/fs"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestEmbeddedStaticAssetsServed(t *testing.T) {
	h := Handler()

	rec := httptest.NewRequest(http.MethodGet, "/", nil)
	rw := httptest.NewRecorder()
	h.ServeHTTP(rw, rec)
	if rw.Code != http.StatusOK {
		t.Fatalf("/ status = %d, want 200", rw.Code)
	}
	if ct := rw.Header().Get("Content-Type"); !strings.Contains(strings.ToLower(ct), "text/html") {
		t.Fatalf("/ Content-Type = %q, want text/html", ct)
	}
	if !strings.Contains(rw.Body.String(), `id="root"`) {
		t.Fatalf("/ body missing React root mount element")
	}

	// Verify at least one JS and one CSS bundle in dist/assets are served with correct MIME types.
	entries, err := fs.ReadDir(assets, "dist/assets")
	if err != nil {
		t.Fatalf("read dist/assets: %v", err)
	}
	var checkedJS, checkedCSS bool
	for _, e := range entries {
		name := e.Name()
		want := ""
		if strings.HasSuffix(name, ".js") {
			want = "javascript"
			checkedJS = true
		} else if strings.HasSuffix(name, ".css") {
			want = "text/css"
			checkedCSS = true
		} else {
			continue
		}
		req := httptest.NewRequest(http.MethodGet, "/assets/"+name, nil)
		w := httptest.NewRecorder()
		h.ServeHTTP(w, req)
		if w.Code != http.StatusOK {
			t.Errorf("/assets/%s status = %d, want 200", name, w.Code)
		}
		if ct := strings.ToLower(w.Header().Get("Content-Type")); !strings.Contains(ct, want) {
			t.Errorf("/assets/%s Content-Type = %q, want %q", name, ct, want)
		}
	}
	if !checkedJS || !checkedCSS {
		t.Fatalf("expected embedded JS and CSS bundles in dist/assets (js=%v css=%v)", checkedJS, checkedCSS)
	}

	unknown := httptest.NewRecorder()
	h.ServeHTTP(unknown, httptest.NewRequest(http.MethodGet, "/unknown", nil))
	if unknown.Code != http.StatusNotFound {
		t.Errorf("/unknown status = %d, want 404", unknown.Code)
	}
}
