package db

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"

	"clouddrive/shared/contract"
	"clouddrive/shared/pathsanitize"
)

var (
	ErrNotFound        = errors.New("not found")
	ErrVersionConflict = errors.New("version conflict")
	ErrCaseCollision   = errors.New("case-insensitive path collision")
	ErrAlreadyExists   = errors.New("already exists")
)

type User struct {
	UserID       string
	Username     string
	PasswordHash string
	Role         string
	RootPrefix   string
	QuotaBytes   int64
	IsSuspended  bool
	CreatedAt    time.Time
}

type UserUsage struct {
	UserID      string
	Username    string
	Role        string
	RootPrefix  string
	QuotaBytes  int64
	IsSuspended bool
	FileCount  int64
	UsedBytes  int64
	CreatedAt  time.Time
}

type Device struct {
	ClientID     string
	UserID       string
	DeviceName   string
	APIKeyPrefix string
	APIKeyHash   string
	RevokedAt    *time.Time
	CreatedAt    time.Time
	LastSeenAt   *time.Time
}

type FileRecord struct {
	FileID       string
	RelPath      string
	RelPathLower string
	SizeBytes    int64
	SHA256Hash   string
	Version      int64
	IsDeleted    bool
	DeletedAt    *time.Time
	PurgeAfter   *time.Time
	UpdatedAt    time.Time
}

type UploadSession struct {
	UploadID       string
	ClientID       string
	RelPath        string
	ExpectedSize   int64
	ExpectedSHA256 string
	BaseVersion    int64
	ChunkSize      int64
	IdempotencyKey string
	Status         string
	ExpiresAt      time.Time
	CreatedAt      time.Time
	UpdatedAt      time.Time
}

type UpsertResult struct {
	File FileRecord
	Seq  int64
}

func (s *Store) CreateUser(ctx context.Context, username, passwordHash string) (User, error) {
	var total int
	_ = s.sql.QueryRowContext(ctx, `SELECT COUNT(*) FROM users`).Scan(&total)
	role := "user"
	rootPrefix := "users/" + username
	if total == 0 {
		role = "superadmin"
		rootPrefix = ""
	}
	return s.CreateUserWithOptions(ctx, username, passwordHash, role, rootPrefix, 0)
}

func (s *Store) CreateUserWithOptions(ctx context.Context, username, passwordHash, role, rootPrefix string, quotaBytes int64) (User, error) {
	if role != "superadmin" && role != "user" {
		role = "user"
	}
	if quotaBytes < 0 {
		quotaBytes = 0
	}
	now := time.Now().UTC()
	u := User{
		UserID:       newID("u"),
		Username:     username,
		PasswordHash: passwordHash,
		Role:         role,
		RootPrefix:   rootPrefix,
		QuotaBytes:   quotaBytes,
		CreatedAt:    now,
	}
	_, err := s.sql.ExecContext(ctx,
		`INSERT INTO users (user_id, username, password_hash, role, root_prefix, quota_bytes, created_at) VALUES (?, ?, ?, ?, ?, ?, ?)`,
		u.UserID, u.Username, u.PasswordHash, u.Role, u.RootPrefix, u.QuotaBytes, now.Format(time.RFC3339Nano),
	)
	if err != nil {
		return User{}, err
	}
	return u, nil
}

func (s *Store) GetUserByUsername(ctx context.Context, username string) (User, error) {
	var u User
	var created string
	var suspended int
	err := s.sql.QueryRowContext(ctx,
		`SELECT user_id, username, password_hash, role, root_prefix, quota_bytes, is_suspended, created_at FROM users WHERE username = ?`,
		username,
	).Scan(&u.UserID, &u.Username, &u.PasswordHash, &u.Role, &u.RootPrefix, &u.QuotaBytes, &suspended, &created)
	if errors.Is(err, sql.ErrNoRows) {
		return User{}, ErrNotFound
	}
	if err != nil {
		return User{}, err
	}
	u.IsSuspended = suspended != 0
	u.CreatedAt, _ = time.Parse(time.RFC3339Nano, created)
	return u, nil
}

func (s *Store) GetUserByID(ctx context.Context, userID string) (User, error) {
	var u User
	var created string
	var suspended int
	err := s.sql.QueryRowContext(ctx,
		`SELECT user_id, username, password_hash, role, root_prefix, quota_bytes, is_suspended, created_at FROM users WHERE user_id = ?`,
		userID,
	).Scan(&u.UserID, &u.Username, &u.PasswordHash, &u.Role, &u.RootPrefix, &u.QuotaBytes, &suspended, &created)
	if errors.Is(err, sql.ErrNoRows) {
		return User{}, ErrNotFound
	}
	if err != nil {
		return User{}, err
	}
	u.IsSuspended = suspended != 0
	u.CreatedAt, _ = time.Parse(time.RFC3339Nano, created)
	return u, nil
}

func (s *Store) CountSuperAdmins(ctx context.Context) (int, error) {
	var n int
	err := s.sql.QueryRowContext(ctx, `SELECT COUNT(*) FROM users WHERE role = 'superadmin'`).Scan(&n)
	return n, err
}

func (s *Store) GetPrefixUsageBytes(ctx context.Context, rootPrefix string) (fileCount int64, usedBytes int64, err error) {
	if rootPrefix == "" {
		err = s.sql.QueryRowContext(ctx, `
			SELECT COUNT(*), COALESCE(SUM(size_bytes), 0)
			FROM files
			WHERE is_deleted = 0 AND rel_path NOT LIKE 'users/%'
		`).Scan(&fileCount, &usedBytes)
		return
	}
	like := rootPrefix + "/%"
	err = s.sql.QueryRowContext(ctx, `
		SELECT COUNT(*), COALESCE(SUM(size_bytes), 0)
		FROM files
		WHERE is_deleted = 0 AND rel_path LIKE ?
	`, like).Scan(&fileCount, &usedBytes)
	return
}

func (s *Store) ListUsersWithUsage(ctx context.Context) ([]UserUsage, error) {
	rows, err := s.sql.QueryContext(ctx, `
		SELECT user_id, username, role, root_prefix, quota_bytes, is_suspended, created_at
		FROM users
		ORDER BY created_at ASC
	`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []UserUsage
	for rows.Next() {
		var u UserUsage
		var created string
		var suspended int
		if err := rows.Scan(&u.UserID, &u.Username, &u.Role, &u.RootPrefix, &u.QuotaBytes, &suspended, &created); err != nil {
			return nil, err
		}
		u.IsSuspended = suspended != 0
		u.CreatedAt, _ = time.Parse(time.RFC3339Nano, created)
		out = append(out, u)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	for i := range out {
		count, used, err := s.GetPrefixUsageBytes(ctx, out[i].RootPrefix)
		if err == nil {
			out[i].FileCount = count
			out[i].UsedBytes = used
		}
	}
	return out, nil
}

func (s *Store) UpdateUserPassword(ctx context.Context, userID, passwordHash string) error {
	res, err := s.sql.ExecContext(ctx,
		`UPDATE users SET password_hash = ? WHERE user_id = ?`,
		passwordHash, userID,
	)
	if err != nil {
		return err
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return ErrNotFound
	}
	return nil
}

func (s *Store) UpdateUsername(ctx context.Context, userID, newUsername string) error {
	res, err := s.sql.ExecContext(ctx,
		`UPDATE users SET username = ? WHERE user_id = ?`,
		newUsername, userID,
	)
	if err != nil {
		return err
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return ErrNotFound
	}
	return nil
}

func (s *Store) UpdateUserQuota(ctx context.Context, userID string, quotaBytes int64) error {
	if quotaBytes < 0 {
		quotaBytes = 0
	}
	res, err := s.sql.ExecContext(ctx,
		`UPDATE users SET quota_bytes = ? WHERE user_id = ?`,
		quotaBytes, userID,
	)
	if err != nil {
		return err
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return ErrNotFound
	}
	return nil
}

func (s *Store) RevokeAllUserDevices(ctx context.Context, userID string) error {
	_, err := s.sql.ExecContext(ctx,
		`UPDATE devices SET revoked_at = ? WHERE user_id = ? AND revoked_at IS NULL`,
		nowRFC3339(), userID,
	)
	return err
}

func (s *Store) RevokeOtherUserDevices(ctx context.Context, userID, keepClientID string) error {
	_, err := s.sql.ExecContext(ctx,
		`UPDATE devices SET revoked_at = ? WHERE user_id = ? AND client_id != ? AND revoked_at IS NULL`,
		nowRFC3339(), userID, keepClientID,
	)
	return err
}

func (s *Store) DeleteUser(ctx context.Context, userID string) error {
	res, err := s.sql.ExecContext(ctx, `DELETE FROM users WHERE user_id = ?`, userID)
	if err != nil {
		return err
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return ErrNotFound
	}
	return nil
}

func (s *Store) SoftDeleteFilesByPrefix(ctx context.Context, rootPrefix string, retentionDays int, originClientID string) ([]FileRecord, error) {
	if rootPrefix == "" {
		return nil, errors.New("refusing to bulk delete empty prefix")
	}
	like := rootPrefix + "/%"
	rows, err := s.sql.QueryContext(ctx, `
		SELECT file_id, rel_path, rel_path_lower, size_bytes, sha256_hash, version, is_deleted, deleted_at, purge_after, updated_at
		FROM files
		WHERE is_deleted = 0 AND rel_path LIKE ?
	`, like)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var targets []FileRecord
	for rows.Next() {
		var f FileRecord
		var isDel int
		var deletedAt, purgeAfter sql.NullString
		var updated string
		if err := rows.Scan(&f.FileID, &f.RelPath, &f.RelPathLower, &f.SizeBytes, &f.SHA256Hash, &f.Version, &isDel, &deletedAt, &purgeAfter, &updated); err != nil {
			return nil, err
		}
		targets = append(targets, f)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}

	var deleted []FileRecord
	for _, f := range targets {
		res, err := s.SoftDeleteFileTx(ctx, f.FileID, f.Version, retentionDays, originClientID)
		if err == nil {
			deleted = append(deleted, res.File)
		}
	}
	return deleted, nil
}

func (s *Store) UpsertDevice(ctx context.Context, d Device) error {
	now := time.Now().UTC().Format(time.RFC3339Nano)
	_, err := s.sql.ExecContext(ctx, `
		INSERT INTO devices (client_id, user_id, device_name, api_key_prefix, api_key_hash, revoked_at, created_at, last_seen_at)
		VALUES (?, ?, ?, ?, ?, NULL, ?, ?)
		ON CONFLICT(client_id) DO UPDATE SET
			user_id = excluded.user_id,
			device_name = excluded.device_name,
			api_key_prefix = excluded.api_key_prefix,
			api_key_hash = excluded.api_key_hash,
			revoked_at = NULL,
			last_seen_at = excluded.last_seen_at
	`, d.ClientID, d.UserID, d.DeviceName, d.APIKeyPrefix, d.APIKeyHash, now, now)
	return err
}

func (s *Store) GetDeviceOwnerID(ctx context.Context, clientID string) (string, error) {
	var userID string
	err := s.sql.QueryRowContext(ctx, `SELECT user_id FROM devices WHERE client_id = ?`, clientID).Scan(&userID)
	if errors.Is(err, sql.ErrNoRows) {
		return "", ErrNotFound
	}
	return userID, err
}

func (s *Store) GetActiveDeviceByKeyHash(ctx context.Context, keyHash string) (Device, error) {
	var d Device
	var created string
	var revoked, lastSeen sql.NullString
	err := s.sql.QueryRowContext(ctx, `
		SELECT client_id, user_id, device_name, api_key_prefix, api_key_hash, revoked_at, created_at, last_seen_at
		FROM devices
		WHERE api_key_hash = ? AND revoked_at IS NULL
	`, keyHash).Scan(&d.ClientID, &d.UserID, &d.DeviceName, &d.APIKeyPrefix, &d.APIKeyHash, &revoked, &created, &lastSeen)
	if errors.Is(err, sql.ErrNoRows) {
		return Device{}, ErrNotFound
	}
	if err != nil {
		return Device{}, err
	}
	d.CreatedAt, _ = time.Parse(time.RFC3339Nano, created)
	if lastSeen.Valid {
		t, _ := time.Parse(time.RFC3339Nano, lastSeen.String)
		d.LastSeenAt = &t
	}
	return d, nil
}

func (s *Store) TouchDeviceLastSeen(ctx context.Context, clientID string) error {
	_, err := s.sql.ExecContext(ctx,
		`UPDATE devices SET last_seen_at = ? WHERE client_id = ?`,
		nowRFC3339(), clientID,
	)
	return err
}

func (s *Store) RevokeDevice(ctx context.Context, clientID, userID string) error {
	res, err := s.sql.ExecContext(ctx,
		`UPDATE devices SET revoked_at = ? WHERE client_id = ? AND user_id = ? AND revoked_at IS NULL`,
		nowRFC3339(), clientID, userID,
	)
	if err != nil {
		return err
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return ErrNotFound
	}
	return nil
}

func (s *Store) GetActiveFileByPath(ctx context.Context, relPath string) (FileRecord, error) {
	return s.scanFileRow(s.sql.QueryRowContext(ctx, `
		SELECT file_id, rel_path, rel_path_lower, size_bytes, sha256_hash, version, is_deleted, deleted_at, purge_after, updated_at
		FROM files
		WHERE rel_path = ? AND is_deleted = 0
	`, relPath))
}

func (s *Store) GetFileByID(ctx context.Context, fileID string) (FileRecord, error) {
	return s.scanFileRow(s.sql.QueryRowContext(ctx, `
		SELECT file_id, rel_path, rel_path_lower, size_bytes, sha256_hash, version, is_deleted, deleted_at, purge_after, updated_at
		FROM files
		WHERE file_id = ?
	`, fileID))
}

func (s *Store) GetActiveFileBySHA256(ctx context.Context, sha256Hex string) (FileRecord, error) {
	return s.scanFileRow(s.sql.QueryRowContext(ctx, `
		SELECT file_id, rel_path, rel_path_lower, size_bytes, sha256_hash, version, is_deleted, deleted_at, purge_after, updated_at
		FROM files
		WHERE sha256_hash = ? AND is_deleted = 0
		LIMIT 1
	`, sha256Hex))
}

func (s *Store) CheckCaseCollision(ctx context.Context, relPath, excludeFileID string) error {
	lower := pathsanitize.LowerKey(relPath)
	var existingID, existingPath string
	err := s.sql.QueryRowContext(ctx, `
		SELECT file_id, rel_path FROM files
		WHERE rel_path_lower = ? AND is_deleted = 0
		LIMIT 1
	`, lower).Scan(&existingID, &existingPath)
	if errors.Is(err, sql.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	if existingID != excludeFileID && existingPath != relPath {
		return fmt.Errorf("%w: %q conflicts with %q", ErrCaseCollision, relPath, existingPath)
	}
	return nil
}

// UpsertFileTx inserts or updates a file with optimistic concurrency checking
// on baseVersion and appends a monotonic change_log entry in the same tx.
func (s *Store) UpsertFileTx(ctx context.Context, relPath string, sizeBytes int64, sha256Hex string, baseVersion int64, originClientID string) (UpsertResult, error) {
	tx, err := s.sql.BeginTx(ctx, nil)
	if err != nil {
		return UpsertResult{}, err
	}
	defer func() { _ = tx.Rollback() }()

	lower := pathsanitize.LowerKey(relPath)
	var existing FileRecord
	var updatedStr string
	err = tx.QueryRowContext(ctx, `
		SELECT file_id, rel_path, rel_path_lower, size_bytes, sha256_hash, version, updated_at
		FROM files
		WHERE rel_path = ? AND is_deleted = 0
	`, relPath).Scan(&existing.FileID, &existing.RelPath, &existing.RelPathLower, &existing.SizeBytes, &existing.SHA256Hash, &existing.Version, &updatedStr)

	now := time.Now().UTC()
	nowStr := now.Format(time.RFC3339Nano)

	var out FileRecord
	switch {
	case errors.Is(err, sql.ErrNoRows):
		if baseVersion != 0 {
			return UpsertResult{}, fmt.Errorf("%w: expected base_version 0 for new file, got %d", ErrVersionConflict, baseVersion)
		}
		var collPath string
		collErr := tx.QueryRowContext(ctx, `SELECT rel_path FROM files WHERE rel_path_lower = ? AND is_deleted = 0 LIMIT 1`, lower).Scan(&collPath)
		if collErr == nil && collPath != relPath {
			return UpsertResult{}, fmt.Errorf("%w: %q conflicts with %q", ErrCaseCollision, relPath, collPath)
		}
		if collErr != nil && !errors.Is(collErr, sql.ErrNoRows) {
			return UpsertResult{}, collErr
		}

		out = FileRecord{
			FileID:       newID("f"),
			RelPath:      relPath,
			RelPathLower: lower,
			SizeBytes:    sizeBytes,
			SHA256Hash:   sha256Hex,
			Version:      1,
			IsDeleted:    false,
			UpdatedAt:    now,
		}
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO files (file_id, rel_path, rel_path_lower, size_bytes, sha256_hash, version, is_deleted, updated_at)
			VALUES (?, ?, ?, ?, ?, ?, 0, ?)
		`, out.FileID, out.RelPath, out.RelPathLower, out.SizeBytes, out.SHA256Hash, out.Version, nowStr); err != nil {
			return UpsertResult{}, err
		}

	case err != nil:
		return UpsertResult{}, err

	default:
		if baseVersion != existing.Version {
			return UpsertResult{}, fmt.Errorf("%w: server version is %d, client base_version is %d", ErrVersionConflict, existing.Version, baseVersion)
		}
		out = FileRecord{
			FileID:       existing.FileID,
			RelPath:      relPath,
			RelPathLower: lower,
			SizeBytes:    sizeBytes,
			SHA256Hash:   sha256Hex,
			Version:      existing.Version + 1,
			IsDeleted:    false,
			UpdatedAt:    now,
		}
		if _, err := tx.ExecContext(ctx, `
			UPDATE files
			SET size_bytes = ?, sha256_hash = ?, version = ?, updated_at = ?
			WHERE file_id = ?
		`, out.SizeBytes, out.SHA256Hash, out.Version, nowStr, out.FileID); err != nil {
			return UpsertResult{}, err
		}
	}

	res, err := tx.ExecContext(ctx, `
		INSERT INTO change_log (file_id, event_type, rel_path, size_bytes, sha256_hash, version, origin_client_id, created_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?)
	`, out.FileID, string(contract.EventUpsert), out.RelPath, out.SizeBytes, out.SHA256Hash, out.Version, originClientID, nowStr)
	if err != nil {
		return UpsertResult{}, err
	}
	seq, err := res.LastInsertId()
	if err != nil {
		return UpsertResult{}, err
	}

	if err := tx.Commit(); err != nil {
		return UpsertResult{}, err
	}
	return UpsertResult{File: out, Seq: seq}, nil
}

func (s *Store) RenameFileTx(ctx context.Context, fileID, newRelPath string, baseVersion int64, originClientID string) (UpsertResult, error) {
	tx, err := s.sql.BeginTx(ctx, nil)
	if err != nil {
		return UpsertResult{}, err
	}
	defer func() { _ = tx.Rollback() }()

	var f FileRecord
	var updatedStr string
	err = tx.QueryRowContext(ctx, `
		SELECT file_id, rel_path, rel_path_lower, size_bytes, sha256_hash, version, is_deleted, updated_at
		FROM files
		WHERE file_id = ? AND is_deleted = 0
	`, fileID).Scan(&f.FileID, &f.RelPath, &f.RelPathLower, &f.SizeBytes, &f.SHA256Hash, &f.Version, &f.IsDeleted, &updatedStr)
	if errors.Is(err, sql.ErrNoRows) {
		return UpsertResult{}, ErrNotFound
	}
	if err != nil {
		return UpsertResult{}, err
	}
	if f.Version != baseVersion {
		return UpsertResult{}, fmt.Errorf("%w: server version is %d, client base_version is %d", ErrVersionConflict, f.Version, baseVersion)
	}

	newLower := pathsanitize.LowerKey(newRelPath)
	var conflictID, conflictPath string
	collErr := tx.QueryRowContext(ctx, `
		SELECT file_id, rel_path FROM files
		WHERE rel_path_lower = ? AND is_deleted = 0 AND file_id != ?
		LIMIT 1
	`, newLower, fileID).Scan(&conflictID, &conflictPath)
	if collErr == nil {
		if conflictPath == newRelPath {
			return UpsertResult{}, ErrAlreadyExists
		}
		return UpsertResult{}, fmt.Errorf("%w: %q conflicts with %q", ErrCaseCollision, newRelPath, conflictPath)
	}
	if !errors.Is(collErr, sql.ErrNoRows) {
		return UpsertResult{}, collErr
	}

	now := time.Now().UTC()
	nowStr := now.Format(time.RFC3339Nano)
	f.RelPath = newRelPath
	f.RelPathLower = newLower
	f.Version++
	f.UpdatedAt = now

	if _, err := tx.ExecContext(ctx, `
		UPDATE files SET rel_path = ?, rel_path_lower = ?, version = ?, updated_at = ?
		WHERE file_id = ?
	`, f.RelPath, f.RelPathLower, f.Version, nowStr, f.FileID); err != nil {
		return UpsertResult{}, err
	}

	res, err := tx.ExecContext(ctx, `
		INSERT INTO change_log (file_id, event_type, rel_path, size_bytes, sha256_hash, version, origin_client_id, created_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?)
	`, f.FileID, string(contract.EventRename), f.RelPath, f.SizeBytes, f.SHA256Hash, f.Version, originClientID, nowStr)
	if err != nil {
		return UpsertResult{}, err
	}
	seq, err := res.LastInsertId()
	if err != nil {
		return UpsertResult{}, err
	}

	if err := tx.Commit(); err != nil {
		return UpsertResult{}, err
	}
	return UpsertResult{File: f, Seq: seq}, nil
}

func (s *Store) SoftDeleteFileTx(ctx context.Context, fileID string, baseVersion int64, retentionDays int, originClientID string) (UpsertResult, error) {
	tx, err := s.sql.BeginTx(ctx, nil)
	if err != nil {
		return UpsertResult{}, err
	}
	defer func() { _ = tx.Rollback() }()

	var f FileRecord
	var updatedStr string
	err = tx.QueryRowContext(ctx, `
		SELECT file_id, rel_path, rel_path_lower, size_bytes, sha256_hash, version, updated_at
		FROM files
		WHERE file_id = ? AND is_deleted = 0
	`, fileID).Scan(&f.FileID, &f.RelPath, &f.RelPathLower, &f.SizeBytes, &f.SHA256Hash, &f.Version, &updatedStr)
	if errors.Is(err, sql.ErrNoRows) {
		return UpsertResult{}, ErrNotFound
	}
	if err != nil {
		return UpsertResult{}, err
	}
	if baseVersion > 0 && f.Version != baseVersion {
		return UpsertResult{}, fmt.Errorf("%w: server version is %d, client base_version is %d", ErrVersionConflict, f.Version, baseVersion)
	}

	now := time.Now().UTC()
	purge := now.Add(time.Duration(retentionDays) * 24 * time.Hour)
	nowStr := now.Format(time.RFC3339Nano)
	purgeStr := purge.Format(time.RFC3339Nano)
	f.Version++
	f.IsDeleted = true
	f.DeletedAt = &now
	f.PurgeAfter = &purge
	f.UpdatedAt = now

	if _, err := tx.ExecContext(ctx, `
		UPDATE files SET is_deleted = 1, deleted_at = ?, purge_after = ?, version = ?, updated_at = ?
		WHERE file_id = ?
	`, nowStr, purgeStr, f.Version, nowStr, f.FileID); err != nil {
		return UpsertResult{}, err
	}

	if _, err := tx.ExecContext(ctx, `
		DELETE FROM saved_shares
		WHERE share_id IN (SELECT share_id FROM share_links WHERE file_id = ? AND revoked_at IS NULL)
	`, f.FileID); err != nil {
		return UpsertResult{}, err
	}
	if _, err := tx.ExecContext(ctx, `
		UPDATE share_links SET revoked_at = ?
		WHERE file_id = ? AND revoked_at IS NULL
	`, nowStr, f.FileID); err != nil {
		return UpsertResult{}, err
	}

	res, err := tx.ExecContext(ctx, `
		INSERT INTO change_log (file_id, event_type, rel_path, size_bytes, sha256_hash, version, origin_client_id, created_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?)
	`, f.FileID, string(contract.EventDelete), f.RelPath, f.SizeBytes, f.SHA256Hash, f.Version, originClientID, nowStr)
	if err != nil {
		return UpsertResult{}, err
	}
	seq, err := res.LastInsertId()
	if err != nil {
		return UpsertResult{}, err
	}

	if err := tx.Commit(); err != nil {
		return UpsertResult{}, err
	}
	return UpsertResult{File: f, Seq: seq}, nil
}

func (s *Store) RestoreFileTx(ctx context.Context, fileID, originClientID string) (UpsertResult, error) {
	tx, err := s.sql.BeginTx(ctx, nil)
	if err != nil {
		return UpsertResult{}, err
	}
	defer func() { _ = tx.Rollback() }()

	var f FileRecord
	var updatedStr string
	err = tx.QueryRowContext(ctx, `
		SELECT file_id, rel_path, rel_path_lower, size_bytes, sha256_hash, version, updated_at
		FROM files
		WHERE file_id = ? AND is_deleted = 1
	`, fileID).Scan(&f.FileID, &f.RelPath, &f.RelPathLower, &f.SizeBytes, &f.SHA256Hash, &f.Version, &updatedStr)
	if errors.Is(err, sql.ErrNoRows) {
		return UpsertResult{}, ErrNotFound
	}
	if err != nil {
		return UpsertResult{}, err
	}

	var collPath string
	collErr := tx.QueryRowContext(ctx, `SELECT rel_path FROM files WHERE rel_path_lower = ? AND is_deleted = 0 LIMIT 1`, f.RelPathLower).Scan(&collPath)
	if collErr == nil {
		if collPath == f.RelPath {
			return UpsertResult{}, ErrAlreadyExists
		}
		return UpsertResult{}, fmt.Errorf("%w: %q conflicts with %q", ErrCaseCollision, f.RelPath, collPath)
	}
	if !errors.Is(collErr, sql.ErrNoRows) {
		return UpsertResult{}, collErr
	}

	now := time.Now().UTC()
	nowStr := now.Format(time.RFC3339Nano)
	f.Version++
	f.IsDeleted = false
	f.DeletedAt = nil
	f.PurgeAfter = nil
	f.UpdatedAt = now

	if _, err := tx.ExecContext(ctx, `
		UPDATE files SET is_deleted = 0, deleted_at = NULL, purge_after = NULL, version = ?, updated_at = ?
		WHERE file_id = ?
	`, f.Version, nowStr, f.FileID); err != nil {
		return UpsertResult{}, err
	}

	res, err := tx.ExecContext(ctx, `
		INSERT INTO change_log (file_id, event_type, rel_path, size_bytes, sha256_hash, version, origin_client_id, created_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?)
	`, f.FileID, string(contract.EventUpsert), f.RelPath, f.SizeBytes, f.SHA256Hash, f.Version, originClientID, nowStr)
	if err != nil {
		return UpsertResult{}, err
	}
	seq, err := res.LastInsertId()
	if err != nil {
		return UpsertResult{}, err
	}

	if err := tx.Commit(); err != nil {
		return UpsertResult{}, err
	}
	return UpsertResult{File: f, Seq: seq}, nil
}

type ShareLink struct {
	ShareID       string     `json:"share_id"`
	FileID        string     `json:"file_id,omitempty"`
	FolderPath    string     `json:"folder_path,omitempty"`
	IsFolder      bool       `json:"is_folder"`
	AllowUpload   bool       `json:"allow_upload"`
	Permission    string     `json:"permission"` // "viewer" | "editor"
	SharePath     string     `json:"share_path"`
	RelPath       string     `json:"rel_path"`
	SizeBytes     int64      `json:"size_bytes"`
	CreatedBy     string     `json:"created_by"`
	TokenPrefix   string     `json:"token_prefix"`
	TokenHash     string     `json:"-"`
	PasswordHash  string     `json:"-"`
	HasPassword   bool       `json:"has_password"`
	ExpiresAt     *time.Time `json:"expires_at,omitempty"`
	DownloadCount int64      `json:"download_count"`
	RevokedAt     *time.Time `json:"revoked_at,omitempty"`
	CreatedAt     time.Time  `json:"created_at"`
}

func (s *Store) ListActiveFiles(ctx context.Context) ([]FileRecord, error) {
	rows, err := s.sql.QueryContext(ctx, `
		SELECT file_id, rel_path, rel_path_lower, size_bytes, sha256_hash, version, is_deleted, deleted_at, purge_after, updated_at
		FROM files
		WHERE is_deleted = 0
		ORDER BY rel_path ASC
	`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return scanFileRows(rows)
}

func (s *Store) ListDeletedFiles(ctx context.Context) ([]FileRecord, error) {
	rows, err := s.sql.QueryContext(ctx, `
		SELECT file_id, rel_path, rel_path_lower, size_bytes, sha256_hash, version, is_deleted, deleted_at, purge_after, updated_at
		FROM files
		WHERE is_deleted = 1
		ORDER BY deleted_at DESC
	`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return scanFileRows(rows)
}

func (s *Store) PurgeFileTx(ctx context.Context, fileID string) (FileRecord, error) {
	f, err := s.GetFileByID(ctx, fileID)
	if err != nil {
		return FileRecord{}, err
	}
	if !f.IsDeleted {
		return FileRecord{}, fmt.Errorf("%w: file must be in trash before purging", ErrVersionConflict)
	}
	if _, err := s.sql.ExecContext(ctx, `DELETE FROM files WHERE file_id = ?`, fileID); err != nil {
		return FileRecord{}, err
	}
	return f, nil
}

func (s *Store) CreateShareLink(ctx context.Context, sh ShareLink) (ShareLink, error) {
	now := time.Now().UTC()
	if sh.ShareID == "" {
		sh.ShareID = newID("sh")
	}
	sh.CreatedAt = now
	sh.HasPassword = sh.PasswordHash != ""
	sh.IsFolder = sh.FolderPath != ""

	var fileID, folderPath, pwHash, expires sql.NullString
	if sh.FileID != "" {
		fileID = sql.NullString{String: sh.FileID, Valid: true}
	}
	if sh.FolderPath != "" {
		folderPath = sql.NullString{String: sh.FolderPath, Valid: true}
	}
	if sh.PasswordHash != "" {
		pwHash = sql.NullString{String: sh.PasswordHash, Valid: true}
	}
	if sh.ExpiresAt != nil {
		expires = sql.NullString{String: sh.ExpiresAt.UTC().Format(time.RFC3339Nano), Valid: true}
	}

	if sh.Permission != "editor" {
		sh.Permission = "viewer"
	}
	allowUpload := 0
	if sh.IsFolder && (sh.AllowUpload || sh.Permission == "editor") {
		allowUpload = 1
		sh.AllowUpload = true
		sh.Permission = "editor"
	} else {
		sh.AllowUpload = false
	}

	_, err := s.sql.ExecContext(ctx, `
		INSERT INTO share_links (
			share_id, file_id, folder_path, created_by, token_prefix, token_hash,
			password_hash, expires_at, download_count, revoked_at, created_at, allow_upload,
			permission, share_path
		) VALUES (?, ?, ?, ?, ?, ?, ?, ?, 0, NULL, ?, ?, ?, ?)
	`, sh.ShareID, fileID, folderPath, sh.CreatedBy, sh.TokenPrefix, sh.TokenHash, pwHash, expires, now.Format(time.RFC3339Nano), allowUpload, sh.Permission, sh.SharePath)
	if err != nil {
		return ShareLink{}, err
	}
	return sh, nil
}

func (s *Store) GetActiveShareByTokenHash(ctx context.Context, tokenHash string) (ShareLink, error) {
	var sh ShareLink
	var fileID, folderPath, relPath, pwHash, expires, revoked sql.NullString
	var sizeBytes, allowUploadInt sql.NullInt64
	var isDeleted sql.NullInt64
	var created string
	err := s.sql.QueryRowContext(ctx, `
		SELECT sl.share_id, sl.file_id, sl.folder_path, f.rel_path, f.size_bytes, f.is_deleted,
			sl.created_by, sl.token_prefix, sl.token_hash, sl.password_hash, sl.expires_at,
			sl.download_count, sl.revoked_at, sl.created_at, sl.allow_upload, sl.permission, sl.share_path
		FROM share_links sl
		LEFT JOIN files f ON f.file_id = sl.file_id
		WHERE sl.token_hash = ? AND sl.revoked_at IS NULL
	`, tokenHash).Scan(
		&sh.ShareID, &fileID, &folderPath, &relPath, &sizeBytes, &isDeleted,
		&sh.CreatedBy, &sh.TokenPrefix, &sh.TokenHash, &pwHash, &expires,
		&sh.DownloadCount, &revoked, &created, &allowUploadInt, &sh.Permission, &sh.SharePath,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return ShareLink{}, ErrNotFound
	}
	if err != nil {
		return ShareLink{}, err
	}
	sh.AllowUpload = allowUploadInt.Valid && allowUploadInt.Int64 == 1
	if sh.Permission == "" {
		sh.Permission = "viewer"
	}
	if fileID.Valid {
		if isDeleted.Valid && isDeleted.Int64 == 1 {
			return ShareLink{}, ErrNotFound
		}
		sh.FileID = fileID.String
		sh.RelPath = relPath.String
		sh.SizeBytes = sizeBytes.Int64
	} else if folderPath.Valid {
		sh.IsFolder = true
		sh.FolderPath = folderPath.String
		sh.RelPath = folderPath.String
	}
	if pwHash.Valid && pwHash.String != "" {
		sh.PasswordHash = pwHash.String
		sh.HasPassword = true
	}
	if expires.Valid {
		t, _ := time.Parse(time.RFC3339Nano, expires.String)
		sh.ExpiresAt = &t
		if time.Now().UTC().After(t) {
			return ShareLink{}, ErrNotFound
		}
	}
	sh.CreatedAt, _ = time.Parse(time.RFC3339Nano, created)
	return sh, nil
}

func (s *Store) ListShareLinks(ctx context.Context, userID string) ([]ShareLink, error) {
	rows, err := s.sql.QueryContext(ctx, `
		SELECT sl.share_id, sl.file_id, sl.folder_path, f.rel_path, f.size_bytes, f.is_deleted,
			sl.created_by, sl.token_prefix, sl.token_hash, sl.password_hash, sl.expires_at,
			sl.download_count, sl.revoked_at, sl.created_at, sl.allow_upload, sl.permission, sl.share_path
		FROM share_links sl
		LEFT JOIN files f ON f.file_id = sl.file_id
		WHERE sl.created_by = ? AND sl.revoked_at IS NULL
			AND (sl.file_id IS NULL OR (f.file_id IS NOT NULL AND f.is_deleted = 0))
		ORDER BY sl.created_at DESC
	`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := make([]ShareLink, 0)
	now := time.Now().UTC()
	for rows.Next() {
		var sh ShareLink
		var fileID, folderPath, relPath, pwHash, expires, revoked sql.NullString
		var sizeBytes, isDeleted, allowUploadInt sql.NullInt64
		var created string
		if err := rows.Scan(
			&sh.ShareID, &fileID, &folderPath, &relPath, &sizeBytes, &isDeleted,
			&sh.CreatedBy, &sh.TokenPrefix, &sh.TokenHash, &pwHash, &expires,
			&sh.DownloadCount, &revoked, &created, &allowUploadInt, &sh.Permission, &sh.SharePath,
		); err != nil {
			return nil, err
		}
		sh.AllowUpload = allowUploadInt.Valid && allowUploadInt.Int64 == 1
		if sh.Permission == "" {
			sh.Permission = "viewer"
		}
		if fileID.Valid {
			if isDeleted.Valid && isDeleted.Int64 == 1 {
				continue
			}
			sh.FileID = fileID.String
			sh.RelPath = relPath.String
			sh.SizeBytes = sizeBytes.Int64
		} else if folderPath.Valid {
			sh.IsFolder = true
			sh.FolderPath = folderPath.String
			sh.RelPath = folderPath.String
		}
		if pwHash.Valid && pwHash.String != "" {
			sh.HasPassword = true
		}
		if expires.Valid {
			t, _ := time.Parse(time.RFC3339Nano, expires.String)
			if now.After(t) {
				continue
			}
			sh.ExpiresAt = &t
		}
		sh.CreatedAt, _ = time.Parse(time.RFC3339Nano, created)
		out = append(out, sh)
	}
	return out, rows.Err()
}

func (s *Store) UpdateShareLink(ctx context.Context, shareID, userID, permission string, updatePassword bool, passwordHash string) error {
	if permission != "editor" {
		permission = "viewer"
	}
	allowUpload := 0
	if permission == "editor" {
		allowUpload = 1
	}

	var res sql.Result
	var err error
	if updatePassword {
		var pw sql.NullString
		if passwordHash != "" {
			pw = sql.NullString{String: passwordHash, Valid: true}
		}
		res, err = s.sql.ExecContext(ctx, `
			UPDATE share_links
			SET permission = ?, allow_upload = CASE WHEN folder_path IS NOT NULL THEN ? ELSE 0 END, password_hash = ?
			WHERE share_id = ? AND created_by = ? AND revoked_at IS NULL
		`, permission, allowUpload, pw, shareID, userID)
	} else {
		res, err = s.sql.ExecContext(ctx, `
			UPDATE share_links
			SET permission = ?, allow_upload = CASE WHEN folder_path IS NOT NULL THEN ? ELSE 0 END
			WHERE share_id = ? AND created_by = ? AND revoked_at IS NULL
		`, permission, allowUpload, shareID, userID)
	}
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}

func (s *Store) RevokeShareLink(ctx context.Context, shareID, userID string) error {
	res, err := s.sql.ExecContext(ctx,
		`UPDATE share_links SET revoked_at = ? WHERE share_id = ? AND created_by = ? AND revoked_at IS NULL`,
		nowRFC3339(), shareID, userID,
	)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}

func (s *Store) RevokeShareLinksByFolderPrefix(ctx context.Context, folderPath string) (int64, error) {
	clean := strings.Trim(strings.TrimSpace(folderPath), `/\`)
	if clean == "" {
		return 0, nil
	}
	prefix := clean + "/%"
	tx, err := s.sql.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	defer func() { _ = tx.Rollback() }()

	if _, err := tx.ExecContext(ctx, `
		DELETE FROM saved_shares
		WHERE share_id IN (
			SELECT share_id FROM share_links
			WHERE revoked_at IS NULL
				AND (folder_path = ? OR folder_path LIKE ? OR share_path = ? OR share_path LIKE ?)
		)
	`, clean, prefix, clean, prefix); err != nil {
		return 0, err
	}
	res, err := tx.ExecContext(ctx, `
		UPDATE share_links SET revoked_at = ?
		WHERE revoked_at IS NULL
			AND (folder_path = ? OR folder_path LIKE ? OR share_path = ? OR share_path LIKE ?)
	`, nowRFC3339(), clean, prefix, clean, prefix)
	if err != nil {
		return 0, err
	}
	n, _ := res.RowsAffected()
	if err := tx.Commit(); err != nil {
		return 0, err
	}
	return n, nil
}

func (s *Store) IncrementShareDownload(ctx context.Context, shareID string) {
	_, _ = s.sql.ExecContext(ctx,
		`UPDATE share_links SET download_count = download_count + 1 WHERE share_id = ?`,
		shareID,
	)
}

func scanFileRows(rows *sql.Rows) ([]FileRecord, error) {
	out := make([]FileRecord, 0)
	for rows.Next() {
		var f FileRecord
		var isDel int
		var deletedAt, purgeAfter sql.NullString
		var updated string
		if err := rows.Scan(&f.FileID, &f.RelPath, &f.RelPathLower, &f.SizeBytes, &f.SHA256Hash, &f.Version, &isDel, &deletedAt, &purgeAfter, &updated); err != nil {
			return nil, err
		}
		f.IsDeleted = isDel == 1
		if deletedAt.Valid {
			t, _ := time.Parse(time.RFC3339Nano, deletedAt.String)
			f.DeletedAt = &t
		}
		if purgeAfter.Valid {
			t, _ := time.Parse(time.RFC3339Nano, purgeAfter.String)
			f.PurgeAfter = &t
		}
		f.UpdatedAt, _ = time.Parse(time.RFC3339Nano, updated)
		out = append(out, f)
	}
	return out, rows.Err()
}

func (s *Store) ListManifest(ctx context.Context, cursor int64, limit int) (contract.ManifestResponse, error) {
	if limit <= 0 {
		limit = 200
	}
	if limit > 1000 {
		limit = 1000
	}

	rows, err := s.sql.QueryContext(ctx, `
		SELECT seq, file_id, event_type, rel_path, size_bytes, sha256_hash, version, origin_client_id, created_at
		FROM change_log
		WHERE seq > ?
		ORDER BY seq ASC
		LIMIT ?
	`, cursor, limit+1)
	if err != nil {
		return contract.ManifestResponse{}, err
	}
	defer rows.Close()

	events := make([]contract.ManifestEvent, 0)
	for rows.Next() {
		var ev contract.ManifestEvent
		var eventType, createdStr string
		if err := rows.Scan(&ev.Seq, &ev.FileID, &eventType, &ev.RelPath, &ev.SizeBytes, &ev.SHA256Hash, &ev.Version, &ev.OriginClientID, &createdStr); err != nil {
			return contract.ManifestResponse{}, err
		}
		ev.EventType = contract.EventType(eventType)
		ev.UpdatedAt, _ = time.Parse(time.RFC3339Nano, createdStr)
		events = append(events, ev)
	}
	if err := rows.Err(); err != nil {
		return contract.ManifestResponse{}, err
	}

	hasMore := len(events) > limit
	if hasMore {
		events = events[:limit]
	}
	nextCursor := cursor
	if len(events) > 0 {
		nextCursor = events[len(events)-1].Seq
	}
	return contract.ManifestResponse{
		Events:     events,
		NextCursor: nextCursor,
		HasMore:    hasMore,
	}, nil
}

func (s *Store) CreateUploadSession(ctx context.Context, u UploadSession) (UploadSession, error) {
	now := time.Now().UTC()
	if u.UploadID == "" {
		u.UploadID = newID("up")
	}
	if u.Status == "" {
		u.Status = "in_progress"
	}
	u.CreatedAt = now
	u.UpdatedAt = now

	var idem sql.NullString
	if u.IdempotencyKey != "" {
		idem = sql.NullString{String: u.IdempotencyKey, Valid: true}
	}

	_, err := s.sql.ExecContext(ctx, `
		INSERT INTO upload_sessions (
			upload_id, client_id, rel_path, expected_size, expected_sha256,
			base_version, chunk_size, idempotency_key, status, expires_at, created_at, updated_at
		) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
	`, u.UploadID, u.ClientID, u.RelPath, u.ExpectedSize, u.ExpectedSHA256,
		u.BaseVersion, u.ChunkSize, idem, u.Status,
		u.ExpiresAt.UTC().Format(time.RFC3339Nano),
		now.Format(time.RFC3339Nano),
		now.Format(time.RFC3339Nano),
	)
	if err != nil {
		return UploadSession{}, err
	}
	return u, nil
}

func (s *Store) GetUploadSession(ctx context.Context, uploadID string) (UploadSession, error) {
	return s.scanUploadRow(s.sql.QueryRowContext(ctx, `
		SELECT upload_id, client_id, rel_path, expected_size, expected_sha256,
			base_version, chunk_size, idempotency_key, status, expires_at, created_at, updated_at
		FROM upload_sessions
		WHERE upload_id = ?
	`, uploadID))
}

func (s *Store) GetUploadSessionByIdempotency(ctx context.Context, clientID, key string) (UploadSession, error) {
	return s.scanUploadRow(s.sql.QueryRowContext(ctx, `
		SELECT upload_id, client_id, rel_path, expected_size, expected_sha256,
			base_version, chunk_size, idempotency_key, status, expires_at, created_at, updated_at
		FROM upload_sessions
		WHERE client_id = ? AND idempotency_key = ?
	`, clientID, key))
}

func (s *Store) UpdateUploadStatus(ctx context.Context, uploadID, status string) error {
	res, err := s.sql.ExecContext(ctx,
		`UPDATE upload_sessions SET status = ?, updated_at = ? WHERE upload_id = ?`,
		status, nowRFC3339(), uploadID,
	)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}

func (s *Store) ExpireUploadSessions(ctx context.Context, now time.Time) ([]string, error) {
	rows, err := s.sql.QueryContext(ctx, `
		SELECT upload_id FROM upload_sessions
		WHERE status = 'in_progress' AND expires_at < ?
	`, now.UTC().Format(time.RFC3339Nano))
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var ids []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		ids = append(ids, id)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	for _, id := range ids {
		_ = s.UpdateUploadStatus(ctx, id, "expired")
	}
	return ids, nil
}

func (s *Store) scanFileRow(row *sql.Row) (FileRecord, error) {
	var f FileRecord
	var isDel int
	var deletedAt, purgeAfter sql.NullString
	var updated string
	err := row.Scan(&f.FileID, &f.RelPath, &f.RelPathLower, &f.SizeBytes, &f.SHA256Hash, &f.Version, &isDel, &deletedAt, &purgeAfter, &updated)
	if errors.Is(err, sql.ErrNoRows) {
		return FileRecord{}, ErrNotFound
	}
	if err != nil {
		return FileRecord{}, err
	}
	f.IsDeleted = isDel == 1
	if deletedAt.Valid {
		t, _ := time.Parse(time.RFC3339Nano, deletedAt.String)
		f.DeletedAt = &t
	}
	if purgeAfter.Valid {
		t, _ := time.Parse(time.RFC3339Nano, purgeAfter.String)
		f.PurgeAfter = &t
	}
	f.UpdatedAt, _ = time.Parse(time.RFC3339Nano, updated)
	return f, nil
}

func (s *Store) scanUploadRow(row *sql.Row) (UploadSession, error) {
	var u UploadSession
	var idem sql.NullString
	var expires, created, updated string
	err := row.Scan(&u.UploadID, &u.ClientID, &u.RelPath, &u.ExpectedSize, &u.ExpectedSHA256,
		&u.BaseVersion, &u.ChunkSize, &idem, &u.Status, &expires, &created, &updated)
	if errors.Is(err, sql.ErrNoRows) {
		return UploadSession{}, ErrNotFound
	}
	if err != nil {
		return UploadSession{}, err
	}
	if idem.Valid {
		u.IdempotencyKey = idem.String
	}
	u.ExpiresAt, _ = time.Parse(time.RFC3339Nano, expires)
	u.CreatedAt, _ = time.Parse(time.RFC3339Nano, created)
	u.UpdatedAt, _ = time.Parse(time.RFC3339Nano, updated)
	return u, nil
}
