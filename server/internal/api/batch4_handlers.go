package api

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"time"

	"clouddrive/server/internal/storage"
)

func (s *Server) handleAdminOverview(w http.ResponseWriter, r *http.Request) {
	stats, err := s.db.GetSystemStats(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "failed to collect stats", true)
		return
	}
	totalDisk, usedDisk, freeDisk, _ := storage.DiskUsage(s.store.RootDir())
	writeJSON(w, http.StatusOK, map[string]any{
		"total_users":     stats.TotalUsers,
		"suspended_users": stats.SuspendedUsers,
		"active_files":    stats.ActiveFiles,
		"active_devices":  stats.ActiveDevices,
		"disk_total":      totalDisk,
		"disk_used":       usedDisk,
		"disk_free":       freeDisk,
	})
}

func (s *Server) handleAdminBackupDB(w http.ResponseWriter, r *http.Request) {
	me, _ := userFromContext(r.Context())
	tmp, err := os.CreateTemp("", "clouddrive-backup-*.db")
	if err != nil {
		writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "gagal membuat file backup sementara", true)
		return
	}
	tmpPath := tmp.Name()
	_ = tmp.Close()
	_ = os.Remove(tmpPath)
	defer func() { _ = os.Remove(tmpPath) }()

	if err := s.db.BackupDatabase(r.Context(), tmpPath); err != nil {
		writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "gagal membuat snapshot database", true)
		return
	}
	f, err := os.Open(tmpPath)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "gagal membuka snapshot database", true)
		return
	}
	defer f.Close()

	filename := fmt.Sprintf("clouddrive-backup-%s.db", time.Now().UTC().Format("20060102-150405"))
	s.audit(r, me.UserID, me.Username, "admin.backup_db", filename)

	w.Header().Set("Content-Type", "application/octet-stream")
	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="%s"`, filename))
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(http.StatusOK)
	_, _ = io.Copy(w, f)
}

func (s *Server) handleAdminSetUserSuspended(w http.ResponseWriter, r *http.Request) {
	me, _ := userFromContext(r.Context())
	targetID := r.PathValue("user_id")
	var req struct {
		Suspended bool `json:"suspended"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "INVALID_REQUEST", "invalid JSON body", false)
		return
	}
	if targetID == me.UserID && req.Suspended {
		writeError(w, http.StatusBadRequest, "INVALID_ACTION", "tidak dapat menonaktifkan akun sendiri", false)
		return
	}
	if err := s.db.SetUserSuspended(r.Context(), targetID, req.Suspended); err != nil {
		writeError(w, http.StatusNotFound, "NOT_FOUND", "user tidak ditemukan", false)
		return
	}
	action := "user.unsuspend"
	if req.Suspended {
		action = "user.suspend"
		_ = s.db.RevokeAllUserDevices(r.Context(), targetID)
	}
	s.audit(r, me.UserID, me.Username, action, targetID)
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) handleListFileComments(w http.ResponseWriter, r *http.Request) {
	u, _ := userFromContext(r.Context())
	fileID := r.PathValue("file_id")
	meta, err := s.db.GetFileByID(r.Context(), fileID)
	if err != nil || meta.IsDeleted || !inScope(u, meta.RelPath) {
		writeError(w, http.StatusNotFound, "NOT_FOUND", "file not found", false)
		return
	}
	list, err := s.db.ListFileComments(r.Context(), fileID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "failed to load comments", true)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"comments": list})
}

func (s *Server) handleAddFileComment(w http.ResponseWriter, r *http.Request) {
	u, _ := userFromContext(r.Context())
	fileID := r.PathValue("file_id")
	meta, err := s.db.GetFileByID(r.Context(), fileID)
	if err != nil || meta.IsDeleted || !inScope(u, meta.RelPath) {
		writeError(w, http.StatusNotFound, "NOT_FOUND", "file not found", false)
		return
	}
	var req struct {
		Body string `json:"body"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "INVALID_REQUEST", "invalid JSON body", false)
		return
	}
	body := strings.TrimSpace(req.Body)
	if body == "" || len([]rune(body)) > 1000 {
		writeError(w, http.StatusBadRequest, "INVALID_REQUEST", "catatan wajib diisi (maks. 1000 karakter)", false)
		return
	}
	c, err := s.db.AddFileComment(r.Context(), fileID, u.UserID, u.Username, body)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "failed to save comment", true)
		return
	}
	writeJSON(w, http.StatusCreated, c)
}

func (s *Server) handleDeleteFileComment(w http.ResponseWriter, r *http.Request) {
	u, _ := userFromContext(r.Context())
	fileID := r.PathValue("file_id")
	commentID := r.PathValue("comment_id")
	meta, err := s.db.GetFileByID(r.Context(), fileID)
	if err != nil || meta.IsDeleted || !inScope(u, meta.RelPath) {
		writeError(w, http.StatusNotFound, "NOT_FOUND", "file not found", false)
		return
	}
	if cFileID, err := s.db.GetCommentFileID(r.Context(), commentID); err != nil || cFileID != fileID {
		writeError(w, http.StatusNotFound, "NOT_FOUND", "comment not found", false)
		return
	}
	if err := s.db.DeleteFileComment(r.Context(), commentID, u.UserID, u.Role == "superadmin"); err != nil {
		writeError(w, http.StatusNotFound, "NOT_FOUND", "comment not found", false)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
