package credentials

import (
	"errors"
	"os"
	"path/filepath"
)

var ErrNotFound = errors.New("credential not found")

// DefaultPath returns the per-user location for the encrypted device token.
func DefaultPath(clientID string) string {
	base, err := os.UserConfigDir()
	if err != nil || base == "" {
		base = "."
	}
	name := "token.dpapi"
	if clientID != "" {
		name = "token-" + clientID + ".dpapi"
	}
	return filepath.Join(base, "CloudDrive", name)
}

// WebDAVPasswordPath returns the per-user DPAPI file path for the WebDAV password.
func WebDAVPasswordPath(clientID string) string {
	base, err := os.UserConfigDir()
	if err != nil || base == "" {
		base = "."
	}
	name := "webdav.dpapi"
	if clientID != "" {
		name = "webdav-" + clientID + ".dpapi"
	}
	return filepath.Join(base, "CloudDrive", name)
}

func Delete(path string) error {
	err := os.Remove(path)
	if os.IsNotExist(err) {
		return nil
	}
	return err
}
