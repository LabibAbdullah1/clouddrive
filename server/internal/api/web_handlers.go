package api

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"net/http"
	"path/filepath"
	"strings"
	"time"

	"clouddrive/server/internal/db"
	"clouddrive/server/internal/storage"
	"clouddrive/shared/pathsanitize"
	"golang.org/x/crypto/bcrypt"
)

func (s *Server) handleStorageQuota(w http.ResponseWriter, _ *http.Request) {
	total, used, free, err := storage.DiskUsage(s.store.RootDir())
	if err != nil {
		writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "failed to inspect disk quota", true)
		return
	}
	writeJSON(w, http.StatusOK, map[string]uint64{
		"total_bytes": total,
		"used_bytes":  used,
		"free_bytes":  free,
	})
}

func (s *Server) handleListFiles(w http.ResponseWriter, r *http.Request) {
	files, err := s.db.ListActiveFiles(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "failed to list files", true)
		return
	}
	type fileDTO struct {
		FileID     string    `json:"file_id"`
		RelPath    string    `json:"rel_path"`
		SizeBytes  int64     `json:"size_bytes"`
		SHA256Hash string    `json:"sha256_hash"`
		Version    int64     `json:"version"`
		UpdatedAt  time.Time `json:"updated_at"`
	}
	out := make([]fileDTO, 0, len(files))
	for _, f := range files {
		out = append(out, fileDTO{
			FileID:     f.FileID,
			RelPath:    f.RelPath,
			SizeBytes:  f.SizeBytes,
			SHA256Hash: f.SHA256Hash,
			Version:    f.Version,
			UpdatedAt:  f.UpdatedAt,
		})
	}
	writeJSON(w, http.StatusOK, map[string]any{"files": out})
}

func (s *Server) handleListTrash(w http.ResponseWriter, r *http.Request) {
	files, err := s.db.ListDeletedFiles(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "failed to list trash", true)
		return
	}
	type trashDTO struct {
		FileID     string     `json:"file_id"`
		RelPath    string     `json:"rel_path"`
		SizeBytes  int64      `json:"size_bytes"`
		DeletedAt  *time.Time `json:"deleted_at,omitempty"`
		PurgeAfter *time.Time `json:"purge_after,omitempty"`
	}
	out := make([]trashDTO, 0, len(files))
	for _, f := range files {
		out = append(out, trashDTO{
			FileID:     f.FileID,
			RelPath:    f.RelPath,
			SizeBytes:  f.SizeBytes,
			DeletedAt:  f.DeletedAt,
			PurgeAfter: f.PurgeAfter,
		})
	}
	writeJSON(w, http.StatusOK, map[string]any{"files": out})
}

func (s *Server) handlePurge(w http.ResponseWriter, r *http.Request) {
	fileID := r.PathValue("file_id")
	rec, err := s.db.PurgeFileTx(r.Context(), fileID)
	if errors.Is(err, db.ErrNotFound) {
		writeError(w, http.StatusNotFound, "NOT_FOUND", "file not found", false)
		return
	}
	if errors.Is(err, db.ErrVersionConflict) {
		writeError(w, http.StatusConflict, "VERSION_CONFLICT", err.Error(), false)
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "failed to purge file", true)
		return
	}
	_ = s.store.DeleteTrash(rec.FileID, rec.RelPath)
	_ = s.store.DeleteBlob(rec.RelPath)
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) handleWebUpload(w http.ResponseWriter, r *http.Request) {
	dev, _ := deviceFromContext(r.Context())
	if err := r.ParseMultipartForm(32 << 20); err != nil {
		writeError(w, http.StatusBadRequest, "INVALID_REQUEST", "invalid multipart upload", false)
		return
	}
	file, header, err := r.FormFile("file")
	if err != nil {
		writeError(w, http.StatusBadRequest, "INVALID_REQUEST", "missing file field", false)
		return
	}
	defer file.Close()

	dirPrefix := strings.Trim(strings.TrimSpace(r.FormValue("path")), `/\`)
	rawRel := header.Filename
	if dirPrefix != "" {
		rawRel = dirPrefix + "/" + header.Filename
	}
	cleanPath, err := pathsanitize.Sanitize(rawRel)
	if err != nil {
		writeError(w, http.StatusBadRequest, "INVALID_PATH", err.Error(), false)
		return
	}

	size, hashHex, err := s.store.WriteBlobStream(cleanPath, file)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "failed to save uploaded file", true)
		return
	}

	var baseVer int64
	if existing, err := s.db.GetActiveFileByPath(r.Context(), cleanPath); err == nil {
		baseVer = existing.Version
	}
	res, err := s.db.UpsertFileTx(r.Context(), cleanPath, size, hashHex, baseVer, dev.ClientID)
	if errors.Is(err, db.ErrCaseCollision) {
		writeError(w, http.StatusConflict, "CASE_COLLISION", err.Error(), false)
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "failed to index uploaded file", true)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"file_id":     res.File.FileID,
		"rel_path":    res.File.RelPath,
		"size_bytes":  res.File.SizeBytes,
		"version":     res.File.Version,
		"sha256_hash": res.File.SHA256Hash,
	})
}

type createShareRequest struct {
	FileID         string `json:"file_id"`
	ExpiresInHours int    `json:"expires_in_hours"`
	Password       string `json:"password"`
}

func hashShareToken(raw string) string {
	sum := sha256.Sum256([]byte(raw))
	return hex.EncodeToString(sum[:])
}

func (s *Server) handleCreateShare(w http.ResponseWriter, r *http.Request) {
	dev, _ := deviceFromContext(r.Context())
	var req createShareRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "INVALID_REQUEST", "invalid JSON body", false)
		return
	}
	f, err := s.db.GetFileByID(r.Context(), strings.TrimSpace(req.FileID))
	if err != nil || f.IsDeleted {
		writeError(w, http.StatusNotFound, "NOT_FOUND", "file not found", false)
		return
	}

	rawBytes := make([]byte, 24)
	_, _ = rand.Read(rawBytes)
	rawToken := base64.RawURLEncoding.EncodeToString(rawBytes)

	var pwHash string
	if req.Password != "" {
		b, err := bcrypt.GenerateFromPassword([]byte(req.Password), 10)
		if err != nil {
			writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "failed to hash password", true)
			return
		}
		pwHash = string(b)
	}

	var expires *time.Time
	if req.ExpiresInHours > 0 {
		t := time.Now().UTC().Add(time.Duration(req.ExpiresInHours) * time.Hour)
		expires = &t
	}

	sh, err := s.db.CreateShareLink(r.Context(), db.ShareLink{
		FileID:       f.FileID,
		CreatedBy:    dev.UserID,
		TokenPrefix:  rawToken[:8],
		TokenHash:    hashShareToken(rawToken),
		PasswordHash: pwHash,
		ExpiresAt:    expires,
	})
	if err != nil {
		writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "failed to create share link", true)
		return
	}

	writeJSON(w, http.StatusCreated, map[string]any{
		"share_id":     sh.ShareID,
		"file_id":      f.FileID,
		"rel_path":     f.RelPath,
		"share_path":   "/s/" + rawToken,
		"token_prefix": sh.TokenPrefix,
		"has_password": sh.HasPassword,
		"expires_at":   sh.ExpiresAt,
	})
}

func (s *Server) handleListShares(w http.ResponseWriter, r *http.Request) {
	dev, _ := deviceFromContext(r.Context())
	links, err := s.db.ListShareLinks(r.Context(), dev.UserID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "failed to list share links", true)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"shares": links})
}

func (s *Server) handleRevokeShare(w http.ResponseWriter, r *http.Request) {
	dev, _ := deviceFromContext(r.Context())
	shareID := r.PathValue("share_id")
	if err := s.db.RevokeShareLink(r.Context(), shareID, dev.UserID); err != nil {
		writeError(w, http.StatusNotFound, "NOT_FOUND", "share link not found", false)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) handleSharePage(w http.ResponseWriter, r *http.Request) {
	token := r.PathValue("token")
	sh, err := s.db.GetActiveShareByTokenHash(r.Context(), hashShareToken(token))
	if err != nil {
		http.Error(w, "Link tidak ditemukan atau sudah kedaluwarsa.", http.StatusNotFound)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Referrer-Policy", "no-referrer")

	name := html.EscapeString(filepath.Base(sh.RelPath))
	sizeText := formatBytes(sh.SizeBytes)
	safeToken := html.EscapeString(token)

	actionHTML := fmt.Sprintf(`<a class="btn" href="/s/%s/download">Download File</a>`, safeToken)
	if sh.HasPassword {
		actionHTML = fmt.Sprintf(`
<form method="POST" action="/s/%s/unlock">
  <input type="password" name="password" placeholder="Masukkan password link" required autofocus>
  <button class="btn" type="submit">Buka &amp; Download</button>
</form>`, safeToken)
	}

	_, _ = fmt.Fprintf(w, `<!doctype html>
<html lang="id"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1">
<title>%s — CloudDrive</title>
<style>
  *{box-sizing:border-box}body{margin:0;min-height:100vh;display:grid;place-items:center;font-family:system-ui,-apple-system,Segoe UI,sans-serif;background:#f4f6f9;color:#111827;padding:20px}
  .card{width:100%%;max-width:420px;background:#fff;border:1px solid #e5e7eb;border-radius:14px;padding:28px;text-align:center}
  h1{font-size:18px;margin:0 0 6px;word-break:break-word}.meta{font-size:13px;color:#6b7280;margin-bottom:20px}
  input{width:100%%;padding:10px 12px;border:1px solid #d1d5db;border-radius:8px;margin-bottom:10px;font-size:14px}
  .btn{display:inline-block;width:100%%;padding:11px 16px;border:0;border-radius:8px;background:#1d4ed8;color:#fff;font-weight:600;font-size:14px;text-decoration:none;cursor:pointer}
  .btn:hover{background:#1e40af}.brand{font-size:12px;color:#9ca3af;margin-top:18px}
</style></head>
<body><div class="card"><h1>%s</h1><div class="meta">%s</div>%s<div class="brand">Dibagikan lewat CloudDrive</div></div></body></html>`,
		name, name, sizeText, actionHTML)
}

func (s *Server) handleShareUnlock(w http.ResponseWriter, r *http.Request) {
	token := r.PathValue("token")
	key := clientIP(r) + "|share:" + hashShareToken(token)[:12]
	if allowed, retryAfter := s.shareLimiter.check(key); !allowed {
		w.Header().Set("Retry-After", fmt.Sprintf("%d", retryAfter))
		http.Error(w, "Terlalu banyak percobaan password. Coba lagi beberapa menit.", http.StatusTooManyRequests)
		return
	}
	sh, err := s.db.GetActiveShareByTokenHash(r.Context(), hashShareToken(token))
	if err != nil {
		http.Error(w, "Link tidak ditemukan atau sudah kedaluwarsa.", http.StatusNotFound)
		return
	}
	pw := r.FormValue("password")
	if sh.HasPassword && bcrypt.CompareHashAndPassword([]byte(sh.PasswordHash), []byte(pw)) != nil {
		s.shareLimiter.recordFailure(key)
		http.Error(w, "Password salah.", http.StatusUnauthorized)
		return
	}
	s.shareLimiter.reset(key)
	s.serveSharedBlob(w, r, sh)
}

func (s *Server) handleShareDownload(w http.ResponseWriter, r *http.Request) {
	token := r.PathValue("token")
	sh, err := s.db.GetActiveShareByTokenHash(r.Context(), hashShareToken(token))
	if err != nil {
		http.Error(w, "Link tidak ditemukan atau sudah kedaluwarsa.", http.StatusNotFound)
		return
	}
	if sh.HasPassword {
		http.Error(w, "Link ini dilindungi password.", http.StatusUnauthorized)
		return
	}
	s.serveSharedBlob(w, r, sh)
}

func (s *Server) serveSharedBlob(w http.ResponseWriter, r *http.Request, sh db.ShareLink) {
	f, info, err := s.store.OpenBlob(sh.RelPath)
	if err != nil {
		http.Error(w, "File tidak tersedia.", http.StatusNotFound)
		return
	}
	defer f.Close()

	s.db.IncrementShareDownload(r.Context(), sh.ShareID)
	fileName := filepath.Base(sh.RelPath)
	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="%s"`, strings.ReplaceAll(fileName, `"`, "")))
	w.Header().Set("X-Content-Type-Options", "nosniff")
	http.ServeContent(w, r, fileName, info.ModTime(), f)
}

func formatBytes(b int64) string {
	const unit = 1024
	if b < unit {
		return fmt.Sprintf("%d B", b)
	}
	div, exp := int64(unit), 0
	for n := b / unit; n >= unit; n /= unit {
		div *= unit
		exp++
	}
	return fmt.Sprintf("%.1f %cB", float64(b)/float64(div), "KMGTPE"[exp])
}
