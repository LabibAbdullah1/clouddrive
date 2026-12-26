package db

import (
	"context"
	"database/sql"
	"errors"
	"time"
)

type AuditLog struct {
	LogID     string    `json:"log_id"`
	UserID    string    `json:"user_id"`
	Username  string    `json:"username"`
	Action    string    `json:"action"`
	Target    string    `json:"target"`
	IPAddress string    `json:"ip_address"`
	CreatedAt time.Time `json:"created_at"`
}

type UserTOTP struct {
	UserID    string
	Secret    string
	Enabled   bool
	CreatedAt time.Time
}

func (s *Store) ListUserDevices(ctx context.Context, userID string) ([]Device, error) {
	rows, err := s.sql.QueryContext(ctx, `
		SELECT client_id, user_id, device_name, api_key_prefix, api_key_hash, revoked_at, created_at, last_seen_at
		FROM devices
		WHERE user_id = ? AND revoked_at IS NULL
		ORDER BY COALESCE(last_seen_at, created_at) DESC
	`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []Device
	for rows.Next() {
		var d Device
		var created string
		var revoked, lastSeen sql.NullString
		if err := rows.Scan(&d.ClientID, &d.UserID, &d.DeviceName, &d.APIKeyPrefix, &d.APIKeyHash, &revoked, &created, &lastSeen); err != nil {
			return nil, err
		}
		d.CreatedAt, _ = time.Parse(time.RFC3339Nano, created)
		if lastSeen.Valid {
			t, _ := time.Parse(time.RFC3339Nano, lastSeen.String)
			d.LastSeenAt = &t
		}
		out = append(out, d)
	}
	return out, rows.Err()
}

func (s *Store) WriteAuditLog(ctx context.Context, entry AuditLog) error {
	if entry.LogID == "" {
		entry.LogID = newID("al")
	}
	_, err := s.sql.ExecContext(ctx, `
		INSERT INTO audit_logs (log_id, user_id, username, action, target, ip_address, created_at)
		VALUES (?, ?, ?, ?, ?, ?, ?)
	`, entry.LogID, entry.UserID, entry.Username, entry.Action, entry.Target, entry.IPAddress, nowRFC3339())
	return err
}

func (s *Store) ListAuditLogs(ctx context.Context, limit int) ([]AuditLog, error) {
	if limit <= 0 || limit > 500 {
		limit = 200
	}
	rows, err := s.sql.QueryContext(ctx, `
		SELECT log_id, COALESCE(user_id, ''), username, action, target, ip_address, created_at
		FROM audit_logs
		ORDER BY created_at DESC
		LIMIT ?
	`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []AuditLog
	for rows.Next() {
		var a AuditLog
		var created string
		if err := rows.Scan(&a.LogID, &a.UserID, &a.Username, &a.Action, &a.Target, &a.IPAddress, &created); err != nil {
			return nil, err
		}
		a.CreatedAt, _ = time.Parse(time.RFC3339Nano, created)
		out = append(out, a)
	}
	return out, rows.Err()
}

func (s *Store) GetUserTOTP(ctx context.Context, userID string) (UserTOTP, error) {
	var t UserTOTP
	var enabled int
	var created string
	err := s.sql.QueryRowContext(ctx,
		`SELECT user_id, secret, enabled, created_at FROM user_totp WHERE user_id = ?`,
		userID,
	).Scan(&t.UserID, &t.Secret, &enabled, &created)
	if errors.Is(err, sql.ErrNoRows) {
		return UserTOTP{}, ErrNotFound
	}
	if err != nil {
		return UserTOTP{}, err
	}
	t.Enabled = enabled == 1
	t.CreatedAt, _ = time.Parse(time.RFC3339Nano, created)
	return t, nil
}

func (s *Store) SaveUserTOTPSecret(ctx context.Context, userID, secret string) error {
	_, err := s.sql.ExecContext(ctx, `
		INSERT INTO user_totp (user_id, secret, enabled, created_at)
		VALUES (?, ?, 0, ?)
		ON CONFLICT(user_id) DO UPDATE SET secret = excluded.secret, enabled = 0, created_at = excluded.created_at
	`, userID, secret, nowRFC3339())
	return err
}

func (s *Store) SetUserTOTPEnabled(ctx context.Context, userID string, enabled bool) error {
	val := 0
	if enabled {
		val = 1
	}
	_, err := s.sql.ExecContext(ctx, `UPDATE user_totp SET enabled = ? WHERE user_id = ?`, val, userID)
	return err
}

func (s *Store) DeleteUserTOTP(ctx context.Context, userID string) error {
	_, err := s.sql.ExecContext(ctx, `DELETE FROM user_totp WHERE user_id = ?`, userID)
	return err
}

func (s *Store) SetShareMaxDownloads(ctx context.Context, shareID string, maxDownloads int64) error {
	if maxDownloads < 0 {
		maxDownloads = 0
	}
	_, err := s.sql.ExecContext(ctx, `UPDATE share_links SET max_downloads = ? WHERE share_id = ?`, maxDownloads, shareID)
	return err
}

func (s *Store) GetShareMaxDownloads(ctx context.Context, shareID string) (int64, error) {
	var n int64
	err := s.sql.QueryRowContext(ctx, `SELECT max_downloads FROM share_links WHERE share_id = ?`, shareID).Scan(&n)
	return n, err
}

func (s *Store) GetShareDownloadCounts(ctx context.Context, userID string) (map[string]int64, error) {
	rows, err := s.sql.QueryContext(ctx, `SELECT share_id, max_downloads FROM share_links WHERE created_by = ?`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make(map[string]int64)
	for rows.Next() {
		var id string
		var n int64
		if err := rows.Scan(&id, &n); err == nil {
			out[id] = n
		}
	}
	return out, rows.Err()
}

func (s *Store) StarFile(ctx context.Context, userID, fileID string) error {
	_, err := s.sql.ExecContext(ctx, `
		INSERT INTO file_stars (user_id, file_id, created_at)
		VALUES (?, ?, ?)
		ON CONFLICT(user_id, file_id) DO NOTHING
	`, userID, fileID, nowRFC3339())
	return err
}

func (s *Store) UnstarFile(ctx context.Context, userID, fileID string) error {
	_, err := s.sql.ExecContext(ctx, `DELETE FROM file_stars WHERE user_id = ? AND file_id = ?`, userID, fileID)
	return err
}

func (s *Store) ListStarredFileIDs(ctx context.Context, userID string) ([]string, error) {
	rows, err := s.sql.QueryContext(ctx, `
		SELECT s.file_id
		FROM file_stars s
		JOIN files f ON f.file_id = s.file_id
		WHERE s.user_id = ? AND f.is_deleted = 0
		ORDER BY s.created_at DESC
	`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err == nil {
			out = append(out, id)
		}
	}
	return out, rows.Err()
}

func (s *Store) GetLatestOriginByFileID(ctx context.Context, fileID string) (origin string, at time.Time) {
	var created string
	if err := s.sql.QueryRowContext(ctx,
		`SELECT origin_client_id, created_at FROM change_log WHERE file_id = ? ORDER BY seq DESC LIMIT 1`,
		fileID,
	).Scan(&origin, &created); err == nil {
		at, _ = time.Parse(time.RFC3339Nano, created)
	}
	return
}

func (s *Store) GetLatestOriginByPrefix(ctx context.Context, folderPrefix string) (origin string, at time.Time) {
	var created string
	if err := s.sql.QueryRowContext(ctx,
		`SELECT origin_client_id, created_at FROM change_log WHERE rel_path LIKE ? ORDER BY seq DESC LIMIT 1`,
		folderPrefix+"/%",
	).Scan(&origin, &created); err == nil {
		at, _ = time.Parse(time.RFC3339Nano, created)
	}
	return
}

type ReceivedShare struct {
	ShareID       string     `json:"share_id"`
	Name          string     `json:"name"`
	IsFolder      bool       `json:"is_folder"`
	Permission    string     `json:"permission"`
	OwnerUsername string     `json:"owner_username"`
	SharePath     string     `json:"share_path"`
	HasPassword   bool       `json:"has_password"`
	ExpiresAt     *time.Time `json:"expires_at,omitempty"`
	SavedAt       time.Time  `json:"saved_at"`
}

func (s *Store) SaveSharedWithMe(ctx context.Context, userID, shareID string) error {
	_, err := s.sql.ExecContext(ctx, `
		INSERT INTO saved_shares (user_id, share_id, saved_at)
		VALUES (?, ?, ?)
		ON CONFLICT(user_id, share_id) DO UPDATE SET saved_at = excluded.saved_at
	`, userID, shareID, nowRFC3339())
	return err
}

func (s *Store) RemoveSharedWithMe(ctx context.Context, userID, shareID string) error {
	_, err := s.sql.ExecContext(ctx,
		`DELETE FROM saved_shares WHERE user_id = ? AND share_id = ?`,
		userID, shareID,
	)
	return err
}

func (s *Store) ListSharedWithMe(ctx context.Context, userID string) ([]ReceivedShare, error) {
	rows, err := s.sql.QueryContext(ctx, `
		SELECT sl.share_id, sl.folder_path, f.rel_path, sl.permission, u.username,
			sl.share_path, sl.password_hash, sl.expires_at, sl.download_count,
			sl.max_downloads, ss.saved_at
		FROM saved_shares ss
		JOIN share_links sl ON sl.share_id = ss.share_id
		JOIN users u ON u.user_id = sl.created_by
		LEFT JOIN files f ON f.file_id = sl.file_id
		WHERE ss.user_id = ?
			AND sl.revoked_at IS NULL
			AND (sl.folder_path IS NOT NULL AND sl.folder_path != '' OR f.is_deleted = 0)
		ORDER BY ss.saved_at DESC
	`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	now := time.Now().UTC()
	var out []ReceivedShare
	for rows.Next() {
		var item ReceivedShare
		var folderPath, relPath, pwHash, expires sql.NullString
		var downloadCount, maxDownloads int64
		var saved string
		if err := rows.Scan(
			&item.ShareID, &folderPath, &relPath, &item.Permission, &item.OwnerUsername,
			&item.SharePath, &pwHash, &expires, &downloadCount, &maxDownloads, &saved,
		); err != nil {
			return nil, err
		}
		if expires.Valid && expires.String != "" {
			if t, pErr := time.Parse(time.RFC3339Nano, expires.String); pErr == nil {
				if now.After(t) {
					continue
				}
				item.ExpiresAt = &t
			}
		}
		if maxDownloads > 0 && downloadCount >= maxDownloads {
			continue
		}
		if folderPath.Valid && folderPath.String != "" {
			item.IsFolder = true
			item.Name = folderPath.String
		} else if relPath.Valid {
			item.Name = relPath.String
		}
		if idx := lastSlash(item.Name); idx >= 0 {
			item.Name = item.Name[idx+1:]
		}
		item.HasPassword = pwHash.Valid && pwHash.String != ""
		item.SavedAt, _ = time.Parse(time.RFC3339Nano, saved)
		out = append(out, item)
	}
	return out, rows.Err()
}

func lastSlash(p string) int {
	for i := len(p) - 1; i >= 0; i-- {
		if p[i] == '/' || p[i] == '\\' {
			return i
		}
	}
	return -1
}
