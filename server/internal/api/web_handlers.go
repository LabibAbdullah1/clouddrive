package api

import (
	"archive/zip"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"encoding/xml"
	"errors"
	"fmt"
	"html"
	"io"
	"net/http"
	"net/url"
	"path/filepath"
	"strconv"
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

// isSystemSecretPath hides ONLY CloudDrive internal system files (database,
// signing secret, logs, temp/chunk/trash dirs). User files such as .env,
// config.json, or .key remain visible and editable by the user.
func isSystemSecretPath(relPath string) bool {
	norm := strings.ToLower(strings.ReplaceAll(relPath, `\`, `/`))
	for _, seg := range strings.Split(norm, "/") {
		switch seg {
		case ".share_secret", ".chunks", ".trash", ".tmp",
			"clouddrive.db", "clouddrive.db-wal", "clouddrive.db-shm",
			"server.log":
			return true
		}
		if strings.HasPrefix(seg, ".clouddrive-state.db") {
			return true
		}
	}
	return false
}

type createFileRequest struct {
	RelPath string `json:"rel_path"`
	Content string `json:"content"`
}

func (s *Server) handleCreateFile(w http.ResponseWriter, r *http.Request) {
	dev, _ := deviceFromContext(r.Context())
	var req createFileRequest
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 5<<20)).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "INVALID_REQUEST", "invalid JSON body", false)
		return
	}
	cleanPath, err := pathsanitize.Sanitize(req.RelPath)
	if err != nil {
		writeError(w, http.StatusBadRequest, "INVALID_PATH", err.Error(), false)
		return
	}
	if isSystemSecretPath(cleanPath) {
		writeError(w, http.StatusForbidden, "FORBIDDEN", "nama file sistem CloudDrive tidak diizinkan", false)
		return
	}
	if _, err := s.db.GetActiveFileByPath(r.Context(), cleanPath); err == nil {
		writeError(w, http.StatusConflict, "ALREADY_EXISTS", "file sudah ada", false)
		return
	}

	size, hashHex, err := s.store.WriteBlobStream(cleanPath, strings.NewReader(req.Content))
	if err != nil {
		writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "failed to write file", true)
		return
	}
	res, err := s.db.UpsertFileTx(r.Context(), cleanPath, size, hashHex, 0, dev.ClientID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "failed to index file", true)
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{
		"file_id":    res.File.FileID,
		"rel_path":   res.File.RelPath,
		"size_bytes": res.File.SizeBytes,
		"version":    res.File.Version,
	})
}

type saveContentRequest struct {
	Content     string `json:"content"`
	BaseVersion int64  `json:"base_version"`
}

func (s *Server) handleSaveFileContent(w http.ResponseWriter, r *http.Request) {
	dev, _ := deviceFromContext(r.Context())
	fileID := r.PathValue("file_id")
	meta, err := s.db.GetFileByID(r.Context(), fileID)
	if err != nil || meta.IsDeleted {
		writeError(w, http.StatusNotFound, "NOT_FOUND", "file not found", false)
		return
	}
	if isSystemSecretPath(meta.RelPath) {
		writeError(w, http.StatusForbidden, "FORBIDDEN", "file sistem CloudDrive tidak dapat diedit", false)
		return
	}

	var req saveContentRequest
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 5<<20)).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "INVALID_REQUEST", "invalid JSON body", false)
		return
	}
	if req.BaseVersion > 0 && meta.Version != req.BaseVersion {
		writeError(w, http.StatusConflict, "VERSION_CONFLICT", fmt.Sprintf("server version is %d, client base_version is %d", meta.Version, req.BaseVersion), false)
		return
	}

	size, hashHex, err := s.store.WriteBlobStream(meta.RelPath, strings.NewReader(req.Content))
	if err != nil {
		writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "failed to save file", true)
		return
	}
	res, err := s.db.UpsertFileTx(r.Context(), meta.RelPath, size, hashHex, meta.Version, dev.ClientID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "failed to update metadata", true)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"file_id":    res.File.FileID,
		"rel_path":   res.File.RelPath,
		"size_bytes": res.File.SizeBytes,
		"version":    res.File.Version,
	})
}

// handlePreviewDocx extracts readable paragraphs from word/document.xml inside
// a .docx archive using only the Go stdlib (read-only preview for shared hosting).
func (s *Server) handlePreviewDocx(w http.ResponseWriter, r *http.Request) {
	fileID := r.PathValue("file_id")
	meta, err := s.db.GetFileByID(r.Context(), fileID)
	if err != nil || meta.IsDeleted {
		writeError(w, http.StatusNotFound, "NOT_FOUND", "file not found", false)
		return
	}
	f, info, err := s.store.OpenBlob(meta.RelPath)
	if err != nil {
		writeError(w, http.StatusNotFound, "NOT_FOUND", "blob missing", false)
		return
	}
	defer f.Close()

	zr, err := zip.NewReader(f, info.Size())
	if err != nil {
		writeError(w, http.StatusBadRequest, "INVALID_DOCX", "file bukan arsip .docx yang valid", false)
		return
	}
	var docFile *zip.File
	for _, zf := range zr.File {
		if zf.Name == "word/document.xml" {
			docFile = zf
			break
		}
	}
	if docFile == nil {
		writeError(w, http.StatusBadRequest, "INVALID_DOCX", "word/document.xml tidak ditemukan", false)
		return
	}

	rc, err := docFile.Open()
	if err != nil {
		writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "failed to open document.xml", true)
		return
	}
	defer rc.Close()

	dec := xml.NewDecoder(io.LimitReader(rc, 5<<20))
	var paragraphs []string
	var cur strings.Builder
	inText := false
	for {
		tok, err := dec.Token()
		if err != nil {
			break
		}
		switch t := tok.(type) {
		case xml.StartElement:
			if t.Name.Local == "t" {
				inText = true
			} else if t.Name.Local == "tab" {
				cur.WriteByte('\t')
			} else if t.Name.Local == "br" {
				cur.WriteByte('\n')
			}
		case xml.EndElement:
			if t.Name.Local == "t" {
				inText = false
			} else if t.Name.Local == "p" {
				if line := cur.String(); line != "" {
					paragraphs = append(paragraphs, line)
				}
				cur.Reset()
			}
		case xml.CharData:
			if inText {
				cur.Write(t)
			}
		}
	}
	if cur.Len() > 0 {
		paragraphs = append(paragraphs, cur.String())
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"rel_path": meta.RelPath,
		"text":     strings.Join(paragraphs, "\n\n"),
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
		if isSystemSecretPath(f.RelPath) {
			continue
		}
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
	if isSystemSecretPath(cleanPath) {
		writeError(w, http.StatusForbidden, "FORBIDDEN", "file sistem atau kredensial tidak diizinkan", false)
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
	FolderPath     string `json:"folder_path"`
	ExpiresInHours int    `json:"expires_in_hours"`
	Password       string `json:"password"`
	AllowUpload    bool   `json:"allow_upload"`
}

func hashShareToken(raw string) string {
	sum := sha256.Sum256([]byte(raw))
	return hex.EncodeToString(sum[:])
}

func (s *Server) signShare(rawToken string, expUnix int64) string {
	mac := hmac.New(sha256.New, s.shareSecret)
	mac.Write([]byte(fmt.Sprintf("%s|%d", rawToken, expUnix)))
	return base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
}

func (s *Server) verifyShareSig(r *http.Request, token string) bool {
	sig := strings.TrimSpace(r.URL.Query().Get("sig"))
	if sig == "" {
		sig = strings.TrimSpace(r.FormValue("sig"))
	}
	if sig == "" {
		return false
	}
	expStr := strings.TrimSpace(r.URL.Query().Get("exp"))
	if expStr == "" {
		expStr = strings.TrimSpace(r.FormValue("exp"))
	}
	var expUnix int64
	if expStr != "" {
		parsed, err := strconv.ParseInt(expStr, 10, 64)
		if err != nil {
			return false
		}
		expUnix = parsed
		if expUnix > 0 && time.Now().UTC().Unix() > expUnix {
			return false
		}
	}
	expected := s.signShare(token, expUnix)
	return hmac.Equal([]byte(sig), []byte(expected))
}

func (s *Server) shareQuery(token string, expUnix int64) string {
	sig := s.signShare(token, expUnix)
	q := url.Values{}
	if expUnix > 0 {
		q.Set("exp", strconv.FormatInt(expUnix, 10))
	}
	q.Set("sig", sig)
	return q.Encode()
}

func (s *Server) handleCreateShare(w http.ResponseWriter, r *http.Request) {
	dev, _ := deviceFromContext(r.Context())
	var req createShareRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "INVALID_REQUEST", "invalid JSON body", false)
		return
	}

	req.FileID = strings.TrimSpace(req.FileID)
	req.FolderPath = strings.Trim(strings.TrimSpace(req.FolderPath), `/\`)
	if req.FileID == "" && req.FolderPath == "" {
		writeError(w, http.StatusBadRequest, "INVALID_REQUEST", "file_id or folder_path is required", false)
		return
	}

	var fileID, folderPath, displayPath string
	if req.FolderPath != "" {
		clean, err := pathsanitize.Sanitize(req.FolderPath)
		if err != nil {
			writeError(w, http.StatusBadRequest, "INVALID_PATH", err.Error(), false)
			return
		}
		folderPath = clean
		displayPath = clean
	} else {
		f, err := s.db.GetFileByID(r.Context(), req.FileID)
		if err != nil || f.IsDeleted {
			writeError(w, http.StatusNotFound, "NOT_FOUND", "file not found", false)
			return
		}
		fileID = f.FileID
		displayPath = f.RelPath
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
	var expUnix int64
	if req.ExpiresInHours > 0 {
		t := time.Now().UTC().Add(time.Duration(req.ExpiresInHours) * time.Hour)
		expires = &t
		expUnix = t.Unix()
	}

	sh, err := s.db.CreateShareLink(r.Context(), db.ShareLink{
		FileID:       fileID,
		FolderPath:   folderPath,
		AllowUpload:  folderPath != "" && req.AllowUpload,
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

	signedPath := "/s/" + rawToken + "?" + s.shareQuery(rawToken, expUnix)
	writeJSON(w, http.StatusCreated, map[string]any{
		"share_id":     sh.ShareID,
		"file_id":      fileID,
		"folder_path":  folderPath,
		"is_folder":    sh.IsFolder,
		"allow_upload": sh.AllowUpload,
		"rel_path":     displayPath,
		"share_path":   signedPath,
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

func (s *Server) resolveSignedShare(w http.ResponseWriter, r *http.Request) (db.ShareLink, string, int64, bool) {
	token := r.PathValue("token")
	if !s.verifyShareSig(r, token) {
		http.Error(w, "Tanda tangan link tidak valid atau sudah kedaluwarsa.", http.StatusForbidden)
		return db.ShareLink{}, "", 0, false
	}
	sh, err := s.db.GetActiveShareByTokenHash(r.Context(), hashShareToken(token))
	if err != nil {
		http.Error(w, "Link tidak ditemukan atau sudah kedaluwarsa.", http.StatusNotFound)
		return db.ShareLink{}, "", 0, false
	}
	var expUnix int64
	if sh.ExpiresAt != nil {
		expUnix = sh.ExpiresAt.Unix()
	}
	return sh, token, expUnix, true
}

func (s *Server) filesInFolder(r *http.Request, folderPath string) ([]db.FileRecord, error) {
	all, err := s.db.ListActiveFiles(r.Context())
	if err != nil {
		return nil, err
	}
	prefix := strings.TrimSuffix(folderPath, "/") + "/"
	var out []db.FileRecord
	for _, f := range all {
		if strings.HasPrefix(f.RelPath, prefix) && !isSystemSecretPath(f.RelPath) && filepath.Base(f.RelPath) != ".keep" {
			out = append(out, f)
		}
	}
	return out, nil
}

func (s *Server) handleSharePage(w http.ResponseWriter, r *http.Request) {
	sh, token, expUnix, ok := s.resolveSignedShare(w, r)
	if !ok {
		return
	}
	qs := s.shareQuery(token, expUnix)
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Referrer-Policy", "no-referrer")

	title := html.EscapeString(filepath.Base(sh.RelPath))
	safeToken := html.EscapeString(token)
	var bodyHTML string

	if sh.HasPassword {
		pwUpload := ""
		if sh.IsFolder && sh.AllowUpload {
			pwUpload = fmt.Sprintf(`
<hr style="border:0;border-top:1px solid #dfe3e8;margin:18px 0">
<form method="POST" action="/s/%s/upload?%s" enctype="multipart/form-data">
  <div class="meta" style="margin-bottom:8px">Atau upload file ke folder ini (maks. 50 MB):</div>
  <input type="password" name="password" placeholder="Password link" required>
  <input type="file" name="file" required>
  <button class="btn" type="submit">Upload File</button>
</form>`, safeToken, html.EscapeString(qs))
		}
		bodyHTML = fmt.Sprintf(`
<div class="meta">%s</div>
<form method="POST" action="/s/%s/unlock?%s">
  <input type="password" name="password" placeholder="Masukkan password link" required autofocus>
  <button class="btn" type="submit">Buka</button>
</form>%s`,
			func() string {
				if sh.IsFolder {
					return "Folder bersama"
				}
				return formatBytes(sh.SizeBytes)
			}(), safeToken, html.EscapeString(qs), pwUpload)
	} else if sh.IsFolder {
		files, _ := s.filesInFolder(r, sh.FolderPath)
		var rows strings.Builder
		prefix := sh.FolderPath + "/"
		for _, f := range files {
			rel := html.EscapeString(strings.TrimPrefix(f.RelPath, prefix))
			rows.WriteString(fmt.Sprintf(`<div class="row"><span class="fname">%s</span><a class="dl" href="/s/%s/download?%s&amp;file_id=%s">%s</a></div>`,
				rel, safeToken, html.EscapeString(qs), url.QueryEscape(f.FileID), formatBytes(f.SizeBytes)))
		}
		if rows.Len() == 0 {
			rows.WriteString(`<div class="meta">Folder kosong.</div>`)
		}
		uploadForm := ""
		if sh.AllowUpload {
			uploadForm = fmt.Sprintf(`
<hr style="border:0;border-top:1px solid #dfe3e8;margin:18px 0">
<form method="POST" action="/s/%s/upload?%s" enctype="multipart/form-data">
  <div class="meta" style="margin-bottom:8px">Upload file ke folder ini (maks. 50 MB, tidak menimpa file lama):</div>
  <input type="file" name="file" required>
  <button class="btn" type="submit">Upload File</button>
</form>`, safeToken, html.EscapeString(qs))
		}
		bodyHTML = fmt.Sprintf(`<div class="meta">%d file di folder ini</div><div class="list">%s</div><a class="btn" href="/s/%s/zip?%s">Download Semua (.zip)</a>%s`,
			len(files), rows.String(), safeToken, html.EscapeString(qs), uploadForm)
	} else {
		bodyHTML = fmt.Sprintf(`<div class="meta">%s</div><a class="btn" href="/s/%s/download?%s">Download File</a>`,
			formatBytes(sh.SizeBytes), safeToken, html.EscapeString(qs))
	}

	_, _ = fmt.Fprintf(w, `<!doctype html>
<html lang="id"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1">
<title>%s — CloudDrive</title>
<style>
  *{box-sizing:border-box}body{margin:0;min-height:100dvh;display:grid;place-items:center;font-family:system-ui,-apple-system,Segoe UI,sans-serif;background:#f4f5f7;color:#111827;padding:18px}
  .card{width:100%%;max-width:480px;background:#fff;border:1px solid #dfe3e8;border-radius:10px;padding:24px;text-align:center}
  h1{font-size:18px;margin:0 0 4px;word-break:break-word}.meta{font-size:13px;color:#52606d;margin-bottom:16px}
  .list{text-align:left;border:1px solid #dfe3e8;border-radius:8px;margin-bottom:16px;max-height:300px;overflow:auto}
  .row{display:flex;justify-content:space-between;align-items:center;gap:10px;padding:10px 12px;border-bottom:1px solid #dfe3e8;font-size:13px}
  .row:last-child{border-bottom:0}.fname{word-break:break-word}.dl{color:#0f52ba;font-weight:600;text-decoration:none;white-space:nowrap}
  input{width:100%%;min-height:42px;padding:9px 12px;border:1px solid #dfe3e8;border-radius:6px;margin-bottom:10px;font-size:14px}
  .btn{display:inline-flex;align-items:center;justify-content:center;width:100%%;min-height:44px;padding:0 16px;border:0;border-radius:6px;background:#0f52ba;color:#fff;font-weight:600;font-size:14px;text-decoration:none;cursor:pointer}
  .btn:hover{background:#0a3d8f}.brand{font-size:12px;color:#7b8794;margin-top:16px}
</style></head>
<body><div class="card"><h1>%s</h1>%s<div class="brand">Signed link · CloudDrive</div></div></body></html>`,
		title, title, bodyHTML)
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
	if sh.IsFolder {
		s.serveSharedZip(w, r, sh)
		return
	}
	_ = expUnix
	s.serveSharedBlob(w, r, sh.ShareID, sh.RelPath)
}

func (s *Server) handleShareDownload(w http.ResponseWriter, r *http.Request) {
	sh, _, _, ok := s.resolveSignedShare(w, r)
	if !ok {
		return
	}
	if sh.HasPassword {
		http.Error(w, "Link ini dilindungi password.", http.StatusUnauthorized)
		return
	}
	if sh.IsFolder {
		fileID := strings.TrimSpace(r.URL.Query().Get("file_id"))
		if fileID == "" {
			s.serveSharedZip(w, r, sh)
			return
		}
		rec, err := s.db.GetFileByID(r.Context(), fileID)
		if err != nil || rec.IsDeleted || !strings.HasPrefix(rec.RelPath, sh.FolderPath+"/") {
			http.Error(w, "File tidak berada dalam folder yang dibagikan.", http.StatusForbidden)
			return
		}
		s.serveSharedBlob(w, r, sh.ShareID, rec.RelPath)
		return
	}
	s.serveSharedBlob(w, r, sh.ShareID, sh.RelPath)
}

func (s *Server) handleShareZip(w http.ResponseWriter, r *http.Request) {
	sh, _, _, ok := s.resolveSignedShare(w, r)
	if !ok {
		return
	}
	if sh.HasPassword {
		http.Error(w, "Link ini dilindungi password.", http.StatusUnauthorized)
		return
	}
	if !sh.IsFolder {
		http.Error(w, "Link ini bukan folder.", http.StatusBadRequest)
		return
	}
	s.serveSharedZip(w, r, sh)
}

func (s *Server) handleShareUpload(w http.ResponseWriter, r *http.Request) {
	sh, token, expUnix, ok := s.resolveSignedShare(w, r)
	if !ok {
		return
	}
	if !sh.IsFolder || !sh.AllowUpload {
		http.Error(w, "Upload tidak diizinkan pada link ini.", http.StatusForbidden)
		return
	}
	ip := clientIP(r)
	if !s.uploadLimiter.allow(ip) {
		w.Header().Set("Retry-After", "60")
		http.Error(w, "Terlalu banyak upload. Coba lagi sebentar.", http.StatusTooManyRequests)
		return
	}

	const maxPublicUploadBytes = 50 << 20 // 50 MiB
	r.Body = http.MaxBytesReader(w, r.Body, maxPublicUploadBytes)
	if err := r.ParseMultipartForm(16 << 20); err != nil {
		http.Error(w, "File terlalu besar atau form tidak valid (maks. 50 MB).", http.StatusRequestEntityTooLarge)
		return
	}

	if sh.HasPassword {
		key := ip + "|share:" + hashShareToken(token)[:12]
		if allowed, retryAfter := s.shareLimiter.check(key); !allowed {
			w.Header().Set("Retry-After", fmt.Sprintf("%d", retryAfter))
			http.Error(w, "Terlalu banyak percobaan password.", http.StatusTooManyRequests)
			return
		}
		if bcrypt.CompareHashAndPassword([]byte(sh.PasswordHash), []byte(r.FormValue("password"))) != nil {
			s.shareLimiter.recordFailure(key)
			http.Error(w, "Password salah.", http.StatusUnauthorized)
			return
		}
		s.shareLimiter.reset(key)
	}

	file, header, err := r.FormFile("file")
	if err != nil {
		http.Error(w, "File wajib dipilih.", http.StatusBadRequest)
		return
	}
	defer file.Close()

	baseName := filepath.Base(header.Filename)
	relCandidate, err := pathsanitize.Sanitize(sh.FolderPath + "/" + baseName)
	if err != nil || isSystemSecretPath(relCandidate) {
		http.Error(w, "Nama file tidak diizinkan.", http.StatusForbidden)
		return
	}

	// Anti-overwrite: append " (1)", " (2)", etc. if a file already exists at that path.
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

	qs := s.shareQuery(token, expUnix)
	if strings.Contains(r.Header.Get("Accept"), "application/json") {
		writeJSON(w, http.StatusCreated, map[string]any{
			"rel_path":   finalPath,
			"size_bytes": size,
		})
		return
	}
	http.Redirect(w, r, "/s/"+token+"?"+qs, http.StatusSeeOther)
}

func (s *Server) uniqueRelPath(r *http.Request, relPath string) string {
	if _, err := s.db.GetActiveFileByPath(r.Context(), relPath); errors.Is(err, db.ErrNotFound) {
		return relPath
	}
	dir := filepath.ToSlash(filepath.Dir(filepath.FromSlash(relPath)))
	base := filepath.Base(filepath.FromSlash(relPath))
	ext := filepath.Ext(base)
	name := strings.TrimSuffix(base, ext)
	for i := 1; i < 1000; i++ {
		cand := fmt.Sprintf("%s (%d)%s", name, i, ext)
		if dir != "." && dir != "" {
			cand = dir + "/" + cand
		}
		if _, err := s.db.GetActiveFileByPath(r.Context(), cand); errors.Is(err, db.ErrNotFound) {
			return cand
		}
	}
	return fmt.Sprintf("%s/%s-%d%s", dir, name, time.Now().UnixNano(), ext)
}

func (s *Server) serveSharedZip(w http.ResponseWriter, r *http.Request, sh db.ShareLink) {
	files, err := s.filesInFolder(r, sh.FolderPath)
	if err != nil {
		http.Error(w, "Gagal membaca isi folder.", http.StatusInternalServerError)
		return
	}
	s.db.IncrementShareDownload(r.Context(), sh.ShareID)
	zipName := strings.ReplaceAll(filepath.Base(sh.FolderPath), `"`, "") + ".zip"
	w.Header().Set("Content-Type", "application/zip")
	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="%s"`, zipName))
	w.Header().Set("X-Content-Type-Options", "nosniff")

	zw := zip.NewWriter(w)
	defer zw.Close()
	prefix := sh.FolderPath + "/"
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

func (s *Server) serveSharedBlob(w http.ResponseWriter, r *http.Request, shareID, relPath string) {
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

	s.db.IncrementShareDownload(r.Context(), shareID)
	fileName := filepath.Base(relPath)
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
