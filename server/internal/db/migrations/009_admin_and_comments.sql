ALTER TABLE users ADD COLUMN is_suspended INTEGER NOT NULL DEFAULT 0;

CREATE TABLE IF NOT EXISTS file_comments (
    comment_id TEXT PRIMARY KEY,
    file_id    TEXT NOT NULL REFERENCES files(file_id) ON DELETE CASCADE,
    user_id    TEXT NOT NULL REFERENCES users(user_id) ON DELETE CASCADE,
    username   TEXT NOT NULL,
    body       TEXT NOT NULL,
    created_at TEXT NOT NULL
);

CREATE INDEX IF NOT EXISTS idx_file_comments_file ON file_comments(file_id, created_at);
