package mount

import (
	"errors"
	"slices"
	"testing"
)

func TestNormalizeAndPickDriveLetter(t *testing.T) {
	if got := NormalizeDriveLetter("e:\\"); got != "E:" {
		t.Fatalf("got %q want E:", got)
	}
	if got := NormalizeDriveLetter("z"); got != "Z:" {
		t.Fatalf("got %q want Z:", got)
	}

	got, err := PickDriveLetter("E:", func(l string) bool { return false })
	if err != nil || got != "E:" {
		t.Fatalf("expected E:, got %q err=%v", got, err)
	}

	got, err = PickDriveLetter("E:", func(l string) bool { return l == "E:" || l == "F:" })
	if err != nil || got != "G:" {
		t.Fatalf("expected fallback G:, got %q err=%v", got, err)
	}

	_, err = PickDriveLetter("E:", func(l string) bool { return true })
	if !errors.Is(err, ErrNoFreeDriveLetter) {
		t.Fatalf("expected ErrNoFreeDriveLetter, got %v", err)
	}
}

func TestBuildArgsIncludesCacheLimits(t *testing.T) {
	args := BuildArgs(Options{
		ServerURL:    "https://clouddrive.subly.my.id/",
		Username:     "admin",
		CacheMaxSize: "2G",
		CacheMaxAge:  "15m",
		CacheDir:     `C:\Cache`,
	}, "E:", "OBSCURED")

	checks := []string{
		"https://clouddrive.subly.my.id/webdav",
		"writes",
		"2G",
		"15m",
		"CloudDrive",
	}
	for _, want := range checks {
		if !slices.Contains(args, want) {
			t.Errorf("expected arg %q in %v", want, args)
		}
	}
}
