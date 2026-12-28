package config

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
)

type SafetyGuardConfig struct {
	MaxDeletePercent int `json:"max_delete_percent"`
	MaxDeleteCount   int `json:"max_delete_count"`
	MaxUploadCount   int `json:"max_upload_count"`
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
	if c.SafetyGuard.MaxUploadCount <= 0 {
		c.SafetyGuard.MaxUploadCount = 5000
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

// AppDataDir returns the per-user CloudDrive config/state directory (e.g. %APPDATA%\CloudDrive).
func AppDataDir() string {
	base, err := os.UserConfigDir()
	if err != nil || base == "" {
		base = "."
	}
	return filepath.Join(base, "CloudDrive")
}

// DefaultStateDBPath returns the state SQLite path stored outside the user's sync folder.
func DefaultStateDBPath(clientID string) string {
	name := "state.db"
	if strings.TrimSpace(clientID) != "" {
		name = "state-" + strings.TrimSpace(clientID) + ".db"
	}
	return filepath.Join(AppDataDir(), name)
}

// DefaultIgnorePath returns the ignore config file path stored outside the user's sync folder.
func DefaultIgnorePath() string {
	return filepath.Join(AppDataDir(), "syncignore")
}

// MigrateLegacyLocalFile moves oldPath (and SQLite -wal/-shm sidecars when isSQLite is true)
// into newPath if newPath does not already exist, leaving the sync folder clean.
func MigrateLegacyLocalFile(oldPath, newPath string, isSQLite bool) error {
	if oldPath == "" || newPath == "" || filepath.Clean(oldPath) == filepath.Clean(newPath) {
		return nil
	}
	if _, err := os.Stat(newPath); err == nil {
		return nil
	}
	if _, err := os.Stat(oldPath); err != nil {
		return nil
	}
	if err := os.MkdirAll(filepath.Dir(newPath), 0o755); err != nil {
		return err
	}

	copyOne := func(src, dst string) error {
		in, err := os.Open(src)
		if err != nil {
			return err
		}
		defer in.Close()
		out, err := os.OpenFile(dst, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o600)
		if err != nil {
			return err
		}
		if _, err := io.Copy(out, in); err != nil {
			_ = out.Close()
			return err
		}
		return out.Close()
	}

	if err := copyOne(oldPath, newPath); err != nil {
		return err
	}
	if isSQLite {
		for _, suffix := range []string{"-wal", "-shm"} {
			src := oldPath + suffix
			if _, err := os.Stat(src); err == nil {
				_ = copyOne(src, newPath+suffix)
			}
		}
	}
	_ = os.Remove(oldPath)
	if isSQLite {
		for _, suffix := range []string{"-wal", "-shm"} {
			_ = os.Remove(oldPath + suffix)
		}
	}
	return nil
}
