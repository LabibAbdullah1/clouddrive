package webui

import (
	"embed"
	"io/fs"
	"net/http"
	"strings"
)

//go:embed index.html static/*
var assets embed.FS

// Handler serves the modular CloudDrive Web File Manager UI and its embedded
// CSS/JS assets with zero external CDN or Node.js build step.
func Handler() http.Handler {
	indexHTML, err := assets.ReadFile("index.html")
	if err != nil {
		panic(err)
	}
	staticFS, err := fs.Sub(assets, "static")
	if err != nil {
		panic(err)
	}
	fileSrv := http.StripPrefix("/static/", http.FileServerFS(staticFS))

	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Referrer-Policy", "no-referrer")

		if strings.HasPrefix(r.URL.Path, "/static/") {
			w.Header().Set("Cache-Control", "public, max-age=3600")
			fileSrv.ServeHTTP(w, r)
			return
		}
		if r.URL.Path == "/" || r.URL.Path == "/index.html" {
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			w.Header().Set("Cache-Control", "no-cache")
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write(indexHTML)
			return
		}
		http.NotFound(w, r)
	})
}
