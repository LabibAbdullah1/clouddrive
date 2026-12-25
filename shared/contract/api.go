package contract

import "time"

// ErrorResponse matches the standard REST API v1 error envelope.
type ErrorResponse struct {
	Error APIError `json:"error"`
}

type APIError struct {
	Code      string `json:"code"`
	Message   string `json:"message"`
	Retryable bool   `json:"retryable"`
}

type EventType string

const (
	EventUpsert EventType = "upsert"
	EventDelete EventType = "delete"
	EventRename EventType = "rename"
)

type ManifestEvent struct {
	Seq            int64     `json:"seq"`
	FileID         string    `json:"file_id"`
	EventType      EventType `json:"event_type"`
	RelPath        string    `json:"rel_path"`
	SizeBytes      int64     `json:"size_bytes"`
	SHA256Hash     string    `json:"sha256_hash"`
	Version        int64     `json:"version"`
	OriginClientID string    `json:"origin_client_id"`
	UpdatedAt      time.Time `json:"updated_at"`
}

type ManifestResponse struct {
	Events     []ManifestEvent `json:"events"`
	NextCursor int64           `json:"next_cursor"`
	HasMore    bool            `json:"has_more"`
}

type UploadInitRequest struct {
	RelPath        string `json:"rel_path"`
	ExpectedSize   int64  `json:"expected_size"`
	ExpectedSHA256 string `json:"expected_sha256"`
	BaseVersion    int64  `json:"base_version"`
	ChunkSize      int64  `json:"chunk_size"`
}

type UploadInitResponse struct {
	Status      string    `json:"status"`
	UploadID    string    `json:"upload_id,omitempty"`
	ChunkSize   int64     `json:"chunk_size,omitempty"`
	TotalChunks int       `json:"total_chunks,omitempty"`
	ExpiresAt   time.Time `json:"expires_at,omitempty"`
	FileID      string    `json:"file_id,omitempty"`
	Version     int64     `json:"version,omitempty"`
	Seq         int64     `json:"seq,omitempty"`
}

type UploadStatusResponse struct {
	UploadID       string    `json:"upload_id"`
	Status         string    `json:"status"`
	ReceivedChunks []int     `json:"received_chunks"`
	TotalChunks    int       `json:"total_chunks"`
	ExpiresAt      time.Time `json:"expires_at"`
}

type UploadCompleteRequest struct {
	UploadID string `json:"upload_id"`
}

type UploadCompleteResponse struct {
	FileID     string `json:"file_id"`
	RelPath    string `json:"rel_path"`
	Version    int64  `json:"version"`
	Seq        int64  `json:"seq"`
	SHA256Hash string `json:"sha256_hash"`
	SizeBytes  int64  `json:"size_bytes"`
}

type RenameRequest struct {
	FileID      string `json:"file_id"`
	NewRelPath  string `json:"new_rel_path"`
	BaseVersion int64  `json:"base_version"`
}
