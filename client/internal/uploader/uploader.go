package uploader

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"os"
	"time"

	"clouddrive/client/internal/api"
	"clouddrive/shared/contract"
)

const DefaultChunkSize int64 = 4 * 1024 * 1024

type UploadResult struct {
	FileID     string
	Version    int64
	Seq        int64
	SizeBytes  int64
	SHA256Hash string
	Deduplicated bool
}

// HashFile computes the streaming SHA-256 digest and byte size of a local file.
func HashFile(path string) (int64, string, error) {
	f, err := os.Open(path)
	if err != nil {
		return 0, "", err
	}
	defer f.Close()

	h := sha256.New()
	n, err := io.Copy(h, f)
	if err != nil {
		return 0, "", err
	}
	return n, hex.EncodeToString(h.Sum(nil)), nil
}

// UploadFile uploads a file using resumable chunked upload with per-chunk
// SHA-256 verification and automatic retry on retryable errors.
func UploadFile(ctx context.Context, client *api.Client, localPath, relPath string, baseVersion, chunkSize int64, resumeUploadID string) (UploadResult, error) {
	if chunkSize <= 0 {
		chunkSize = DefaultChunkSize
	}

	size, fileHash, err := HashFile(localPath)
	if err != nil {
		return UploadResult{}, err
	}

	uploadID := resumeUploadID
	received := map[int]bool{}
	totalChunks := 1
	if size > 0 {
		totalChunks = int((size + chunkSize - 1) / chunkSize)
	}

	if uploadID != "" {
		st, err := client.UploadStatus(ctx, uploadID)
		if err == nil && st.Status == "in_progress" {
			for _, idx := range st.ReceivedChunks {
				received[idx] = true
			}
			totalChunks = st.TotalChunks
		} else {
			uploadID = ""
		}
	}

	if uploadID == "" {
		initRes, err := client.UploadInit(ctx, contract.UploadInitRequest{
			RelPath:        relPath,
			ExpectedSize:   size,
			ExpectedSHA256: fileHash,
			BaseVersion:    baseVersion,
			ChunkSize:      chunkSize,
		}, "")
		if err != nil {
			return UploadResult{}, err
		}
		if initRes.Status == "already_exists" {
			return UploadResult{
				FileID:       initRes.FileID,
				Version:      initRes.Version,
				Seq:          initRes.Seq,
				SizeBytes:    size,
				SHA256Hash:   fileHash,
				Deduplicated: true,
			}, nil
		}
		uploadID = initRes.UploadID
		chunkSize = initRes.ChunkSize
		totalChunks = initRes.TotalChunks
	}

	f, err := os.Open(localPath)
	if err != nil {
		return UploadResult{}, err
	}
	defer f.Close()

	for i := 0; i < totalChunks; i++ {
		if received[i] {
			continue
		}
		offset := int64(i) * chunkSize
		partSize := chunkSize
		if size == 0 {
			partSize = 0
		} else if offset+partSize > size {
			partSize = size - offset
		}

		buf := make([]byte, partSize)
		if partSize > 0 {
			if _, err := f.ReadAt(buf, offset); err != nil && !errors.Is(err, io.EOF) {
				return UploadResult{}, err
			}
		}
		sum := sha256.Sum256(buf)
		chunkHash := hex.EncodeToString(sum[:])

		if err := uploadChunkWithRetry(ctx, client, uploadID, i, buf, chunkHash); err != nil {
			return UploadResult{}, err
		}
	}

	comp, err := client.UploadComplete(ctx, uploadID)
	if err != nil {
		return UploadResult{}, err
	}
	return UploadResult{
		FileID:     comp.FileID,
		Version:    comp.Version,
		Seq:        comp.Seq,
		SizeBytes:  comp.SizeBytes,
		SHA256Hash: comp.SHA256Hash,
	}, nil
}

func uploadChunkWithRetry(ctx context.Context, client *api.Client, uploadID string, index int, data []byte, chunkHash string) error {
	var lastErr error
	for attempt := 0; attempt < 3; attempt++ {
		err := client.UploadChunk(ctx, uploadID, index, bytes.NewReader(data), int64(len(data)), chunkHash)
		if err == nil {
			return nil
		}
		lastErr = err
		var apiErr *api.APIError
		if errors.As(err, &apiErr) && !apiErr.Retryable {
			return err
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(time.Duration(attempt+1) * 50 * time.Millisecond):
		}
	}
	return lastErr
}
