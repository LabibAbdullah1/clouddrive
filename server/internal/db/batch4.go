package db

import (
	"context"
	"database/sql"
	"errors"
	"time"
)

type SystemStats struct {
	TotalUsers     int64 `json:"total_users"`
	SuspendedUsers int64 `json:"suspended_users"`
	ActiveFiles    int64 `json:"active_files"`
	ActiveDevices  int64 `json:"active_devices"`
}

type FileComment struct {
	CommentID string    `json:"comment_id"`
	FileID    string    `json:"file_id"`
	UserID    string    `json:"user_id"`
	Username  string    `json:"username"`
	Body      string    `json:"body"`
	CreatedAt time.Time `json:"created_at"`
}

func (s *Store) SetUserSuspended(ctx context.Context, userID string, suspended bool) error {
	flag := 0
	if suspended {
		flag = 1
	}
	res, err := s.sql.ExecContext(ctx,
		`UPDATE users SET is_suspended = ? WHERE user_id = ?`,
		flag, userID,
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

func (s *Store) BackupDatabase(ctx context.Context, destPath string) error {
	_, err := s.sql.ExecContext(ctx, `VACUUM INTO ?`, destPath)
	return err
}

func (s *Store) GetSystemStats(ctx context.Context) (SystemStats, error) {
	var st SystemStats
	_ = s.sql.QueryRowContext(ctx, `SELECT COUNT(*) FROM users`).Scan(&st.TotalUsers)
	_ = s.sql.QueryRowContext(ctx, `SELECT COUNT(*) FROM users WHERE is_suspended = 1`).Scan(&st.SuspendedUsers)
	_ = s.sql.QueryRowContext(ctx, `SELECT COUNT(*) FROM files WHERE is_deleted = 0`).Scan(&st.ActiveFiles)
	_ = s.sql.QueryRowContext(ctx, `SELECT COUNT(*) FROM devices WHERE revoked_at IS NULL`).Scan(&st.ActiveDevices)
	return st, nil
}

func (s *Store) AddFileComment(ctx context.Context, fileID, userID, username, body string) (FileComment, error) {
	now := time.Now().UTC()
	c := FileComment{
		CommentID: newID("cmt"),
		FileID:    fileID,
		UserID:    userID,
		Username:  username,
		Body:      body,
		CreatedAt: now,
	}
	_, err := s.sql.ExecContext(ctx, `
		INSERT INTO file_comments (comment_id, file_id, user_id, username, body, created_at)
		VALUES (?, ?, ?, ?, ?, ?)
	`, c.CommentID, c.FileID, c.UserID, c.Username, c.Body, now.Format(time.RFC3339Nano))
	if err != nil {
		return FileComment{}, err
	}
	return c, nil
}

func (s *Store) ListFileComments(ctx context.Context, fileID string) ([]FileComment, error) {
	rows, err := s.sql.QueryContext(ctx, `
		SELECT comment_id, file_id, user_id, username, body, created_at
		FROM file_comments
		WHERE file_id = ?
		ORDER BY created_at ASC
	`, fileID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := make([]FileComment, 0)
	for rows.Next() {
		var c FileComment
		var created string
		if err := rows.Scan(&c.CommentID, &c.FileID, &c.UserID, &c.Username, &c.Body, &created); err != nil {
			return nil, err
		}
		c.CreatedAt, _ = time.Parse(time.RFC3339Nano, created)
		out = append(out, c)
	}
	return out, rows.Err()
}

func (s *Store) DeleteFileComment(ctx context.Context, commentID, userID string, isAdmin bool) error {
	var res sql.Result
	var err error
	if isAdmin {
		res, err = s.sql.ExecContext(ctx, `DELETE FROM file_comments WHERE comment_id = ?`, commentID)
	} else {
		res, err = s.sql.ExecContext(ctx, `DELETE FROM file_comments WHERE comment_id = ? AND user_id = ?`, commentID, userID)
	}
	if err != nil {
		return err
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return ErrNotFound
	}
	return nil
}

func (s *Store) GetCommentFileID(ctx context.Context, commentID string) (string, error) {
	var fileID string
	err := s.sql.QueryRowContext(ctx, `SELECT file_id FROM file_comments WHERE comment_id = ?`, commentID).Scan(&fileID)
	if errors.Is(err, sql.ErrNoRows) {
		return "", ErrNotFound
	}
	return fileID, err
}
