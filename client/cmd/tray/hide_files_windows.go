//go:build windows

package main

import (
	"os"
	"path/filepath"
	"syscall"

	"golang.org/x/sys/windows"
)

func hideLocalSystemFiles(syncDir string) {
	if syncDir == "" {
		return
	}
	names := []string{
		".syncignore",
		".clouddrive-state.db",
		".clouddrive-state.db-wal",
		".clouddrive-state.db-shm",
	}
	for _, name := range names {
		p := filepath.Join(syncDir, name)
		if _, err := os.Stat(p); err != nil {
			continue
		}
		ptr, err := syscall.UTF16PtrFromString(p)
		if err != nil {
			continue
		}
		attrs, err := windows.GetFileAttributes(ptr)
		if err != nil {
			continue
		}
		if attrs&windows.FILE_ATTRIBUTE_HIDDEN == 0 {
			_ = windows.SetFileAttributes(ptr, attrs|windows.FILE_ATTRIBUTE_HIDDEN)
		}
	}
}
