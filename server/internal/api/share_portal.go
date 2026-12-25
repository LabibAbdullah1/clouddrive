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
	"net/url"
	"path/filepath"
	"strings"

	"clouddrive/server/internal/db"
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

func (s *Server) handleSharePage(w http.ResponseWriter, r *http.Request) {
	sh, token, expUnix, ok := s.resolveSignedShare(w, r)
	if !ok {
		return
	}
	qs := s.shareQuery(token, expUnix)
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Referrer-Policy", "no-referrer")

	if sh.HasPassword && !s.isShareUnlocked(r, sh, token) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		title := html.EscapeString(filepath.Base(sh.RelPath))
		kind := "File bersama"
		if sh.IsFolder {
			kind = "Folder bersama"
		}
		_, _ = fmt.Fprintf(w, `<!doctype html>
<html lang="id"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1">
<title>%s — CloudDrive</title>
<style>
  *{box-sizing:border-box}body{margin:0;min-height:100dvh;display:grid;place-items:center;font-family:system-ui,-apple-system,Segoe UI,sans-serif;background:#f4f5f7;color:#111827;padding:18px}
  .card{width:100%%;max-width:400px;background:#fff;border:1px solid #dfe3e8;border-radius:10px;padding:24px;text-align:center}
  h1{font-size:18px;margin:0 0 4px;word-break:break-word}.meta{font-size:13px;color:#52606d;margin-bottom:18px}
  input{width:100%%;min-height:42px;padding:9px 12px;border:1px solid #dfe3e8;border-radius:6px;margin-bottom:10px;font-size:14px}
  .btn{display:inline-flex;align-items:center;justify-content:center;width:100%%;min-height:44px;border:0;border-radius:6px;background:#0f52ba;color:#fff;font-weight:600;font-size:14px;cursor:pointer}
  .btn:hover{background:#0a3d8f}.brand{font-size:12px;color:#7b8794;margin-top:16px}
</style></head>
<body><div class="card"><h1>%s</h1><div class="meta">%s · Dilindungi password</div>
<form method="POST" action="/s/%s/unlock?%s">
  <input type="password" name="password" placeholder="Masukkan password link" required autofocus>
  <button class="btn" type="submit">Buka</button>
</form><div class="brand">Signed link · CloudDrive</div></div></body></html>`,
			title, title, kind, html.EscapeString(token), html.EscapeString(qs))
		return
	}

	// Single file share: if format is NOT previewable, auto-download directly.
	if !sh.IsFolder && !isPreviewableExt(sh.RelPath) {
		http.Redirect(w, r, "/s/"+token+"/download?"+qs, http.StatusFound)
		return
	}

	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	_, _ = fmt.Fprintf(w, sharePortalHTML,
		html.EscapeString(filepath.Base(sh.RelPath)),
		token,
		qs,
		sh.IsFolder,
		sh.Permission,
		filepath.Base(sh.RelPath),
		sh.FileID,
		sh.RelPath,
		sh.SizeBytes,
	)
}

func (s *Server) handleShareUnlock(w http.ResponseWriter, r *http.Request) {
	sh, token, expUnix, ok := s.resolveSignedShare(w, r)
	if !ok {
		return
	}
	key := clientIP(r) + "|share:" + hashShareToken(token)[:12]
	if allowed, retryAfter := s.shareLimiter.check(key); !allowed {
		w.Header().Set("Retry-After", fmt.Sprintf("%d", retryAfter))
		http.Error(w, "Terlalu banyak percobaan password. Coba lagi beberapa menit.", http.StatusTooManyRequests)
		return
	}
	pw := r.FormValue("password")
	if sh.HasPassword && bcrypt.CompareHashAndPassword([]byte(sh.PasswordHash), []byte(pw)) != nil {
		s.shareLimiter.recordFailure(key)
		http.Error(w, "Password salah.", http.StatusUnauthorized)
		return
	}
	s.shareLimiter.reset(key)
	s.setShareAuthCookie(w, token, sh.PasswordHash)
	http.Redirect(w, r, "/s/"+token+"?"+s.shareQuery(token, expUnix), http.StatusSeeOther)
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
	if !sh.IsFolder {
		f, err := s.db.GetFileByID(r.Context(), sh.FileID)
		if err != nil || f.IsDeleted {
			writeError(w, http.StatusNotFound, "NOT_FOUND", "file not found", false)
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{
			"is_folder":  false,
			"permission": sh.Permission,
			"file": map[string]any{
				"file_id":    f.FileID,
				"rel_path":   f.RelPath,
				"name":       filepath.Base(f.RelPath),
				"size_bytes": f.SizeBytes,
				"version":    f.Version,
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
	}
	files := make([]item, 0)
	for _, f := range all {
		if !strings.HasPrefix(f.RelPath, rootPrefix) || isSystemSecretPath(f.RelPath) {
			continue
		}
		rel := strings.TrimPrefix(f.RelPath, rootPrefix)
		files = append(files, item{
			FileID:    f.FileID,
			RelPath:   rel,
			Name:      filepath.Base(rel),
			SizeBytes: f.SizeBytes,
			Version:   f.Version,
		})
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"is_folder":  true,
		"permission": sh.Permission,
		"name":       filepath.Base(sh.FolderPath),
		"files":      files,
	})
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

func _() {
	_ = url.QueryEscape
}

const sharePortalHTML = `<!doctype html>
<html lang="id"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1,viewport-fit=cover">
<title>%s — CloudDrive</title>
<link rel="stylesheet" href="/static/styles.css">
<style>
  .share-header{background:var(--surface);border-bottom:1px solid var(--border);padding:12px 16px;display:flex;align-items:center;justify-content:space-between;gap:10px;position:sticky;top:0;z-index:30}
  .share-brand{display:flex;align-items:center;gap:8px;font-weight:700;font-size:15px}
  .share-main{max-width:1040px;margin:0 auto;padding:18px 16px calc(32px + env(safe-area-inset-bottom))}
  @media(max-width:640px){.share-main{padding:12px 12px calc(32px + env(safe-area-inset-bottom))}.share-main .btn{min-height:44px}.share-main .topbar .btn{flex:1 1 auto}}
</style></head>
<body>
<header class="share-header">
  <div class="share-brand">
    <span class="mark" style="width:26px;height:26px" aria-hidden="true">
      <svg width="15" height="15" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><path d="M6.5 19h11a4.5 4.5 0 0 0 .9-8.9A5.5 5.5 0 0 0 7.7 8.5 4 4 0 0 0 6.5 19Z"/></svg>
    </span>
    <span>CloudDrive Share</span>
  </div>
  <span class="badge-perm" id="perm-badge"></span>
</header>
<main class="share-main">
  <div class="topbar">
    <nav class="breadcrumbs" id="crumbs" aria-label="Lokasi folder"></nav>
    <div class="toolbar" id="top-actions"></div>
  </div>
  <div id="content"></div>
</main>
<div id="modal-bg" class="modal-backdrop hidden" role="dialog" aria-modal="true"><div class="modal" id="modal-box"><div class="modal-head"><h2 id="modal-title"></h2><div class="row-actions" id="modal-actions"></div></div><div id="modal-body"></div></div></div>
<div id="toast" class="hidden" role="status" aria-live="polite"></div>
<input id="up-input" type="file" multiple class="hidden">
<script src="/static/icons.js"></script>
<script>
const CFG={token:%q,qs:%q,isFolder:%t,perm:%q,name:%q,fileId:%q,relPath:%q,sizeBytes:%d};
const base='/s/'+CFG.token;
const state={files:[],cwd:'',viewer:null};
const $=id=>document.getElementById(id);
const esc=s=>String(s).replace(/[&<>"']/g,c=>({'&':'&amp;','<':'&lt;','>':'&gt;','"':'&quot;',"'":'&#39;'}[c]));
const fmtB=b=>{if(!b||b<1024)return (b||0)+' B';const u=['KB','MB','GB','TB'];let i=-1;do{b/=1024;i++}while(b>=1024&&i<3);return b.toFixed(1)+' '+u[i]};
function fileExt(p){const b=String(p||'').split('/').pop();if(b.startsWith('.')&&b.indexOf('.',1)===-1)return b.slice(1).toLowerCase();const d=b.lastIndexOf('.');return d>=0?b.slice(d+1).toLowerCase():''}
const imgE=new Set(['png','jpg','jpeg','gif','webp','bmp','ico']),vidE=new Set(['mp4','webm','mov']),audE=new Set(['mp3','wav','ogg','m4a']);
const txtE=new Set(['txt','md','json','yaml','yml','env','csv','html','htm','css','js','ts','go','py','php','sql','log','xml','ini','conf','sh','ps1','bat','gitignore','htaccess']);
let tt;function toast(m){$('toast').textContent=m;$('toast').classList.remove('hidden');clearTimeout(tt);tt=setTimeout(()=>$('toast').classList.add('hidden'),2600)}
function qUrl(p,extra=''){return base+p+'?'+CFG.qs+(extra?'&'+extra:'')}
const isEd=CFG.perm==='editor';
$('perm-badge').textContent=isEd?'Editor':'Lihat saja';
if(isEd)$('perm-badge').classList.add('editor');

function closeModal(){$('modal-bg').classList.add('hidden');$('modal-body').innerHTML='';$('modal-actions').innerHTML='';state.viewer=null}
$('modal-bg').onclick=e=>{if(e.target===$('modal-bg'))closeModal()};
document.addEventListener('keydown',e=>{if(e.key==='Escape')closeModal();if((e.ctrlKey||e.metaKey)&&e.key.toLowerCase()==='s'&&state.viewer&&$('save-btn')){e.preventDefault();$('save-btn').click()}});

async function load(){
  const res=await fetch(qUrl('/data'));
  if(!res.ok){$('content').innerHTML='<div class="panel"><div class="state-box"><strong>Gagal memuat data</strong>Silakan periksa tautan atau muat ulang halaman.</div></div>';return}
  const d=await res.json();
  if(!d.is_folder){renderSingleFile(d.file);return}
  state.files=d.files||[];
  renderFolder();
}

function renderSingleFile(f){
  $('crumbs').textContent=f.name;
  $('top-actions').innerHTML='<a class="btn btn-primary" href="'+qUrl('/download')+'">'+ICONS.download+'<span>Download ('+fmtB(f.size_bytes)+')</span></a>';
  renderPreviewInto($('content'),f,false);
}

function renderFolder(){
  let bc='<button class="crumb-btn" data-p="" type="button">'+esc(CFG.name)+'</button>';
  if(state.cwd){let a='';for(const pt of state.cwd.split('/')){a=a?a+'/'+pt:pt;bc+='<span class="crumb-sep">/</span><button class="crumb-btn" data-p="'+esc(a)+'" type="button">'+esc(pt)+'</button>'}}
  $('crumbs').innerHTML=bc;
  $('crumbs').querySelectorAll('button').forEach(b=>b.onclick=()=>{state.cwd=b.dataset.p;renderFolder()});
  let act='<a class="btn" href="'+qUrl('/zip',state.cwd?'sub='+encodeURIComponent(state.cwd):'')+'">'+ICONS.download+'<span>Unduh .zip</span></a>';
  if(isEd){act='<button class="btn" id="new-btn" type="button">'+ICONS.plus+'<span>Baru</span></button><button class="btn btn-primary" id="up-btn" type="button">'+ICONS.upload+'<span>Upload</span></button>'+act}
  $('top-actions').innerHTML=act;
  if($('up-btn'))$('up-btn').onclick=()=>$('up-input').click();
  if($('new-btn'))$('new-btn').onclick=openNewModal;

  const prefix=state.cwd?state.cwd+'/':'',folders=new Set(),here=[];
  for(const f of state.files){
    if(!f.rel_path.startsWith(prefix))continue;
    const rest=f.rel_path.slice(prefix.length),sl=rest.indexOf('/');
    if(sl>=0)folders.add(rest.slice(0,sl));else if(rest!=='.keep')here.push(f);
  }
  const rows=[];
  for(const n of [...folders].sort()){
    const nx=prefix+n;
    rows.push('<tr><td><div class="name-cell">'+ICONS.folder+'<button class="item-link" data-f="'+esc(nx)+'" type="button">'+esc(n)+'</button></div></td><td class="size-cell">Folder</td><td class="actions-cell"><div class="row-actions"><button class="btn btn-sm" data-f="'+esc(nx)+'" type="button">'+ICONS.eye+'<span>Buka</span></button></div></td></tr>');
  }
  for(const f of here){
    const d=f.rel_path.slice(prefix.length);
    const edBtns=isEd?'<button class="btn btn-sm" data-r="'+esc(f.file_id)+'" type="button">'+ICONS.edit+'<span>Rename</span></button><button class="btn btn-sm btn-danger" data-del="'+esc(f.file_id)+'" type="button">'+ICONS.trash+'<span>Hapus</span></button>':'';
    rows.push('<tr><td><div class="name-cell">'+iconForFile(f.rel_path)+'<button class="item-link" data-o="'+esc(f.file_id)+'" type="button">'+esc(d)+'</button></div></td><td class="size-cell">'+fmtB(f.size_bytes)+'</td><td class="actions-cell"><div class="row-actions"><button class="btn btn-sm" data-o="'+esc(f.file_id)+'" type="button">'+ICONS.eye+'<span>Buka</span></button><a class="btn btn-sm" href="'+qUrl('/download','file_id='+encodeURIComponent(f.file_id))+'">'+ICONS.download+'<span>Unduh</span></a>'+edBtns+'</div></td></tr>');
  }
  $('content').innerHTML='<div class="panel"><table><thead><tr><th>Nama</th><th>Ukuran</th><th style="text-align:right">Aksi</th></tr></thead><tbody>'+(rows.length?rows.join(''):'<tr><td colspan="3"><div class="state-box"><strong>Folder ini kosong</strong>'+(isEd?'Tekan Upload atau Baru untuk menambahkan file.':'Belum ada file yang dibagikan di folder ini.')+'</div></td></tr>')+'</tbody></table></div>';
  $('content').querySelectorAll('[data-f]').forEach(b=>b.onclick=()=>{state.cwd=b.dataset.f;renderFolder()});
  $('content').querySelectorAll('[data-o]').forEach(b=>b.onclick=()=>{const f=state.files.find(x=>x.file_id===b.dataset.o);if(f)openPreviewModal(f)});
  $('content').querySelectorAll('[data-r]').forEach(b=>b.onclick=()=>{const f=state.files.find(x=>x.file_id===b.dataset.r);if(f)openRenameModal(f)});
  $('content').querySelectorAll('[data-del]').forEach(b=>b.onclick=()=>{const f=state.files.find(x=>x.file_id===b.dataset.del);if(f)openDeleteModal(f)});
}

function openRenameModal(f){
  $('modal-box').className='modal modal-sm';
  $('modal-title').textContent='Ganti Nama File';
  $('modal-actions').innerHTML='';
  $('modal-body').innerHTML='<label for="rn-in">Nama atau path baru</label><input id="rn-in" type="text" value="'+esc(f.rel_path)+'"><div class="modal-foot"><button class="btn" id="m-close" type="button">Batal</button><button class="btn btn-primary" id="rn-ok" type="button">Simpan</button></div>';
  $('m-close').onclick=closeModal;
  const submit=async()=>{
    const nx=$('rn-in').value.trim();if(!nx||nx===f.rel_path){closeModal();return}
    const rs=await fetch(qUrl('/rename'),{method:'POST',headers:{'Content-Type':'application/json'},body:JSON.stringify({file_id:f.file_id,new_rel_path:nx,base_version:f.version})});
    if(rs.ok){closeModal();toast('Nama diperbarui.');await load()}else toast('Gagal rename.');
  };
  $('rn-ok').onclick=submit;$('rn-in').onkeydown=e=>{if(e.key==='Enter')submit()};
  $('modal-bg').classList.remove('hidden');setTimeout(()=>{$('rn-in').focus();$('rn-in').select()},20);
}

function openDeleteModal(f){
  $('modal-box').className='modal modal-sm';
  $('modal-title').textContent='Hapus File';
  $('modal-actions').innerHTML='';
  $('modal-body').innerHTML='<p class="modal-desc">Pindahkan <strong>'+esc(f.name)+'</strong> ke Trash? Admin tetap bisa memulihkannya selama 30 hari.</p><div class="modal-foot"><button class="btn" id="m-close" type="button">Batal</button><button class="btn btn-danger" id="dl-ok" type="button">Hapus</button></div>';
  $('m-close').onclick=closeModal;
  $('dl-ok').onclick=async()=>{
    const rs=await fetch(qUrl('/delete','file_id='+encodeURIComponent(f.file_id)),{method:'DELETE'});
    if(rs.ok){closeModal();toast('File dipindahkan ke Trash.');await load()}else toast('Gagal menghapus file.');
  };
  $('modal-bg').classList.remove('hidden');
}

$('up-input').onchange=async e=>{
  let ok=0;
  for(const f of e.target.files){
    const fd=new FormData();fd.append('file',f);fd.append('sub',state.cwd);
    const rs=await fetch(qUrl('/upload'),{method:'POST',body:fd});
    if(rs.ok)ok++;else toast('Gagal upload '+f.name);
  }
  e.target.value='';if(ok>0)toast(ok+' file berhasil diunggah.');await load();
};

function openNewModal(){
  $('modal-box').className='modal modal-sm';
  $('modal-title').textContent='Buat Baru';
  $('modal-actions').innerHTML='';
  $('modal-body').innerHTML='<label for="nt">Jenis</label><select id="nt"><option value="file">File teks / kode</option><option value="folder">Folder baru</option></select><label for="nn">Nama</label><input id="nn" type="text" placeholder="catatan.txt atau folder-baru"><div class="modal-foot"><button class="btn" id="m-close" type="button">Batal</button><button class="btn btn-primary" id="nc" type="button">Buat</button></div>';
  $('m-close').onclick=closeModal;
  $('nc').onclick=async()=>{
    const k=$('nt').value,n=$('nn').value.trim().replace(/^\/+|\/+$/g,'');if(!n)return;
    const p=(state.cwd?state.cwd+'/':'')+(k==='folder'?n+'/.keep':n);
    const rs=await fetch(qUrl('/create'),{method:'POST',headers:{'Content-Type':'application/json'},body:JSON.stringify({rel_path:p,content:''})});
    if(rs.ok){closeModal();toast(k==='folder'?'Folder dibuat.':'File dibuat.');await load()}else toast('Gagal membuat.');
  };
  $('modal-bg').classList.remove('hidden');setTimeout(()=>$('nn').focus(),20);
}

function openPreviewModal(f){
  $('modal-box').className='modal modal-lg';
  $('modal-title').textContent=f.name;
  $('modal-actions').innerHTML='<a class="btn btn-sm" href="'+qUrl('/download','file_id='+encodeURIComponent(f.file_id))+'">'+ICONS.download+'<span>Unduh</span></a><button class="btn btn-sm" id="m-close" type="button">Tutup</button>';
  $('m-close').onclick=closeModal;
  $('modal-bg').classList.remove('hidden');
  renderPreviewInto($('modal-body'),f,true);
}

async function renderPreviewInto(target,f,inModal){
  const ext=fileExt(f.rel_path||f.name),fid=encodeURIComponent(f.file_id||'');
  const inlineUrl=qUrl('/download','inline=1'+(CFG.isFolder?'&file_id='+fid:''));
  if(imgE.has(ext)){target.innerHTML='<img class="preview-media" src="'+inlineUrl+'" alt="'+esc(f.name)+'">';return}
  if(ext==='pdf'){target.innerHTML='<iframe class="preview-frame" src="'+inlineUrl+'"></iframe>';return}
  if(vidE.has(ext)){target.innerHTML='<video class="preview-media" controls src="'+inlineUrl+'"></video>';return}
  if(audE.has(ext)){target.innerHTML='<audio style="width:100%%" controls src="'+inlineUrl+'"></audio>';return}
  if(ext==='docx'){
    const rs=await fetch(qUrl('/preview-docx',CFG.isFolder?'file_id='+fid:''));
    const d=rs.ok?await rs.json():{text:'Gagal memuat preview .docx'};
    target.innerHTML='<div class="modal-desc">Mode baca saja. Download untuk edit penuh di Word.</div><div class="docx-text">'+esc(d.text||'(Kosong)')+'</div>';
    return;
  }
  if(txtE.has(ext)||!ext){
    const rs=await fetch(inlineUrl);const text=rs.ok?await rs.text():'';
    const ro=isEd?'':' readonly';
    target.innerHTML='<textarea id="ed" class="editor-area" spellcheck="false"'+ro+'></textarea>';
    $('ed').value=text;
    if(isEd){
      state.viewer=f;
      const bar=inModal?$('modal-actions'):$('top-actions');
      const sb=document.createElement('button');sb.id='save-btn';sb.className='btn btn-sm btn-primary';sb.textContent='Simpan';
      sb.onclick=async()=>{
        const sv=await fetch(qUrl('/content'),{method:'PUT',headers:{'Content-Type':'application/json'},body:JSON.stringify({file_id:f.file_id,content:$('ed').value,base_version:f.version})});
        if(sv.ok){const d=await sv.json();f.version=d.version;toast('Perubahan disimpan.')}else toast('Gagal menyimpan.');
      };
      bar.prepend(sb);
    }
    return;
  }
  target.innerHTML='<div class="panel"><div class="state-box"><strong>Format tidak didukung untuk preview</strong>Gunakan tombol Download di atas untuk membuka file.</div></div>';
}
load();
</script></body></html>`
