-- CloudDrive v2.2 schema extension: allow sharing folders (nullable file_id + folder_path).

CREATE TABLE IF NOT EXISTS share_links_new (
    share_id       TEXT PRIMARY KEY,
    file_id        TEXT REFERENCES files(file_id) ON DELETE CASCADE,
    folder_path    TEXT,
    created_by     TEXT NOT NULL REFERENCES users(user_id) ON DELETE CASCADE,
    token_prefix   TEXT NOT NULL,
    token_hash     TEXT NOT NULL UNIQUE,
    password_hash  TEXT,
    expires_at     TEXT,
    download_count INTEGER NOT NULL DEFAULT 0,
    revoked_at     TEXT,
    created_at     TEXT NOT NULL,
    CHECK (file_id IS NOT NULL OR folder_path IS NOT NULL)
);

INSERT INTO share_links_new (
    share_id, file_id, folder_path, created_by, token_prefix, token_hash,
    password_hash, expires_at, download_count, revoked_at, created_at
)
SELECT
    share_id, file_id, NULL, created_by, token_prefix, token_hash,
    password_hash, expires_at, download_count, revoked_at, created_at
FROM share_links;

DROP TABLE share_links;
ALTER TABLE share_links_new RENAME TO share_links;

CREATE INDEX IF NOT EXISTS idx_share_links_file_id
    ON share_links (file_id);

CREATE INDEX IF NOT EXISTS idx_share_links_active
    ON share_links (revoked_at, expires_at);
