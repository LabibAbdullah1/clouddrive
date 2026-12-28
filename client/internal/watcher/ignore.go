package watcher

import (
	"bufio"
	"os"
	"path"
	"strings"
)

type ignoreRule struct {
	pattern string
	dirOnly bool
	negate  bool
}

// IgnoreMatcher evaluates .syncignore patterns against POSIX relative paths.
type IgnoreMatcher struct {
	rules []ignoreRule
}

// DefaultIgnoreLines returns the built-in safety ignore patterns.
func DefaultIgnoreLines() []string {
	return []string{
		"node_modules/",
		"vendor/",
		"dist/",
		"build/",
		".git/",
		"*.tmp",
		"*.part",
		"*.swp",
		"~$*",
		"Thumbs.db",
		"desktop.ini",
		".DS_Store",
		".syncignore",
		".clouddrive-state.db*",
		".keep",
	}
}

func DefaultIgnoreMatcher() *IgnoreMatcher {
	return NewIgnoreMatcher(DefaultIgnoreLines())
}

// IsInternalFile reports whether relPath is a CloudDrive internal/marker file
// that must never be synced to the user's Windows folder or unignored.
func IsInternalFile(relPath string) bool {
	norm := strings.ToLower(strings.Trim(strings.ReplaceAll(relPath, `\`, `/`), "/"))
	if norm == "" {
		return false
	}
	segments := strings.Split(norm, "/")
	base := segments[len(segments)-1]
	return base == ".syncignore" || base == ".keep" || strings.HasPrefix(base, ".clouddrive-state.db")
}

func NewIgnoreMatcher(lines []string) *IgnoreMatcher {
	var rules []ignoreRule
	for _, raw := range lines {
		line := strings.TrimSpace(raw)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		negate := false
		if strings.HasPrefix(line, "!") {
			negate = true
			line = strings.TrimSpace(strings.TrimPrefix(line, "!"))
			if line == "" {
				continue
			}
		}
		dirOnly := strings.HasSuffix(line, "/")
		line = strings.Trim(line, "/")
		if line == "" {
			continue
		}
		rules = append(rules, ignoreRule{
			pattern: strings.ToLower(strings.ReplaceAll(line, `\`, `/`)),
			dirOnly: dirOnly,
			negate:  negate,
		})
	}
	return &IgnoreMatcher{rules: rules}
}

func LoadIgnoreFile(filePath string) (*IgnoreMatcher, error) {
	lines, err := readIgnoreLines(filePath)
	if err != nil {
		return nil, err
	}
	return NewIgnoreMatcher(lines), nil
}

// LoadIgnoreFileMerged loads user ignore lines merged ON TOP of DefaultIgnoreLines,
// so deleting/emptying the ignore file never disables massive-folder protection.
func LoadIgnoreFileMerged(filePath string) (*IgnoreMatcher, error) {
	lines, err := readIgnoreLines(filePath)
	if err != nil {
		return DefaultIgnoreMatcher(), err
	}
	combined := append(DefaultIgnoreLines(), lines...)
	return NewIgnoreMatcher(combined), nil
}

func readIgnoreLines(filePath string) ([]string, error) {
	f, err := os.Open(filePath)
	if err != nil {
		return nil, err
	}
	defer f.Close()

	var lines []string
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		lines = append(lines, sc.Text())
	}
	if err := sc.Err(); err != nil {
		return nil, err
	}
	return lines, nil
}

func (m *IgnoreMatcher) ShouldIgnore(relPath string) bool {
	if m == nil {
		return false
	}
	norm := strings.ToLower(strings.Trim(strings.ReplaceAll(relPath, `\`, `/`), "/"))
	if norm == "" {
		return false
	}
	if IsInternalFile(norm) {
		return true
	}
	segments := strings.Split(norm, "/")
	base := segments[len(segments)-1]

	ignored := false
	for _, r := range m.rules {
		matched := false
		if r.dirOnly {
			for _, seg := range segments {
				if ok, _ := path.Match(r.pattern, seg); ok {
					matched = true
					break
				}
			}
		} else if strings.Contains(r.pattern, "/") {
			matched, _ = path.Match(r.pattern, norm)
		} else {
			if ok, _ := path.Match(r.pattern, base); ok {
				matched = true
			} else {
				for _, seg := range segments {
					if ok, _ := path.Match(r.pattern, seg); ok {
						matched = true
						break
					}
				}
			}
		}
		if matched {
			ignored = !r.negate
		}
	}
	return ignored
}
