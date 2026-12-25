-- CloudDrive v2.3 schema extension: admin-controlled upload access per folder share link.

ALTER TABLE share_links ADD COLUMN allow_upload INTEGER NOT NULL DEFAULT 0 CHECK (allow_upload IN (0, 1));
