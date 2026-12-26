package storage

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"

	"clouddrive/shared/pathsanitize"
)

var (
	ErrChunkChecksumMismatch = errors.New("chunk sha256 mismatch")
	ErrFileChecksumMismatch  = errors.New("assembled file sha256 mismatch")
	ErrMissingChunk          = errors.New("missing chunk")
	ErrSymlinkEscape         = errors.New("path escapes storage root")
)

type BlobStore interface {
	EnsureDirs() error
	ProbeWritable() error
	WriteChunk(uploadID string, index int, r io.Reader, expectedSHA256 string) (int64, error)
	ReceivedChunks(uploadID string) ([]int, error)
	Assemble(uploadID string, totalChunks int, relPath, expectedSHA256 string) (int64, string, error)
	MoveBlob(oldRelPath, newRelPath string) error
	CopyBlob(srcRelPath, dstRelPath string) (int64, string, error)
	OpenBlob(relPath string) (*os.File, os.FileInfo, error)
	WriteBlobStream(relPath string, r io.Reader) (int64, string, error)
	MoveToTrash(fileID, relPath string) error
	RestoreFromTrash(fileID, relPath string) error
	DeleteTrash(fileID, relPath string) error
	RootDir() string
	DeleteBlob(relPath string) error
	CleanupUpload(uploadID string) error
	SweepExpiredChunks(ttl time.Duration) (int, error)
	WalkBlobs(fn func(relPath string, info os.FileInfo) error) error
}

type LocalStore struct {
	rootDir   string
	blobsDir  string
	chunksDir string
	tmpDir    string
	trashDir  string
}

func NewLocalStore(rootDir string) *LocalStore {
	return &LocalStore{
		rootDir:   rootDir,
		blobsDir:  filepath.Join(rootDir, "blobs"),
		chunksDir: filepath.Join(rootDir, ".chunks"),
		tmpDir:    filepath.Join(rootDir, ".tmp"),
		trashDir:  filepath.Join(rootDir, ".trash"),
	}
}

func (l *LocalStore) RootDir() string {
	return l.rootDir
}

func (l *LocalStore) EnsureDirs() error {
	for _, d := range []string{l.rootDir, l.blobsDir, l.chunksDir, l.tmpDir, l.trashDir} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			return err
		}
	}
	return nil
}

func (l *LocalStore) ProbeWritable() error {
	f, err := os.CreateTemp(l.tmpDir, ".probe-*")
	if err != nil {
		return err
	}
	name := f.Name()
	_ = f.Close()
	return os.Remove(name)
}

func (l *LocalStore) WriteChunk(uploadID string, index int, r io.Reader, expectedSHA256 string) (int64, error) {
	if err := validateUploadID(uploadID); err != nil {
		return 0, err
	}
	if index < 0 {
		return 0, fmt.Errorf("invalid chunk index: %d", index)
	}

	dir := filepath.Join(l.chunksDir, uploadID)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return 0, err
	}

	tmpPath := filepath.Join(dir, fmt.Sprintf("%d.part.tmp", index))
	finalPath := filepath.Join(dir, fmt.Sprintf("%d.part", index))

	f, err := os.Create(tmpPath)
	if err != nil {
		return 0, err
	}

	hasher := sha256.New()
	n, copyErr := io.Copy(io.MultiWriter(f, hasher), r)
	closeErr := f.Close()
	if copyErr != nil || closeErr != nil {
		_ = os.Remove(tmpPath)
		if copyErr != nil {
			return 0, copyErr
		}
		return 0, closeErr
	}

	if expectedSHA256 != "" {
		got := hex.EncodeToString(hasher.Sum(nil))
		if !strings.EqualFold(got, expectedSHA256) {
			_ = os.Remove(tmpPath)
			return 0, fmt.Errorf("%w: got %s want %s", ErrChunkChecksumMismatch, got, expectedSHA256)
		}
	}

	if err := os.Rename(tmpPath, finalPath); err != nil {
		_ = os.Remove(tmpPath)
		return 0, err
	}
	return n, nil
}

func (l *LocalStore) ReceivedChunks(uploadID string) ([]int, error) {
	if err := validateUploadID(uploadID); err != nil {
		return nil, err
	}
	dir := filepath.Join(l.chunksDir, uploadID)
	entries, err := os.ReadDir(dir)
	if os.IsNotExist(err) {
		return []int{}, nil
	}
	if err != nil {
		return nil, err
	}
	var out []int
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".part") {
			continue
		}
		idxStr := strings.TrimSuffix(e.Name(), ".part")
		idx, err := strconv.Atoi(idxStr)
		if err == nil && idx >= 0 {
			out = append(out, idx)
		}
	}
	sort.Ints(out)
	return out, nil
}

// Assemble streams all chunks into a temporary file on the same filesystem,
// computes SHA-256 in a single pass, verifies expectedSHA256, and atomically
// renames into blobs/<relPath>.
func (l *LocalStore) Assemble(uploadID string, totalChunks int, relPath, expectedSHA256 string) (int64, string, error) {
	if err := validateUploadID(uploadID); err != nil {
		return 0, "", err
	}
	destPath, err := l.safeBlobPath(relPath)
	if err != nil {
		return 0, "", err
	}

	tmpFile, err := os.CreateTemp(l.tmpDir, "assemble-*")
	if err != nil {
		return 0, "", err
	}
	tmpPath := tmpFile.Name()
	cleanupTmp := func() {
		_ = tmpFile.Close()
		_ = os.Remove(tmpPath)
	}

	hasher := sha256.New()
	mw := io.MultiWriter(tmpFile, hasher)
	var totalBytes int64

	for i := 0; i < totalChunks; i++ {
		chunkPath := filepath.Join(l.chunksDir, uploadID, fmt.Sprintf("%d.part", i))
		cf, err := os.Open(chunkPath)
		if os.IsNotExist(err) {
			cleanupTmp()
			return 0, "", fmt.Errorf("%w: %d", ErrMissingChunk, i)
		}
		if err != nil {
			cleanupTmp()
			return 0, "", err
		}
		n, copyErr := io.Copy(mw, cf)
		_ = cf.Close()
		if copyErr != nil {
			cleanupTmp()
			return 0, "", copyErr
		}
		totalBytes += n
	}

	if err := tmpFile.Sync(); err != nil {
		cleanupTmp()
		return 0, "", err
	}
	if err := tmpFile.Close(); err != nil {
		_ = os.Remove(tmpPath)
		return 0, "", err
	}

	gotHash := hex.EncodeToString(hasher.Sum(nil))
	if expectedSHA256 != "" && !strings.EqualFold(gotHash, expectedSHA256) {
		_ = os.Remove(tmpPath)
		return 0, "", fmt.Errorf("%w: got %s want %s", ErrFileChecksumMismatch, gotHash, expectedSHA256)
	}

	if err := os.MkdirAll(filepath.Dir(destPath), 0o755); err != nil {
		_ = os.Remove(tmpPath)
		return 0, "", err
	}
	if err := os.Rename(tmpPath, destPath); err != nil {
		_ = os.Remove(tmpPath)
		return 0, "", err
	}

	_ = l.CleanupUpload(uploadID)
	return totalBytes, gotHash, nil
}

func (l *LocalStore) MoveBlob(oldRelPath, newRelPath string) error {
	src, err := l.safeBlobPath(oldRelPath)
	if err != nil {
		return err
	}
	dst, err := l.safeBlobPath(newRelPath)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		return err
	}
	return os.Rename(src, dst)
}

func (l *LocalStore) OpenBlob(relPath string) (*os.File, os.FileInfo, error) {
	p, err := l.safeBlobPath(relPath)
	if err != nil {
		return nil, nil, err
	}
	f, err := os.Open(p)
	if err != nil {
		return nil, nil, err
	}
	info, err := f.Stat()
	if err != nil {
		_ = f.Close()
		return nil, nil, err
	}
	return f, info, nil
}

func (l *LocalStore) WriteBlobStream(relPath string, r io.Reader) (int64, string, error) {
	destPath, err := l.safeBlobPath(relPath)
	if err != nil {
		return 0, "", err
	}
	tmpFile, err := os.CreateTemp(l.tmpDir, "upload-*")
	if err != nil {
		return 0, "", err
	}
	tmpPath := tmpFile.Name()
	h := sha256.New()
	n, copyErr := io.Copy(io.MultiWriter(tmpFile, h), r)
	closeErr := tmpFile.Close()
	if copyErr != nil || closeErr != nil {
		_ = os.Remove(tmpPath)
		if copyErr != nil {
			return 0, "", copyErr
		}
		return 0, "", closeErr
	}
	if err := os.MkdirAll(filepath.Dir(destPath), 0o755); err != nil {
		_ = os.Remove(tmpPath)
		return 0, "", err
	}
	if err := os.Rename(tmpPath, destPath); err != nil {
		_ = os.Remove(tmpPath)
		return 0, "", err
	}
	return n, hex.EncodeToString(h.Sum(nil)), nil
}

func (l *LocalStore) CopyBlob(srcRelPath, dstRelPath string) (int64, string, error) {
	src, _, err := l.OpenBlob(srcRelPath)
	if err != nil {
		return 0, "", err
	}
	defer src.Close()
	return l.WriteBlobStream(dstRelPath, src)
}

func (l *LocalStore) MoveToTrash(fileID, relPath string) error {
	src, err := l.safeBlobPath(relPath)
	if err != nil {
		return err
	}
	if _, err := os.Stat(src); os.IsNotExist(err) {
		return nil
	}
	if err := os.MkdirAll(l.trashDir, 0o755); err != nil {
		return err
	}
	dst := filepath.Join(l.trashDir, fmt.Sprintf("%s_%s", fileID, filepath.Base(src)))
	return os.Rename(src, dst)
}

func (l *LocalStore) RestoreFromTrash(fileID, relPath string) error {
	dst, err := l.safeBlobPath(relPath)
	if err != nil {
		return err
	}
	src := filepath.Join(l.trashDir, fmt.Sprintf("%s_%s", fileID, filepath.Base(dst)))
	if _, err := os.Stat(src); os.IsNotExist(err) {
		return nil
	}
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		return err
	}
	return os.Rename(src, dst)
}

func (l *LocalStore) DeleteTrash(fileID, relPath string) error {
	p := filepath.Join(l.trashDir, fmt.Sprintf("%s_%s", fileID, filepath.Base(relPath)))
	err := os.Remove(p)
	if os.IsNotExist(err) {
		return nil
	}
	return err
}

func (l *LocalStore) DeleteBlob(relPath string) error {
	p, err := l.safeBlobPath(relPath)
	if err != nil {
		return err
	}
	err = os.Remove(p)
	if os.IsNotExist(err) {
		return nil
	}
	return err
}

func (l *LocalStore) CleanupUpload(uploadID string) error {
	if err := validateUploadID(uploadID); err != nil {
		return err
	}
	return os.RemoveAll(filepath.Join(l.chunksDir, uploadID))
}

func (l *LocalStore) SweepExpiredChunks(ttl time.Duration) (int, error) {
	entries, err := os.ReadDir(l.chunksDir)
	if os.IsNotExist(err) {
		return 0, nil
	}
	if err != nil {
		return 0, err
	}
	cutoff := time.Now().Add(-ttl)
	removed := 0
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		info, err := e.Info()
		if err != nil {
			continue
		}
		if info.ModTime().Before(cutoff) {
			if err := os.RemoveAll(filepath.Join(l.chunksDir, e.Name())); err == nil {
				removed++
			}
		}
	}
	return removed, nil
}

func (l *LocalStore) WalkBlobs(fn func(relPath string, info os.FileInfo) error) error {
	return filepath.Walk(l.blobsDir, func(p string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		if info.IsDir() {
			return nil
		}
		rel, err := filepath.Rel(l.blobsDir, p)
		if err != nil {
			return err
		}
		clean, err := pathsanitize.Sanitize(rel)
		if err != nil {
			return nil
		}
		return fn(clean, info)
	})
}

func (l *LocalStore) safeBlobPath(relPath string) (string, error) {
	clean, err := pathsanitize.Sanitize(relPath)
	if err != nil {
		return "", err
	}
	absBase, err := filepath.Abs(l.blobsDir)
	if err != nil {
		return "", err
	}
	target := filepath.Join(absBase, filepath.FromSlash(clean))
	absTarget, err := filepath.Abs(target)
	if err != nil {
		return "", err
	}
	rel, err := filepath.Rel(absBase, absTarget)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(os.PathSeparator)) {
		return "", ErrSymlinkEscape
	}
	return absTarget, nil
}

func validateUploadID(id string) error {
	if id == "" || strings.ContainsAny(id, `/\`) || strings.Contains(id, "..") {
		return fmt.Errorf("invalid upload id: %q", id)
	}
	return nil
}
