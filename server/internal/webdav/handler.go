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
	wd      *xwebdav.Handler
	mu      sync.Mutex
	failed  map[string][]time.Time
	retDays int
}

// NewHandler creates a WebDAV handler backed by <dataDir>/blobs with metadata
// hooks that keep files and change_log synchronized with REST sync clients.
func NewHandler(store *db.Store, dataDir string, trashRetentionDays int) *Handler {
	if trashRetentionDays <= 0 {
		trashRetentionDays = 30
	}
	blobsDir := filepath.Join(dataDir, "blobs")
	trashDir := filepath.Join(dataDir, ".trash")
	_ = os.MkdirAll(blobsDir, 0o755)
	_ = os.MkdirAll(trashDir, 0o755)

	sfs := &syncedFS{
		inner:   xwebdav.Dir(blobsDir),
		blobs:   blobsDir,
		trash:   trashDir,
		db:      store,
		retDays: trashRetentionDays,
	}

	return &Handler{
		db:    store,
		blobs: blobsDir,
		wd: &xwebdav.Handler{
			Prefix:     "/webdav",
			FileSystem: sfs,
			LockSystem: xwebdav.NewMemLS(),
		},
		failed:  make(map[string][]time.Time),
		retDays: trashRetentionDays,
	}
}

func (h *Handler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Referrer-Policy", "no-referrer")

	ip := r.RemoteAddr
	if host, _, ok := strings.Cut(ip, ":"); ok && host != "" {
		ip = host
	}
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

	// Intercept PROPFIND requests asking for RFC 4331 quota bytes so Windows
	// Explorer / rclone display real server disk capacity instead of 1 PB.
	if r.Method == "PROPFIND" {
		reqBody, _ := io.ReadAll(http.MaxBytesReader(w, r.Body, 64*1024))
		r.Body = io.NopCloser(bytes.NewReader(reqBody))
		wantsQuota := bytes.Contains(reqBody, []byte("quota-available-bytes")) || bytes.Contains(reqBody, []byte("quota-used-bytes"))
		if wantsQuota {
			rec := httptest.NewRecorder()
			h.wd.ServeHTTP(rec, r)
			body := rec.Body.Bytes()
			if rec.Code == http.StatusMultiStatus {
				if _, used, free, err := storage.DiskUsage(h.blobs); err == nil {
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

	h.wd.ServeHTTP(w, r)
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
	inner   xwebdav.FileSystem
	blobs   string
	trash   string
	db      *db.Store
	retDays int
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
	return "/" + clean, clean, nil
}

func (s *syncedFS) Mkdir(ctx context.Context, name string, perm os.FileMode) error {
	wdPath, _, err := s.sanitize(name)
	if err != nil {
		return os.ErrPermission
	}
	return s.inner.Mkdir(ctx, wdPath, perm)
}

func (s *syncedFS) Stat(ctx context.Context, name string) (os.FileInfo, error) {
	wdPath, _, err := s.sanitize(name)
	if err != nil {
		return nil, os.ErrPermission
	}
	return s.inner.Stat(ctx, wdPath)
}

func (s *syncedFS) OpenFile(ctx context.Context, name string, flag int, perm os.FileMode) (xwebdav.File, error) {
	wdPath, rel, err := s.sanitize(name)
	if err != nil {
		return nil, os.ErrPermission
	}
	f, err := s.inner.OpenFile(ctx, wdPath, flag, perm)
	if err != nil {
		return nil, err
	}
	isWrite := flag&(os.O_WRONLY|os.O_RDWR|os.O_CREATE|os.O_TRUNC|os.O_APPEND) != 0
	if !isWrite || rel == "" {
		return f, nil
	}
	return &syncedFile{
		File:    f,
		ctx:     ctx,
		blobs:   s.blobs,
		relPath: rel,
		db:      s.db,
	}, nil
}

func (s *syncedFS) RemoveAll(ctx context.Context, name string) error {
	wdPath, rel, err := s.sanitize(name)
	if err != nil {
		return os.ErrPermission
	}
	if rel == "" {
		return os.ErrPermission
	}
	// Soft-delete metadata AND move the physical blob out of blobs/ into .trash/
	// so it disappears cleanly from WebDAV/Explorer while remaining recoverable.
	if rec, err := s.db.GetActiveFileByPath(ctx, rel); err == nil {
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

	// Support editor atomic saves (write temp -> MOVE temp -> target):
	// if destination already exists in metadata, upsert the new content hash
	// and soft-delete the temp source record instead of failing with HTTP 500.
	bgCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	oldRec, oldErr := s.db.GetActiveFileByPath(bgCtx, oldRel)
	newRec, newErr := s.db.GetActiveFileByPath(bgCtx, newRel)

	if newErr == nil && oldRel != newRel {
		size, hashHex, hErr := hashBlobFile(filepath.Join(s.blobs, filepath.FromSlash(newRel)))
		if hErr != nil {
			return hErr
		}
		if _, err := s.db.UpsertFileTx(bgCtx, newRel, size, hashHex, newRec.Version, OriginWebDAV); err != nil {
			return err
		}
		if oldErr == nil {
			_, _ = s.db.SoftDeleteFileTx(bgCtx, oldRec.FileID, oldRec.Version, s.retDays, OriginWebDAV)
		}
		return nil
	}

	if oldErr == nil {
		if _, err := s.db.RenameFileTx(bgCtx, oldRec.FileID, newRel, oldRec.Version, OriginWebDAV); err != nil {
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
	ctx     context.Context
	blobs   string
	relPath string
	db      *db.Store
	wrote   bool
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

	fullPath := filepath.Join(sf.blobs, filepath.FromSlash(sf.relPath))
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
