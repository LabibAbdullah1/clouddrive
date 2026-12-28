package api

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"math"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"clouddrive/server/internal/cache"
	"clouddrive/server/internal/db"
	"clouddrive/server/internal/storage"
	"clouddrive/shared/contract"
	"clouddrive/shared/pathsanitize"
	"golang.org/x/crypto/bcrypt"
)

type Config struct {
	DefaultChunkBytes   int64
	MaxChunkBytes       int64
	MaxFileBytes        int64
	ChunkTTL            time.Duration
	TrashRetentionDays  int
	LoginRatePerMinute  int
}

func DefaultConfig() Config {
	return Config{
		DefaultChunkBytes:  4 * 1024 * 1024,
		MaxChunkBytes:      10 * 1024 * 1024,
		MaxFileBytes:       10 * 1024 * 1024 * 1024,
		ChunkTTL:           24 * time.Hour,
		TrashRetentionDays: 30,
		LoginRatePerMinute: 10,
	}
}

type Server struct {
	db            *db.Store
	store         storage.BlobStore
	cache         *cache.Client
	cfg           Config
	shareSecret   []byte
	limiter       *ipRateLimiter
	shareLimiter  *ipRateLimiter
	uploadLimiter *ipRateLimiter
	mux           *http.ServeMux
}

func loadOrCreateShareSecret(rootDir string) []byte {
	if env := strings.TrimSpace(os.Getenv("CLOUDDRIVE_SHARE_SECRET")); env != "" {
		return []byte(env)
	}
	secretPath := filepath.Join(rootDir, ".share_secret")
	if b, err := os.ReadFile(secretPath); err == nil && len(bytes.TrimSpace(b)) >= 32 {
		return bytes.TrimSpace(b)
	}
	raw := make([]byte, 32)
	_, _ = rand.Read(raw)
	encoded := []byte(hex.EncodeToString(raw))
	_ = os.MkdirAll(rootDir, 0o755)
	_ = os.WriteFile(secretPath, encoded, 0o600)
	return encoded
}

func NewServer(store *db.Store, blobs storage.BlobStore, cfg Config) *Server {
	if cfg.DefaultChunkBytes <= 0 {
		cfg = DefaultConfig()
	}
	var redisClient *cache.Client
	if rawRedis := strings.TrimSpace(os.Getenv("CLOUDDRIVE_REDIS_URL")); rawRedis != "" {
		rc, err := cache.NewClient(rawRedis)
		if err != nil {
			log.Printf("redis config ignored: %v", err)
		} else {
			ctx, cancel := context.WithTimeout(context.Background(), 500*time.Millisecond)
			if pingErr := rc.Ping(ctx); pingErr != nil {
				log.Printf("redis unavailable (fallback to memory): %v", pingErr)
			} else {
				log.Printf("redis connected")
			}
			cancel()
			redisClient = rc
		}
	}

	s := &Server{
		db:            store,
		store:         blobs,
		cache:         redisClient,
		cfg:           cfg,
		shareSecret:   loadOrCreateShareSecret(blobs.RootDir()),
		limiter:       newIPRateLimiter(cfg.LoginRatePerMinute),
		shareLimiter:  newProgressiveLimiter(5, time.Minute, true),
		uploadLimiter: newProgressiveLimiter(10, time.Minute, false),
		mux:           http.NewServeMux(),
	}
	if redisClient != nil {
		s.limiter.attachRedis(redisClient, "login")
		s.shareLimiter.attachRedis(redisClient, "share")
		s.uploadLimiter.attachRedis(redisClient, "upload")
	}
	s.registerRoutes()
	s.startOrphanChunkCleanup()
	return s
}

// startOrphanChunkCleanup periodically removes abandoned resumable upload chunk directories older than ChunkTTL.
func (s *Server) startOrphanChunkCleanup() {
	ttl := s.cfg.ChunkTTL
	if ttl <= 0 {
		ttl = 24 * time.Hour
	}
	go func() {
		clean := func() {
			chunksDir := filepath.Join(s.store.RootDir(), ".chunks")
			entries, err := os.ReadDir(chunksDir)
			if err != nil {
				return
			}
			cutoff := time.Now().Add(-ttl)
			removed := 0
			for _, ent := range entries {
				info, iErr := ent.Info()
				if iErr != nil {
					continue
				}
				if info.ModTime().Before(cutoff) {
					if rErr := os.RemoveAll(filepath.Join(chunksDir, ent.Name())); rErr == nil {
						removed++
					}
				}
			}
			if removed > 0 {
				log.Printf("cleaned up %d expired resumable chunk entries", removed)
			}
		}
		time.Sleep(30 * time.Second)
		clean()
		ticker := time.NewTicker(6 * time.Hour)
		defer ticker.Stop()
		for range ticker.C {
			clean()
		}
	}()
}

func (s *Server) Handler() http.Handler {
	return s.mux
}

func (s *Server) registerRoutes() {
	s.mux.HandleFunc("GET /healthz", s.handleHealthz)
	s.mux.HandleFunc("GET /readyz", s.handleReadyz)

	s.mux.HandleFunc("POST /api/v1/auth/login", s.handleLogin)
	s.mux.HandleFunc("POST /api/v1/auth/logout", s.requireAuth(s.handleLogout))
	s.mux.HandleFunc("GET /api/v1/auth/me", s.requireAuth(s.handleAuthMe))
	s.mux.HandleFunc("POST /api/v1/auth/change-password", s.requireAuth(s.handleChangeOwnPassword))
	s.mux.HandleFunc("GET /api/v1/auth/2fa/status", s.requireAuth(s.handleTOTPStatus))
	s.mux.HandleFunc("POST /api/v1/auth/2fa/setup", s.requireAuth(s.handleTOTPSetup))
	s.mux.HandleFunc("POST /api/v1/auth/2fa/enable", s.requireAuth(s.handleTOTPEnable))
	s.mux.HandleFunc("POST /api/v1/auth/2fa/disable", s.requireAuth(s.handleTOTPDisable))
	s.mux.HandleFunc("GET /api/v1/devices", s.requireAuth(s.handleListDevices))
	s.mux.HandleFunc("DELETE /api/v1/devices/{client_id}", s.requireAuth(s.handleRevokeDevice))

	s.mux.HandleFunc("GET /api/v1/admin/users", s.requireSuperAdmin(s.handleAdminListUsers))
	s.mux.HandleFunc("GET /api/v1/admin/overview", s.requireSuperAdmin(s.handleAdminOverview))
	s.mux.HandleFunc("GET /api/v1/admin/backup-db", s.requireSuperAdmin(s.handleAdminBackupDB))
	s.mux.HandleFunc("POST /api/v1/admin/users", s.requireSuperAdmin(s.handleAdminCreateUser))
	s.mux.HandleFunc("PATCH /api/v1/admin/users/{user_id}/suspend", s.requireSuperAdmin(s.handleAdminSetUserSuspended))
	s.mux.HandleFunc("PATCH /api/v1/admin/users/{user_id}/username", s.requireSuperAdmin(s.handleAdminUpdateUsername))
	s.mux.HandleFunc("PATCH /api/v1/admin/users/{user_id}/quota", s.requireSuperAdmin(s.handleAdminUpdateUserQuota))
	s.mux.HandleFunc("PATCH /api/v1/admin/users/{user_id}/password", s.requireSuperAdmin(s.handleAdminResetUserPassword))
	s.mux.HandleFunc("DELETE /api/v1/admin/users/{user_id}", s.requireSuperAdmin(s.handleAdminDeleteUser))
	s.mux.HandleFunc("GET /api/v1/admin/audit", s.requireSuperAdmin(s.handleAdminListAudit))

	s.mux.HandleFunc("GET /api/v1/sync/manifest", s.requireAuth(s.handleManifest))

	s.mux.HandleFunc("POST /api/v1/upload/init", s.requireAuth(s.handleUploadInit))
	s.mux.HandleFunc("PUT /api/v1/upload/chunk/{upload_id}", s.requireAuth(s.handleUploadChunk))
	s.mux.HandleFunc("GET /api/v1/upload/status/{upload_id}", s.requireAuth(s.handleUploadStatus))
	s.mux.HandleFunc("POST /api/v1/upload/complete", s.requireAuth(s.handleUploadComplete))
	s.mux.HandleFunc("DELETE /api/v1/upload/{upload_id}", s.requireAuth(s.handleUploadAbort))

	s.mux.HandleFunc("GET /api/v1/storage/quota", s.requireAuth(s.handleStorageQuota))
	s.mux.HandleFunc("GET /api/v1/client/latest", s.requireAuth(s.handleClientLatest))
	s.mux.HandleFunc("GET /api/v1/files", s.requireAuth(s.handleListFiles))
	s.mux.HandleFunc("GET /api/v1/files/trash", s.requireAuth(s.handleListTrash))
	s.mux.HandleFunc("DELETE /api/v1/files/trash", s.requireAuth(s.handleEmptyTrash))
	s.mux.HandleFunc("POST /api/v1/files/copy", s.requireAuth(s.handleCopyFile))
	s.mux.HandleFunc("POST /api/v1/folders/move", s.requireAuth(s.handleMoveFolder))
	s.mux.HandleFunc("POST /api/v1/folders/copy", s.requireAuth(s.handleCopyFolder))
	s.mux.HandleFunc("POST /api/v1/folders/rename", s.requireAuth(s.handleRenameFolder))
	s.mux.HandleFunc("DELETE /api/v1/folders", s.requireAuth(s.handleDeleteFolder))
	s.mux.HandleFunc("POST /api/v1/files/create", s.requireAuth(s.handleCreateFile))
	s.mux.HandleFunc("POST /api/v1/files/upload", s.requireAuth(s.handleWebUpload))
	s.mux.HandleFunc("GET /api/v1/files/download", s.requireAuth(s.handleDownload))
	s.mux.HandleFunc("GET /api/v1/files/{file_id}/thumb", s.requireAuth(s.handleFileThumb))
	s.mux.HandleFunc("GET /api/v1/storage/insights", s.requireAuth(s.handleStorageInsights))
	s.mux.HandleFunc("POST /api/v1/files/{file_id}/media-token", s.requireAuth(s.handleCreateMediaToken))
	s.mux.HandleFunc("GET /api/v1/files/stream", s.handleStreamMedia)
	s.mux.HandleFunc("POST /api/v1/files/download-zip", s.requireAuth(s.handleDownloadSelectedZip))
	s.mux.HandleFunc("PUT /api/v1/files/{file_id}/content", s.requireAuth(s.handleSaveFileContent))
	s.mux.HandleFunc("GET /api/v1/files/{file_id}/preview-docx", s.requireAuth(s.handlePreviewDocx))
	s.mux.HandleFunc("GET /api/v1/files/{file_id}/preview-zip", s.requireAuth(s.handlePreviewZip))
	s.mux.HandleFunc("POST /api/v1/files/{file_id}/extract-zip", s.requireAuth(s.handleExtractZip))
	s.mux.HandleFunc("GET /api/v1/files/{file_id}/preview-xlsx", s.requireAuth(s.handlePreviewXlsx))
	s.mux.HandleFunc("POST /api/v1/files/rename", s.requireAuth(s.handleRename))
	s.mux.HandleFunc("DELETE /api/v1/files/{file_id}", s.requireAuth(s.handleDelete))
	s.mux.HandleFunc("DELETE /api/v1/files/{file_id}/purge", s.requireAuth(s.handlePurge))
	s.mux.HandleFunc("POST /api/v1/files/{file_id}/restore", s.requireAuth(s.handleRestore))
	s.mux.HandleFunc("GET /api/v1/files/stars", s.requireAuth(s.handleListStars))
	s.mux.HandleFunc("POST /api/v1/files/{file_id}/star", s.requireAuth(s.handleStarFile))
	s.mux.HandleFunc("DELETE /api/v1/files/{file_id}/star", s.requireAuth(s.handleUnstarFile))
	s.mux.HandleFunc("GET /api/v1/files/{file_id}/versions", s.requireAuth(s.handleListFileVersions))
	s.mux.HandleFunc("POST /api/v1/files/{file_id}/versions/{version}/restore", s.requireAuth(s.handleRestoreFileVersion))
	s.mux.HandleFunc("GET /api/v1/files/{file_id}/comments", s.requireAuth(s.handleListFileComments))
	s.mux.HandleFunc("POST /api/v1/files/{file_id}/comments", s.requireAuth(s.handleAddFileComment))
	s.mux.HandleFunc("DELETE /api/v1/files/{file_id}/comments/{comment_id}", s.requireAuth(s.handleDeleteFileComment))

	s.mux.HandleFunc("POST /api/v1/shares", s.requireAuth(s.handleCreateShare))
	s.mux.HandleFunc("GET /api/v1/shares", s.requireAuth(s.handleListShares))
	s.mux.HandleFunc("POST /api/v1/shares/claim", s.requireAuth(s.handleClaimShare))
	s.mux.HandleFunc("GET /api/v1/shares/received", s.requireAuth(s.handleListReceivedShares))
	s.mux.HandleFunc("DELETE /api/v1/shares/received/{share_id}", s.requireAuth(s.handleRemoveReceivedShare))
	s.mux.HandleFunc("PATCH /api/v1/shares/{share_id}", s.requireAuth(s.handleUpdateShare))
	s.mux.HandleFunc("DELETE /api/v1/shares/{share_id}", s.requireAuth(s.handleRevokeShare))

	// Public HMAC-signed share portal routes (no bearer token required).
	s.mux.HandleFunc("GET /s/{token}", s.handleSharePage)
	s.mux.HandleFunc("POST /s/{token}/unlock", s.handleShareUnlock)
	s.mux.HandleFunc("GET /s/{token}/data", s.handleShareData)
	s.mux.HandleFunc("GET /s/{token}/download", s.handleShareDownload)
	s.mux.HandleFunc("GET /s/{token}/zip", s.handleShareZip)
	s.mux.HandleFunc("GET /s/{token}/preview-docx", s.handleSharePreviewDocx)
	s.mux.HandleFunc("POST /s/{token}/create", s.handleShareCreate)
	s.mux.HandleFunc("PUT /s/{token}/content", s.handleShareSaveContent)
	s.mux.HandleFunc("POST /s/{token}/rename", s.handleShareRename)
	s.mux.HandleFunc("POST /s/{token}/rename-folder", s.handleShareRenameFolder)
	s.mux.HandleFunc("DELETE /s/{token}/delete", s.handleShareDelete)
	s.mux.HandleFunc("DELETE /s/{token}/delete-folder", s.handleShareDeleteFolder)
	s.mux.HandleFunc("POST /s/{token}/upload", s.handleShareUpload)
}

func (s *Server) handleHealthz(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

func (s *Server) handleReadyz(w http.ResponseWriter, r *http.Request) {
	if err := s.db.Ping(r.Context()); err != nil {
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{"status": "unready", "db": "error", "storage": "unknown"})
		return
	}
	if err := s.store.ProbeWritable(); err != nil {
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{"status": "unready", "db": "ok", "storage": "error"})
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "ready", "db": "ok", "storage": "ok"})
}

type loginRequest struct {
	Username   string `json:"username"`
	Password   string `json:"password"`
	ClientID   string `json:"client_id"`
	DeviceName string `json:"device_name"`
	TOTPCode   string `json:"totp_code"`
}

func (s *Server) handleLogin(w http.ResponseWriter, r *http.Request) {
	ip := clientIP(r)
	if allowed, retryAfter := s.limiter.check(ip); !allowed {
		writeRateLimited(w, retryAfter, "terlalu banyak percobaan login, coba lagi nanti")
		return
	}

	var req loginRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "INVALID_REQUEST", "invalid JSON body", false)
		return
	}
	req.Username = strings.TrimSpace(req.Username)
	req.ClientID = strings.TrimSpace(req.ClientID)
	if req.Username == "" || req.Password == "" || req.ClientID == "" {
		writeError(w, http.StatusBadRequest, "INVALID_REQUEST", "username, password, and client_id are required", false)
		return
	}
	if req.DeviceName == "" {
		req.DeviceName = req.ClientID
	}

	userKey := ip + "|" + strings.ToLower(req.Username)
	if allowed, retryAfter := s.limiter.check(userKey); !allowed {
		writeRateLimited(w, retryAfter, "akun diblokir sementara karena terlalu banyak percobaan gagal")
		return
	}

	u, err := s.db.GetUserByUsername(r.Context(), req.Username)
	if err != nil {
		s.limiter.recordFailure(ip)
		s.limiter.recordFailure(userKey)
		writeError(w, http.StatusUnauthorized, "UNAUTHORIZED", "invalid credentials", false)
		return
	}
	if err := bcrypt.CompareHashAndPassword([]byte(u.PasswordHash), []byte(req.Password)); err != nil {
		s.limiter.recordFailure(ip)
		s.limiter.recordFailure(userKey)
		s.audit(r, u.UserID, u.Username, "auth.login_failed", req.ClientID)
		writeError(w, http.StatusUnauthorized, "UNAUTHORIZED", "invalid credentials", false)
		return
	}
	if u.IsSuspended {
		s.audit(r, u.UserID, u.Username, "auth.login_suspended", req.ClientID)
		writeError(w, http.StatusForbidden, "ACCOUNT_SUSPENDED", "akun Anda sedang dinonaktifkan oleh admin", false)
		return
	}
	if totpRec, err := s.db.GetUserTOTP(r.Context(), u.UserID); err == nil && totpRec.Enabled {
		if strings.TrimSpace(req.TOTPCode) == "" {
			writeError(w, http.StatusUnauthorized, "TOTP_REQUIRED", "masukkan kode 2FA 6 digit", false)
			return
		}
		if !verifyTOTP(totpRec.Secret, req.TOTPCode, time.Now()) {
			s.limiter.recordFailure(ip)
			s.limiter.recordFailure(userKey)
			s.audit(r, u.UserID, u.Username, "auth.totp_failed", req.ClientID)
			writeError(w, http.StatusUnauthorized, "INVALID_TOTP", "kode 2FA salah", false)
			return
		}
	}
	s.limiter.reset(ip)
	s.limiter.reset(userKey)
	s.audit(r, u.UserID, u.Username, "auth.login", req.ClientID)

	rawBytes := make([]byte, 24)
	_, _ = rand.Read(rawBytes)
	rawKey := "cd_live_" + hex.EncodeToString(rawBytes)
	prefix := rawKey[:14]

	clientID := req.ClientID
	// Prevent legacy cached "web-ui" tabs or cross-user client_id collisions from overwriting active sessions.
	ownerID, ownerErr := s.db.GetDeviceOwnerID(r.Context(), clientID)
	if clientID == "web-ui" || (ownerErr == nil && ownerID != u.UserID) {
		sfx := make([]byte, 3)
		_, _ = rand.Read(sfx)
		clientID = clientID + "-" + hex.EncodeToString(sfx)
	}

	dev := db.Device{
		ClientID:     clientID,
		UserID:       u.UserID,
		DeviceName:   req.DeviceName,
		APIKeyPrefix: prefix,
		APIKeyHash:   hashAPIKey(rawKey),
	}
	if err := s.db.UpsertDevice(r.Context(), dev); err != nil {
		writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "failed to register device", true)
		return
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"access_token": rawKey,
		"token_type":   "Bearer",
		"client_id":    dev.ClientID,
		"device_name":  dev.DeviceName,
	})
}

func (s *Server) handleLogout(w http.ResponseWriter, r *http.Request) {
	dev, _ := deviceFromContext(r.Context())
	if err := s.db.RevokeDevice(r.Context(), dev.ClientID, dev.UserID); err != nil {
		writeError(w, http.StatusNotFound, "NOT_FOUND", "device not found", false)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) handleRevokeDevice(w http.ResponseWriter, r *http.Request) {
	dev, _ := deviceFromContext(r.Context())
	targetID := r.PathValue("client_id")
	if err := s.db.RevokeDevice(r.Context(), targetID, dev.UserID); err != nil {
		writeError(w, http.StatusNotFound, "NOT_FOUND", "device not found", false)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) handleManifest(w http.ResponseWriter, r *http.Request) {
	u, _ := userFromContext(r.Context())
	cursor, _ := strconv.ParseInt(r.URL.Query().Get("cursor"), 10, 64)
	limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
	if cursor < 0 {
		cursor = 0
	}
	resp, err := s.db.ListManifest(r.Context(), cursor, limit)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "failed to read manifest", true)
		return
	}
	filtered := make([]contract.ManifestEvent, 0, len(resp.Events))
	for _, ev := range resp.Events {
		if !inScope(u, ev.RelPath) {
			continue
		}
		ev.RelPath = stripScope(u, ev.RelPath)
		filtered = append(filtered, ev)
	}
	resp.Events = filtered
	writeJSON(w, http.StatusOK, resp)
}

func (s *Server) handleUploadInit(w http.ResponseWriter, r *http.Request) {
	dev, _ := deviceFromContext(r.Context())
	u, _ := userFromContext(r.Context())
	var req contract.UploadInitRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "INVALID_REQUEST", "invalid JSON body", false)
		return
	}

	rawClean, err := pathsanitize.Sanitize(req.RelPath)
	if err != nil {
		writeError(w, http.StatusBadRequest, "INVALID_PATH", err.Error(), false)
		return
	}
	cleanPath, ok := scopePath(u, rawClean)
	if !ok {
		writeError(w, http.StatusForbidden, "FORBIDDEN", "path tidak diizinkan dalam ruang Anda", false)
		return
	}
	if req.ExpectedSize < 0 || req.ExpectedSize > s.cfg.MaxFileBytes {
		writeError(w, http.StatusRequestEntityTooLarge, "FILE_TOO_LARGE", "file size exceeds server limit", false)
		return
	}
	var existingSize int64
	if existing, err := s.db.GetActiveFileByPath(r.Context(), cleanPath); err == nil {
		existingSize = existing.SizeBytes
	}
	if err := s.checkUserQuota(r.Context(), u, req.ExpectedSize-existingSize); err != nil {
		writeError(w, http.StatusInsufficientStorage, "QUOTA_EXCEEDED", err.Error(), false)
		return
	}

	idemKey := strings.TrimSpace(r.Header.Get("Idempotency-Key"))
	if idemKey != "" {
		if existing, err := s.db.GetUploadSessionByIdempotency(r.Context(), dev.ClientID, idemKey); err == nil {
			writeJSON(w, http.StatusOK, contract.UploadInitResponse{
				Status:      "initialized",
				UploadID:    existing.UploadID,
				ChunkSize:   existing.ChunkSize,
				TotalChunks: calcTotalChunks(existing.ExpectedSize, existing.ChunkSize),
				ExpiresAt:   existing.ExpiresAt,
			})
			return
		}
	}

	if err := s.db.CheckCaseCollision(r.Context(), cleanPath, ""); err != nil {
		writeError(w, http.StatusConflict, "CASE_COLLISION", err.Error(), false)
		return
	}

	// Check existing active file at same path: instant dedup or early conflict check.
	if existing, err := s.db.GetActiveFileByPath(r.Context(), cleanPath); err == nil {
		if req.ExpectedSHA256 != "" && strings.EqualFold(existing.SHA256Hash, req.ExpectedSHA256) && existing.SizeBytes == req.ExpectedSize {
			writeJSON(w, http.StatusOK, contract.UploadInitResponse{
				Status:  "already_exists",
				FileID:  existing.FileID,
				Version: existing.Version,
			})
			return
		}
		if req.BaseVersion != existing.Version {
			writeError(w, http.StatusConflict, "VERSION_CONFLICT",
				fmt.Sprintf("server version is %d, client base_version is %d", existing.Version, req.BaseVersion), false)
			return
		}
	} else if !errors.Is(err, db.ErrNotFound) {
		writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "failed to query file metadata", true)
		return
	} else if req.BaseVersion != 0 {
		writeError(w, http.StatusConflict, "VERSION_CONFLICT", "expected base_version 0 for new file", false)
		return
	}

	chunkSize := req.ChunkSize
	if chunkSize <= 0 {
		chunkSize = s.cfg.DefaultChunkBytes
	}
	if chunkSize > s.cfg.MaxChunkBytes {
		chunkSize = s.cfg.MaxChunkBytes
	}

	sess, err := s.db.CreateUploadSession(r.Context(), db.UploadSession{
		ClientID:       dev.ClientID,
		RelPath:        cleanPath,
		ExpectedSize:   req.ExpectedSize,
		ExpectedSHA256: strings.ToLower(req.ExpectedSHA256),
		BaseVersion:    req.BaseVersion,
		ChunkSize:      chunkSize,
		IdempotencyKey: idemKey,
		ExpiresAt:      time.Now().UTC().Add(s.cfg.ChunkTTL),
	})
	if err != nil {
		writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "failed to create upload session", true)
		return
	}

	writeJSON(w, http.StatusOK, contract.UploadInitResponse{
		Status:      "initialized",
		UploadID:    sess.UploadID,
		ChunkSize:   sess.ChunkSize,
		TotalChunks: calcTotalChunks(sess.ExpectedSize, sess.ChunkSize),
		ExpiresAt:   sess.ExpiresAt,
	})
}

func (s *Server) handleUploadChunk(w http.ResponseWriter, r *http.Request) {
	dev, _ := deviceFromContext(r.Context())
	uploadID := r.PathValue("upload_id")
	sess, err := s.db.GetUploadSession(r.Context(), uploadID)
	if err != nil || sess.ClientID != dev.ClientID {
		writeError(w, http.StatusNotFound, "UPLOAD_NOT_FOUND", "upload session not found", false)
		return
	}
	if sess.Status != "in_progress" || time.Now().UTC().After(sess.ExpiresAt) {
		writeError(w, http.StatusNotFound, "UPLOAD_NOT_FOUND", "upload session expired or closed", false)
		return
	}

	idx, err := strconv.Atoi(r.URL.Query().Get("index"))
	total := calcTotalChunks(sess.ExpectedSize, sess.ChunkSize)
	if err != nil || idx < 0 || idx >= total {
		writeError(w, http.StatusBadRequest, "INVALID_REQUEST", "chunk index out of range", false)
		return
	}

	r.Body = http.MaxBytesReader(w, r.Body, sess.ChunkSize+1024)
	n, err := s.store.WriteChunk(uploadID, idx, r.Body, strings.TrimSpace(r.Header.Get("X-Chunk-SHA256")))
	if errors.Is(err, storage.ErrChunkChecksumMismatch) {
		writeError(w, http.StatusBadRequest, "CHUNK_CHECKSUM_MISMATCH", err.Error(), true)
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "failed to write chunk", true)
		return
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"upload_id":      uploadID,
		"index":          idx,
		"received_bytes": n,
	})
}

func (s *Server) handleUploadStatus(w http.ResponseWriter, r *http.Request) {
	dev, _ := deviceFromContext(r.Context())
	uploadID := r.PathValue("upload_id")
	sess, err := s.db.GetUploadSession(r.Context(), uploadID)
	if err != nil || sess.ClientID != dev.ClientID {
		writeError(w, http.StatusNotFound, "UPLOAD_NOT_FOUND", "upload session not found", false)
		return
	}

	chunks, err := s.store.ReceivedChunks(uploadID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "failed to inspect chunks", true)
		return
	}

	writeJSON(w, http.StatusOK, contract.UploadStatusResponse{
		UploadID:       sess.UploadID,
		Status:         sess.Status,
		ReceivedChunks: chunks,
		TotalChunks:    calcTotalChunks(sess.ExpectedSize, sess.ChunkSize),
		ExpiresAt:      sess.ExpiresAt,
	})
}

func (s *Server) handleUploadComplete(w http.ResponseWriter, r *http.Request) {
	dev, _ := deviceFromContext(r.Context())
	var req contract.UploadCompleteRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "INVALID_REQUEST", "invalid JSON body", false)
		return
	}

	sess, err := s.db.GetUploadSession(r.Context(), req.UploadID)
	if err != nil || sess.ClientID != dev.ClientID {
		writeError(w, http.StatusNotFound, "UPLOAD_NOT_FOUND", "upload session not found", false)
		return
	}
	if sess.Status == "completed" {
		f, err := s.db.GetActiveFileByPath(r.Context(), sess.RelPath)
		if err == nil {
			writeJSON(w, http.StatusOK, contract.UploadCompleteResponse{
				FileID:     f.FileID,
				RelPath:    f.RelPath,
				Version:    f.Version,
				SHA256Hash: f.SHA256Hash,
				SizeBytes:  f.SizeBytes,
			})
			return
		}
	}
	if sess.Status != "in_progress" {
		writeError(w, http.StatusNotFound, "UPLOAD_NOT_FOUND", "upload session is no longer active", false)
		return
	}

	totalChunks := calcTotalChunks(sess.ExpectedSize, sess.ChunkSize)
	sizeBytes, gotHash, err := s.store.Assemble(sess.UploadID, totalChunks, sess.RelPath, sess.ExpectedSHA256)
	if errors.Is(err, storage.ErrMissingChunk) {
		writeError(w, http.StatusBadRequest, "MISSING_CHUNK", err.Error(), true)
		return
	}
	if errors.Is(err, storage.ErrFileChecksumMismatch) {
		writeError(w, http.StatusBadRequest, "FILE_CHECKSUM_MISMATCH", err.Error(), false)
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "failed to assemble upload", true)
		return
	}

	res, err := s.db.UpsertFileTx(r.Context(), sess.RelPath, sizeBytes, gotHash, sess.BaseVersion, dev.ClientID)
	if errors.Is(err, db.ErrVersionConflict) {
		writeError(w, http.StatusConflict, "VERSION_CONFLICT", err.Error(), false)
		return
	}
	if errors.Is(err, db.ErrCaseCollision) {
		writeError(w, http.StatusConflict, "CASE_COLLISION", err.Error(), false)
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "failed to record metadata", true)
		return
	}

	_ = s.db.UpdateUploadStatus(r.Context(), sess.UploadID, "completed")
	writeJSON(w, http.StatusOK, contract.UploadCompleteResponse{
		FileID:     res.File.FileID,
		RelPath:    res.File.RelPath,
		Version:    res.File.Version,
		Seq:        res.Seq,
		SHA256Hash: res.File.SHA256Hash,
		SizeBytes:  res.File.SizeBytes,
	})
}

func (s *Server) handleUploadAbort(w http.ResponseWriter, r *http.Request) {
	dev, _ := deviceFromContext(r.Context())
	uploadID := r.PathValue("upload_id")
	sess, err := s.db.GetUploadSession(r.Context(), uploadID)
	if err != nil || sess.ClientID != dev.ClientID {
		writeError(w, http.StatusNotFound, "UPLOAD_NOT_FOUND", "upload session not found", false)
		return
	}
	_ = s.db.UpdateUploadStatus(r.Context(), uploadID, "aborted")
	_ = s.store.CleanupUpload(uploadID)
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) handleDownload(w http.ResponseWriter, r *http.Request) {
	u, _ := userFromContext(r.Context())
	fileID := strings.TrimSpace(r.URL.Query().Get("file_id"))
	if fileID == "" {
		writeError(w, http.StatusBadRequest, "INVALID_REQUEST", "file_id is required", false)
		return
	}
	meta, err := s.db.GetFileByID(r.Context(), fileID)
	if err != nil || meta.IsDeleted || !inScope(u, meta.RelPath) {
		writeError(w, http.StatusNotFound, "NOT_FOUND", "file not found", false)
		return
	}
	if isSystemSecretPath(meta.RelPath) {
		writeError(w, http.StatusForbidden, "FORBIDDEN", "file sistem atau kredensial tidak dapat diunduh", false)
		return
	}
	f, info, err := s.store.OpenBlob(meta.RelPath)
	if err != nil {
		writeError(w, http.StatusNotFound, "NOT_FOUND", "blob missing on storage", false)
		return
	}
	defer f.Close()

	w.Header().Set("ETag", `"`+meta.SHA256Hash+`"`)
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	if r.URL.Query().Get("inline") == "1" {
		w.Header().Set("Content-Disposition", fmt.Sprintf(`inline; filename="%s"`, strings.ReplaceAll(filepath.Base(meta.RelPath), `"`, "")))
	}
	http.ServeContent(w, r, meta.RelPath, info.ModTime(), f)
}

func (s *Server) handleRename(w http.ResponseWriter, r *http.Request) {
	dev, _ := deviceFromContext(r.Context())
	u, _ := userFromContext(r.Context())
	var req contract.RenameRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "INVALID_REQUEST", "invalid JSON body", false)
		return
	}
	rawNew, err := pathsanitize.Sanitize(req.NewRelPath)
	if err != nil {
		writeError(w, http.StatusBadRequest, "INVALID_PATH", err.Error(), false)
		return
	}
	newPath, ok := scopePath(u, rawNew)
	if !ok {
		writeError(w, http.StatusForbidden, "FORBIDDEN", "path tidak diizinkan dalam ruang Anda", false)
		return
	}
	existing, err := s.db.GetFileByID(r.Context(), req.FileID)
	if err != nil || existing.IsDeleted || !inScope(u, existing.RelPath) {
		writeError(w, http.StatusNotFound, "NOT_FOUND", "file not found", false)
		return
	}
	if err := s.store.MoveBlob(existing.RelPath, newPath); err != nil {
		writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "failed to move blob", true)
		return
	}
	res, err := s.db.RenameFileTx(r.Context(), req.FileID, newPath, req.BaseVersion, dev.ClientID)
	if err != nil {
		_ = s.store.MoveBlob(newPath, existing.RelPath) // rollback disk move
		if errors.Is(err, db.ErrVersionConflict) {
			writeError(w, http.StatusConflict, "VERSION_CONFLICT", err.Error(), false)
			return
		}
		if errors.Is(err, db.ErrCaseCollision) || errors.Is(err, db.ErrAlreadyExists) {
			writeError(w, http.StatusConflict, "CASE_COLLISION", err.Error(), false)
			return
		}
		writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "failed to rename metadata", true)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"file_id":  res.File.FileID,
		"rel_path": stripScope(u, res.File.RelPath),
		"version":  res.File.Version,
		"seq":      res.Seq,
	})
}

func (s *Server) handleDelete(w http.ResponseWriter, r *http.Request) {
	dev, _ := deviceFromContext(r.Context())
	u, _ := userFromContext(r.Context())
	fileID := r.PathValue("file_id")
	baseVersion, _ := strconv.ParseInt(r.URL.Query().Get("base_version"), 10, 64)

	meta, err := s.db.GetFileByID(r.Context(), fileID)
	if err != nil || meta.IsDeleted || !inScope(u, meta.RelPath) {
		writeError(w, http.StatusNotFound, "NOT_FOUND", "file not found", false)
		return
	}

	res, err := s.db.SoftDeleteFileTx(r.Context(), fileID, baseVersion, s.cfg.TrashRetentionDays, dev.ClientID)
	if errors.Is(err, db.ErrNotFound) {
		writeError(w, http.StatusNotFound, "NOT_FOUND", "file not found", false)
		return
	}
	if errors.Is(err, db.ErrVersionConflict) {
		writeError(w, http.StatusConflict, "VERSION_CONFLICT", err.Error(), false)
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "failed to delete file", true)
		return
	}
	_ = s.store.MoveToTrash(res.File.FileID, res.File.RelPath)
	writeJSON(w, http.StatusOK, map[string]any{
		"file_id":     res.File.FileID,
		"is_deleted":  true,
		"seq":         res.Seq,
		"purge_after": res.File.PurgeAfter,
	})
}

func (s *Server) handleRestore(w http.ResponseWriter, r *http.Request) {
	dev, _ := deviceFromContext(r.Context())
	u, _ := userFromContext(r.Context())
	fileID := r.PathValue("file_id")

	meta, err := s.db.GetFileByID(r.Context(), fileID)
	if err != nil || !meta.IsDeleted || !inScope(u, meta.RelPath) {
		writeError(w, http.StatusNotFound, "NOT_FOUND", "deleted file not found", false)
		return
	}
	if err := s.checkUserQuota(r.Context(), u, meta.SizeBytes); err != nil {
		writeError(w, http.StatusInsufficientStorage, "QUOTA_EXCEEDED", err.Error(), false)
		return
	}

	res, err := s.db.RestoreFileTx(r.Context(), fileID, dev.ClientID)
	if errors.Is(err, db.ErrNotFound) {
		writeError(w, http.StatusNotFound, "NOT_FOUND", "deleted file not found", false)
		return
	}
	if errors.Is(err, db.ErrCaseCollision) || errors.Is(err, db.ErrAlreadyExists) {
		writeError(w, http.StatusConflict, "CASE_COLLISION", err.Error(), false)
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "failed to restore file", true)
		return
	}
	_ = s.store.RestoreFromTrash(res.File.FileID, res.File.RelPath)
	writeJSON(w, http.StatusOK, map[string]any{
		"file_id":  res.File.FileID,
		"rel_path": stripScope(u, res.File.RelPath),
		"version":  res.File.Version,
		"seq":      res.Seq,
	})
}

func calcTotalChunks(totalSize, chunkSize int64) int {
	if totalSize == 0 {
		return 1
	}
	return int(math.Ceil(float64(totalSize) / float64(chunkSize)))
}
