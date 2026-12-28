package syncer

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"clouddrive/client/internal/api"
	"clouddrive/client/internal/db"
	"clouddrive/shared/contract"
)

type fakeFile struct {
	id      string
	relPath string
	version int64
	data    []byte
	hash    string
	deleted bool
}

type fakeUpload struct {
	relPath     string
	baseVersion int64
	chunks      map[int][]byte
}

type fakeServer struct {
	mu      sync.Mutex
	seq     int64
	nextID  int
	files   map[string]*fakeFile
	uploads map[string]*fakeUpload
	events  []contract.ManifestEvent
}

func newFakeServer(t *testing.T) (*httptest.Server, *fakeServer) {
	t.Helper()
	fs := &fakeServer{
		files:   map[string]*fakeFile{},
		uploads: map[string]*fakeUpload{},
	}

	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		cid := r.Header.Get("X-Client-ID")
		fs.mu.Lock()
		defer fs.mu.Unlock()

		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/api/v1/sync/manifest":
			cur, _ := strconv.ParseInt(r.URL.Query().Get("cursor"), 10, 64)
			var out []contract.ManifestEvent
			nextCur := cur
			for _, ev := range fs.events {
				if ev.Seq > cur {
					out = append(out, ev)
					nextCur = ev.Seq
				}
			}
			_ = json.NewEncoder(w).Encode(contract.ManifestResponse{Events: out, NextCursor: nextCur, HasMore: false})

		case r.Method == http.MethodPost && r.URL.Path == "/api/v1/upload/init":
			var req contract.UploadInitRequest
			_ = json.NewDecoder(r.Body).Decode(&req)
			fs.nextID++
			uid := fmt.Sprintf("up_%d", fs.nextID)
			fs.uploads[uid] = &fakeUpload{relPath: req.RelPath, baseVersion: req.BaseVersion, chunks: map[int][]byte{}}
			total := 1
			if req.ExpectedSize > 0 {
				total = int((req.ExpectedSize + req.ChunkSize - 1) / req.ChunkSize)
			}
			_ = json.NewEncoder(w).Encode(contract.UploadInitResponse{
				Status: "initialized", UploadID: uid, ChunkSize: req.ChunkSize, TotalChunks: total, ExpiresAt: time.Now().Add(time.Hour),
			})

		case r.Method == http.MethodPut && strings.HasPrefix(r.URL.Path, "/api/v1/upload/chunk/"):
			uid := strings.TrimPrefix(r.URL.Path, "/api/v1/upload/chunk/")
			idx, _ := strconv.Atoi(r.URL.Query().Get("index"))
			b, _ := io.ReadAll(r.Body)
			fs.uploads[uid].chunks[idx] = b
			_, _ = w.Write([]byte(`{}`))

		case r.Method == http.MethodPost && r.URL.Path == "/api/v1/upload/complete":
			var req contract.UploadCompleteRequest
			_ = json.NewDecoder(r.Body).Decode(&req)
			up := fs.uploads[req.UploadID]
			var buf bytes.Buffer
			for i := 0; i < len(up.chunks); i++ {
				buf.Write(up.chunks[i])
			}
			sum := sha256.Sum256(buf.Bytes())
			hash := hex.EncodeToString(sum[:])

			var ff *fakeFile
			for _, f := range fs.files {
				if !f.deleted && f.relPath == up.relPath {
					ff = f
					break
				}
			}
			if ff == nil {
				fs.nextID++
				ff = &fakeFile{id: fmt.Sprintf("f_%d", fs.nextID), relPath: up.relPath, version: 1}
				fs.files[ff.id] = ff
			} else {
				ff.version++
			}
			ff.data = buf.Bytes()
			ff.hash = hash
			fs.seq++
			fs.events = append(fs.events, contract.ManifestEvent{
				Seq: fs.seq, FileID: ff.id, EventType: contract.EventUpsert, RelPath: ff.relPath,
				SizeBytes: int64(len(ff.data)), SHA256Hash: hash, Version: ff.version, OriginClientID: cid, UpdatedAt: time.Now(),
			})
			_ = json.NewEncoder(w).Encode(contract.UploadCompleteResponse{
				FileID: ff.id, RelPath: ff.relPath, Version: ff.version, Seq: fs.seq, SHA256Hash: hash, SizeBytes: int64(len(ff.data)),
			})

		case r.Method == http.MethodGet && r.URL.Path == "/api/v1/files/download":
			fid := r.URL.Query().Get("file_id")
			ff := fs.files[fid]
			_, _ = w.Write(ff.data)

		case r.Method == http.MethodPost && r.URL.Path == "/api/v1/files/rename":
			var req contract.RenameRequest
			_ = json.NewDecoder(r.Body).Decode(&req)
			ff := fs.files[req.FileID]
			ff.relPath = req.NewRelPath
			ff.version++
			fs.seq++
			fs.events = append(fs.events, contract.ManifestEvent{
				Seq: fs.seq, FileID: ff.id, EventType: contract.EventRename, RelPath: ff.relPath,
				SizeBytes: int64(len(ff.data)), SHA256Hash: ff.hash, Version: ff.version, OriginClientID: cid, UpdatedAt: time.Now(),
			})
			_ = json.NewEncoder(w).Encode(map[string]any{"file_id": ff.id, "rel_path": ff.relPath, "version": ff.version, "seq": fs.seq})

		case r.Method == http.MethodDelete && strings.HasPrefix(r.URL.Path, "/api/v1/files/"):
			fid := strings.TrimPrefix(r.URL.Path, "/api/v1/files/")
			ff := fs.files[fid]
			ff.deleted = true
			ff.version++
			fs.seq++
			fs.events = append(fs.events, contract.ManifestEvent{
				Seq: fs.seq, FileID: ff.id, EventType: contract.EventDelete, RelPath: ff.relPath,
				Version: ff.version, OriginClientID: cid, UpdatedAt: time.Now(),
			})
			_ = json.NewEncoder(w).Encode(map[string]any{"file_id": ff.id, "is_deleted": true, "seq": fs.seq})
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	t.Cleanup(ts.Close)
	return ts, fs
}

func makeClient(t *testing.T, url, id string) (*Engine, string) {
	t.Helper()
	tmp := t.TempDir()
	syncDir := filepath.Join(tmp, "sync")
	_ = os.MkdirAll(syncDir, 0o755)
	st, err := db.Open(filepath.Join(tmp, "state.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })
	eng := NewEngine(Config{
		ClientID:         id,
		SyncDir:          syncDir,
		ChunkSize:        16,
		MaxDeletePercent: 20,
		MaxDeleteCount:   100,
	}, api.NewClient(url, "tok", id), st, nil)
	return eng, syncDir
}

func TestTwoClientSyncConflictRenameIgnoreAndGuard(t *testing.T) {
	ts, fs := newFakeServer(t)
	ctx := context.Background()
	engA, dirA := makeClient(t, ts.URL, "clientA")
	engB, dirB := makeClient(t, ts.URL, "clientB")

	// 1. Client A creates valid file + ignored files
	_ = os.MkdirAll(filepath.Join(dirA, "node_modules"), 0o755)
	_ = os.WriteFile(filepath.Join(dirA, "node_modules", "ignored.js"), []byte("skip"), 0o644)
	_ = os.WriteFile(filepath.Join(dirA, "draft.tmp"), []byte("skip"), 0o644)
	_ = os.WriteFile(filepath.Join(dirA, "hello.txt"), []byte("v1 from A"), 0o644)

	rep, err := engA.SyncOnce(ctx)
	if err != nil || rep.Uploaded != 1 {
		t.Fatalf("engA push: rep=%+v err=%v", rep, err)
	}

	// 2. Echo suppression: A syncs again -> nothing pulled or uploaded
	rep, err = engA.SyncOnce(ctx)
	if err != nil || rep.Pulled != 0 || rep.Uploaded != 0 {
		t.Fatalf("echo suppression failed: rep=%+v err=%v", rep, err)
	}

	// 3. Client B pulls hello.txt
	rep, err = engB.SyncOnce(ctx)
	if err != nil || rep.Pulled != 1 {
		t.Fatalf("engB pull: rep=%+v err=%v", rep, err)
	}
	bData, _ := os.ReadFile(filepath.Join(dirB, "hello.txt"))
	if string(bData) != "v1 from A" {
		t.Fatalf("unexpected B data: %q", bData)
	}

	// 4. Parallel edit -> conflict copy preserved on B
	_ = os.WriteFile(filepath.Join(dirA, "hello.txt"), []byte("v2 from A"), 0o644)
	_ = os.WriteFile(filepath.Join(dirB, "hello.txt"), []byte("v2 from B local"), 0o644)
	if _, err := engA.SyncOnce(ctx); err != nil {
		t.Fatalf("engA v2: %v", err)
	}
	rep, err = engB.SyncOnce(ctx)
	if err != nil || rep.Conflicts != 1 {
		t.Fatalf("expected 1 conflict on B: rep=%+v err=%v", rep, err)
	}
	entries, _ := os.ReadDir(dirB)
	foundConflict := false
	for _, e := range entries {
		if strings.Contains(e.Name(), ".conflict-") {
			foundConflict = true
		}
	}
	if !foundConflict {
		t.Fatal("expected .conflict-* file on client B")
	}

	// 5. Rename heuristic on A
	_ = os.Rename(filepath.Join(dirA, "hello.txt"), filepath.Join(dirA, "renamed.txt"))
	rep, err = engA.SyncOnce(ctx)
	if err != nil || rep.Renamed != 1 || rep.Uploaded != 0 {
		t.Fatalf("expected rename heuristic on A: rep=%+v err=%v", rep, err)
	}

	// 6. Mass-delete safety guard: create 5 files, delete 3 (60% > 20%)
	for i := 0; i < 5; i++ {
		_ = os.WriteFile(filepath.Join(dirA, fmt.Sprintf("f%d.txt", i)), []byte(fmt.Sprintf("file-%d", i)), 0o644)
	}
	if _, err := engA.SyncOnce(ctx); err != nil {
		t.Fatalf("seed 5 files: %v", err)
	}
	for i := 0; i < 3; i++ {
		_ = os.Remove(filepath.Join(dirA, fmt.Sprintf("f%d.txt", i)))
	}
	_, err = engA.SyncOnce(ctx)
	if !errors.Is(err, ErrSafetyGuardTriggered) {
		t.Fatalf("expected ErrSafetyGuardTriggered, got %v", err)
	}
	fs.mu.Lock()
	deletedCount := 0
	for _, f := range fs.files {
		if f.deleted {
			deletedCount++
		}
	}
	fs.mu.Unlock()
	if deletedCount != 0 {
		t.Fatalf("safety guard failed: %d files deleted on server", deletedCount)
	}
}

func TestKeepSkippedAndMassUploadGuard(t *testing.T) {
	ts, fs := newFakeServer(t)
	defer ts.Close()
	ctx := context.Background()

	dir := t.TempDir()
	st, err := db.Open(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()

	// Seed a remote .keep event representing an empty folder from Web.
	fs.mu.Lock()
	fs.seq++
	fs.events = append(fs.events, contract.ManifestEvent{
		Seq:            fs.seq,
		FileID:         "f_keep_1",
		EventType:      contract.EventUpsert,
		RelPath:        "EmptyRemote/.keep",
		SizeBytes:      0,
		SHA256Hash:     "e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855",
		Version:        1,
		OriginClientID: "web",
	})
	fs.mu.Unlock()

	eng := NewEngine(Config{
		ClientID:       "dev-win",
		SyncDir:        dir,
		MaxUploadCount: 3,
	}, api.NewClient(ts.URL, "tok", "dev-win"), st, nil)

	if _, err := eng.SyncOnce(ctx); err != nil {
		t.Fatalf("SyncOnce pull .keep: %v", err)
	}
	if info, err := os.Stat(filepath.Join(dir, "EmptyRemote")); err != nil || !info.IsDir() {
		t.Fatalf("expected EmptyRemote dir to be created locally, err=%v", err)
	}
	if _, err := os.Stat(filepath.Join(dir, "EmptyRemote", ".keep")); !os.IsNotExist(err) {
		t.Fatalf("expected .keep file NOT to be downloaded locally, err=%v", err)
	}

	// Create 4 new files (> MaxUploadCount=3) -> must trigger ErrMassUploadGuardTriggered.
	for i := 0; i < 4; i++ {
		if err := os.WriteFile(filepath.Join(dir, fmt.Sprintf("bulk_%d.txt", i)), []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	_, err = eng.SyncOnce(ctx)
	if !errors.Is(err, ErrMassUploadGuardTriggered) {
		t.Fatalf("expected ErrMassUploadGuardTriggered, got %v", err)
	}
}
