package webui

import (
	"fmt"
	"html"
	"net/http"
)

// RenderErrorPage writes a styled, security-hardened HTML error page that matches
// CloudDrive's light/dark theme tokens for browser navigation errors.
func RenderErrorPage(w http.ResponseWriter, status int, title, message, backHref, backLabel string) {
	if backHref == "" {
		backHref = "/"
	}
	if backLabel == "" {
		backLabel = "Kembali ke CloudDrive"
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Referrer-Policy", "no-referrer")
	w.Header().Set("X-Frame-Options", "DENY")
	w.WriteHeader(status)

	_, _ = fmt.Fprintf(w, `<!doctype html>
<html lang="id">
<head>
  <meta charset="utf-8">
  <meta name="viewport" content="width=device-width,initial-scale=1,viewport-fit=cover">
  <title>%d - %s | CloudDrive</title>
  <script>
    (function(){try{var t=localStorage.getItem('cd_theme');if(t==='dark'||(!t&&window.matchMedia&&window.matchMedia('(prefers-color-scheme: dark)').matches)){document.documentElement.classList.add('dark');}}catch(e){}})();
  </script>
  <style>
    :root{color-scheme:light;--bg:#f6f7f9;--surface:#fff;--border:#d9dee5;--text:#141923;--muted:#525d6b;--accent:#0f52ba;--accent-hover:#0a3f94;--accent-text:#fff;--danger:#b42318;--danger-soft:#fef3f2}
    :root.dark{color-scheme:dark;--bg:#0f1217;--surface:#171b22;--border:#2c3440;--text:#eef1f5;--muted:#a3aebc;--accent:#4b8cf5;--accent-hover:#69a1f8;--accent-text:#0b1220;--danger:#f97066;--danger-soft:#3a1818}
    *{box-sizing:border-box}
    body{margin:0;min-height:100dvh;display:grid;place-items:center;padding:20px;background:var(--bg);color:var(--text);font-family:system-ui,-apple-system,"Segoe UI",Roboto,sans-serif;line-height:1.45}
    .card{width:100%%;max-width:420px;background:var(--surface);border:1px solid var(--border);border-radius:10px;padding:28px 24px;text-align:center}
    .code{display:inline-block;padding:4px 10px;border-radius:6px;background:var(--danger-soft);color:var(--danger);font-family:ui-monospace,SFMono-Regular,Menlo,Consolas,monospace;font-size:13px;font-weight:600;margin-bottom:14px}
    h1{margin:0 0 8px;font-size:20px;font-weight:600;letter-spacing:-0.01em}
    p{margin:0 0 20px;font-size:14px;color:var(--muted)}
    .btn{display:inline-flex;align-items:center;justify-content:center;min-height:44px;padding:0 18px;border-radius:6px;background:var(--accent);color:var(--accent-text);font-size:14px;font-weight:600;text-decoration:none;cursor:pointer}
    .btn:hover{background:var(--accent-hover)}
    .brand{margin-top:18px;font-size:12px;color:var(--muted)}
  </style>
</head>
<body>
  <main class="card">
    <div class="code">HTTP %d</div>
    <h1>%s</h1>
    <p>%s</p>
    <a class="btn" href="%s">%s</a>
    <div class="brand">CloudDrive</div>
  </main>
</body>
</html>`,
		status,
		html.EscapeString(title),
		status,
		html.EscapeString(title),
		html.EscapeString(message),
		html.EscapeString(backHref),
		html.EscapeString(backLabel),
	)
}
