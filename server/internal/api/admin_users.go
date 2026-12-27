package api

import (
	"encoding/json"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"

	"golang.org/x/crypto/bcrypt"
)

var (
	errQuotaExceeded = errors.New("kuota penyimpanan tidak mencukupi")
	validUsernameRe  = regexp.MustCompile(`^[a-z0-9][a-z0-9._-]{1,31}$`)
	reservedNames    = map[string]bool{
		"admin": true, "root": true, "system": true, "users": true,
		"superadmin": true, "api": true, "webdav": true, "static": true, "assets": true,
	}
)

func (s *Server) handleAuthMe(w http.ResponseWriter, r *http.Request) {
	u, _ := userFromContext(r.Context())
	writeJSON(w, http.StatusOK, map[string]any{
		"user_id":     u.UserID,
		"username":    u.Username,
		"role":        u.Role,
		"root_prefix": u.RootPrefix,
		"quota_bytes": u.QuotaBytes,
	})
}

func (s *Server) handleChangeOwnPassword(w http.ResponseWriter, r *http.Request) {
	dev, _ := deviceFromContext(r.Context())
	u, _ := userFromContext(r.Context())
	var req struct {
		CurrentPassword string `json:"current_password"`
		NewPassword     string `json:"new_password"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "INVALID_REQUEST", "invalid JSON body", false)
		return
	}
	if len(req.NewPassword) < 8 {
		writeError(w, http.StatusBadRequest, "INVALID_REQUEST", "password baru minimal 8 karakter", false)
		return
	}
	if err := bcrypt.CompareHashAndPassword([]byte(u.PasswordHash), []byte(req.CurrentPassword)); err != nil {
		writeError(w, http.StatusUnauthorized, "UNAUTHORIZED", "password saat ini salah", false)
		return
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(req.NewPassword), 12)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "failed to hash password", true)
		return
	}
	if err := s.db.UpdateUserPassword(r.Context(), u.UserID, string(hash)); err != nil {
		writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "failed to update password", true)
		return
	}
	_ = s.db.RevokeOtherUserDevices(r.Context(), u.UserID, dev.ClientID)
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) handleAdminListUsers(w http.ResponseWriter, r *http.Request) {
	users, err := s.db.ListUsersWithUsage(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "failed to list users", true)
		return
	}
	type userDTO struct {
		UserID      string    `json:"user_id"`
		Username    string    `json:"username"`
		Role        string    `json:"role"`
		RootPrefix  string    `json:"root_prefix"`
		QuotaBytes  int64     `json:"quota_bytes"`
		IsSuspended bool      `json:"is_suspended"`
		FileCount   int64     `json:"file_count"`
		UsedBytes   int64     `json:"used_bytes"`
		CreatedAt   time.Time `json:"created_at"`
	}
	out := make([]userDTO, 0, len(users))
	for _, u := range users {
		out = append(out, userDTO{
			UserID:      u.UserID,
			Username:    u.Username,
			Role:        u.Role,
			RootPrefix:  u.RootPrefix,
			QuotaBytes:  u.QuotaBytes,
			IsSuspended: u.IsSuspended,
			FileCount:   u.FileCount,
			UsedBytes:   u.UsedBytes,
			CreatedAt:   u.CreatedAt,
		})
	}
	writeJSON(w, http.StatusOK, map[string]any{"users": out})
}

func (s *Server) handleAdminCreateUser(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Username   string `json:"username"`
		Password   string `json:"password"`
		Role       string `json:"role"`
		QuotaBytes int64  `json:"quota_bytes"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "INVALID_REQUEST", "invalid JSON body", false)
		return
	}
	username := strings.ToLower(strings.TrimSpace(req.Username))
	if !validUsernameRe.MatchString(username) {
		writeError(w, http.StatusBadRequest, "INVALID_USERNAME", "username 2-32 karakter (huruf kecil, angka, titik, -, _)", false)
		return
	}
	if len(req.Password) < 8 {
		writeError(w, http.StatusBadRequest, "INVALID_REQUEST", "password minimal 8 karakter", false)
		return
	}
	role := "user"
	if req.Role == "superadmin" {
		role = "superadmin"
	}
	if role == "user" && reservedNames[username] {
		writeError(w, http.StatusBadRequest, "INVALID_USERNAME", "username tidak diizinkan (reserved)", false)
		return
	}
	if role == "user" && req.QuotaBytes <= 0 {
		writeError(w, http.StatusBadRequest, "INVALID_QUOTA", "kuota penyimpanan wajib lebih dari 0 untuk user biasa", false)
		return
	}
	if _, err := s.db.GetUserByUsername(r.Context(), username); err == nil {
		writeError(w, http.StatusConflict, "ALREADY_EXISTS", "username sudah terdaftar", false)
		return
	}

	hash, err := bcrypt.GenerateFromPassword([]byte(req.Password), 12)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "failed to hash password", true)
		return
	}
	rootPrefix := "users/" + username
	if role == "superadmin" {
		rootPrefix = ""
	}
	u, err := s.db.CreateUserWithOptions(r.Context(), username, string(hash), role, rootPrefix, req.QuotaBytes)
	if err != nil {
		writeError(w, http.StatusConflict, "ALREADY_EXISTS", "gagal membuat user", false)
		return
	}
	if rootPrefix != "" {
		_ = os.MkdirAll(filepath.Join(s.store.RootDir(), filepath.FromSlash(rootPrefix)), 0o755)
	}
	me, _ := userFromContext(r.Context())
	s.audit(r, me.UserID, me.Username, "user.create", u.Username)
	writeJSON(w, http.StatusCreated, map[string]any{
		"user_id":     u.UserID,
		"username":    u.Username,
		"role":        u.Role,
		"root_prefix": u.RootPrefix,
		"quota_bytes": u.QuotaBytes,
		"created_at":  u.CreatedAt,
	})
}

func (s *Server) handleAdminUpdateUserQuota(w http.ResponseWriter, r *http.Request) {
	userID := r.PathValue("user_id")
	target, err := s.db.GetUserByID(r.Context(), userID)
	if err != nil {
		writeError(w, http.StatusNotFound, "NOT_FOUND", "user tidak ditemukan", false)
		return
	}
	var req struct {
		QuotaBytes int64 `json:"quota_bytes"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "INVALID_REQUEST", "invalid JSON body", false)
		return
	}
	if target.Role == "user" && req.QuotaBytes <= 0 {
		writeError(w, http.StatusBadRequest, "INVALID_QUOTA", "kuota user biasa wajib lebih dari 0", false)
		return
	}
	if err := s.db.UpdateUserQuota(r.Context(), userID, req.QuotaBytes); err != nil {
		writeError(w, http.StatusNotFound, "NOT_FOUND", "user tidak ditemukan", false)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) handleAdminResetUserPassword(w http.ResponseWriter, r *http.Request) {
	userID := r.PathValue("user_id")
	if _, err := s.db.GetUserByID(r.Context(), userID); err != nil {
		writeError(w, http.StatusNotFound, "NOT_FOUND", "user tidak ditemukan", false)
		return
	}
	var req struct {
		Password string `json:"password"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "INVALID_REQUEST", "invalid JSON body", false)
		return
	}
	if len(req.Password) < 8 {
		writeError(w, http.StatusBadRequest, "INVALID_REQUEST", "password minimal 8 karakter", false)
		return
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(req.Password), 12)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "failed to hash password", true)
		return
	}
	if err := s.db.UpdateUserPassword(r.Context(), userID, string(hash)); err != nil {
		writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "failed to update password", true)
		return
	}
	_ = s.db.RevokeAllUserDevices(r.Context(), userID)
	me, _ := userFromContext(r.Context())
	s.audit(r, me.UserID, me.Username, "user.reset_password", userID)
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) handleAdminUpdateUsername(w http.ResponseWriter, r *http.Request) {
	me, _ := userFromContext(r.Context())
	userID := r.PathValue("user_id")
	var req struct {
		Username string `json:"username"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "INVALID_REQUEST", "invalid JSON body", false)
		return
	}
	newName := strings.ToLower(strings.TrimSpace(req.Username))
	if !validUsernameRe.MatchString(newName) {
		writeError(w, http.StatusBadRequest, "INVALID_USERNAME", "username hanya boleh huruf kecil, angka, titik, garis bawah, atau strip (2-32 karakter)", false)
		return
	}
	if reservedNames[newName] {
		writeError(w, http.StatusBadRequest, "INVALID_USERNAME", "username tersebut tidak diperbolehkan", false)
		return
	}
	target, err := s.db.GetUserByID(r.Context(), userID)
	if err != nil {
		writeError(w, http.StatusNotFound, "NOT_FOUND", "user tidak ditemukan", false)
		return
	}
	if target.Username == newName {
		w.WriteHeader(http.StatusNoContent)
		return
	}
	if existing, err := s.db.GetUserByUsername(r.Context(), newName); err == nil && existing.UserID != userID {
		writeError(w, http.StatusConflict, "ALREADY_EXISTS", "username sudah digunakan oleh akun lain", false)
		return
	}
	if err := s.db.UpdateUsername(r.Context(), userID, newName); err != nil {
		writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "gagal memperbarui username", true)
		return
	}
	s.audit(r, me.UserID, me.Username, "user.rename", target.Username+" -> "+newName)
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) handleAdminDeleteUser(w http.ResponseWriter, r *http.Request) {
	me, _ := userFromContext(r.Context())
	userID := r.PathValue("user_id")
	if userID == me.UserID {
		writeError(w, http.StatusBadRequest, "FORBIDDEN", "tidak dapat menghapus akun sendiri", false)
		return
	}
	target, err := s.db.GetUserByID(r.Context(), userID)
	if err != nil {
		writeError(w, http.StatusNotFound, "NOT_FOUND", "user tidak ditemukan", false)
		return
	}
	if target.Role == "superadmin" {
		count, _ := s.db.CountSuperAdmins(r.Context())
		if count <= 1 {
			writeError(w, http.StatusBadRequest, "FORBIDDEN", "tidak dapat menghapus super admin terakhir", false)
			return
		}
	}
	delFiles, _ := strconv.ParseBool(r.URL.Query().Get("delete_files"))
	if delFiles && target.RootPrefix != "" {
		if deleted, err := s.db.SoftDeleteFilesByPrefix(r.Context(), target.RootPrefix, s.cfg.TrashRetentionDays, "admin_delete_user"); err == nil {
			for _, f := range deleted {
				_ = s.store.MoveToTrash(f.FileID, f.RelPath)
			}
		}
	}
	_ = s.db.RevokeAllUserDevices(r.Context(), userID)
	if err := s.db.DeleteUser(r.Context(), userID); err != nil {
		writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "failed to delete user", true)
		return
	}
	s.audit(r, me.UserID, me.Username, "user.delete", target.Username)
	w.WriteHeader(http.StatusNoContent)
}
