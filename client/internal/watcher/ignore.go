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
}

// IgnoreMatcher evaluates .syncignore patterns against POSIX relative paths.
type IgnoreMatcher struct {
	rules []ignoreRule
}

func DefaultIgnoreMatcher() *IgnoreMatcher {
	return NewIgnoreMatcher([]string{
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
	})
}

func NewIgnoreMatcher(lines []string) *IgnoreMatcher {
	var rules []ignoreRule
	for _, raw := range lines {
		line := strings.TrimSpace(raw)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		dirOnly := strings.HasSuffix(line, "/")
		line = strings.Trim(line, "/")
		if line == "" {
			continue
		}
		rules = append(rules, ignoreRule{
			pattern: strings.ToLower(strings.ReplaceAll(line, `\`, `/`)),
			dirOnly: dirOnly,
		})
	}
	return &IgnoreMatcher{rules: rules}
}

func LoadIgnoreFile(filePath string) (*IgnoreMatcher, error) {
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
	return NewIgnoreMatcher(lines), nil
}

func (m *IgnoreMatcher) ShouldIgnore(relPath string) bool {
	if m == nil {
		return false
	}
	norm := strings.ToLower(strings.Trim(strings.ReplaceAll(relPath, `\`, `/`), "/"))
	if norm == "" {
		return false
	}
	segments := strings.Split(norm, "/")
	base := segments[len(segments)-1]

	if base == ".syncignore" || strings.HasPrefix(base, ".clouddrive-state.db") {
		return true
	}

	for _, r := range m.rules {
		if r.dirOnly {
			for _, seg := range segments {
				if matched, _ := path.Match(r.pattern, seg); matched {
					return true
				}
			}
			continue
		}
		if strings.Contains(r.pattern, "/") {
			if matched, _ := path.Match(r.pattern, norm); matched {
				return true
			}
			continue
		}
		if matched, _ := path.Match(r.pattern, base); matched {
			return true
		}
		for _, seg := range segments {
			if matched, _ := path.Match(r.pattern, seg); matched {
				return true
			}
		}
	}
	return false
}
