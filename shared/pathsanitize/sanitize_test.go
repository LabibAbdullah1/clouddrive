package pathsanitize

import (
	"errors"
	"testing"
)

func TestSanitizeValid(t *testing.T) {
	tests := []struct {
		input string
		want  string
	}{
		{"file.txt", "file.txt"},
		{"Documents/report.pdf", "Documents/report.pdf"},
		{`Documents\Work\notes.md`, "Documents/Work/notes.md"},
		{"a//b///c.txt", "a/b/c.txt"},
		{"./folder/file.png", "folder/file.png"},
		{"console/conway.txt", "console/conway.txt"},
		{"folder/file with spaces.docx", "folder/file with spaces.docx"},
		{"laporan/tahun-2026.xlsx", "laporan/tahun-2026.xlsx"},
	}

	for _, tc := range tests {
		got, err := Sanitize(tc.input)
		if err != nil {
			t.Errorf("Sanitize(%q) unexpected error: %v", tc.input, err)
			continue
		}
		if got != tc.want {
			t.Errorf("Sanitize(%q) = %q, want %q", tc.input, got, tc.want)
		}
	}
}

func TestSanitizeRejected(t *testing.T) {
	tests := []struct {
		input   string
		wantErr error
	}{
		{"", ErrEmptyPath},
		{".", ErrEmptyPath},
		{"file\x00.txt", ErrNullByte},
		{"/etc/passwd", ErrAbsolutePath},
		{`\\server\share\file.txt`, ErrAbsolutePath},
		{"C:/Windows/System32", ErrDriveLetter},
		{`D:\data\secret.txt`, ErrDriveLetter},
		{"../secret.txt", ErrPathTraversal},
		{`a\..\..\secret.txt`, ErrPathTraversal},
		{"a/../b.txt", ErrPathTraversal},
		{"CON", ErrReservedName},
		{"folder/nul.txt", ErrReservedName},
		{"folder/COM1.log", ErrReservedName},
		{"folder/lpt9", ErrReservedName},
		{"bad:name.txt", ErrInvalidChar},
		{"bad*name.txt", ErrInvalidChar},
		{"bad?name.txt", ErrInvalidChar},
		{"bad|name.txt", ErrInvalidChar},
		{"trailing.", ErrTrailingDotSpce},
		{"folder /file.txt", ErrTrailingDotSpce},
		{"control\x07char.txt", ErrInvalidChar},
		{string([]byte{0xff, 0xfe}), ErrInvalidUTF8},
	}

	for _, tc := range tests {
		_, err := Sanitize(tc.input)
		if !errors.Is(err, tc.wantErr) {
			t.Errorf("Sanitize(%q) error = %v, want %v", tc.input, err, tc.wantErr)
		}
	}
}

func TestLowerKey(t *testing.T) {
	if LowerKey("Photos/IMG_001.JPG") != LowerKey("photos/img_001.jpg") {
		t.Fatal("expected case-insensitive collision keys to match")
	}
}
