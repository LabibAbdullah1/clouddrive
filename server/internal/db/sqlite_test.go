package db

import (
	"context"
	"errors"
	"path/filepath"
	"testing"
	"time"
)

func openTestStore(t *testing.T) *Store {
	t.Helper()
	dbPath := filepath.Join(t.TempDir(), "test.db")
	s, err := Open(dbPath)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	t.Cleanup(func() { _ = s.Close() })
	return s
}

func TestUserAndDeviceLifecycle(t *testing.T) {
	s := openTestStore(t)
	ctx := context.Background()

	u, err := s.CreateUser(ctx, "admin", "$2a$12$hash")
	if err != nil {
		t.Fatalf("CreateUser: %v", err)
	}

	got, err := s.GetUserByUsername(ctx, "admin")
	if err != nil || got.UserID != u.UserID {
		t.Fatalf("GetUserByUsername: got=%v err=%v", got, err)
	}

	d := Device{
		ClientID:     "pc-1",
		UserID:       u.UserID,
		DeviceName:   "Laptop",
		APIKeyPrefix: "cd_live_abc",
		APIKeyHash:   "hash_123",
	}
	if err := s.UpsertDevice(ctx, d); err != nil {
		t.Fatalf("UpsertDevice: %v", err)
	}
	if _, err := s.GetActiveDeviceByKeyHash(ctx, "hash_123"); err != nil {
		t.Fatalf("GetActiveDeviceByKeyHash: %v", err)
	}
	if err := s.RevokeDevice(ctx, "pc-1", u.UserID); err != nil {
		t.Fatalf("RevokeDevice: %v", err)
	}
	if _, err := s.GetActiveDeviceByKeyHash(ctx, "hash_123"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("expected ErrNotFound after revoke, got %v", err)
	}
}

func TestFileVersioningConflictSoftDeleteAndManifest(t *testing.T) {
	s := openTestStore(t)
	ctx := context.Background()

	// Create v1
	r1, err := s.UpsertFileTx(ctx, "Docs/Notes.txt", 100, "sha_v1", 0, "c1")
	if err != nil {
		t.Fatalf("UpsertFileTx v1: %v", err)
	}
	if r1.File.Version != 1 || r1.Seq != 1 {
		t.Fatalf("unexpected v1 result: %+v", r1)
	}

	// Case collision rejected
	if _, err := s.UpsertFileTx(ctx, "docs/notes.txt", 50, "sha_col", 0, "c2"); !errors.Is(err, ErrCaseCollision) {
		t.Fatalf("expected ErrCaseCollision, got %v", err)
	}

	// Stale base_version rejected
	if _, err := s.UpsertFileTx(ctx, "Docs/Notes.txt", 120, "sha_bad", 0, "c2"); !errors.Is(err, ErrVersionConflict) {
		t.Fatalf("expected ErrVersionConflict, got %v", err)
	}

	// Update v2
	r2, err := s.UpsertFileTx(ctx, "Docs/Notes.txt", 120, "sha_v2", 1, "c2")
	if err != nil || r2.File.Version != 2 {
		t.Fatalf("UpsertFileTx v2: res=%+v err=%v", r2, err)
	}

	// Rename v3
	r3, err := s.RenameFileTx(ctx, r2.File.FileID, "Docs/Archive.txt", 2, "c2")
	if err != nil || r3.File.Version != 3 {
		t.Fatalf("RenameFileTx: res=%+v err=%v", r3, err)
	}

	// Soft delete v4
	if _, err := s.SoftDeleteFileTx(ctx, r3.File.FileID, 3, 30, "c2"); err != nil {
		t.Fatalf("SoftDeleteFileTx: %v", err)
	}

	// Same path can be recreated after soft delete
	if _, err := s.UpsertFileTx(ctx, "Docs/Archive.txt", 10, "sha_new", 0, "c1"); err != nil {
		t.Fatalf("recreate after soft delete failed: %v", err)
	}

	// Manifest pagination with monotonic cursor
	p1, err := s.ListManifest(ctx, 0, 2)
	if err != nil {
		t.Fatalf("ListManifest p1: %v", err)
	}
	if len(p1.Events) != 2 || !p1.HasMore || p1.NextCursor != 2 {
		t.Fatalf("unexpected page 1: %+v", p1)
	}
	p2, err := s.ListManifest(ctx, p1.NextCursor, 10)
	if err != nil {
		t.Fatalf("ListManifest p2: %v", err)
	}
	if len(p2.Events) != 3 || p2.HasMore {
		t.Fatalf("unexpected page 2: %+v", p2)
	}
}

func TestUploadSessionIdempotencyAndExpiry(t *testing.T) {
	s := openTestStore(t)
	ctx := context.Background()

	u, err := s.CreateUploadSession(ctx, UploadSession{
		ClientID:       "c1",
		RelPath:        "a.bin",
		ExpectedSize:   1024,
		ExpectedSHA256: "abc",
		ChunkSize:      512,
		IdempotencyKey: "idem-1",
		ExpiresAt:      time.Now().UTC().Add(-time.Hour),
	})
	if err != nil {
		t.Fatalf("CreateUploadSession: %v", err)
	}
	got, err := s.GetUploadSessionByIdempotency(ctx, "c1", "idem-1")
	if err != nil || got.UploadID != u.UploadID {
		t.Fatalf("GetUploadSessionByIdempotency: got=%+v err=%v", got, err)
	}
	expired, err := s.ExpireUploadSessions(ctx, time.Now().UTC())
	if err != nil || len(expired) != 1 || expired[0] != u.UploadID {
		t.Fatalf("ExpireUploadSessions: expired=%v err=%v", expired, err)
	}
}

func TestShareLinksAndListFiles(t *testing.T) {
	s := openTestStore(t)
	ctx := context.Background()

	u, err := s.CreateUser(ctx, "owner", "hash")
	if err != nil {
		t.Fatal(err)
	}
	f, err := s.UpsertFileTx(ctx, "photos/pic.png", 42, "sha_pic", 0, "web")
	if err != nil {
		t.Fatal(err)
	}

	active, err := s.ListActiveFiles(ctx)
	if err != nil || len(active) != 1 {
		t.Fatalf("ListActiveFiles: %+v err=%v", active, err)
	}

	exp := time.Now().UTC().Add(time.Hour)
	sh, err := s.CreateShareLink(ctx, ShareLink{
		FileID:      f.File.FileID,
		CreatedBy:   u.UserID,
		TokenPrefix: "abcd1234",
		TokenHash:   "tokhash_1",
		ExpiresAt:   &exp,
	})
	if err != nil {
		t.Fatalf("CreateShareLink: %v", err)
	}

	got, err := s.GetActiveShareByTokenHash(ctx, "tokhash_1")
	if err != nil || got.RelPath != "photos/pic.png" {
		t.Fatalf("GetActiveShareByTokenHash: %+v err=%v", got, err)
	}
	s.IncrementShareDownload(ctx, sh.ShareID)

	list, err := s.ListShareLinks(ctx, u.UserID)
	if err != nil || len(list) != 1 || list[0].DownloadCount != 1 {
		t.Fatalf("ListShareLinks: %+v err=%v", list, err)
	}

	if err := s.RevokeShareLink(ctx, sh.ShareID, u.UserID); err != nil {
		t.Fatalf("RevokeShareLink: %v", err)
	}
	if _, err := s.GetActiveShareByTokenHash(ctx, "tokhash_1"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("expected ErrNotFound after revoke, got %v", err)
	}

	// Soft delete -> list trash -> purge
	if _, err := s.SoftDeleteFileTx(ctx, f.File.FileID, 1, 30, "web"); err != nil {
		t.Fatal(err)
	}
	trash, err := s.ListDeletedFiles(ctx)
	if err != nil || len(trash) != 1 {
		t.Fatalf("ListDeletedFiles: %+v err=%v", trash, err)
	}
	if _, err := s.PurgeFileTx(ctx, f.File.FileID); err != nil {
		t.Fatalf("PurgeFileTx: %v", err)
	}
	trash, _ = s.ListDeletedFiles(ctx)
	if len(trash) != 0 {
		t.Fatalf("expected empty trash after purge, got %d", len(trash))
	}
}

func TestAutoRevokeShareLinksOnDelete(t *testing.T) {
	s := openTestStore(t)
	ctx := context.Background()

	u, err := s.CreateUser(ctx, "owner", "hash")
	if err != nil {
		t.Fatal(err)
	}
	f, err := s.UpsertFileTx(ctx, "docs/a.txt", 10, "aaa", 0, "web")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.CreateShareLink(ctx, ShareLink{
		FileID: f.File.FileID, CreatedBy: u.UserID, TokenPrefix: "t1", TokenHash: "th_file_1",
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.CreateShareLink(ctx, ShareLink{
		FolderPath: "photos", CreatedBy: u.UserID, TokenPrefix: "t2", TokenHash: "th_dir_1",
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.CreateShareLink(ctx, ShareLink{
		FolderPath: "photos/2026", CreatedBy: u.UserID, TokenPrefix: "t3", TokenHash: "th_dir_2",
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.CreateShareLink(ctx, ShareLink{
		FolderPath: "photos-other", CreatedBy: u.UserID, TokenPrefix: "t4", TokenHash: "th_dir_3",
	}); err != nil {
		t.Fatal(err)
	}

	if _, err := s.SoftDeleteFileTx(ctx, f.File.FileID, 1, 30, "web"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.GetActiveShareByTokenHash(ctx, "th_file_1"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("expected file share revoked on delete, got %v", err)
	}

	n, err := s.RevokeShareLinksByFolderPrefix(ctx, "photos")
	if err != nil || n != 2 {
		t.Fatalf("RevokeShareLinksByFolderPrefix(photos) = %d err=%v, want 2", n, err)
	}
	if _, err := s.GetActiveShareByTokenHash(ctx, "th_dir_1"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("expected folder share revoked, got %v", err)
	}
	if _, err := s.GetActiveShareByTokenHash(ctx, "th_dir_2"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("expected subfolder share revoked, got %v", err)
	}
	if _, err := s.GetActiveShareByTokenHash(ctx, "th_dir_3"); err != nil {
		t.Fatalf("expected sibling folder photos-other share to stay active, got %v", err)
	}
	list, err := s.ListShareLinks(ctx, u.UserID)
	if err != nil || len(list) != 1 || list[0].FolderPath != "photos-other" {
		t.Fatalf("ListShareLinks remaining = %+v err=%v", list, err)
	}
}
