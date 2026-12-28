package api

import (
	"archive/zip"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"io"
	"net/http"
	"path/filepath"
	"strings"

	"clouddrive/server/internal/db"
	"clouddrive/server/internal/webui"
	"clouddrive/shared/pathsanitize"
	"golang.org/x/crypto/bcrypt"
)

func (s *Server) shareCookieName(token string) string {
	return "cd_sh_" + hashShareToken(token)[:10]
}

// Binding the cookie MAC to sh.PasswordHash ensures that changing or removing
// the share password instantly invalidates all previously unlocked sessions.
func (s *Server) shareCookieValue(token, passwordHash string) string {
	mac := hmac.New(sha256.New, s.shareSecret)
	mac.Write([]byte("cookie|" + token + "|" + passwordHash))
	return base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
}

func (s *Server) isShareUnlocked(r *http.Request, sh db.ShareLink, token string) bool {
	if !sh.HasPassword {
		return true
	}
	c, err := r.Cookie(s.shareCookieName(token))
	if err != nil || c.Value == "" {
		return false
	}
	want := s.shareCookieValue(token, sh.PasswordHash)
	return hmac.Equal([]byte(c.Value), []byte(want))
}

func (s *Server) setShareAuthCookie(w http.ResponseWriter, token, passwordHash string) {
	// No MaxAge/Expires => browser session cookie (every new device/session must re-enter password).
	http.SetCookie(w, &http.Cookie{
		Name:     s.shareCookieName(token),
		Value:    s.shareCookieValue(token, passwordHash),
		Path:     "/s/" + token,
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
	})
}

func isPreviewableExt(relPath string) bool {
	ext := strings.TrimPrefix(strings.ToLower(filepath.Ext(relPath)), ".")
	base := strings.ToLower(filepath.Base(relPath))
	if strings.HasPrefix(base, ".") && !strings.Contains(base[1:], ".") {
		ext = strings.TrimPrefix(base, ".")
	}
	switch ext {
	case "png", "jpg", "jpeg", "gif", "webp", "bmp", "ico",
		"pdf", "mp4", "webm", "mov", "mp3", "wav", "ogg", "m4a",
		"docx",
		"txt", "md", "json", "yaml", "yml", "env", "csv", "html", "htm",
		"css", "js", "ts", "go", "py", "php", "sql", "log", "xml",
		"ini", "conf", "sh", "ps1", "bat", "gitignore", "htaccess":
		return true
	}
	return ext == ""
}

func renderSharePasswordPage(w http.ResponseWriter, status int, sh db.ShareLink, token, qs, errMsg string) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Referrer-Policy", "no-referrer")
	w.Header().Set("X-Frame-Options", "DENY")
	w.WriteHeader(status)

	title := html.EscapeString(filepath.Base(sh.RelPath))
	kind := "File bersama"
	if sh.IsFolder {
		kind = "Folder bersama"
	}
	errBlock := ""
	if errMsg != "" {
		errBlock = fmt.Sprintf(`<div class="err" role="alert">%s</div>`, html.EscapeString(errMsg))
	}
	_, _ = fmt.Fprintf(w, `<!doctype html>
<html lang="id"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1,viewport-fit=cover">
<title>%s - CloudDrive</title>
<script>(function(){try{var t=localStorage.getItem('cd_theme');if(t==='dark'||(!t&&window.matchMedia&&window.matchMedia('(prefers-color-scheme: dark)').matches)){document.documentElement.classList.add('dark');}}catch(e){}})();</script>
<style>
  :root{color-scheme:light;--bg:#f6f7f9;--surface:#fff;--border:#d9dee5;--text:#141923;--muted:#525d6b;--accent:#0f52ba;--accent-hover:#0a3f94;--accent-text:#fff;--danger:#b42318;--danger-soft:#fef3f2}
  :root.dark{color-scheme:dark;--bg:#0f1217;--surface:#171b22;--border:#2c3440;--text:#eef1f5;--muted:#a3aebc;--accent:#4b8cf5;--accent-hover:#69a1f8;--accent-text:#0b1220;--danger:#f97066;--danger-soft:#3a1818}
  *{box-sizing:border-box}
  body{margin:0;min-height:100dvh;display:grid;place-items:center;font-family:system-ui,-apple-system,"Segoe UI",Roboto,sans-serif;background:var(--bg);color:var(--text);padding:18px}
  .card{width:100%%;max-width:400px;background:var(--surface);border:1px solid var(--border);border-radius:10px;padding:26px 24px;text-align:center}
  h1{font-size:18px;margin:0 0 4px;word-break:break-word}
  .meta{font-size:13px;color:var(--muted);margin-bottom:18px}
  .field{position:relative;margin-bottom:10px}
  input{width:100%%;min-height:44px;padding:9px 44px 9px 12px;border:1px solid var(--border);border-radius:6px;background:var(--surface);color:var(--text);font-size:14px}
  input:focus{outline:2px solid var(--accent);outline-offset:1px}
  .toggle{position:absolute;right:0;top:0;height:100%%;width:42px;border:0;background:transparent;color:var(--muted);cursor:pointer;display:grid;place-items:center}
  .toggle:hover{color:var(--text)}
  .err{margin:0 0 12px;padding:9px 12px;border-radius:6px;background:var(--danger-soft);border:1px solid var(--danger);color:var(--danger);font-size:13px;text-align:left}
  .btn{display:inline-flex;align-items:center;justify-content:center;width:100%%;min-height:44px;border:0;border-radius:6px;background:var(--accent);color:var(--accent-text);font-weight:600;font-size:14px;cursor:pointer}
  .btn:hover{background:var(--accent-hover)}
  .brand{font-size:12px;color:var(--muted);margin-top:16px}
</style></head>
<body><main class="card"><h1>%s</h1><div class="meta">%s · Dilindungi password</div>
<form method="POST" action="/s/%s/unlock?%s">
  <div class="field">
    <input id="pw" type="password" name="password" placeholder="Masukkan password link" required autofocus>
    <button type="button" class="toggle" aria-label="Tampilkan password" onclick="var i=document.getElementById('pw');var s=i.type==='password';i.type=s?'text':'password';this.setAttribute('aria-label',s?'Sembunyikan password':'Tampilkan password');">
      <svg width="18" height="18" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.75" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="M2.5 12s3.5-6.5 9.5-6.5 9.5 6.5 9.5 6.5-3.5 6.5-9.5 6.5S2.5 12 2.5 12Z"/><circle cx="12" cy="12" r="2.75"/></svg>
    </button>
  </div>
  %s
  <button class="btn" type="submit">Buka</button>
</form><div class="brand">Signed link · CloudDrive</div></main></body></html>`,
		title, title, kind, html.EscapeString(token), html.EscapeString(qs), errBlock)
}

func (s *Server) handleSharePage(w http.ResponseWriter, r *http.Request) {
	sh, token, expUnix, ok := s.resolveSignedShare(w, r)
	if !ok {
		return
	}
	qs := s.shareQuery(token, expUnix)
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Referrer-Policy", "no-referrer")

	if sh.HasPassword && !s.isShareUnlocked(r, sh, token) {
		renderSharePasswordPage(w, http.StatusOK, sh, token, qs, "")
		return
	}

	// Single file share: if format is NOT previewable, auto-download directly.
	if !sh.IsFolder && !isPreviewableExt(sh.RelPath) {
		http.Redirect(w, r, "/s/"+token+"/download?"+qs, http.StatusFound)
		return
	}

	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-cache")
	boot := map[string]any{
		"token":      token,
		"query":      qs,
		"isFolder":   sh.IsFolder,
		"permission": sh.Permission,
		"name":       filepath.Base(sh.RelPath),
		"fileId":     sh.FileID,
		"relPath":    sh.RelPath,
		"sizeBytes":  sh.SizeBytes,
	}
	rawBoot, err := json.Marshal(boot)
	if err != nil {
		http.Error(w, "Gagal menyiapkan halaman berbagi.", http.StatusInternalServerError)
		return
	}
	safeJSON := strings.ReplaceAll(string(rawBoot), "<", `\u003c`)
	inject := fmt.Sprintf("<script>window.__CLOUDDRIVE_SHARE__=%s;</script><title>%s - CloudDrive</title>", safeJSON, html.EscapeString(filepath.Base(sh.RelPath)))
	doc := strings.Replace(string(webui.IndexHTML()), "<title>CloudDrive</title>", inject, 1)
	_, _ = io.WriteString(w, doc)
}

func (s *Server) handleShareUnlock(w http.ResponseWriter, r *http.Request) {
	sh, token, expUnix, ok := s.resolveSignedShare(w, r)
	if !ok {
		return
	}
	qs := s.shareQuery(token, expUnix)
	key := clientIP(r) + "|share:" + hashShareToken(token)[:12]
	if allowed, retryAfter := s.shareLimiter.check(key); !allowed {
		w.Header().Set("Retry-After", fmt.Sprintf("%d", retryAfter))
		renderSharePasswordPage(w, http.StatusTooManyRequests, sh, token, qs, "Terlalu banyak percobaan password. Coba lagi beberapa menit.")
		return
	}
	pw := r.FormValue("password")
	if sh.HasPassword && bcrypt.CompareHashAndPassword([]byte(sh.PasswordHash), []byte(pw)) != nil {
		s.shareLimiter.recordFailure(key)
		renderSharePasswordPage(w, http.StatusUnauthorized, sh, token, qs, "Password salah. Silakan coba lagi.")
		return
	}
	s.shareLimiter.reset(key)
	s.setShareAuthCookie(w, token, sh.PasswordHash)
	http.Redirect(w, r, "/s/"+token+"?"+qs, http.StatusSeeOther)
}

func friendlyEditorName(origin, ownerUsername string) string {
	switch strings.ToLower(strings.TrimSpace(origin)) {
	case "", "web-ui", "webdav":
		if ownerUsername != "" {
			return ownerUsername
		}
		return "Pemilik"
	case "share_editor", "share":
		return "Editor link"
	case "share_drop":
		return "Penerima link"
	default:
		return origin
	}
}

func (s *Server) handleShareData(w http.ResponseWriter, r *http.Request) {
	sh, token, _, ok := s.resolveSignedShare(w, r)
	if !ok {
		return
	}
	if !s.isShareUnlocked(r, sh, token) {
		writeError(w, http.StatusUnauthorized, "UNAUTHORIZED", "password required", false)
		return
	}
	ownerUsername := ""
	if owner, err := s.db.GetUserByID(r.Context(), sh.CreatedBy); err == nil {
		ownerUsername = owner.Username
	}
	if !sh.IsFolder {
		f, err := s.db.GetFileByID(r.Context(), sh.FileID)
		if err != nil || f.IsDeleted {
			writeError(w, http.StatusNotFound, "NOT_FOUND", "file not found", false)
			return
		}
		origin, at := s.db.GetLatestOriginByFileID(r.Context(), f.FileID)
		updatedAt := f.UpdatedAt
		if !at.IsZero() {
			updatedAt = at
		}
		writeJSON(w, http.StatusOK, map[string]any{
			"is_folder":      false,
			"permission":     sh.Permission,
			"owner_username": ownerUsername,
			"updated_by":     friendlyEditorName(origin, ownerUsername),
			"updated_at":     updatedAt,
			"file": map[string]any{
				"file_id":    f.FileID,
				"rel_path":   f.RelPath,
				"name":       filepath.Base(f.RelPath),
				"size_bytes": f.SizeBytes,
				"version":    f.Version,
				"updated_at": updatedAt,
			},
		})
		return
	}

	all, err := s.db.ListActiveFiles(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "failed to list files", true)
		return
	}
	rootPrefix := sh.FolderPath + "/"
	type item struct {
		FileID    string `json:"file_id"`
		RelPath   string `json:"rel_path"`
		Name      string `json:"name"`
		SizeBytes int64  `json:"size_bytes"`
		Version   int64  `json:"version"`
		UpdatedAt string `json:"updated_at,omitempty"`
	}
	files := make([]item, 0)
	folderSet := make(map[string]bool)
	for _, f := range all {
		if !strings.HasPrefix(f.RelPath, rootPrefix) || isSystemSecretPath(f.RelPath) {
			continue
		}
		rel := strings.TrimPrefix(f.RelPath, rootPrefix)
		parts := strings.Split(rel, "/")
		for i := 0; i < len(parts)-1; i++ {
			sub := strings.Join(parts[:i+1], "/")
			if sub != "" {
				folderSet[sub] = true
			}
		}
		if filepath.Base(rel) == ".keep" {
			continue
		}
		files = append(files, item{
			FileID:    f.FileID,
			RelPath:   rel,
			Name:      filepath.Base(rel),
			SizeBytes: f.SizeBytes,
			Version:   f.Version,
			UpdatedAt: f.UpdatedAt.Format("2006-01-02T15:04:05Z07:00"),
		})
	}
	folders := make([]string, 0, len(folderSet))
	for fp := range folderSet {
		folders = append(folders, fp)
	}
	origin, at := s.db.GetLatestOriginByPrefix(r.Context(), sh.FolderPath)
	resp := map[string]any{
		"is_folder":      true,
		"permission":     sh.Permission,
		"name":           filepath.Base(sh.FolderPath),
		"owner_username": ownerUsername,
		"updated_by":     friendlyEditorName(origin, ownerUsername),
		"folders":        folders,
		"files":          files,
	}
	if !at.IsZero() {
		resp["updated_at"] = at
	}
	writeJSON(w, http.StatusOK, resp)
}

func (s *Server) handleShareDownload(w http.ResponseWriter, r *http.Request) {
	sh, token, _, ok := s.resolveSignedShare(w, r)
	if !ok {
		return
	}
	if !s.isShareUnlocked(r, sh, token) {
		http.Error(w, "Link ini dilindungi password.", http.StatusUnauthorized)
		return
	}
	inline := r.URL.Query().Get("inline") == "1"
	if sh.IsFolder {
		fileID := strings.TrimSpace(r.URL.Query().Get("file_id"))
		if fileID == "" {
			s.serveSharedZip(w, r, sh, r.URL.Query().Get("sub"))
			return
		}
		rec, err := s.db.GetFileByID(r.Context(), fileID)
		if err != nil || rec.IsDeleted || !strings.HasPrefix(rec.RelPath, sh.FolderPath+"/") {
			http.Error(w, "File tidak berada dalam folder yang dibagikan.", http.StatusForbidden)
			return
		}
		s.serveSharedBlobMode(w, r, sh.ShareID, rec.RelPath, inline)
		return
	}
	s.serveSharedBlobMode(w, r, sh.ShareID, sh.RelPath, inline)
}

func (s *Server) handleShareZip(w http.ResponseWriter, r *http.Request) {
	sh, token, _, ok := s.resolveSignedShare(w, r)
	if !ok {
		return
	}
	if !s.isShareUnlocked(r, sh, token) {
		http.Error(w, "Link ini dilindungi password.", http.StatusUnauthorized)
		return
	}
	if !sh.IsFolder {
		http.Error(w, "Link ini bukan folder.", http.StatusBadRequest)
		return
	}
	s.serveSharedZip(w, r, sh, r.URL.Query().Get("sub"))
}

func (s *Server) handleSharePreviewDocx(w http.ResponseWriter, r *http.Request) {
	sh, token, _, ok := s.resolveSignedShare(w, r)
	if !ok {
		return
	}
	if !s.isShareUnlocked(r, sh, token) {
		writeError(w, http.StatusUnauthorized, "UNAUTHORIZED", "password required", false)
		return
	}
	targetID := sh.FileID
	if sh.IsFolder {
		targetID = strings.TrimSpace(r.URL.Query().Get("file_id"))
	}
	rec, err := s.db.GetFileByID(r.Context(), targetID)
	if err != nil || rec.IsDeleted {
		writeError(w, http.StatusNotFound, "NOT_FOUND", "file not found", false)
		return
	}
	if sh.IsFolder && !strings.HasPrefix(rec.RelPath, sh.FolderPath+"/") {
		writeError(w, http.StatusForbidden, "FORBIDDEN", "file di luar folder share", false)
		return
	}
	f, info, err := s.store.OpenBlob(rec.RelPath)
	if err != nil {
		writeError(w, http.StatusNotFound, "NOT_FOUND", "blob missing", false)
		return
	}
	defer f.Close()
	text, err := extractDocxText(f, info.Size())
	if err != nil {
		writeError(w, http.StatusBadRequest, "INVALID_DOCX", err.Error(), false)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"text": text})
}

func (s *Server) handleShareCreate(w http.ResponseWriter, r *http.Request) {
	sh, token, _, ok := s.resolveSignedShare(w, r)
	if !ok {
		return
	}
	if !s.isShareUnlocked(r, sh, token) {
		writeError(w, http.StatusUnauthorized, "UNAUTHORIZED", "password required", false)
		return
	}
	if !sh.IsFolder || sh.Permission != "editor" {
		writeError(w, http.StatusForbidden, "FORBIDDEN", "akses editor diperlukan", false)
		return
	}
	var req struct {
		RelPath string `json:"rel_path"`
		Content string `json:"content"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 5<<20)).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "INVALID_REQUEST", "invalid JSON", false)
		return
	}
	fullRel, err := pathsanitize.Sanitize(sh.FolderPath + "/" + strings.TrimLeft(req.RelPath, `/\`))
	if err != nil || !strings.HasPrefix(fullRel, sh.FolderPath+"/") || isSystemSecretPath(fullRel) {
		writeError(w, http.StatusForbidden, "FORBIDDEN", "path tidak diizinkan", false)
		return
	}
	if _, err := s.db.GetActiveFileByPath(r.Context(), fullRel); err == nil {
		writeError(w, http.StatusConflict, "ALREADY_EXISTS", "file sudah ada", false)
		return
	}
	size, hashHex, err := s.store.WriteBlobStream(fullRel, strings.NewReader(req.Content))
	if err != nil {
		writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "failed to write file", true)
		return
	}
	res, err := s.db.UpsertFileTx(r.Context(), fullRel, size, hashHex, 0, "share_editor")
	if err != nil {
		writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "failed to index file", true)
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{
		"file_id":    res.File.FileID,
		"rel_path":   strings.TrimPrefix(res.File.RelPath, sh.FolderPath+"/"),
		"size_bytes": res.File.SizeBytes,
		"version":    res.File.Version,
	})
}

func (s *Server) handleShareSaveContent(w http.ResponseWriter, r *http.Request) {
	sh, token, _, ok := s.resolveSignedShare(w, r)
	if !ok {
		return
	}
	if !s.isShareUnlocked(r, sh, token) {
		writeError(w, http.StatusUnauthorized, "UNAUTHORIZED", "password required", false)
		return
	}
	if sh.Permission != "editor" {
		writeError(w, http.StatusForbidden, "FORBIDDEN", "akses editor diperlukan", false)
		return
	}
	var req struct {
		FileID      string `json:"file_id"`
		Content     string `json:"content"`
		BaseVersion int64  `json:"base_version"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 5<<20)).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "INVALID_REQUEST", "invalid JSON", false)
		return
	}
	targetID := req.FileID
	if !sh.IsFolder {
		targetID = sh.FileID
	}
	meta, err := s.db.GetFileByID(r.Context(), targetID)
	if err != nil || meta.IsDeleted {
		writeError(w, http.StatusNotFound, "NOT_FOUND", "file not found", false)
		return
	}
	if sh.IsFolder && !strings.HasPrefix(meta.RelPath, sh.FolderPath+"/") {
		writeError(w, http.StatusForbidden, "FORBIDDEN", "file di luar folder share", false)
		return
	}
	if !sh.IsFolder && meta.FileID != sh.FileID {
		writeError(w, http.StatusForbidden, "FORBIDDEN", "file tidak sesuai share", false)
		return
	}
	if req.BaseVersion > 0 && meta.Version != req.BaseVersion {
		writeError(w, http.StatusConflict, "VERSION_CONFLICT", "file telah diubah oleh pengguna lain", false)
		return
	}
	sum := sha256.Sum256([]byte(req.Content))
	newHash := fmt.Sprintf("%x", sum)
	if newHash == meta.SHA256Hash && int64(len(req.Content)) == meta.SizeBytes {
		writeJSON(w, http.StatusOK, map[string]any{
			"file_id":    meta.FileID,
			"size_bytes": meta.SizeBytes,
			"version":    meta.Version,
			"unchanged":  true,
		})
		return
	}
	size, hashHex, err := s.store.WriteBlobStream(meta.RelPath, strings.NewReader(req.Content))
	if err != nil {
		writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "failed to save file", true)
		return
	}
	res, err := s.db.UpsertFileTx(r.Context(), meta.RelPath, size, hashHex, meta.Version, "share_editor")
	if err != nil {
		writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "failed to update metadata", true)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"file_id":    res.File.FileID,
		"size_bytes": res.File.SizeBytes,
		"version":    res.File.Version,
	})
}

func (s *Server) handleShareRename(w http.ResponseWriter, r *http.Request) {
	sh, token, _, ok := s.resolveSignedShare(w, r)
	if !ok {
		return
	}
	if !s.isShareUnlocked(r, sh, token) {
		writeError(w, http.StatusUnauthorized, "UNAUTHORIZED", "password required", false)
		return
	}
	if !sh.IsFolder || sh.Permission != "editor" {
		writeError(w, http.StatusForbidden, "FORBIDDEN", "akses editor diperlukan", false)
		return
	}
	var req struct {
		FileID      string `json:"file_id"`
		NewRelPath  string `json:"new_rel_path"`
		BaseVersion int64  `json:"base_version"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "INVALID_REQUEST", "invalid JSON", false)
		return
	}
	existing, err := s.db.GetFileByID(r.Context(), req.FileID)
	if err != nil || existing.IsDeleted || !strings.HasPrefix(existing.RelPath, sh.FolderPath+"/") {
		writeError(w, http.StatusForbidden, "FORBIDDEN", "file di luar folder share", false)
		return
	}
	newFull, err := pathsanitize.Sanitize(sh.FolderPath + "/" + strings.TrimLeft(req.NewRelPath, `/\`))
	if err != nil || !strings.HasPrefix(newFull, sh.FolderPath+"/") || isSystemSecretPath(newFull) {
		writeError(w, http.StatusForbidden, "FORBIDDEN", "nama baru tidak diizinkan", false)
		return
	}
	if err := s.store.MoveBlob(existing.RelPath, newFull); err != nil {
		writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "failed to move file", true)
		return
	}
	res, err := s.db.RenameFileTx(r.Context(), existing.FileID, newFull, req.BaseVersion, "share_editor")
	if err != nil {
		_ = s.store.MoveBlob(newFull, existing.RelPath)
		if errors.Is(err, db.ErrVersionConflict) {
			writeError(w, http.StatusConflict, "VERSION_CONFLICT", err.Error(), false)
			return
		}
		writeError(w, http.StatusConflict, "ALREADY_EXISTS", err.Error(), false)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"file_id":  res.File.FileID,
		"rel_path": strings.TrimPrefix(res.File.RelPath, sh.FolderPath+"/"),
		"version":  res.File.Version,
	})
}

func (s *Server) handleShareDelete(w http.ResponseWriter, r *http.Request) {
	sh, token, _, ok := s.resolveSignedShare(w, r)
	if !ok {
		return
	}
	if !s.isShareUnlocked(r, sh, token) {
		writeError(w, http.StatusUnauthorized, "UNAUTHORIZED", "password required", false)
		return
	}
	if !sh.IsFolder || sh.Permission != "editor" {
		writeError(w, http.StatusForbidden, "FORBIDDEN", "akses editor diperlukan", false)
		return
	}
	fileID := strings.TrimSpace(r.URL.Query().Get("file_id"))
	if fileID == "" {
		writeError(w, http.StatusBadRequest, "INVALID_REQUEST", "file_id is required", false)
		return
	}
	rec, err := s.db.GetFileByID(r.Context(), fileID)
	if err != nil || rec.IsDeleted || !strings.HasPrefix(rec.RelPath, sh.FolderPath+"/") {
		writeError(w, http.StatusForbidden, "FORBIDDEN", "file di luar folder share", false)
		return
	}
	res, err := s.db.SoftDeleteFileTx(r.Context(), rec.FileID, rec.Version, s.cfg.TrashRetentionDays, "share_editor")
	if err != nil {
		writeError(w, http.StatusConflict, "VERSION_CONFLICT", err.Error(), false)
		return
	}
	_ = s.store.MoveToTrash(res.File.FileID, res.File.RelPath)
	writeJSON(w, http.StatusOK, map[string]any{
		"file_id":    res.File.FileID,
		"is_deleted": true,
	})
}

func (s *Server) handleShareRenameFolder(w http.ResponseWriter, r *http.Request) {
	sh, token, _, ok := s.resolveSignedShare(w, r)
	if !ok {
		return
	}
	if !s.isShareUnlocked(r, sh, token) {
		writeError(w, http.StatusUnauthorized, "UNAUTHORIZED", "password required", false)
		return
	}
	if !sh.IsFolder || sh.Permission != "editor" {
		writeError(w, http.StatusForbidden, "FORBIDDEN", "akses editor diperlukan", false)
		return
	}
	var req struct {
		FolderPath string `json:"folder_path"`
		NewName    string `json:"new_name"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "INVALID_REQUEST", "invalid JSON", false)
		return
	}
	srcRel := strings.Trim(strings.TrimSpace(req.FolderPath), `/\`)
	newName := strings.Trim(strings.TrimSpace(req.NewName), `/\`)
	if srcRel == "" || newName == "" || strings.ContainsAny(newName, `/\`) {
		writeError(w, http.StatusBadRequest, "INVALID_PATH", "nama folder baru tidak valid", false)
		return
	}
	parentRel := ""
	if idx := strings.LastIndex(srcRel, "/"); idx >= 0 {
		parentRel = srcRel[:idx]
	}
	dstRel := newName
	if parentRel != "" {
		dstRel = parentRel + "/" + newName
	}
	srcFull, err1 := pathsanitize.Sanitize(sh.FolderPath + "/" + srcRel)
	dstFull, err2 := pathsanitize.Sanitize(sh.FolderPath + "/" + dstRel)
	if err1 != nil || err2 != nil ||
		!strings.HasPrefix(srcFull, sh.FolderPath+"/") ||
		!strings.HasPrefix(dstFull, sh.FolderPath+"/") ||
		isSystemSecretPath(dstFull) {
		writeError(w, http.StatusForbidden, "FORBIDDEN", "path folder tidak diizinkan", false)
		return
	}
	if srcFull == dstFull {
		writeJSON(w, http.StatusOK, map[string]any{"renamed": 0, "folder_path": dstRel})
		return
	}
	all, err := s.db.ListActiveFiles(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "failed to list files", true)
		return
	}
	prefix := srcFull + "/"
	renamed := 0
	for _, f := range all {
		if !strings.HasPrefix(f.RelPath, prefix) || isSystemSecretPath(f.RelPath) {
			continue
		}
		inside := strings.TrimPrefix(f.RelPath, prefix)
		target := dstFull + "/" + inside
		if err := s.store.MoveBlob(f.RelPath, target); err != nil {
			continue
		}
		if _, err := s.db.RenameFileTx(r.Context(), f.FileID, target, f.Version, "share_editor"); err != nil {
			_ = s.store.MoveBlob(target, f.RelPath)
			continue
		}
		renamed++
	}
	writeJSON(w, http.StatusOK, map[string]any{"renamed": renamed, "folder_path": dstRel})
}

func (s *Server) handleShareDeleteFolder(w http.ResponseWriter, r *http.Request) {
	sh, token, _, ok := s.resolveSignedShare(w, r)
	if !ok {
		return
	}
	if !s.isShareUnlocked(r, sh, token) {
		writeError(w, http.StatusUnauthorized, "UNAUTHORIZED", "password required", false)
		return
	}
	if !sh.IsFolder || sh.Permission != "editor" {
		writeError(w, http.StatusForbidden, "FORBIDDEN", "akses editor diperlukan", false)
		return
	}
	sub := strings.Trim(strings.TrimSpace(r.URL.Query().Get("sub")), `/\`)
	if sub == "" {
		writeError(w, http.StatusBadRequest, "INVALID_REQUEST", "sub folder path is required", false)
		return
	}
	fullFolder, err := pathsanitize.Sanitize(sh.FolderPath + "/" + sub)
	if err != nil || !strings.HasPrefix(fullFolder, sh.FolderPath+"/") {
		writeError(w, http.StatusForbidden, "FORBIDDEN", "folder di luar share", false)
		return
	}
	all, err := s.db.ListActiveFiles(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "failed to list files", true)
		return
	}
	prefix := fullFolder + "/"
	deleted := 0
	for _, f := range all {
		if !strings.HasPrefix(f.RelPath, prefix) || isSystemSecretPath(f.RelPath) {
			continue
		}
		res, dErr := s.db.SoftDeleteFileTx(r.Context(), f.FileID, f.Version, s.cfg.TrashRetentionDays, "share_editor")
		if dErr != nil {
			continue
		}
		_ = s.store.MoveToTrash(res.File.FileID, res.File.RelPath)
		deleted++
	}
	_, _ = s.db.RevokeShareLinksByFolderPrefix(r.Context(), fullFolder)
	writeJSON(w, http.StatusOK, map[string]any{"deleted": deleted})
}

func (s *Server) handleShareUpload(w http.ResponseWriter, r *http.Request) {
	sh, token, _, ok := s.resolveSignedShare(w, r)
	if !ok {
		return
	}
	if !s.isShareUnlocked(r, sh, token) {
		writeError(w, http.StatusUnauthorized, "UNAUTHORIZED", "password required", false)
		return
	}
	if !sh.IsFolder || (sh.Permission != "editor" && !sh.AllowUpload) {
		http.Error(w, "Upload tidak diizinkan pada link ini.", http.StatusForbidden)
		return
	}
	if !s.uploadLimiter.allow(clientIP(r)) {
		w.Header().Set("Retry-After", "60")
		http.Error(w, "Terlalu banyak upload. Coba lagi sebentar.", http.StatusTooManyRequests)
		return
	}

	const maxPublicUploadBytes = 50 << 20
	r.Body = http.MaxBytesReader(w, r.Body, maxPublicUploadBytes)
	if err := r.ParseMultipartForm(16 << 20); err != nil {
		http.Error(w, "File terlalu besar atau form tidak valid (maks. 50 MB).", http.StatusRequestEntityTooLarge)
		return
	}

	file, header, err := r.FormFile("file")
	if err != nil {
		http.Error(w, "File wajib dipilih.", http.StatusBadRequest)
		return
	}
	defer file.Close()

	sub := strings.Trim(strings.TrimSpace(r.FormValue("sub")), `/\`)
	targetDir := sh.FolderPath
	if sub != "" {
		cleanSub, err := pathsanitize.Sanitize(sh.FolderPath + "/" + sub)
		if err != nil || !strings.HasPrefix(cleanSub, sh.FolderPath+"/") {
			http.Error(w, "Folder tujuan tidak valid.", http.StatusForbidden)
			return
		}
		targetDir = cleanSub
	}

	baseName := filepath.Base(header.Filename)
	relCandidate, err := pathsanitize.Sanitize(targetDir + "/" + baseName)
	if err != nil || isSystemSecretPath(relCandidate) {
		http.Error(w, "Nama file tidak diizinkan.", http.StatusForbidden)
		return
	}

	finalPath := s.uniqueRelPath(r, relCandidate)
	size, hashHex, err := s.store.WriteBlobStream(finalPath, file)
	if err != nil {
		http.Error(w, "Gagal menyimpan file.", http.StatusInternalServerError)
		return
	}
	if _, err := s.db.UpsertFileTx(r.Context(), finalPath, size, hashHex, 0, "share_upload"); err != nil {
		_ = s.store.DeleteBlob(finalPath)
		http.Error(w, "Gagal mencatat metadata file.", http.StatusInternalServerError)
		return
	}

	writeJSON(w, http.StatusCreated, map[string]any{
		"rel_path":   strings.TrimPrefix(finalPath, sh.FolderPath+"/"),
		"size_bytes": size,
	})
}

func (s *Server) serveSharedZip(w http.ResponseWriter, r *http.Request, sh db.ShareLink, sub string) {
	targetFolder := sh.FolderPath
	sub = strings.Trim(strings.TrimSpace(sub), `/\`)
	if sub != "" {
		if clean, err := pathsanitize.Sanitize(sh.FolderPath + "/" + sub); err == nil && strings.HasPrefix(clean, sh.FolderPath+"/") {
			targetFolder = clean
		}
	}
	files, err := s.filesInFolder(r, targetFolder)
	if err != nil {
		http.Error(w, "Gagal membaca isi folder.", http.StatusInternalServerError)
		return
	}
	s.db.IncrementShareDownload(r.Context(), sh.ShareID)
	zipName := strings.ReplaceAll(filepath.Base(targetFolder), `"`, "") + ".zip"
	w.Header().Set("Content-Type", "application/zip")
	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="%s"`, zipName))
	w.Header().Set("X-Content-Type-Options", "nosniff")

	zw := zip.NewWriter(w)
	defer zw.Close()
	prefix := targetFolder + "/"
	for _, rec := range files {
		f, _, err := s.store.OpenBlob(rec.RelPath)
		if err != nil {
			continue
		}
		entry, err := zw.Create(strings.TrimPrefix(rec.RelPath, prefix))
		if err == nil {
			_, _ = io.Copy(entry, f)
		}
		_ = f.Close()
	}
}

func (s *Server) serveSharedBlobMode(w http.ResponseWriter, r *http.Request, shareID, relPath string, inline bool) {
	if isSystemSecretPath(relPath) {
		http.Error(w, "File tidak tersedia.", http.StatusForbidden)
		return
	}
	f, info, err := s.store.OpenBlob(relPath)
	if err != nil {
		http.Error(w, "File tidak tersedia.", http.StatusNotFound)
		return
	}
	defer f.Close()

	if !inline {
		s.db.IncrementShareDownload(r.Context(), shareID)
	}
	fileName := filepath.Base(relPath)
	disp := "attachment"
	if inline {
		disp = "inline"
	}
	w.Header().Set("Content-Disposition", fmt.Sprintf(`%s; filename="%s"`, disp, strings.ReplaceAll(fileName, `"`, "")))
	w.Header().Set("X-Content-Type-Options", "nosniff")
	http.ServeContent(w, r, fileName, info.ModTime(), f)
}


