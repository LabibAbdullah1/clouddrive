-- CloudDrive v2.0 schema extension: public share links.

CREATE TABLE IF NOT EXISTS share_links (
    share_id       TEXT PRIMARY KEY,
    file_id        TEXT NOT NULL REFERENCES files(file_id) ON DELETE CASCADE,
    created_by     TEXT NOT NULL REFERENCES users(user_id) ON DELETE CASCADE,
    token_prefix   TEXT NOT NULL,
    token_hash     TEXT NOT NULL UNIQUE,
    password_hash  TEXT,
    expires_at     TEXT,
    download_count INTEGER NOT NULL DEFAULT 0,
    revoked_at     TEXT,
    created_at     TEXT NOT NULL
);

CREATE INDEX IF NOT EXISTS idx_share_links_file_id
    ON share_links (file_id);

CREATE INDEX IF NOT EXISTS idx_share_links_active
    ON share_links (revoked_at, expires_at);
