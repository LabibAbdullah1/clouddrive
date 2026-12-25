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

	bomPath := filepath.Join(tmp, "bom.json")
	bomData := append([]byte{0xEF, 0xBB, 0xBF}, []byte(`{"server_url":"https://drive.example.com","client_id":"pc-1","sync_dir":"C:\\CloudDrive"}`)...)
	if err := os.WriteFile(bomPath, bomData, 0o644); err != nil {
		t.Fatal(err)
	}
	loaded, err := Load(bomPath)
	if err != nil {
		t.Fatalf("expected UTF-8 BOM config to load cleanly, got %v", err)
	}
	if loaded.Mount.DriveLetter != "E:" || loaded.Mount.CacheMaxSize != "1G" || loaded.Mount.CacheMaxAge != "10m" {
		t.Fatalf("unexpected mount defaults: %+v", loaded.Mount)
	}

	// Round-trip Save -> Load
	savePath := filepath.Join(tmp, "saved.json")
	loaded.Mount.Enabled = true
	loaded.Mount.DriveLetter = "F:"
	if err := Save(savePath, loaded); err != nil {
		t.Fatalf("Save: %v", err)
	}
	reloaded, err := Load(savePath)
	if err != nil || !reloaded.Mount.Enabled || reloaded.Mount.DriveLetter != "F:" {
		t.Fatalf("reload mismatch: %+v err=%v", reloaded.Mount, err)
	}
}
