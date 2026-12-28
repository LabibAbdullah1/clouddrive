package webdav

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"clouddrive/server/internal/api"
	"clouddrive/server/internal/db"
	"clouddrive/server/internal/storage"
	"clouddrive/shared/pathsanitize"
	"golang.org/x/crypto/bcrypt"
	xwebdav "golang.org/x/net/webdav"
)

const OriginWebDAV = "webdav"

type Handler struct {
	db      *db.Store
	blobs   string
	trash   string
	mu      sync.Mutex
	failed  map[string][]time.Time
	retDays int
	locks   xwebdav.LockSystem
}

// NewHandler creates a WebDAV handler backed by <dataDir>/blobs with per-user
// isolation, quota enforcement, and metadata hooks synchronized with REST sync.
func NewHandler(store *db.Store, dataDir string, trashRetentionDays int) *Handler {
	if trashRetentionDays <= 0 {
		trashRetentionDays = 30
	}
	blobsDir := filepath.Join(dataDir, "blobs")
	trashDir := filepath.Join(dataDir, ".trash")
	_ = os.MkdirAll(blobsDir, 0o755)
	_ = os.MkdirAll(trashDir, 0o755)

	return &Handler{
		db:      store,
		blobs:   blobsDir,
		trash:   trashDir,
		failed:  make(map[string][]time.Time),
		retDays: trashRetentionDays,
		locks:   xwebdav.NewMemLS(),
	}
}

func (h *Handler) handlerForUser(u db.User) *xwebdav.Handler {
	rootDir := h.blobs
	if u.RootPrefix != "" {
		rootDir = filepath.Join(h.blobs, filepath.FromSlash(u.RootPrefix))
		_ = os.MkdirAll(rootDir, 0o755)
	}
	sfs := &syncedFS{
		inner:      xwebdav.Dir(rootDir),
		blobs:      rootDir,
		trash:      h.trash,
		db:         h.db,
		retDays:    h.retDays,
		prefix:     u.RootPrefix,
		hideUsers:  u.RootPrefix == "",
		quotaBytes: u.QuotaBytes,
	}
	return &xwebdav.Handler{
		Prefix:     "/webdav",
		FileSystem: sfs,
		LockSystem: h.locks,
	}
}

func (h *Handler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Referrer-Policy", "no-referrer")

	ip := api.RealClientIP(r)
	if !h.allowAttempt(ip) {
		w.Header().Set("Retry-After", "60")
		http.Error(w, "too many failed authentication attempts", http.StatusTooManyRequests)
		return
	}

	user, pass, ok := r.BasicAuth()
	if !ok || user == "" || pass == "" {
		w.Header().Set("WWW-Authenticate", `Basic realm="CloudDrive"`)
		http.Error(w, "unauthorized", http.StatusUnauthorized)
		return
	}

	u, err := h.db.GetUserByUsername(r.Context(), user)
	if err != nil || bcrypt.CompareHashAndPassword([]byte(u.PasswordHash), []byte(pass)) != nil {
		h.recordFailure(ip)
		w.Header().Set("WWW-Authenticate", `Basic realm="CloudDrive"`)
		http.Error(w, "unauthorized", http.StatusUnauthorized)
		return
	}

	wd := h.handlerForUser(u)

	// Intercept PROPFIND requests asking for RFC 4331 quota bytes so Windows
	// Explorer / rclone display the user's private quota (or host disk for
	// unlimited superadmin) instead of leaking the hosting disk to regular users.
	if r.Method == "PROPFIND" {
		reqBody, _ := io.ReadAll(http.MaxBytesReader(w, r.Body, 64*1024))
		r.Body = io.NopCloser(bytes.NewReader(reqBody))
		wantsQuota := bytes.Contains(reqBody, []byte("quota-available-bytes")) || bytes.Contains(reqBody, []byte("quota-used-bytes"))
		if wantsQuota {
			rec := httptest.NewRecorder()
			wd.ServeHTTP(rec, r)
			body := rec.Body.Bytes()
			if rec.Code == http.StatusMultiStatus {
				if u.Role != "superadmin" || u.QuotaBytes > 0 {
					_, used, qErr := h.db.GetPrefixUsageBytes(r.Context(), u.RootPrefix)
					if qErr == nil {
						var totalU, usedU, freeU uint64
						if u.QuotaBytes > 0 {
							totalU = uint64(u.QuotaBytes)
						}
						if used > 0 {
							usedU = uint64(used)
						}
						if totalU > usedU {
							freeU = totalU - usedU
						}
						body = injectQuotaXML(body, freeU, usedU)
					}
				} else if _, used, free, err := storage.DiskUsage(h.blobs); err == nil {
					body = injectQuotaXML(body, free, used)
				}
			}
			for k, vals := range rec.Header() {
				if strings.EqualFold(k, "Content-Length") {
					continue
				}
				for _, v := range vals {
					w.Header().Add(k, v)
				}
			}
			w.WriteHeader(rec.Code)
			_, _ = w.Write(body)
			return
		}
	}

	// Behind a reverse proxy (e.g. Apache .htaccess [P] or Nginx without
	// ProxyPreserveHost), the client's Destination header carries the public
	// domain while r.Host is 127.0.0.1:8080. golang.org/x/net/webdav responds
	// with 502 Bad Gateway whenever those hosts differ, so rewrite Destination
	// to match the request host/path.
	if r.Method == "MOVE" || r.Method == "COPY" {
		if dst := r.Header.Get("Destination"); dst != "" {
			if u, err := url.Parse(dst); err == nil && u.Path != "" {
				r.Header.Set("Destination", u.EscapedPath())
			}
		}
	}

	wd.ServeHTTP(w, r)
}

func injectQuotaXML(body []byte, freeBytes, usedBytes uint64) []byte {
	quotaSnippet := fmt.Sprintf(`<D:quota-available-bytes>%d</D:quota-available-bytes><D:quota-used-bytes>%d</D:quota-used-bytes>`, freeBytes, usedBytes)
	// Replace empty/404 quota prop block or append to the first <D:prop> block.
	if idx := bytes.Index(body, []byte("</D:prop>")); idx >= 0 {
		out := make([]byte, 0, len(body)+len(quotaSnippet))
		out = append(out, body[:idx]...)
		out = append(out, quotaSnippet...)
		out = append(out, body[idx:]...)
		return out
	}
	return body
}

func (h *Handler) allowAttempt(ip string) bool {
	cutoff := time.Now().Add(-time.Minute)
	h.mu.Lock()
	defer h.mu.Unlock()
	if len(h.failed) > 1024 {
		for k, times := range h.failed {
			if len(times) == 0 || times[len(times)-1].Before(cutoff) {
				delete(h.failed, k)
			}
		}
	}
	hist := h.failed[ip]
	kept := hist[:0]
	for _, t := range hist {
		if t.After(cutoff) {
			kept = append(kept, t)
		}
	}
	h.failed[ip] = kept
	return len(kept) < 10
}

func (h *Handler) recordFailure(ip string) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.failed[ip] = append(h.failed[ip], time.Now())
}

type syncedFS struct {
	inner      xwebdav.FileSystem
	blobs      string
	trash      string
	db         *db.Store
	retDays    int
	prefix     string
	hideUsers  bool
	quotaBytes int64
}

func (s *syncedFS) dbPath(localRel string) string {
	if s.prefix == "" {
		return localRel
	}
	return s.prefix + "/" + localRel
}

func (s *syncedFS) isBlockedAdminPath(localRel string) bool {
	if !s.hideUsers {
		return false
	}
	lower := strings.ToLower(localRel)
	return lower == "users" || strings.HasPrefix(lower, "users/")
}

func (s *syncedFS) sanitize(name string) (string, string, error) {
	trimmed := strings.TrimPrefix(name, "/")
	if trimmed == "" {
		return "/", "", nil
	}
	clean, err := pathsanitize.Sanitize(trimmed)
	if err != nil {
		return "", "", err
	}
	if s.isBlockedAdminPath(clean) {
		return "", "", os.ErrNotExist
	}
	return "/" + clean, clean, nil
}

type filteredDir struct {
	xwebdav.File
	hideUsers bool
	isRoot    bool
}

func isHiddenWebDAVEntry(name string) bool {
	low := strings.ToLower(name)
	switch low {
	case ".syncignore", ".keep", ".share_secret", ".chunks", ".trash", ".tmp", ".versions", ".thumbs",
		"clouddrive.db", "clouddrive.db-wal", "clouddrive.db-shm", "server.log":
		return true
	}
	return strings.HasPrefix(low, ".clouddrive-state.db")
}

func (fd *filteredDir) Readdir(count int) ([]os.FileInfo, error) {
	infos, err := fd.File.Readdir(count)
	if err != nil && len(infos) == 0 {
		return nil, err
	}
	out := make([]os.FileInfo, 0, len(infos))
	for _, info := range infos {
		if fd.hideUsers && fd.isRoot && strings.EqualFold(info.Name(), "users") && info.IsDir() {
			continue
		}
		if isHiddenWebDAVEntry(info.Name()) {
			continue
		}
		out = append(out, info)
	}
	return out, err
}

func (s *syncedFS) Mkdir(ctx context.Context, name string, perm os.FileMode) error {
	wdPath, _, err := s.sanitize(name)
	if err != nil {
		return os.ErrPermission
	}
	return s.inner.Mkdir(ctx, wdPath, perm)
}

func (s *syncedFS) Stat(ctx context.Context, name string) (os.FileInfo, error) {
	wdPath, rel, err := s.sanitize(name)
	if err != nil {
		return nil, err
	}
	if rel != "" && isHiddenWebDAVEntry(filepath.Base(filepath.FromSlash(rel))) {
		return nil, os.ErrNotExist
	}
	return s.inner.Stat(ctx, wdPath)
}

func (s *syncedFS) OpenFile(ctx context.Context, name string, flag int, perm os.FileMode) (xwebdav.File, error) {
	wdPath, rel, err := s.sanitize(name)
	if err != nil {
		return nil, err
	}
	if rel != "" && isHiddenWebDAVEntry(filepath.Base(filepath.FromSlash(rel))) {
		return nil, os.ErrNotExist
	}
	f, err := s.inner.OpenFile(ctx, wdPath, flag, perm)
	if err != nil {
		return nil, err
	}
	isWrite := flag&(os.O_WRONLY|os.O_RDWR|os.O_CREATE|os.O_TRUNC|os.O_APPEND) != 0
	if !isWrite || rel == "" {
		return &filteredDir{File: f, hideUsers: s.hideUsers, isRoot: rel == ""}, nil
	}
	return &syncedFile{
		File:       f,
		ctx:        ctx,
		blobs:      s.blobs,
		localRel:   rel,
		relPath:    s.dbPath(rel),
		prefix:     s.prefix,
		quotaBytes: s.quotaBytes,
		db:         s.db,
	}, nil
}

func (s *syncedFS) RemoveAll(ctx context.Context, name string) error {
	wdPath, rel, err := s.sanitize(name)
	if err != nil || rel == "" {
		return os.ErrPermission
	}
	fullDB := s.dbPath(rel)
	// Soft-delete metadata AND move the physical blob out of blobs/ into .trash/
	// so it disappears cleanly from WebDAV/Explorer while remaining recoverable.
	if rec, err := s.db.GetActiveFileByPath(ctx, fullDB); err == nil {
		if _, err := s.db.SoftDeleteFileTx(ctx, rec.FileID, rec.Version, s.retDays, OriginWebDAV); err != nil {
			return err
		}
		src := filepath.Join(s.blobs, filepath.FromSlash(rel))
		if _, statErr := os.Stat(src); statErr == nil {
			_ = os.MkdirAll(s.trash, 0o755)
			dst := filepath.Join(s.trash, fmt.Sprintf("%s_%s", rec.FileID, filepath.Base(src)))
			_ = os.Rename(src, dst)
		}
		return nil
	}
	return s.inner.RemoveAll(ctx, wdPath)
}

func (s *syncedFS) Rename(ctx context.Context, oldName, newName string) error {
	oldWD, oldRel, err := s.sanitize(oldName)
	if err != nil || oldRel == "" {
		return os.ErrPermission
	}
	newWD, newRel, err := s.sanitize(newName)
	if err != nil || newRel == "" {
		return os.ErrPermission
	}

	if err := s.inner.Rename(ctx, oldWD, newWD); err != nil {
		return err
	}

	oldDB := s.dbPath(oldRel)
	newDB := s.dbPath(newRel)

	// Support editor atomic saves (write temp -> MOVE temp -> target):
	// if destination already exists in metadata, upsert the new content hash
	// and soft-delete the temp source record instead of failing with HTTP 500.
	bgCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	oldRec, oldErr := s.db.GetActiveFileByPath(bgCtx, oldDB)
	newRec, newErr := s.db.GetActiveFileByPath(bgCtx, newDB)

	if newErr == nil && oldDB != newDB {
		size, hashHex, hErr := hashBlobFile(filepath.Join(s.blobs, filepath.FromSlash(newRel)))
		if hErr != nil {
			return hErr
		}
		if _, err := s.db.UpsertFileTx(bgCtx, newDB, size, hashHex, newRec.Version, OriginWebDAV); err != nil {
			return err
		}
		if oldErr == nil {
			_, _ = s.db.SoftDeleteFileTx(bgCtx, oldRec.FileID, oldRec.Version, s.retDays, OriginWebDAV)
		}
		return nil
	}

	if oldErr == nil {
		if _, err := s.db.RenameFileTx(bgCtx, oldRec.FileID, newDB, oldRec.Version, OriginWebDAV); err != nil {
			_ = s.inner.Rename(ctx, newWD, oldWD) // rollback disk move
			return err
		}
	}
	return nil
}

func hashBlobFile(fullPath string) (int64, string, error) {
	f, err := os.Open(fullPath)
	if err != nil {
		return 0, "", err
	}
	defer f.Close()
	h := sha256.New()
	n, err := io.Copy(h, f)
	if err != nil {
		return 0, "", err
	}
	return n, hex.EncodeToString(h.Sum(nil)), nil
}

type syncedFile struct {
	xwebdav.File
	ctx        context.Context
	blobs      string
	localRel   string
	relPath    string
	prefix     string
	quotaBytes int64
	db         *db.Store
	wrote      bool
}

func (sf *syncedFile) Write(p []byte) (int, error) {
	n, err := sf.File.Write(p)
	if n > 0 {
		sf.wrote = true
	}
	return n, err
}

func (sf *syncedFile) Close() error {
	closeErr := sf.File.Close()
	if closeErr != nil || !sf.wrote {
		return closeErr
	}

	fullPath := filepath.Join(sf.blobs, filepath.FromSlash(sf.localRel))
	size, hashHex, err := hashBlobFile(fullPath)
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		return err
	}

	// Use a detached timeout context so client disconnects right after upload
	// do not abort the metadata commit.
	bgCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	var existingSize int64
	if existing, err := sf.db.GetActiveFileByPath(bgCtx, sf.relPath); err == nil {
		existingSize = existing.SizeBytes
	}
	if sf.quotaBytes > 0 {
		if _, used, qErr := sf.db.GetPrefixUsageBytes(bgCtx, sf.prefix); qErr == nil {
			if used-existingSize+size > sf.quotaBytes {
				_ = os.Remove(fullPath)
				return errors.New("kuota penyimpanan user telah penuh")
			}
		}
	}

	for attempt := 0; attempt < 2; attempt++ {
		var baseVer int64
		if existing, err := sf.db.GetActiveFileByPath(bgCtx, sf.relPath); err == nil {
			if existing.SHA256Hash == hashHex && existing.SizeBytes == size {
				return nil
			}
			baseVer = existing.Version
		} else if !errors.Is(err, db.ErrNotFound) {
			return err
		}

		_, err = sf.db.UpsertFileTx(bgCtx, sf.relPath, size, hashHex, baseVer, OriginWebDAV)
		if err == nil {
			return nil
		}
		if !errors.Is(err, db.ErrVersionConflict) {
			return err
		}
	}
	return nil
}
