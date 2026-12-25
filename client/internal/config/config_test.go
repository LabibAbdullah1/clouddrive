package config

import (
	"os"
	"path/filepath"
	"testing"
)

func TestLoadDefaultsAndValidation(t *testing.T) {
	tmp := t.TempDir()
	validPath := filepath.Join(tmp, "config.json")
	if err := os.WriteFile(validPath, []byte(`{"server_url":"https://drive.example.com","client_id":"pc-1","sync_dir":"C:\\CloudDrive"}`), 0o644); err != nil {
		t.Fatal(err)
	}
	cfg, err := Load(validPath)
	if err != nil {
		t.Fatalf("Load valid: %v", err)
	}
	if cfg.PollIntervalSeconds != 30 || cfg.DebounceMS != 800 || cfg.ChunkSizeBytes != 4*1024*1024 || cfg.SafetyGuard.MaxDeletePercent != 20 {
		t.Fatalf("unexpected defaults: %+v", cfg)
	}

	badPath := filepath.Join(tmp, "bad.json")
	if err := os.WriteFile(badPath, []byte(`{"server_url":"https://drive.example.com"}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := Load(badPath); err == nil {
		t.Fatal("expected validation error for missing client_id/sync_dir")
	}
}
