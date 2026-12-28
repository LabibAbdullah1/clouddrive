package mount

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"time"
)

type Options struct {
	ServerURL    string
	Username     string
	Password     string
	Preferred    string
	CacheDir     string
	CacheMaxSize string
	CacheMaxAge  string
	VolName      string
	IconPath     string
}

type Manager struct {
	mu          sync.Mutex
	cmd         *exec.Cmd
	activeDrive string
}

func NewManager() *Manager {
	return &Manager{}
}

func (m *Manager) ActiveDrive() string {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.activeDrive
}

func FindRclone() (string, error) {
	if p, err := exec.LookPath("rclone.exe"); err == nil {
		return p, nil
	}
	if p, err := exec.LookPath("rclone"); err == nil {
		return p, nil
	}
	if local := os.Getenv("LOCALAPPDATA"); local != "" {
		candidates := []string{
			filepath.Join(local, "CloudDrive", "bin", "rclone.exe"),
			filepath.Join(local, "Microsoft", "WinGet", "Links", "rclone.exe"),
		}
		for _, cand := range candidates {
			if _, err := os.Stat(cand); err == nil {
				return cand, nil
			}
		}
		// winget installs rclone inside a versioned package folder and the new PATH
		// entry is not visible to processes spawned by the installer itself.
		pkgPattern := filepath.Join(local, "Microsoft", "WinGet", "Packages", "Rclone.Rclone_*", "*", "rclone.exe")
		if matches, err := filepath.Glob(pkgPattern); err == nil && len(matches) > 0 {
			return matches[0], nil
		}
	}
	return "", errors.New("rclone.exe not found — jalankan scripts/setup-virtual-drive.ps1")
}

func ObscurePassword(rclonePath, plain string) (string, error) {
	cmd := exec.Command(rclonePath, "obscure", plain)
	hideWindow(cmd)
	var out bytes.Buffer
	cmd.Stdout = &out
	if err := cmd.Run(); err != nil {
		return "", fmt.Errorf("rclone obscure failed: %w", err)
	}
	return strings.TrimSpace(out.String()), nil
}

// BuildArgs constructs rclone mount arguments for streaming WebDAV with
// automatic local cache eviction so the local SSD never fills up.
func BuildArgs(opts Options, driveLetter, obscuredPass string) []string {
	webdavURL := strings.TrimRight(opts.ServerURL, "/") + "/webdav"
	volName := opts.VolName
	if volName == "" {
		volName = "CloudDrive"
	}
	cacheMaxSize := opts.CacheMaxSize
	if cacheMaxSize == "" {
		cacheMaxSize = "1G"
	}
	cacheMaxAge := opts.CacheMaxAge
	if cacheMaxAge == "" {
		cacheMaxAge = "10m"
	}

	args := []string{
		"mount",
		":webdav:",
		driveLetter,
		"--webdav-url", webdavURL,
		"--webdav-vendor", "other",
		"--webdav-user", opts.Username,
		"--webdav-pass", obscuredPass,
		"--vfs-cache-mode", "full",
		"--vfs-write-back", "3s",
		"--vfs-cache-max-size", cacheMaxSize,
		"--vfs-cache-max-age", cacheMaxAge,
		"--vfs-cache-poll-interval", "1m",
		"--volname", volName,
		"--dir-cache-time", "30s",
		"--log-level", "INFO",
	}
	if opts.CacheDir != "" {
		logFile := filepath.Join(filepath.Dir(opts.CacheDir), "rclone.log")
		args = append(args, "--cache-dir", opts.CacheDir, "--log-file", logFile)
	}
	return args
}

func (m *Manager) Mount(ctx context.Context, opts Options) (string, error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	if m.cmd != nil && m.cmd.Process != nil {
		return m.activeDrive, nil
	}

	rclonePath, err := FindRclone()
	if err != nil {
		return "", err
	}
	if opts.Username == "" || opts.Password == "" {
		return "", errors.New("WebDAV username/password belum diset — jalankan clouddrive mount-login")
	}

	drive, err := PickDriveLetter(opts.Preferred, IsDriveUsed)
	if err != nil {
		return "", err
	}

	obs, err := ObscurePassword(rclonePath, opts.Password)
	if err != nil {
		return "", err
	}

	if opts.CacheDir != "" {
		_ = os.MkdirAll(opts.CacheDir, 0o755)
	}

	args := BuildArgs(opts, drive, obs)
	cmd := exec.CommandContext(ctx, rclonePath, args...)
	hideWindow(cmd)
	if err := cmd.Start(); err != nil {
		return "", fmt.Errorf("failed to start rclone mount: %w", err)
	}

	m.cmd = cmd
	m.activeDrive = drive

	exited := make(chan error, 1)
	go func(c *exec.Cmd) {
		err := c.Wait()
		exited <- err
		m.mu.Lock()
		if m.cmd == c {
			m.cmd = nil
			m.activeDrive = ""
		}
		m.mu.Unlock()
	}(cmd)

	// Wait up to 8 seconds to verify the virtual drive actually appears in Windows.
	deadline := time.Now().Add(8 * time.Second)
	for time.Now().Before(deadline) {
		select {
		case err := <-exited:
			return "", fmt.Errorf("rclone mount exited early: %w", err)
		default:
		}
		if IsDriveUsed(drive) {
			if opts.IconPath != "" {
				_ = SetDriveIcon(drive, opts.IconPath)
			}
			return drive, nil
		}
		time.Sleep(250 * time.Millisecond)
	}
	return "", fmt.Errorf("drive %s tidak muncul setelah 8 detik — pastikan WinFsp terpasang dan kredensial WebDAV benar", drive)
}

func (m *Manager) Unmount() {
	m.mu.Lock()
	cmd := m.cmd
	drive := m.activeDrive
	m.cmd = nil
	m.activeDrive = ""
	m.mu.Unlock()

	if cmd != nil && cmd.Process != nil {
		_ = cmd.Process.Kill()
	}
	if drive != "" {
		RemoveDriveIcon(drive)
	}
}

func hideWindow(cmd *exec.Cmd) {
	if cmd.SysProcAttr == nil {
		cmd.SysProcAttr = &syscall.SysProcAttr{}
	}
	setHideWindow(cmd.SysProcAttr)
}
