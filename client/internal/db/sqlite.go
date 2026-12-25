package db

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"

	_ "modernc.org/sqlite"
)

var ErrNotFound = errors.New("not found")

type Store struct {
	sql *sql.DB
}

type SyncState struct {
	RelPath        string
	FileID         string
	LocalHash      string
	LocalSize      int64
	LocalMtimeNS   int64
	RemoteVersion  int64
	LastSyncedHash string
	UpdatedAt      time.Time
}

type TransferItem struct {
	ID          int64
	Direction   string // "upload" | "download"
	RelPath     string
	UploadID    string
	Attempts    int
	LastError   string
	NextRetryAt time.Time
	CreatedAt   time.Time
}

func Open(dbPath string) (*Store, error) {
	if dbPath != ":memory:" {
		if err := os.MkdirAll(filepath.Dir(dbPath), 0o755); err != nil {
			return nil, fmt.Errorf("create client db dir: %w", err)
		}
	}

	conn, err := sql.Open("sqlite", dbPath)
	if err != nil {
		return nil, fmt.Errorf("open client sqlite: %w", err)
	}
	conn.SetMaxOpenConns(1)
	conn.SetMaxIdleConns(1)

	for _, p := range []string{
		"PRAGMA journal_mode = WAL;",
		"PRAGMA busy_timeout = 5000;",
		"PRAGMA foreign_keys = ON;",
	} {
		if _, err := conn.Exec(p); err != nil {
			_ = conn.Close()
			return nil, err
		}
	}

	s := &Store{sql: conn}
	if err := s.initSchema(context.Background()); err != nil {
		_ = conn.Close()
		return nil, err
	}
	return s, nil
}

func (s *Store) Close() error {
	return s.sql.Close()
}

func (s *Store) initSchema(ctx context.Context) error {
	const ddl = `
CREATE TABLE IF NOT EXISTS kv_state (
	key   TEXT PRIMARY KEY,
	value TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS sync_state (
	rel_path         TEXT PRIMARY KEY,
	file_id          TEXT NOT NULL DEFAULT '',
	local_hash       TEXT NOT NULL DEFAULT '',
	local_size       INTEGER NOT NULL DEFAULT 0,
	local_mtime_ns   INTEGER NOT NULL DEFAULT 0,
	remote_version   INTEGER NOT NULL DEFAULT 0,
	last_synced_hash TEXT NOT NULL DEFAULT '',
	updated_at       TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS transfer_queue (
	id            INTEGER PRIMARY KEY AUTOINCREMENT,
	direction     TEXT NOT NULL CHECK (direction IN ('upload', 'download')),
	rel_path      TEXT NOT NULL,
	upload_id     TEXT NOT NULL DEFAULT '',
	attempts      INTEGER NOT NULL DEFAULT 0,
	last_error    TEXT NOT NULL DEFAULT '',
	next_retry_at TEXT NOT NULL,
	created_at    TEXT NOT NULL
);

CREATE INDEX IF NOT EXISTS idx_transfer_queue_retry
	ON transfer_queue (next_retry_at);
`
	_, err := s.sql.ExecContext(ctx, ddl)
	return err
}

func (s *Store) GetKV(ctx context.Context, key string) (string, error) {
	var v string
	err := s.sql.QueryRowContext(ctx, `SELECT value FROM kv_state WHERE key = ?`, key).Scan(&v)
	if errors.Is(err, sql.ErrNoRows) {
		return "", ErrNotFound
	}
	return v, err
}

func (s *Store) SetKV(ctx context.Context, key, value string) error {
	_, err := s.sql.ExecContext(ctx, `
		INSERT INTO kv_state (key, value) VALUES (?, ?)
		ON CONFLICT(key) DO UPDATE SET value = excluded.value
	`, key, value)
	return err
}

func (s *Store) GetCursor(ctx context.Context) (int64, error) {
	v, err := s.GetKV(ctx, "cursor")
	if errors.Is(err, ErrNotFound) {
		return 0, nil
	}
	if err != nil {
		return 0, err
	}
	var c int64
	_, err = fmt.Sscanf(v, "%d", &c)
	return c, err
}

func (s *Store) SetCursor(ctx context.Context, cursor int64) error {
	return s.SetKV(ctx, "cursor", fmt.Sprintf("%d", cursor))
}

func (s *Store) UpsertSyncState(ctx context.Context, st SyncState) error {
	now := time.Now().UTC().Format(time.RFC3339Nano)
	_, err := s.sql.ExecContext(ctx, `
		INSERT INTO sync_state (rel_path, file_id, local_hash, local_size, local_mtime_ns, remote_version, last_synced_hash, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT(rel_path) DO UPDATE SET
			file_id = excluded.file_id,
			local_hash = excluded.local_hash,
			local_size = excluded.local_size,
			local_mtime_ns = excluded.local_mtime_ns,
			remote_version = excluded.remote_version,
			last_synced_hash = excluded.last_synced_hash,
			updated_at = excluded.updated_at
	`, st.RelPath, st.FileID, st.LocalHash, st.LocalSize, st.LocalMtimeNS, st.RemoteVersion, st.LastSyncedHash, now)
	return err
}

func (s *Store) GetSyncState(ctx context.Context, relPath string) (SyncState, error) {
	var st SyncState
	var updated string
	err := s.sql.QueryRowContext(ctx, `
		SELECT rel_path, file_id, local_hash, local_size, local_mtime_ns, remote_version, last_synced_hash, updated_at
		FROM sync_state WHERE rel_path = ?
	`, relPath).Scan(&st.RelPath, &st.FileID, &st.LocalHash, &st.LocalSize, &st.LocalMtimeNS, &st.RemoteVersion, &st.LastSyncedHash, &updated)
	if errors.Is(err, sql.ErrNoRows) {
		return SyncState{}, ErrNotFound
	}
	if err != nil {
		return SyncState{}, err
	}
	st.UpdatedAt, _ = time.Parse(time.RFC3339Nano, updated)
	return st, nil
}

func (s *Store) GetSyncStateByFileID(ctx context.Context, fileID string) (SyncState, error) {
	var st SyncState
	var updated string
	err := s.sql.QueryRowContext(ctx, `
		SELECT rel_path, file_id, local_hash, local_size, local_mtime_ns, remote_version, last_synced_hash, updated_at
		FROM sync_state WHERE file_id = ? LIMIT 1
	`, fileID).Scan(&st.RelPath, &st.FileID, &st.LocalHash, &st.LocalSize, &st.LocalMtimeNS, &st.RemoteVersion, &st.LastSyncedHash, &updated)
	if errors.Is(err, sql.ErrNoRows) {
		return SyncState{}, ErrNotFound
	}
	if err != nil {
		return SyncState{}, err
	}
	st.UpdatedAt, _ = time.Parse(time.RFC3339Nano, updated)
	return st, nil
}

func (s *Store) DeleteSyncState(ctx context.Context, relPath string) error {
	_, err := s.sql.ExecContext(ctx, `DELETE FROM sync_state WHERE rel_path = ?`, relPath)
	return err
}

func (s *Store) ListSyncStates(ctx context.Context) ([]SyncState, error) {
	rows, err := s.sql.QueryContext(ctx, `
		SELECT rel_path, file_id, local_hash, local_size, local_mtime_ns, remote_version, last_synced_hash, updated_at
		FROM sync_state ORDER BY rel_path ASC
	`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []SyncState
	for rows.Next() {
		var st SyncState
		var updated string
		if err := rows.Scan(&st.RelPath, &st.FileID, &st.LocalHash, &st.LocalSize, &st.LocalMtimeNS, &st.RemoteVersion, &st.LastSyncedHash, &updated); err != nil {
			return nil, err
		}
		st.UpdatedAt, _ = time.Parse(time.RFC3339Nano, updated)
		out = append(out, st)
	}
	return out, rows.Err()
}

func (s *Store) EnqueueTransfer(ctx context.Context, direction, relPath, uploadID string, nextRetry time.Time) (int64, error) {
	now := time.Now().UTC().Format(time.RFC3339Nano)
	res, err := s.sql.ExecContext(ctx, `
		INSERT INTO transfer_queue (direction, rel_path, upload_id, attempts, last_error, next_retry_at, created_at)
		VALUES (?, ?, ?, 0, '', ?, ?)
	`, direction, relPath, uploadID, nextRetry.UTC().Format(time.RFC3339Nano), now)
	if err != nil {
		return 0, err
	}
	return res.LastInsertId()
}

func (s *Store) ListReadyTransfers(ctx context.Context, now time.Time) ([]TransferItem, error) {
	rows, err := s.sql.QueryContext(ctx, `
		SELECT id, direction, rel_path, upload_id, attempts, last_error, next_retry_at, created_at
		FROM transfer_queue
		WHERE next_retry_at <= ?
		ORDER BY id ASC
	`, now.UTC().Format(time.RFC3339Nano))
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []TransferItem
	for rows.Next() {
		var it TransferItem
		var nextStr, createdStr string
		if err := rows.Scan(&it.ID, &it.Direction, &it.RelPath, &it.UploadID, &it.Attempts, &it.LastError, &nextStr, &createdStr); err != nil {
			return nil, err
		}
		it.NextRetryAt, _ = time.Parse(time.RFC3339Nano, nextStr)
		it.CreatedAt, _ = time.Parse(time.RFC3339Nano, createdStr)
		out = append(out, it)
	}
	return out, rows.Err()
}

func (s *Store) RemoveTransfer(ctx context.Context, id int64) error {
	_, err := s.sql.ExecContext(ctx, `DELETE FROM transfer_queue WHERE id = ?`, id)
	return err
}
