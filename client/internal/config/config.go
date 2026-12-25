package config

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
)

type SafetyGuardConfig struct {
	MaxDeletePercent int `json:"max_delete_percent"`
	MaxDeleteCount   int `json:"max_delete_count"`
}

type RateLimitConfig struct {
	UploadKBPS   int `json:"upload_kbps"`
	DownloadKBPS int `json:"download_kbps"`
}

type MountConfig struct {
	Enabled           bool   `json:"enabled"`
	AutoMount         bool   `json:"auto_mount"`
	DriveLetter       string `json:"drive_letter"`
	Username          string `json:"username"`
	CacheMaxSize      string `json:"cache_max_size"`
	CacheMaxAge       string `json:"cache_max_age"`
	SyncFolderEnabled bool   `json:"sync_folder_enabled"`
}

type Config struct {
	ServerURL           string            `json:"server_url"`
	ClientID            string            `json:"client_id"`
	SyncDir             string            `json:"sync_dir"`
	PollIntervalSeconds int               `json:"poll_interval_seconds"`
	DebounceMS          int               `json:"debounce_ms"`
	ChunkSizeBytes      int64             `json:"chunk_size_bytes"`
	MaxParallelChunks   int               `json:"max_parallel_chunks"`
	SafetyGuard         SafetyGuardConfig `json:"safety_guard"`
	RateLimit           RateLimitConfig   `json:"rate_limit"`
	Mount               MountConfig       `json:"mount"`
}

func Load(path string) (Config, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return Config{}, err
	}
	raw = bytes.TrimPrefix(raw, []byte{0xEF, 0xBB, 0xBF})
	var cfg Config
	if err := json.Unmarshal(raw, &cfg); err != nil {
		return Config{}, err
	}
	cfg.ApplyDefaults()
	if err := cfg.Validate(); err != nil {
		return Config{}, err
	}
	return cfg, nil
}

// Save writes cfg as UTF-8 JSON without BOM.
func Save(path string, cfg Config) error {
	cfg.ApplyDefaults()
	b, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return err
	}
	b = append(b, '\n')
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	return os.WriteFile(path, b, 0o644)
}

func (c *Config) ApplyDefaults() {
	if c.PollIntervalSeconds <= 0 {
		c.PollIntervalSeconds = 30
	}
	if c.DebounceMS <= 0 {
		c.DebounceMS = 800
	}
	if c.ChunkSizeBytes <= 0 {
		c.ChunkSizeBytes = 4 * 1024 * 1024
	}
	if c.MaxParallelChunks <= 0 {
		c.MaxParallelChunks = 2
	}
	if c.SafetyGuard.MaxDeletePercent <= 0 {
		c.SafetyGuard.MaxDeletePercent = 20
	}
	if c.SafetyGuard.MaxDeleteCount <= 0 {
		c.SafetyGuard.MaxDeleteCount = 100
	}
	if strings.TrimSpace(c.Mount.DriveLetter) == "" {
		c.Mount.DriveLetter = "E:"
	}
	if strings.TrimSpace(c.Mount.CacheMaxSize) == "" {
		c.Mount.CacheMaxSize = "1G"
	}
	if strings.TrimSpace(c.Mount.CacheMaxAge) == "" {
		c.Mount.CacheMaxAge = "10m"
	}
	if !c.Mount.Enabled && !c.Mount.SyncFolderEnabled {
		c.Mount.SyncFolderEnabled = true
	}
}

func (c Config) Validate() error {
	if strings.TrimSpace(c.ServerURL) == "" {
		return errors.New("server_url is required")
	}
	if strings.TrimSpace(c.ClientID) == "" {
		return errors.New("client_id is required")
	}
	if strings.TrimSpace(c.SyncDir) == "" {
		return errors.New("sync_dir is required")
	}
	return nil
}
