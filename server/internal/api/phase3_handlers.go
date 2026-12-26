package api

import (
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"
)

const maxFileVersions = 5

func (s *Server) versionsDir(fileID string) string {
	return filepath.Join(s.store.RootDir(), ".versions", filepath.Base(fileID))
}

// snapshotFileVersion copies the current blob before overwriting so users can roll back.
func (s *Server) snapshotFileVersion(fileID, relPath string, version int64) {
	src, _, err := s.store.OpenBlob(relPath)
	if err != nil {
		return
	}
	defer src.Close()

	dir := s.versionsDir(fileID)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return
	}
	dstPath := filepath.Join(dir, fmt.Sprintf("v%d", version))
	dst, err := os.Create(dstPath)
	if err != nil {
		return
	}
	_, _ = io.Copy(dst, src)
	_ = dst.Close()

	entries, err := os.ReadDir(dir)
	if err != nil || len(entries) <= maxFileVersions {
		return
	}
	type verEntry struct {
		num  int64
		name string
	}
	var list []verEntry
	for _, e := range entries {
		if n, err := strconv.ParseInt(strings.TrimPrefix(e.Name(), "v"), 10, 64); err == nil {
			list = append(list, verEntry{num: n, name: e.Name()})
		}
	}
	sort.Slice(list, func(i, j int) bool { return list[i].num < list[j].num })
	for len(list) > maxFileVersions {
		_ = os.Remove(filepath.Join(dir, list[0].name))
		list = list[1:]
	}
}

func (s *Server) handleListStars(w http.ResponseWriter, r *http.Request) {
	u, _ := userFromContext(r.Context())
	ids, err := s.db.ListStarredFileIDs(r.Context(), u.UserID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "failed to list starred files", true)
		return
	}
	if ids == nil {
		ids = []string{}
	}
	writeJSON(w, http.StatusOK, map[string]any{"file_ids": ids})
}

func (s *Server) handleStarFile(w http.ResponseWriter, r *http.Request) {
	u, _ := userFromContext(r.Context())
	fileID := r.PathValue("file_id")
	meta, err := s.db.GetFileByID(r.Context(), fileID)
	if err != nil || meta.IsDeleted || !inScope(u, meta.RelPath) {
		writeError(w, http.StatusNotFound, "NOT_FOUND", "file not found", false)
		return
	}
	if err := s.db.StarFile(r.Context(), u.UserID, fileID); err != nil {
		writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "failed to star file", true)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) handleUnstarFile(w http.ResponseWriter, r *http.Request) {
	u, _ := userFromContext(r.Context())
	fileID := r.PathValue("file_id")
	_ = s.db.UnstarFile(r.Context(), u.UserID, fileID)
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) handleListFileVersions(w http.ResponseWriter, r *http.Request) {
	u, _ := userFromContext(r.Context())
	fileID := r.PathValue("file_id")
	meta, err := s.db.GetFileByID(r.Context(), fileID)
	if err != nil || meta.IsDeleted || !inScope(u, meta.RelPath) {
		writeError(w, http.StatusNotFound, "NOT_FOUND", "file not found", false)
		return
	}
	type verDTO struct {
		Version    int64     `json:"version"`
		SizeBytes  int64     `json:"size_bytes"`
		ModifiedAt time.Time `json:"modified_at"`
	}
	entries, err := os.ReadDir(s.versionsDir(fileID))
	if err != nil {
		writeJSON(w, http.StatusOK, map[string]any{"versions": []verDTO{}})
		return
	}
	out := make([]verDTO, 0, len(entries))
	for _, e := range entries {
		ver, pErr := strconv.ParseInt(strings.TrimPrefix(e.Name(), "v"), 10, 64)
		if pErr != nil {
			continue
		}
		info, iErr := e.Info()
		if iErr != nil {
			continue
		}
		out = append(out, verDTO{
			Version:    ver,
			SizeBytes:  info.Size(),
			ModifiedAt: info.ModTime().UTC(),
		})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Version > out[j].Version })
	writeJSON(w, http.StatusOK, map[string]any{"versions": out})
}

func (s *Server) handleRestoreFileVersion(w http.ResponseWriter, r *http.Request) {
	dev, _ := deviceFromContext(r.Context())
	u, _ := userFromContext(r.Context())
	fileID := r.PathValue("file_id")
	verStr := r.PathValue("version")
	verNum, err := strconv.ParseInt(verStr, 10, 64)
	if err != nil || verNum <= 0 {
		writeError(w, http.StatusBadRequest, "INVALID_REQUEST", "invalid version", false)
		return
	}
	meta, err := s.db.GetFileByID(r.Context(), fileID)
	if err != nil || meta.IsDeleted || !inScope(u, meta.RelPath) {
		writeError(w, http.StatusNotFound, "NOT_FOUND", "file not found", false)
		return
	}
	srcPath := filepath.Join(s.versionsDir(fileID), fmt.Sprintf("v%d", verNum))
	f, err := os.Open(srcPath)
	if err != nil {
		writeError(w, http.StatusNotFound, "NOT_FOUND", "version not found", false)
		return
	}
	defer f.Close()

	s.snapshotFileVersion(meta.FileID, meta.RelPath, meta.Version)
	size, hashHex, err := s.store.WriteBlobStream(meta.RelPath, f)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "failed to restore version", true)
		return
	}
	res, err := s.db.UpsertFileTx(r.Context(), meta.RelPath, size, hashHex, meta.Version, dev.ClientID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "failed to index restored version", true)
		return
	}
	s.audit(r, u.UserID, u.Username, "file.restore_version", fmt.Sprintf("%s@v%d", stripScope(u, meta.RelPath), verNum))
	writeJSON(w, http.StatusOK, map[string]any{
		"file_id":    res.File.FileID,
		"rel_path":   stripScope(u, res.File.RelPath),
		"size_bytes": res.File.SizeBytes,
		"version":    res.File.Version,
	})
}
