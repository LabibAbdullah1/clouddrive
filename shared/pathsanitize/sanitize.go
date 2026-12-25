package pathsanitize

import (
	"errors"
	"path"
	"strings"
	"unicode/utf8"
)

var (
	ErrEmptyPath       = errors.New("path must not be empty")
	ErrInvalidUTF8     = errors.New("path contains invalid UTF-8")
	ErrNullByte        = errors.New("path contains null byte")
	ErrAbsolutePath    = errors.New("absolute paths are not allowed")
	ErrPathTraversal   = errors.New("path traversal is not allowed")
	ErrDriveLetter     = errors.New("windows drive letters are not allowed")
	ErrInvalidChar     = errors.New("path contains invalid character for Windows")
	ErrReservedName    = errors.New("path segment uses a Windows reserved device name")
	ErrTrailingDotSpce = errors.New("path segment must not end with a dot or space")
)

var windowsReservedNames = map[string]struct{}{
	"CON": {}, "PRN": {}, "AUX": {}, "NUL": {},
	"COM1": {}, "COM2": {}, "COM3": {}, "COM4": {}, "COM5": {},
	"COM6": {}, "COM7": {}, "COM8": {}, "COM9": {},
	"LPT1": {}, "LPT2": {}, "LPT3": {}, "LPT4": {}, "LPT5": {},
	"LPT6": {}, "LPT7": {}, "LPT8": {}, "LPT9": {},
}

// Sanitize validates and normalizes a relative sync path into canonical POSIX
// form (forward slashes, no leading slash, no traversal, safe on both Linux and
// Windows NTFS).
func Sanitize(raw string) (string, error) {
	if raw == "" {
		return "", ErrEmptyPath
	}
	if !utf8.ValidString(raw) {
		return "", ErrInvalidUTF8
	}
	if strings.ContainsRune(raw, '\x00') {
		return "", ErrNullByte
	}

	// Normalize Windows backslashes to POSIX forward slashes first.
	p := strings.ReplaceAll(raw, `\`, `/`)

	// Reject POSIX absolute paths and UNC paths.
	if strings.HasPrefix(p, "/") {
		return "", ErrAbsolutePath
	}

	// Reject Windows drive prefixes like "C:" or "C:/foo".
	if len(p) >= 2 && isASCIIAlpha(p[0]) && p[1] == ':' {
		return "", ErrDriveLetter
	}

	// Reject explicit traversal segments before cleaning so "a/../b" fails loudly.
	rawSegments := strings.Split(p, "/")
	for _, seg := range rawSegments {
		if seg == ".." {
			return "", ErrPathTraversal
		}
	}

	cleaned := path.Clean(p)
	if cleaned == "." || cleaned == "" {
		return "", ErrEmptyPath
	}
	if cleaned == ".." || strings.HasPrefix(cleaned, "../") || strings.HasPrefix(cleaned, "/") {
		return "", ErrPathTraversal
	}

	for _, seg := range strings.Split(cleaned, "/") {
		if err := validateSegment(seg); err != nil {
			return "", err
		}
	}

	return cleaned, nil
}

// LowerKey returns the canonical case-folded key used to detect
// case-sensitivity collisions between Linux and Windows NTFS.
func LowerKey(sanitized string) string {
	return strings.ToLower(sanitized)
}

func validateSegment(seg string) error {
	if seg == "" || seg == "." || seg == ".." {
		return ErrPathTraversal
	}

	// Windows prohibits trailing dots and spaces in file/folder names.
	if strings.HasSuffix(seg, ".") || strings.HasSuffix(seg, " ") {
		return ErrTrailingDotSpce
	}

	for _, r := range seg {
		if r < 0x20 {
			return ErrInvalidChar
		}
		switch r {
		case '<', '>', ':', '"', '|', '?', '*':
			return ErrInvalidChar
		}
	}

	// Reserved device names apply even with an extension (e.g., "CON.txt").
	base := seg
	if dot := strings.IndexByte(seg, '.'); dot >= 0 {
		base = seg[:dot]
	}
	if _, reserved := windowsReservedNames[strings.ToUpper(base)]; reserved {
		return ErrReservedName
	}

	return nil
}

func isASCIIAlpha(b byte) bool {
	return (b >= 'a' && b <= 'z') || (b >= 'A' && b <= 'Z')
}
