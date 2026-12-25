-- CloudDrive v3.0 schema extension: Viewer/Editor permissions and reusable share_path.

ALTER TABLE share_links ADD COLUMN permission TEXT NOT NULL DEFAULT 'viewer' CHECK (permission IN ('viewer', 'editor'));
ALTER TABLE share_links ADD COLUMN share_path TEXT NOT NULL DEFAULT '';

-- Backfill existing upload-enabled folder shares as editor.
UPDATE share_links SET permission = 'editor' WHERE allow_upload = 1 AND folder_path IS NOT NULL;
