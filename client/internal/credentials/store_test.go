package credentials

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

func TestSaveLoadDeleteRoundTrip(t *testing.T) {
	p := filepath.Join(t.TempDir(), "nested", "token.dpapi")
	secret := "cd_live_super_secret_token_value_12345"

	if _, err := Load(p); !errors.Is(err, ErrNotFound) {
		t.Fatalf("expected ErrNotFound, got %v", err)
	}

	if err := Save(p, secret); err != nil {
		t.Fatalf("Save: %v", err)
	}

	raw, err := os.ReadFile(p)
	if err != nil {
		t.Fatalf("ReadFile: %v", err)
	}
	if runtime.GOOS == "windows" && bytes.Contains(raw, []byte(secret)) {
		t.Fatal("expected DPAPI ciphertext on disk not to contain plaintext token")
	}

	got, err := Load(p)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if got != secret {
		t.Fatalf("got %q want %q", got, secret)
	}

	if err := Delete(p); err != nil {
		t.Fatalf("Delete: %v", err)
	}
	if _, err := Load(p); !errors.Is(err, ErrNotFound) {
		t.Fatalf("expected ErrNotFound after delete, got %v", err)
	}
}
