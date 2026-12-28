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
	"io"
	"net/http"
	"net/url"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"clouddrive/server/internal/db"
	"clouddrive/server/internal/storage"
	"clouddrive/server/internal/webui"
	"clouddrive/shared/pathsanitize"
	"golang.org/x/crypto/bcrypt"
)

func (s *Server) handleStorageQuota(w http.ResponseWriter, r *http.Request) {
	u, _ := userFromContext(r.Context())
	if u.Role != "superadmin" || u.QuotaBytes > 0 {
		_, used, err := s.db.GetPrefixUsageBytes(r.Context(), u.RootPrefix)
		if err != nil {
			writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "failed to inspect quota usage", true)
			return
		}
		var total uint64
		if u.QuotaBytes > 0 {
			total = uint64(u.QuotaBytes)
		}
		var usedU uint64
		if used > 0 {
			usedU = uint64(used)
		}
		var free uint64
		if total > usedU {
			free = total - usedU
		}
		writeJSON(w, http.StatusOK, map[string]uint64{
			"total_bytes": total,
			"used_bytes":  usedU,
			"free_bytes":  free,
		})
		return
	}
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
		case ".share_secret", ".chunks", ".trash", ".tmp", ".versions", ".thumbs",
			".syncignore",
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
	u, _ := userFromContext(r.Context())
	var req createFileRequest
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 5<<20)).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "INVALID_REQUEST", "invalid JSON body", false)
		return
	}
	rawClean, err := pathsanitize.Sanitize(req.RelPath)
	if err != nil {
		writeError(w, http.StatusBadRequest, "INVALID_PATH", err.Error(), false)
		return
	}
	if isSystemSecretPath(rawClean) {
		writeError(w, http.StatusForbidden, "FORBIDDEN", "nama file sistem CloudDrive tidak diizinkan", false)
		return
	}
	cleanPath, ok := scopePath(u, rawClean)
	if !ok {
		writeError(w, http.StatusForbidden, "FORBIDDEN", "path tidak diizinkan dalam ruang Anda", false)
		return
	}
	if _, err := s.db.GetActiveFileByPath(r.Context(), cleanPath); err == nil {
		writeError(w, http.StatusConflict, "ALREADY_EXISTS", "file sudah ada", false)
		return
	}
	if err := s.checkUserQuota(r.Context(), u, int64(len(req.Content))); err != nil {
		writeError(w, http.StatusInsufficientStorage, "QUOTA_EXCEEDED", err.Error(), false)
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
		"rel_path":   stripScope(u, res.File.RelPath),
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
	u, _ := userFromContext(r.Context())
	fileID := r.PathValue("file_id")
	meta, err := s.db.GetFileByID(r.Context(), fileID)
	if err != nil || meta.IsDeleted || !inScope(u, meta.RelPath) {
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
	if err := s.checkUserQuota(r.Context(), u, int64(len(req.Content))-meta.SizeBytes); err != nil {
		writeError(w, http.StatusInsufficientStorage, "QUOTA_EXCEEDED", err.Error(), false)
		return
	}

	sum := sha256.Sum256([]byte(req.Content))
	newHash := hex.EncodeToString(sum[:])
	if newHash == meta.SHA256Hash && int64(len(req.Content)) == meta.SizeBytes {
		writeJSON(w, http.StatusOK, map[string]any{
			"file_id":    meta.FileID,
			"rel_path":   stripScope(u, meta.RelPath),
			"size_bytes": meta.SizeBytes,
			"version":    meta.Version,
			"unchanged":  true,
		})
		return
	}

	s.snapshotFileVersion(meta.FileID, meta.RelPath, meta.Version)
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
		"rel_path":   stripScope(u, res.File.RelPath),
		"size_bytes": res.File.SizeBytes,
		"version":    res.File.Version,
	})
}

// handlePreviewDocx extracts readable paragraphs from word/document.xml inside
// a .docx archive using only the Go stdlib (read-only preview for shared hosting).
// extractDocxText reads readable paragraphs from word/document.xml inside a .docx zip.
func extractDocxText(r io.ReaderAt, size int64) (string, error) {
	zr, err := zip.NewReader(r, size)
	if err != nil {
		return "", errors.New("file bukan arsip .docx yang valid")
	}
	var docFile *zip.File
	for _, zf := range zr.File {
		if zf.Name == "word/document.xml" {
			docFile = zf
			break
		}
	}
	if docFile == nil {
		return "", errors.New("word/document.xml tidak ditemukan")
	}
	rc, err := docFile.Open()
	if err != nil {
		return "", err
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
	return strings.Join(paragraphs, "\n\n"), nil
}

func (s *Server) handlePreviewDocx(w http.ResponseWriter, r *http.Request) {
	u, _ := userFromContext(r.Context())
	fileID := r.PathValue("file_id")
	meta, err := s.db.GetFileByID(r.Context(), fileID)
	if err != nil || meta.IsDeleted || !inScope(u, meta.RelPath) {
		writeError(w, http.StatusNotFound, "NOT_FOUND", "file not found", false)
		return
	}
	f, info, err := s.store.OpenBlob(meta.RelPath)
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
	writeJSON(w, http.StatusOK, map[string]any{
		"rel_path": meta.RelPath,
		"text":     text,
	})
}

func (s *Server) handleListFiles(w http.ResponseWriter, r *http.Request) {
	u, _ := userFromContext(r.Context())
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
		if isSystemSecretPath(f.RelPath) || !inScope(u, f.RelPath) {
			continue
		}
		out = append(out, fileDTO{
			FileID:     f.FileID,
			RelPath:    stripScope(u, f.RelPath),
			SizeBytes:  f.SizeBytes,
			SHA256Hash: f.SHA256Hash,
			Version:    f.Version,
			UpdatedAt:  f.UpdatedAt,
		})
	}
	writeJSON(w, http.StatusOK, map[string]any{"files": out})
}

func (s *Server) handleDownloadSelectedZip(w http.ResponseWriter, r *http.Request) {
	u, _ := userFromContext(r.Context())
	var req struct {
		FileIDs []string `json:"file_ids"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "INVALID_REQUEST", "invalid JSON body", false)
		return
	}
	if len(req.FileIDs) == 0 {
		writeError(w, http.StatusBadRequest, "INVALID_REQUEST", "file_ids is required", false)
		return
	}

	var targets []db.FileRecord
	seen := make(map[string]bool, len(req.FileIDs))
	for _, id := range req.FileIDs {
		id = strings.TrimSpace(id)
		if id == "" || seen[id] {
			continue
		}
		seen[id] = true
		rec, err := s.db.GetFileByID(r.Context(), id)
		if err != nil || rec.IsDeleted || isSystemSecretPath(rec.RelPath) || !inScope(u, rec.RelPath) {
			continue
		}
		targets = append(targets, rec)
	}
	if len(targets) == 0 {
		writeError(w, http.StatusNotFound, "NOT_FOUND", "no accessible files found", false)
		return
	}

	w.Header().Set("Content-Type", "application/zip")
	w.Header().Set("Content-Disposition", `attachment; filename="clouddrive-selected.zip"`)
	w.Header().Set("X-Content-Type-Options", "nosniff")
	zw := zip.NewWriter(w)
	defer zw.Close()

	usedNames := make(map[string]int)
	for _, rec := range targets {
		f, _, err := s.store.OpenBlob(rec.RelPath)
		if err != nil {
			continue
		}
		entryName := stripScope(u, rec.RelPath)
		if cnt := usedNames[entryName]; cnt > 0 {
			ext := filepath.Ext(entryName)
			base := strings.TrimSuffix(entryName, ext)
			entryName = fmt.Sprintf("%s (%d)%s", base, cnt, ext)
		}
		usedNames[stripScope(u, rec.RelPath)]++
		ew, err := zw.Create(entryName)
		if err != nil {
			_ = f.Close()
			continue
		}
		_, _ = io.Copy(ew, f)
		_ = f.Close()
	}
}

func (s *Server) handleListTrash(w http.ResponseWriter, r *http.Request) {
	u, _ := userFromContext(r.Context())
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
		if !inScope(u, f.RelPath) {
			continue
		}
		out = append(out, trashDTO{
			FileID:     f.FileID,
			RelPath:    stripScope(u, f.RelPath),
			SizeBytes:  f.SizeBytes,
			DeletedAt:  f.DeletedAt,
			PurgeAfter: f.PurgeAfter,
		})
	}
	writeJSON(w, http.StatusOK, map[string]any{"files": out})
}

func (s *Server) handlePurge(w http.ResponseWriter, r *http.Request) {
	u, _ := userFromContext(r.Context())
	fileID := r.PathValue("file_id")
	meta, err := s.db.GetFileByID(r.Context(), fileID)
	if err != nil || !inScope(u, meta.RelPath) {
		writeError(w, http.StatusNotFound, "NOT_FOUND", "file not found", false)
		return
	}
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
	u, _ := userFromContext(r.Context())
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
	if dirPrefix == "" {
		dirPrefix = strings.Trim(strings.TrimSpace(r.FormValue("folder")), `/\`)
	}
	rawRel := header.Filename
	if dirPrefix != "" {
		rawRel = dirPrefix + "/" + header.Filename
	}
	rawClean, err := pathsanitize.Sanitize(rawRel)
	if err != nil {
		writeError(w, http.StatusBadRequest, "INVALID_PATH", err.Error(), false)
		return
	}
	if isSystemSecretPath(rawClean) {
		writeError(w, http.StatusForbidden, "FORBIDDEN", "file sistem atau kredensial tidak diizinkan", false)
		return
	}
	cleanPath, ok := scopePath(u, rawClean)
	if !ok {
		writeError(w, http.StatusForbidden, "FORBIDDEN", "path tidak diizinkan dalam ruang Anda", false)
		return
	}

	var existingSize int64
	var baseVer int64
	if existing, err := s.db.GetActiveFileByPath(r.Context(), cleanPath); err == nil {
		baseVer = existing.Version
		existingSize = existing.SizeBytes
	}
	if err := s.checkUserQuota(r.Context(), u, header.Size-existingSize); err != nil {
		writeError(w, http.StatusInsufficientStorage, "QUOTA_EXCEEDED", err.Error(), false)
		return
	}

	size, hashHex, err := s.store.WriteBlobStream(cleanPath, file)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "failed to save uploaded file", true)
		return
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
		"rel_path":    stripScope(u, res.File.RelPath),
		"size_bytes":  res.File.SizeBytes,
		"version":     res.File.Version,
		"sha256_hash": res.File.SHA256Hash,
	})
}

type createShareRequest struct {
	FileID         string `json:"file_id"`
	FolderPath     string `json:"folder_path"`
	ExpiresInHours int    `json:"expires_in_hours"`
	MaxDownloads   int64  `json:"max_downloads"`
	Password       string `json:"password"`
	Permission     string `json:"permission"`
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
	u, _ := userFromContext(r.Context())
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
		scoped, ok := scopePath(u, clean)
		if !ok {
			writeError(w, http.StatusForbidden, "FORBIDDEN", "folder tidak diizinkan dalam ruang Anda", false)
			return
		}
		folderPath = scoped
		displayPath = clean
	} else {
		f, err := s.db.GetFileByID(r.Context(), req.FileID)
		if err != nil || f.IsDeleted || !inScope(u, f.RelPath) {
			writeError(w, http.StatusNotFound, "NOT_FOUND", "file not found", false)
			return
		}
		fileID = f.FileID
		displayPath = stripScope(u, f.RelPath)
	}

	rawBytes := make([]byte, 24)
	_, _ = rand.Read(rawBytes)
	perm := "viewer"
	if req.Permission == "editor" || (folderPath != "" && req.AllowUpload) {
		perm = "editor"
	}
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

	signedPath := "/s/" + rawToken + "?" + s.shareQuery(rawToken, expUnix)
	sh, err := s.db.CreateShareLink(r.Context(), db.ShareLink{
		FileID:       fileID,
		FolderPath:   folderPath,
		AllowUpload:  folderPath != "" && perm == "editor",
		Permission:   perm,
		SharePath:    signedPath,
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

	if req.MaxDownloads > 0 {
		_ = s.db.SetShareMaxDownloads(r.Context(), sh.ShareID, req.MaxDownloads)
	}
	s.audit(r, u.UserID, u.Username, "share.create", displayPath)

	writeJSON(w, http.StatusCreated, map[string]any{
		"share_id":      sh.ShareID,
		"file_id":       fileID,
		"folder_path":   folderPath,
		"is_folder":     sh.IsFolder,
		"permission":    sh.Permission,
		"allow_upload":  sh.AllowUpload,
		"rel_path":      displayPath,
		"share_path":    signedPath,
		"token_prefix":  sh.TokenPrefix,
		"has_password":  sh.HasPassword,
		"expires_at":    sh.ExpiresAt,
		"max_downloads": req.MaxDownloads,
	})
}

func (s *Server) handleUpdateShare(w http.ResponseWriter, r *http.Request) {
	dev, _ := deviceFromContext(r.Context())
	shareID := r.PathValue("share_id")
	var req struct {
		Permission     string `json:"permission"`
		Password       string `json:"password"`
		RemovePassword bool   `json:"remove_password"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "INVALID_REQUEST", "invalid JSON body", false)
		return
	}
	updatePW := false
	pwHash := ""
	if req.RemovePassword {
		updatePW = true
	} else if req.Password != "" {
		b, err := bcrypt.GenerateFromPassword([]byte(req.Password), 10)
		if err != nil {
			writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "failed to hash password", true)
			return
		}
		updatePW = true
		pwHash = string(b)
	}
	if err := s.db.UpdateShareLink(r.Context(), shareID, dev.UserID, req.Permission, updatePW, pwHash); err != nil {
		writeError(w, http.StatusNotFound, "NOT_FOUND", "share link not found", false)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) handleListShares(w http.ResponseWriter, r *http.Request) {
	dev, _ := deviceFromContext(r.Context())
	links, err := s.db.ListShareLinks(r.Context(), dev.UserID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "failed to list share links", true)
		return
	}
	maxMap, _ := s.db.GetShareDownloadCounts(r.Context(), dev.UserID)
	type shareDTO struct {
		db.ShareLink
		MaxDownloads int64 `json:"max_downloads"`
	}
	out := make([]shareDTO, 0, len(links))
	for _, l := range links {
		out = append(out, shareDTO{ShareLink: l, MaxDownloads: maxMap[l.ShareID]})
	}
	writeJSON(w, http.StatusOK, map[string]any{"shares": out})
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

func isShareHTMLNav(r *http.Request) bool {
	p := r.URL.Path
	if strings.HasSuffix(p, "/unlock") {
		return true
	}
	for _, sfx := range []string{"/data", "/create", "/content", "/rename", "/rename-folder", "/delete", "/delete-folder", "/upload", "/preview-docx", "/download", "/zip"} {
		if strings.HasSuffix(p, sfx) {
			return false
		}
	}
	return r.Method == http.MethodGet || r.Method == http.MethodHead
}

func writeShareAccessError(w http.ResponseWriter, r *http.Request, status int, code, title, message string) {
	if isShareHTMLNav(r) {
		webui.RenderErrorPage(w, status, title, message, "/", "Kembali ke CloudDrive")
		return
	}
	writeError(w, status, code, message, false)
}

func (s *Server) resolveSignedShare(w http.ResponseWriter, r *http.Request) (db.ShareLink, string, int64, bool) {
	token := r.PathValue("token")
	if !s.verifyShareSig(r, token) {
		writeShareAccessError(w, r, http.StatusForbidden, "FORBIDDEN", "Link tidak valid atau kedaluwarsa", "Tanda tangan link berbagi tidak valid atau masa berlakunya sudah habis.")
		return db.ShareLink{}, "", 0, false
	}
	sh, err := s.db.GetActiveShareByTokenHash(r.Context(), hashShareToken(token))
	if err != nil {
		writeShareAccessError(w, r, http.StatusNotFound, "NOT_FOUND", "Link tidak ditemukan", "Link berbagi ini tidak ditemukan, sudah dicabut, atau sudah kedaluwarsa.")
		return db.ShareLink{}, "", 0, false
	}
	if maxDL, mErr := s.db.GetShareMaxDownloads(r.Context(), sh.ShareID); mErr == nil && maxDL > 0 && int64(sh.DownloadCount) >= maxDL {
		writeShareAccessError(w, r, http.StatusGone, "GONE", "Batas download tercapai", "Link berbagi ini sudah mencapai batas jumlah download maksimal.")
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
