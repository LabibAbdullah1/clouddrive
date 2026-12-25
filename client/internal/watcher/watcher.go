package watcher

import (
	"context"
	"os"
	"path/filepath"
	"sync"
	"time"

	"clouddrive/shared/pathsanitize"
	"github.com/fsnotify/fsnotify"
)

// Watcher observes a local sync directory recursively, filters ignored paths,
// and debounces rapid bursts of filesystem events.
type Watcher struct {
	rootDir  string
	debounce time.Duration
	ignore   *IgnoreMatcher
	fsw      *fsnotify.Watcher
	events   chan string
	errs     chan error
}

func New(rootDir string, debounce time.Duration, ignore *IgnoreMatcher) (*Watcher, error) {
	if debounce <= 0 {
		debounce = 800 * time.Millisecond
	}
	if ignore == nil {
		ignore = DefaultIgnoreMatcher()
	}
	fsw, err := fsnotify.NewWatcher()
	if err != nil {
		return nil, err
	}
	w := &Watcher{
		rootDir:  rootDir,
		debounce: debounce,
		ignore:   ignore,
		fsw:      fsw,
		events:   make(chan string, 128),
		errs:     make(chan error, 16),
	}
	if err := w.addRecursive(rootDir); err != nil {
		_ = fsw.Close()
		return nil, err
	}
	return w, nil
}

func (w *Watcher) Events() <-chan string { return w.events }
func (w *Watcher) Errors() <-chan error  { return w.errs }

func (w *Watcher) Close() error {
	return w.fsw.Close()
}

func (w *Watcher) Run(ctx context.Context) {
	var mu sync.Mutex
	timers := make(map[string]*time.Timer)

	schedule := func(rel string) {
		mu.Lock()
		defer mu.Unlock()
		if t, ok := timers[rel]; ok {
			t.Stop()
		}
		timers[rel] = time.AfterFunc(w.debounce, func() {
			mu.Lock()
			delete(timers, rel)
			mu.Unlock()
			select {
			case w.events <- rel:
			case <-ctx.Done():
			}
		})
	}

	for {
		select {
		case <-ctx.Done():
			mu.Lock()
			for _, t := range timers {
				t.Stop()
			}
			mu.Unlock()
			return
		case err, ok := <-w.fsw.Errors:
			if !ok {
				return
			}
			select {
			case w.errs <- err:
			default:
			}
		case ev, ok := <-w.fsw.Events:
			if !ok {
				return
			}
			relRaw, err := filepath.Rel(w.rootDir, ev.Name)
			if err != nil {
				continue
			}
			rel, err := pathsanitize.Sanitize(relRaw)
			if err != nil || w.ignore.ShouldIgnore(rel) {
				continue
			}
			if ev.Op&fsnotify.Create != 0 {
				if info, err := os.Stat(ev.Name); err == nil && info.IsDir() {
					_ = w.addRecursive(ev.Name)
					continue
				}
			}
			schedule(rel)
		}
	}
}

func (w *Watcher) addRecursive(dir string) error {
	return filepath.Walk(dir, func(p string, info os.FileInfo, err error) error {
		if err != nil || !info.IsDir() {
			return nil
		}
		if p != w.rootDir {
			rel, relErr := filepath.Rel(w.rootDir, p)
			if relErr == nil && w.ignore.ShouldIgnore(rel) {
				return filepath.SkipDir
			}
		}
		return w.fsw.Add(p)
	})
}
