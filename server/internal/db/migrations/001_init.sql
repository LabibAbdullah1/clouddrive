-- CloudDrive Server initial schema (SQLite pure-Go).
-- Recommended connection PRAGMAs:
--   PRAGMA journal_mode = WAL;
--   PRAGMA busy_timeout = 5000;
--   PRAGMA foreign_keys = ON;

CREATE TABLE IF NOT EXISTS users (
    user_id       TEXT PRIMARY KEY,
    username      TEXT NOT NULL UNIQUE,
    password_hash TEXT NOT NULL,
    created_at    TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS devices (
    client_id      TEXT PRIMARY KEY,
    user_id        TEXT NOT NULL REFERENCES users(user_id) ON DELETE CASCADE,
    device_name    TEXT NOT NULL,
    api_key_prefix TEXT NOT NULL,
    api_key_hash   TEXT NOT NULL UNIQUE,
    revoked_at     TEXT,
    created_at     TEXT NOT NULL,
    last_seen_at   TEXT
);

CREATE TABLE IF NOT EXISTS files (
    file_id        TEXT PRIMARY KEY,
    rel_path       TEXT NOT NULL,
    rel_path_lower TEXT NOT NULL,
    size_bytes     INTEGER NOT NULL DEFAULT 0,
    sha256_hash    TEXT NOT NULL,
    version        INTEGER NOT NULL DEFAULT 1,
    is_deleted     INTEGER NOT NULL DEFAULT 0 CHECK (is_deleted IN (0, 1)),
    deleted_at     TEXT,
    purge_after    TEXT,
    updated_at     TEXT NOT NULL
);

-- Allow recreating a file at the same path when the previous one is soft-deleted.
CREATE UNIQUE INDEX IF NOT EXISTS idx_files_active_rel_path
    ON files (rel_path)
    WHERE is_deleted = 0;

CREATE INDEX IF NOT EXISTS idx_files_active_rel_path_lower
    ON files (rel_path_lower)
    WHERE is_deleted = 0;

CREATE INDEX IF NOT EXISTS idx_files_sha256
    ON files (sha256_hash)
    WHERE is_deleted = 0;

CREATE TABLE IF NOT EXISTS change_log (
    seq              INTEGER PRIMARY KEY AUTOINCREMENT,
    file_id          TEXT NOT NULL REFERENCES files(file_id) ON DELETE CASCADE,
    event_type       TEXT NOT NULL CHECK (event_type IN ('upsert', 'delete', 'rename')),
    rel_path         TEXT NOT NULL,
    size_bytes       INTEGER NOT NULL DEFAULT 0,
    sha256_hash      TEXT NOT NULL,
    version          INTEGER NOT NULL,
    origin_client_id TEXT NOT NULL,
    created_at       TEXT NOT NULL
);

CREATE INDEX IF NOT EXISTS idx_change_log_file_id
    ON change_log (file_id);

CREATE TABLE IF NOT EXISTS upload_sessions (
    upload_id       TEXT PRIMARY KEY,
    client_id       TEXT NOT NULL,
    rel_path        TEXT NOT NULL,
    expected_size   INTEGER NOT NULL,
    expected_sha256 TEXT NOT NULL,
    base_version    INTEGER NOT NULL DEFAULT 0,
    chunk_size      INTEGER NOT NULL,
    idempotency_key TEXT,
    status          TEXT NOT NULL CHECK (status IN ('in_progress', 'completed', 'aborted', 'expired')),
    expires_at      TEXT NOT NULL,
    created_at      TEXT NOT NULL,
    updated_at      TEXT NOT NULL
);

CREATE UNIQUE INDEX IF NOT EXISTS idx_upload_sessions_idempotency
    ON upload_sessions (client_id, idempotency_key)
    WHERE idempotency_key IS NOT NULL;

CREATE INDEX IF NOT EXISTS idx_upload_sessions_expires
    ON upload_sessions (status, expires_at);
