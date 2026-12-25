package db

import (
	"context"
	"path/filepath"
	"testing"
	"time"
)

func TestCursorSyncStateAndQueue(t *testing.T) {
	s, err := Open(filepath.Join(t.TempDir(), "client.db"))
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	defer func() { _ = s.Close() }()
	ctx := context.Background()

	c, err := s.GetCursor(ctx)
	if err != nil || c != 0 {
		t.Fatalf("initial cursor: %d err=%v", c, err)
	}
	if err := s.SetCursor(ctx, 42); err != nil {
		t.Fatalf("SetCursor: %v", err)
	}
	c, err = s.GetCursor(ctx)
	if err != nil || c != 42 {
		t.Fatalf("GetCursor: %d err=%v", c, err)
	}

	st := SyncState{
		RelPath:        "docs/a.txt",
		FileID:         "f_1",
		LocalHash:      "sha1",
		LocalSize:      123,
		RemoteVersion:  2,
		LastSyncedHash: "sha1",
	}
	if err := s.UpsertSyncState(ctx, st); err != nil {
		t.Fatalf("UpsertSyncState: %v", err)
	}
	got, err := s.GetSyncStateByFileID(ctx, "f_1")
	if err != nil || got.RelPath != "docs/a.txt" || got.RemoteVersion != 2 {
		t.Fatalf("GetSyncStateByFileID: %+v err=%v", got, err)
	}

	id, err := s.EnqueueTransfer(ctx, "upload", "docs/a.txt", "up_1", time.Now().UTC().Add(-time.Second))
	if err != nil {
		t.Fatalf("EnqueueTransfer: %v", err)
	}
	ready, err := s.ListReadyTransfers(ctx, time.Now().UTC())
	if err != nil || len(ready) != 1 || ready[0].ID != id {
		t.Fatalf("ListReadyTransfers: %+v err=%v", ready, err)
	}
	if err := s.RemoveTransfer(ctx, id); err != nil {
		t.Fatalf("RemoveTransfer: %v", err)
	}
	ready, _ = s.ListReadyTransfers(ctx, time.Now().UTC())
	if len(ready) != 0 {
		t.Fatalf("expected empty queue, got %d", len(ready))
	}
}
