ALTER TABLE users ADD COLUMN role TEXT NOT NULL DEFAULT 'user' CHECK (role IN ('superadmin', 'user'));
ALTER TABLE users ADD COLUMN root_prefix TEXT NOT NULL DEFAULT '';
ALTER TABLE users ADD COLUMN quota_bytes INTEGER NOT NULL DEFAULT 0;

UPDATE users
SET role = 'superadmin', root_prefix = '', quota_bytes = 0
WHERE user_id = (
  SELECT user_id FROM users ORDER BY created_at ASC LIMIT 1
);
