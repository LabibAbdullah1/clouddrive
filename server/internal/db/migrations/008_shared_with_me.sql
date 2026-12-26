CREATE TABLE IF NOT EXISTS saved_shares (
    user_id    TEXT NOT NULL REFERENCES users(user_id) ON DELETE CASCADE,
    share_id   TEXT NOT NULL REFERENCES share_links(share_id) ON DELETE CASCADE,
    saved_at   TEXT NOT NULL,
    PRIMARY KEY (user_id, share_id)
);

CREATE INDEX IF NOT EXISTS idx_saved_shares_user
    ON saved_shares (user_id, saved_at DESC);
