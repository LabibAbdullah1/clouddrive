package api

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"path/filepath"
	"strings"

	"clouddrive/server/internal/db"
	"clouddrive/shared/pathsanitize"
)

func (s *Server) uniqueDestPath(ctx context.Context, targetRel string) string {
	if _, err := s.db.GetActiveFileByPath(ctx, targetRel); err != nil {
		return targetRel
	}
	ext := filepath.Ext(targetRel)
	base := strings.TrimSuffix(targetRel, ext)
	for i := 1; i < 1000; i++ {
		candidate := fmt.Sprintf("%s (%d)%s", base, i, ext)
		if _, err := s.db.GetActiveFileByPath(ctx, candidate); err != nil {
			return candidate
		}
	}
	return fmt.Sprintf("%s (%d)%s", base, 1000, ext)
}

func (s *Server) handleCopyFile(w http.ResponseWriter, r *http.Request) {
	dev, _ := deviceFromContext(r.Context())
	u, _ := userFromContext(r.Context())
	var req struct {
		FileID     string `json:"file_id"`
		DestFolder string `json:"dest_folder"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "INVALID_REQUEST", "invalid JSON body", false)
		return
	}
	meta, err := s.db.GetFileByID(r.Context(), strings.TrimSpace(req.FileID))
	if err != nil || meta.IsDeleted || !inScope(u, meta.RelPath) {
		writeError(w, http.StatusNotFound, "NOT_FOUND", "file not found", false)
		return
	}
	destDir := strings.Trim(strings.TrimSpace(req.DestFolder), `/\`)
	rawTarget := filepath.Base(meta.RelPath)
	if destDir != "" {
		rawTarget = destDir + "/" + rawTarget
	}
	rawClean, err := pathsanitize.Sanitize(rawTarget)
	if err != nil {
		writeError(w, http.StatusBadRequest, "INVALID_PATH", err.Error(), false)
		return
	}
	if isSystemSecretPath(rawClean) {
		writeError(w, http.StatusForbidden, "FORBIDDEN", "path sistem tidak diizinkan", false)
		return
	}
	scoped, ok := scopePath(u, rawClean)
	if !ok {
		writeError(w, http.StatusForbidden, "FORBIDDEN", "folder tujuan tidak diizinkan", false)
		return
	}
	if err := s.checkUserQuota(r.Context(), u, meta.SizeBytes); err != nil {
		writeError(w, http.StatusInsufficientStorage, "QUOTA_EXCEEDED", err.Error(), false)
		return
	}
	finalPath := s.uniqueDestPath(r.Context(), scoped)
	size, hashHex, err := s.store.CopyBlob(meta.RelPath, finalPath)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "failed to copy file", true)
		return
	}
	res, err := s.db.UpsertFileTx(r.Context(), finalPath, size, hashHex, 0, dev.ClientID)
	if err != nil {
		_ = s.store.DeleteBlob(finalPath)
		writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "failed to index copied file", true)
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{
		"file_id":    res.File.FileID,
		"rel_path":   stripScope(u, res.File.RelPath),
		"size_bytes": res.File.SizeBytes,
		"version":    res.File.Version,
	})
}

func isSameOrNestedFolder(src, dest string) bool {
	if dest == "" {
		return false
	}
	s := strings.ToLower(strings.Trim(src, "/"))
	d := strings.ToLower(strings.Trim(dest, "/"))
	return d == s || strings.HasPrefix(d, s+"/")
}

func (s *Server) listFilesInUserFolder(ctx context.Context, u db.User, cleanFolder string) ([]db.FileRecord, string, bool) {
	scopedFolder, ok := scopePath(u, cleanFolder)
	if !ok {
		return nil, "", false
	}
	all, err := s.db.ListActiveFiles(ctx)
	if err != nil {
		return nil, scopedFolder, true
	}
	prefix := scopedFolder + "/"
	var out []db.FileRecord
	for _, f := range all {
		if strings.HasPrefix(f.RelPath, prefix) && inScope(u, f.RelPath) && !isSystemSecretPath(f.RelPath) {
			out = append(out, f)
		}
	}
	return out, scopedFolder, true
}

func (s *Server) handleMoveFolder(w http.ResponseWriter, r *http.Request) {
	dev, _ := deviceFromContext(r.Context())
	u, _ := userFromContext(r.Context())
	var req struct {
		FolderPath string `json:"folder_path"`
		DestFolder string `json:"dest_folder"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "INVALID_REQUEST", "invalid JSON body", false)
		return
	}
	srcClean, err := pathsanitize.Sanitize(strings.Trim(req.FolderPath, `/\`))
	if err != nil {
		writeError(w, http.StatusBadRequest, "INVALID_PATH", err.Error(), false)
		return
	}
	destClean := ""
	if d := strings.Trim(strings.TrimSpace(req.DestFolder), `/\`); d != "" {
		destClean, err = pathsanitize.Sanitize(d)
		if err != nil {
			writeError(w, http.StatusBadRequest, "INVALID_PATH", err.Error(), false)
			return
		}
	}
	targetFolder := filepath.Base(srcClean)
	if destClean != "" {
		targetFolder = destClean + "/" + targetFolder
	}
	if targetFolder == srcClean {
		writeJSON(w, http.StatusOK, map[string]any{"moved": 0, "folder_path": srcClean})
		return
	}
	if isSameOrNestedFolder(srcClean, destClean) {
		writeError(w, http.StatusBadRequest, "INVALID_DESTINATION", "tidak dapat memindahkan folder ke dalam dirinya sendiri", false)
		return
	}
	scopedTarget, ok := scopePath(u, targetFolder)
	if !ok {
		writeError(w, http.StatusForbidden, "FORBIDDEN", "folder tujuan tidak diizinkan", false)
		return
	}
	files, scopedSrc, ok := s.listFilesInUserFolder(r.Context(), u, srcClean)
	if !ok {
		writeError(w, http.StatusForbidden, "FORBIDDEN", "folder sumber tidak diizinkan", false)
		return
	}
	if len(files) == 0 {
		writeError(w, http.StatusNotFound, "NOT_FOUND", "folder tidak ditemukan atau kosong", false)
		return
	}

	moved := 0
	srcPrefix := scopedSrc + "/"
	for _, f := range files {
		relInside := strings.TrimPrefix(f.RelPath, srcPrefix)
		newFull := s.uniqueDestPath(r.Context(), scopedTarget+"/"+relInside)
		if err := s.store.MoveBlob(f.RelPath, newFull); err != nil {
			continue
		}
		if _, err := s.db.RenameFileTx(r.Context(), f.FileID, newFull, f.Version, dev.ClientID); err != nil {
			_ = s.store.MoveBlob(newFull, f.RelPath)
			continue
		}
		moved++
	}
	writeJSON(w, http.StatusOK, map[string]any{"moved": moved, "folder_path": targetFolder})
}

func (s *Server) handleCopyFolder(w http.ResponseWriter, r *http.Request) {
	dev, _ := deviceFromContext(r.Context())
	u, _ := userFromContext(r.Context())
	var req struct {
		FolderPath string `json:"folder_path"`
		DestFolder string `json:"dest_folder"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "INVALID_REQUEST", "invalid JSON body", false)
		return
	}
	srcClean, err := pathsanitize.Sanitize(strings.Trim(req.FolderPath, `/\`))
	if err != nil {
		writeError(w, http.StatusBadRequest, "INVALID_PATH", err.Error(), false)
		return
	}
	destClean := ""
	if d := strings.Trim(strings.TrimSpace(req.DestFolder), `/\`); d != "" {
		destClean, err = pathsanitize.Sanitize(d)
		if err != nil {
			writeError(w, http.StatusBadRequest, "INVALID_PATH", err.Error(), false)
			return
		}
	}
	if isSameOrNestedFolder(srcClean, destClean) {
		writeError(w, http.StatusBadRequest, "INVALID_DESTINATION", "tidak dapat menyalin folder ke dalam dirinya sendiri", false)
		return
	}
	targetFolder := filepath.Base(srcClean)
	if destClean != "" {
		targetFolder = destClean + "/" + targetFolder
	}
	if targetFolder == srcClean {
		targetFolder = srcClean + " (copy)"
	}
	scopedTarget, ok := scopePath(u, targetFolder)
	if !ok {
		writeError(w, http.StatusForbidden, "FORBIDDEN", "folder tujuan tidak diizinkan", false)
		return
	}
	files, scopedSrc, ok := s.listFilesInUserFolder(r.Context(), u, srcClean)
	if !ok {
		writeError(w, http.StatusForbidden, "FORBIDDEN", "folder sumber tidak diizinkan", false)
		return
	}
	if len(files) == 0 {
		writeError(w, http.StatusNotFound, "NOT_FOUND", "folder tidak ditemukan atau kosong", false)
		return
	}
	var totalBytes int64
	for _, f := range files {
		totalBytes += f.SizeBytes
	}
	if err := s.checkUserQuota(r.Context(), u, totalBytes); err != nil {
		writeError(w, http.StatusInsufficientStorage, "QUOTA_EXCEEDED", err.Error(), false)
		return
	}

	copied := 0
	srcPrefix := scopedSrc + "/"
	for _, f := range files {
		relInside := strings.TrimPrefix(f.RelPath, srcPrefix)
		newFull := s.uniqueDestPath(r.Context(), scopedTarget+"/"+relInside)
		size, hashHex, err := s.store.CopyBlob(f.RelPath, newFull)
		if err != nil {
			continue
		}
		if _, err := s.db.UpsertFileTx(r.Context(), newFull, size, hashHex, 0, dev.ClientID); err != nil {
			_ = s.store.DeleteBlob(newFull)
			continue
		}
		copied++
	}
	writeJSON(w, http.StatusCreated, map[string]any{"copied": copied, "folder_path": targetFolder})
}

func (s *Server) handleEmptyTrash(w http.ResponseWriter, r *http.Request) {
	u, _ := userFromContext(r.Context())
	files, err := s.db.ListDeletedFiles(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "failed to list trash", true)
		return
	}
	purged := 0
	for _, f := range files {
		if !inScope(u, f.RelPath) {
			continue
		}
		rec, err := s.db.PurgeFileTx(r.Context(), f.FileID)
		if err != nil {
			continue
		}
		_ = s.store.DeleteTrash(rec.FileID, rec.RelPath)
		_ = s.store.DeleteBlob(rec.RelPath)
		purged++
	}
	writeJSON(w, http.StatusOK, map[string]any{"purged": purged})
}
