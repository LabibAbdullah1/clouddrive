package api

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"fmt"
	"net/http"
	"net/url"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

const mediaTokenTTL = 2 * time.Hour

func (s *Server) signMediaToken(fileID string, expUnix int64) string {
	mac := hmac.New(sha256.New, s.shareSecret)
	mac.Write([]byte(fmt.Sprintf("media|%s|%d", fileID, expUnix)))
	return base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
}

func (s *Server) verifyMediaToken(fileID string, expUnix int64, sig string) bool {
	if fileID == "" || sig == "" || expUnix <= time.Now().UTC().Unix() {
		return false
	}
	want := s.signMediaToken(fileID, expUnix)
	return hmac.Equal([]byte(sig), []byte(want))
}

func (s *Server) handleCreateMediaToken(w http.ResponseWriter, r *http.Request) {
	u, _ := userFromContext(r.Context())
	fileID := strings.TrimSpace(r.PathValue("file_id"))
	meta, err := s.db.GetFileByID(r.Context(), fileID)
	if err != nil || meta.IsDeleted || !inScope(u, meta.RelPath) {
		writeError(w, http.StatusNotFound, "NOT_FOUND", "file not found", false)
		return
	}
	if isSystemSecretPath(meta.RelPath) {
		writeError(w, http.StatusForbidden, "FORBIDDEN", "file sistem tidak dapat diputar", false)
		return
	}
	exp := time.Now().UTC().Add(mediaTokenTTL)
	expUnix := exp.Unix()
	sig := s.signMediaToken(meta.FileID, expUnix)
	q := url.Values{}
	q.Set("file_id", meta.FileID)
	q.Set("exp", strconv.FormatInt(expUnix, 10))
	q.Set("sig", sig)
	q.Set("v", strconv.FormatInt(meta.Version, 10))

	writeJSON(w, http.StatusOK, map[string]any{
		"url":        "/api/v1/files/stream?" + q.Encode(),
		"expires_at": exp.Format(time.RFC3339),
	})
}

func (s *Server) handleStreamMedia(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	fileID := strings.TrimSpace(q.Get("file_id"))
	expUnix, err := strconv.ParseInt(strings.TrimSpace(q.Get("exp")), 10, 64)
	sig := strings.TrimSpace(q.Get("sig"))
	if err != nil || !s.verifyMediaToken(fileID, expUnix, sig) {
		writeError(w, http.StatusForbidden, "FORBIDDEN", "media stream token tidak valid atau sudah kedaluwarsa", false)
		return
	}
	meta, err := s.db.GetFileByID(r.Context(), fileID)
	if err != nil || meta.IsDeleted || isSystemSecretPath(meta.RelPath) {
		writeError(w, http.StatusNotFound, "NOT_FOUND", "file not found", false)
		return
	}
	f, info, err := s.store.OpenBlob(meta.RelPath)
	if err != nil {
		writeError(w, http.StatusNotFound, "NOT_FOUND", "blob missing on storage", false)
		return
	}
	defer f.Close()

	w.Header().Set("ETag", `"`+meta.SHA256Hash+`"`)
	w.Header().Set("Cache-Control", "private, max-age=3600")
	w.Header().Set("Accept-Ranges", "bytes")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Content-Disposition", fmt.Sprintf(`inline; filename="%s"`, strings.ReplaceAll(filepath.Base(meta.RelPath), `"`, "")))
	http.ServeContent(w, r, meta.RelPath, info.ModTime(), f)
}
