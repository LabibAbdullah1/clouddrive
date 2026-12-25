package watcher

import "testing"

func TestIgnoreMatcher(t *testing.T) {
	m := DefaultIgnoreMatcher()

	ignored := []string{
		"node_modules/pkg/index.js",
		`project\node_modules\a\b.js`,
		".git/HEAD",
		"vendor/github.com/foo/bar.go",
		"docs/draft.tmp",
		"downloads/video.part",
		"~$report.docx",
		"Photos/Thumbs.db",
		"desktop.ini",
	}
	for _, p := range ignored {
		if !m.ShouldIgnore(p) {
			t.Errorf("expected %q to be ignored", p)
		}
	}

	allowed := []string{
		"docs/report.pdf",
		"Photos/vacation.jpg",
		"src/main.go",
		"notes/todo.md",
	}
	for _, p := range allowed {
		if m.ShouldIgnore(p) {
			t.Errorf("expected %q to NOT be ignored", p)
		}
	}
}
