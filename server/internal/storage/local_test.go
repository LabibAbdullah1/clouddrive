package storage

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func sha256Hex(b []byte) string {
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])
}

func TestLocalStoreChunkAssembleAndMove(t *testing.T) {
	st := NewLocalStore(t.TempDir())
	if err := st.EnsureDirs(); err != nil {
		t.Fatalf("EnsureDirs: %v", err)
	}

	c0 := []byte("hello ")
	c1 := []byte("clouddrive!")
	full := append(append([]byte{}, c0...), c1...)

	// Corrupt checksum rejected
	if _, err := st.WriteChunk("up_1", 0, bytes.NewReader(c0), "deadbeef"); !errors.Is(err, ErrChunkChecksumMismatch) {
		t.Fatalf("expected ErrChunkChecksumMismatch, got %v", err)
	}

	if _, err := st.WriteChunk("up_1", 0, bytes.NewReader(c0), sha256Hex(c0)); err != nil {
		t.Fatalf("WriteChunk 0: %v", err)
	}
	if _, err := st.WriteChunk("up_1", 1, bytes.NewReader(c1), sha256Hex(c1)); err != nil {
		t.Fatalf("WriteChunk 1: %v", err)
	}

	gotIdx, err := st.ReceivedChunks("up_1")
	if err != nil || len(gotIdx) != 2 || gotIdx[0] != 0 || gotIdx[1] != 1 {
		t.Fatalf("ReceivedChunks: got=%v err=%v", gotIdx, err)
	}

	// Wrong expected file SHA-256 fails without writing permanent blob
	if _, _, err := st.Assemble("up_1", 2, "docs/hello.txt", "0000"); !errors.Is(err, ErrFileChecksumMismatch) {
		t.Fatalf("expected ErrFileChecksumMismatch, got %v", err)
	}

	size, gotHash, err := st.Assemble("up_1", 2, "docs/hello.txt", sha256Hex(full))
	if err != nil {
		t.Fatalf("Assemble: %v", err)
	}
	if size != int64(len(full)) || gotHash != sha256Hex(full) {
		t.Fatalf("unexpected assemble result: size=%d hash=%s", size, gotHash)
	}

	if err := st.MoveBlob("docs/hello.txt", "archive/hello-renamed.txt"); err != nil {
		t.Fatalf("MoveBlob: %v", err)
	}

	f, _, err := st.OpenBlob("archive/hello-renamed.txt")
	if err != nil {
		t.Fatalf("OpenBlob: %v", err)
	}
	defer f.Close()
	data, _ := io.ReadAll(f)
	if !bytes.Equal(data, full) {
		t.Fatalf("blob mismatch: got %q want %q", data, full)
	}
}

func TestSweepExpiredChunks(t *testing.T) {
	st := NewLocalStore(t.TempDir())
	if err := st.EnsureDirs(); err != nil {
		t.Fatalf("EnsureDirs: %v", err)
	}

	if _, err := st.WriteChunk("old_up", 0, bytes.NewReader([]byte("x")), ""); err != nil {
		t.Fatalf("WriteChunk old_up: %v", err)
	}
	if _, err := st.WriteChunk("fresh_up", 0, bytes.NewReader([]byte("y")), ""); err != nil {
		t.Fatalf("WriteChunk fresh_up: %v", err)
	}

	oldDir := filepath.Join(st.chunksDir, "old_up")
	oldTime := time.Now().Add(-48 * time.Hour)
	if err := os.Chtimes(oldDir, oldTime, oldTime); err != nil {
		t.Fatalf("Chtimes: %v", err)
	}

	removed, err := st.SweepExpiredChunks(24 * time.Hour)
	if err != nil {
		t.Fatalf("SweepExpiredChunks: %v", err)
	}
	if removed != 1 {
		t.Fatalf("expected 1 removed, got %d", removed)
	}
}
