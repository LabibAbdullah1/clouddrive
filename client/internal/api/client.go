package api

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"clouddrive/shared/contract"
)

type APIError struct {
	StatusCode int
	Code       string
	Message    string
	Retryable  bool
}

func (e *APIError) Error() string {
	return fmt.Sprintf("api error %d (%s): %s", e.StatusCode, e.Code, e.Message)
}

type Client struct {
	BaseURL  string
	Token    string
	ClientID string
	HTTP     *http.Client
}

func NewClient(baseURL, token, clientID string) *Client {
	return &Client{
		BaseURL:  strings.TrimRight(baseURL, "/"),
		Token:    token,
		ClientID: clientID,
		HTTP: &http.Client{
			Timeout: 60 * time.Second,
		},
	}
}

type LoginResponse struct {
	AccessToken string `json:"access_token"`
	TokenType   string `json:"token_type"`
	ClientID    string `json:"client_id"`
	DeviceName  string `json:"device_name"`
}

func (c *Client) Login(ctx context.Context, username, password, clientID, deviceName string) (LoginResponse, error) {
	body, _ := json.Marshal(map[string]string{
		"username":    username,
		"password":    password,
		"client_id":   clientID,
		"device_name": deviceName,
	})
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.BaseURL+"/api/v1/auth/login", bytes.NewReader(body))
	if err != nil {
		return LoginResponse{}, err
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := c.HTTP.Do(req)
	if err != nil {
		return LoginResponse{}, err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 300 {
		return LoginResponse{}, decodeError(resp)
	}
	var out LoginResponse
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		return LoginResponse{}, err
	}
	return out, nil
}

func (c *Client) Manifest(ctx context.Context, cursor int64, limit int) (contract.ManifestResponse, error) {
	u := fmt.Sprintf("%s/api/v1/sync/manifest?cursor=%d&limit=%d", c.BaseURL, cursor, limit)
	var out contract.ManifestResponse
	err := c.doJSON(ctx, http.MethodGet, u, nil, nil, &out)
	return out, err
}

func (c *Client) UploadInit(ctx context.Context, req contract.UploadInitRequest, idempotencyKey string) (contract.UploadInitResponse, error) {
	hdr := map[string]string{}
	if idempotencyKey != "" {
		hdr["Idempotency-Key"] = idempotencyKey
	}
	var out contract.UploadInitResponse
	err := c.doJSON(ctx, http.MethodPost, c.BaseURL+"/api/v1/upload/init", req, hdr, &out)
	return out, err
}

func (c *Client) UploadChunk(ctx context.Context, uploadID string, index int, r io.Reader, size int64, chunkSHA256 string) error {
	u := fmt.Sprintf("%s/api/v1/upload/chunk/%s?index=%d", c.BaseURL, url.PathEscape(uploadID), index)
	req, err := http.NewRequestWithContext(ctx, http.MethodPut, u, r)
	if err != nil {
		return err
	}
	req.ContentLength = size
	req.Header.Set("Content-Type", "application/octet-stream")
	if chunkSHA256 != "" {
		req.Header.Set("X-Chunk-SHA256", chunkSHA256)
	}
	c.setAuthHeaders(req)

	resp, err := c.HTTP.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 300 {
		return decodeError(resp)
	}
	return nil
}

func (c *Client) UploadStatus(ctx context.Context, uploadID string) (contract.UploadStatusResponse, error) {
	u := fmt.Sprintf("%s/api/v1/upload/status/%s", c.BaseURL, url.PathEscape(uploadID))
	var out contract.UploadStatusResponse
	err := c.doJSON(ctx, http.MethodGet, u, nil, nil, &out)
	return out, err
}

func (c *Client) UploadComplete(ctx context.Context, uploadID string) (contract.UploadCompleteResponse, error) {
	var out contract.UploadCompleteResponse
	err := c.doJSON(ctx, http.MethodPost, c.BaseURL+"/api/v1/upload/complete", contract.UploadCompleteRequest{UploadID: uploadID}, nil, &out)
	return out, err
}

func (c *Client) DownloadToFile(ctx context.Context, fileID, destPath string) error {
	u := fmt.Sprintf("%s/api/v1/files/download?file_id=%s", c.BaseURL, url.QueryEscape(fileID))
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return err
	}
	c.setAuthHeaders(req)

	resp, err := c.HTTP.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 300 {
		return decodeError(resp)
	}

	if err := os.MkdirAll(filepath.Dir(destPath), 0o755); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(destPath), ".cd-dl-*")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	if _, err := io.Copy(tmp, resp.Body); err != nil {
		_ = tmp.Close()
		_ = os.Remove(tmpName)
		return err
	}
	if err := tmp.Close(); err != nil {
		_ = os.Remove(tmpName)
		return err
	}
	return os.Rename(tmpName, destPath)
}

func (c *Client) Rename(ctx context.Context, fileID, newRelPath string, baseVersion int64) (int64, int64, error) {
	var out struct {
		FileID  string `json:"file_id"`
		RelPath string `json:"rel_path"`
		Version int64  `json:"version"`
		Seq     int64  `json:"seq"`
	}
	err := c.doJSON(ctx, http.MethodPost, c.BaseURL+"/api/v1/files/rename", contract.RenameRequest{
		FileID:      fileID,
		NewRelPath:  newRelPath,
		BaseVersion: baseVersion,
	}, nil, &out)
	return out.Version, out.Seq, err
}

func (c *Client) Delete(ctx context.Context, fileID string, baseVersion int64) error {
	u := fmt.Sprintf("%s/api/v1/files/%s?base_version=%s", c.BaseURL, url.PathEscape(fileID), strconv.FormatInt(baseVersion, 10))
	return c.doJSON(ctx, http.MethodDelete, u, nil, nil, nil)
}

func (c *Client) doJSON(ctx context.Context, method, targetURL string, body any, headers map[string]string, out any) error {
	var r io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			return err
		}
		r = bytes.NewReader(b)
	}
	req, err := http.NewRequestWithContext(ctx, method, targetURL, r)
	if err != nil {
		return err
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	c.setAuthHeaders(req)

	resp, err := c.HTTP.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 300 {
		return decodeError(resp)
	}
	if out != nil && resp.StatusCode != http.StatusNoContent {
		return json.NewDecoder(resp.Body).Decode(out)
	}
	return nil
}

func (c *Client) setAuthHeaders(req *http.Request) {
	if c.Token != "" {
		req.Header.Set("Authorization", "Bearer "+c.Token)
	}
	if c.ClientID != "" {
		req.Header.Set("X-Client-ID", c.ClientID)
	}
}

func decodeError(resp *http.Response) error {
	var env contract.ErrorResponse
	if err := json.NewDecoder(resp.Body).Decode(&env); err == nil && env.Error.Code != "" {
		return &APIError{
			StatusCode: resp.StatusCode,
			Code:       env.Error.Code,
			Message:    env.Error.Message,
			Retryable:  env.Error.Retryable,
		}
	}
	return &APIError{
		StatusCode: resp.StatusCode,
		Code:       "HTTP_ERROR",
		Message:    resp.Status,
		Retryable:  resp.StatusCode >= 500 || resp.StatusCode == http.StatusTooManyRequests,
	}
}
