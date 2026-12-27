package webui

import (
	"embed"
	"io/fs"
	"net/http"
	"strings"
)

//go:embed all:dist
var assets embed.FS

// IndexHTML returns the compiled React entry document for server-side injection
// of non-sensitive Share Portal bootstrap state.
func IndexHTML() []byte {
	b, err := assets.ReadFile("dist/index.html")
	if err != nil {
		panic(err)
	}
	return b
}

// Handler serves the compiled React Web UI and its hashed static assets from the Go binary.
func Handler() http.Handler {
	indexHTML := IndexHTML()
	assetsFS, err := fs.Sub(assets, "dist/assets")
	if err != nil {
		panic(err)
	}
	fileSrv := http.StripPrefix("/assets/", http.FileServerFS(assetsFS))

	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Referrer-Policy", "no-referrer")

		if strings.HasPrefix(r.URL.Path, "/assets/") {
			w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
			fileSrv.ServeHTTP(w, r)
			return
		}
		switch r.URL.Path {
		case "/manifest.webmanifest", "/sw.js", "/icon.svg", "/icon-maskable.svg", "/icon-192.png", "/icon-512.png", "/icon-maskable-512.png":
			name := "dist" + r.URL.Path
			data, err := assets.ReadFile(name)
			if err != nil {
				http.NotFound(w, r)
				return
			}
			switch r.URL.Path {
			case "/manifest.webmanifest":
				w.Header().Set("Content-Type", "application/manifest+json")
				w.Header().Set("Cache-Control", "no-cache")
			case "/sw.js":
				w.Header().Set("Content-Type", "application/javascript; charset=utf-8")
				w.Header().Set("Cache-Control", "no-cache")
			case "/icon.svg", "/icon-maskable.svg":
				w.Header().Set("Content-Type", "image/svg+xml")
				w.Header().Set("Cache-Control", "public, max-age=86400")
			case "/icon-192.png", "/icon-512.png", "/icon-maskable-512.png":
				w.Header().Set("Content-Type", "image/png")
				w.Header().Set("Cache-Control", "public, max-age=86400")
			}
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write(data)
			return
		}
		if r.URL.Path == "/" || r.URL.Path == "/index.html" {
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			w.Header().Set("Cache-Control", "no-cache")
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write(indexHTML)
			return
		}
		RenderErrorPage(
			w,
			http.StatusNotFound,
			"Halaman tidak ditemukan",
			"Alamat yang Anda tuju tidak tersedia atau Anda tidak memiliki akses ke path ini.",
			"/",
			"Kembali ke CloudDrive",
		)
	})
}
