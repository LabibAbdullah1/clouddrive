package webui

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestHandlerUnknownPathReturnsStyled404(t *testing.T) {
	req := httptest.NewRequest(http.MethodGet, "/path-paksa-tidak-ada", nil)
	rec := httptest.NewRecorder()
	Handler().ServeHTTP(rec, req)

	if rec.Code != http.StatusNotFound {
		t.Fatalf("status = %d, want 404", rec.Code)
	}
	if ct := rec.Header().Get("Content-Type"); !strings.Contains(ct, "text/html") {
		t.Fatalf("Content-Type = %q, want text/html", ct)
	}
	body := rec.Body.String()
	if !strings.Contains(body, "Halaman tidak ditemukan") || !strings.Contains(body, `href="/"`) {
		t.Fatalf("unexpected 404 body: %s", body)
	}
}
