package watcher

import (
	"os"
	"path/filepath"
	"testing"
)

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
		"EmptyFolder/.keep",
		".syncignore",
		".clouddrive-state.db-wal",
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

func TestLoadIgnoreFileMergedAndNegate(t *testing.T) {
	dir := t.TempDir()
	ignoreFile := filepath.Join(dir, "syncignore")
	content := "*.log\n!dist/\n!.keep\n!.syncignore\n"
	if err := os.WriteFile(ignoreFile, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	m, err := LoadIgnoreFileMerged(ignoreFile)
	if err != nil {
		t.Fatalf("LoadIgnoreFileMerged: %v", err)
	}
	if !m.ShouldIgnore("node_modules/a/index.js") {
		t.Fatal("default rule node_modules/ must stay active")
	}
	if !m.ShouldIgnore("app.log") {
		t.Fatal("custom rule *.log should be ignored")
	}
	if m.ShouldIgnore("dist/bundle.js") {
		t.Fatal("explicit !dist/ should allow dist/bundle.js")
	}
	if !m.ShouldIgnore("folder/.keep") || !m.ShouldIgnore(".syncignore") {
		t.Fatal("internal files must never be unignored")
	}
}
