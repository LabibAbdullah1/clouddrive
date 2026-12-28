//go:build windows

package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"syscall"
	"time"
	"unsafe"

	"clouddrive/client/internal/api"
	"clouddrive/client/internal/config"
	"clouddrive/client/internal/credentials"
	"clouddrive/client/internal/db"
	"clouddrive/client/internal/mount"
	"clouddrive/client/internal/syncer"
	"clouddrive/client/internal/updater"
	"clouddrive/client/internal/watcher"
	"golang.org/x/sys/windows"
)

const (
	appVersion = "5.0.0"

	wmApp       = 0x8000
	wmTray      = wmApp + 1
	wmDestroy   = 0x0002
	wmCommand   = 0x0111
	wmRButtonUp = 0x0205
	wmLBtnDbl   = 0x0203

	nimAdd    = 0x00000000
	nimModify = 0x00000001
	nimDelete = 0x00000002

	nifMessage = 0x00000001
	nifIcon    = 0x00000002
	nifTip     = 0x00000004
	nifInfo    = 0x00000010

	niifWarning         = 0x00000002
	ninBalloonUserClick = wmApp + 0 // Shell sends 0x0405
	wmBalloonClick      = 0x0405

	mfString     = 0x00000000
	mfGrayed     = 0x00000001
	mfSeparator  = 0x00000800
	tpmRightBtn  = 0x0002
	tpmReturnCmd = 0x0100

	idiApplication = 32512

	idOpenFolder = 1001
	idSyncNow    = 1002
	idPause      = 1003
	idOpenConfig = 1004
	idViewLog    = 1005
	idQuit       = 1006
	idOpenDrive  = 1007
	idToggleMnt  = 1008
	idSettings   = 1009
	idCheckUpd   = 1010
)

var (
	user32   = windows.NewLazySystemDLL("user32.dll")
	shell32  = windows.NewLazySystemDLL("shell32.dll")
	kernel32 = windows.NewLazySystemDLL("kernel32.dll")

	procRegisterClassExW   = user32.NewProc("RegisterClassExW")
	procCreateWindowExW    = user32.NewProc("CreateWindowExW")
	procDefWindowProcW     = user32.NewProc("DefWindowProcW")
	procGetMessageW        = user32.NewProc("GetMessageW")
	procTranslateMessage   = user32.NewProc("TranslateMessage")
	procDispatchMessageW   = user32.NewProc("DispatchMessageW")
	procPostQuitMessage    = user32.NewProc("PostQuitMessage")
	procDestroyWindow      = user32.NewProc("DestroyWindow")
	procLoadIconW          = user32.NewProc("LoadIconW")
	procLoadImageW         = user32.NewProc("LoadImageW")
	procCreatePopupMenu    = user32.NewProc("CreatePopupMenu")
	procAppendMenuW        = user32.NewProc("AppendMenuW")
	procDestroyMenu        = user32.NewProc("DestroyMenu")
	procTrackPopupMenu     = user32.NewProc("TrackPopupMenu")
	procGetCursorPos       = user32.NewProc("GetCursorPos")
	procSetForegroundWin   = user32.NewProc("SetForegroundWindow")
	procPostMessageW       = user32.NewProc("PostMessageW")
	procShellNotifyIconW   = shell32.NewProc("Shell_NotifyIconW")
	procGetModuleHandleW   = kernel32.NewProc("GetModuleHandleW")
)

type wndClassExW struct {
	cbSize        uint32
	style         uint32
	lpfnWndProc   uintptr
	cbClsExtra    int32
	cbWndExtra    int32
	hInstance     uintptr
	hIcon         uintptr
	hCursor       uintptr
	hbrBackground uintptr
	lpszMenuName  *uint16
	lpszClassName *uint16
	hIconSm       uintptr
}

type point struct {
	x, y int32
}

type msg struct {
	hwnd    uintptr
	message uint32
	wParam  uintptr
	lParam  uintptr
	time    uint32
	pt      point
}

type notifyIconDataW struct {
	cbSize           uint32
	hWnd             uintptr
	uID              uint32
	uFlags           uint32
	uCallbackMessage uint32
	hIcon            uintptr
	szTip            [128]uint16
	dwState          uint32
	dwStateMask      uint32
	szInfo           [256]uint16
	uTimeout         uint32
	szInfoTitle      [64]uint16
	dwInfoFlags      uint32
}

type trayApp struct {
	configPath     string
	logPath        string
	cfg            config.Config
	token          string
	authAlertShown bool

	hwnd       uintptr
	statusMu   sync.Mutex
	statusText string
	paused     bool
	recentSync []string

	syncNowCh chan struct{}
	mounter   *mount.Manager
	ctx       context.Context
	cancel    context.CancelFunc
}

var globalTray *trayApp

func main() {
	runtime.LockOSThread()

	defaultCfg := ""
	if localApp := os.Getenv("LOCALAPPDATA"); localApp != "" {
		defaultCfg = filepath.Join(localApp, "CloudDrive", "config.json")
	}
	cfgFlag := flag.String("config", defaultCfg, "path to config.json")
	settingsFlag := flag.Bool("settings", false, "open account settings window")
	flag.Parse()

	logDir := filepath.Dir(*cfgFlag)
	if logDir == "" || logDir == "." {
		logDir = "."
	}
	_ = os.MkdirAll(logDir, 0o755)
	logPath := filepath.Join(logDir, "sync.log")

	logFile, err := os.OpenFile(logPath, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
	if err == nil {
		defer logFile.Close()
		slog.SetDefault(slog.New(slog.NewTextHandler(logFile, &slog.HandlerOptions{Level: slog.LevelInfo})))
	}

	app := &trayApp{
		configPath: *cfgFlag,
		logPath:    logPath,
		statusText: "Starting...",
		syncNowCh:  make(chan struct{}, 1),
		mounter:    mount.NewManager(),
	}

	if cfg, err := config.Load(*cfgFlag); err != nil {
		slog.Error("failed to load config", "path", *cfgFlag, "err", err)
		app.statusText = "Config error — check config.json"
	} else {
		app.cfg = cfg
		tokPath := credentials.DefaultPath(cfg.ClientID)
		if tok, err := credentials.Load(tokPath); err != nil {
			slog.Error("failed to load saved DPAPI token", "path", tokPath, "err", err)
			app.statusText = "Not logged in — run clouddrive login"
		} else {
			app.token = tok
		}
	}

	globalTray = app

	if *settingsFlag {
		openSettingsWindow(app.configPath, app.cfg, app.statusText, true, nil)
		return
	}

	ctx, cancel := context.WithCancel(context.Background())
	app.ctx = ctx
	app.cancel = cancel

	if app.cfg.Mount.Enabled && app.cfg.Mount.AutoMount {
		go app.mountVirtualDrive()
	}
	if app.cfg.Mount.SyncFolderEnabled {
		go app.runSyncLoop(ctx)
	} else {
		app.statusText = "Stream mode"
	}

	if err := app.runWindow(); err != nil {
		slog.Error("tray window failed", "err", err)
		os.Exit(1)
	}
	app.mounter.Unmount()
	cancel()
}

func (a *trayApp) mountVirtualDrive() {
	passPath := credentials.WebDAVPasswordPath(a.cfg.ClientID)
	pass, err := credentials.Load(passPath)
	if err != nil {
		slog.Warn("WebDAV password not found", "path", passPath, "err", err)
		a.setStatus("Mount failed: run setup-virtual-drive")
		return
	}
	cacheDir := filepath.Join(filepath.Dir(a.configPath), "vfs-cache")
	iconPath := ""
	if exe, err := os.Executable(); err == nil {
		cand := filepath.Join(filepath.Dir(exe), "clouddrive.ico")
		if _, statErr := os.Stat(cand); statErr == nil {
			iconPath = cand
		}
	}
	drive, err := a.mounter.Mount(a.ctx, mount.Options{
		ServerURL:    a.cfg.ServerURL,
		Username:     a.cfg.Mount.Username,
		Password:     pass,
		Preferred:    a.cfg.Mount.DriveLetter,
		CacheDir:     cacheDir,
		CacheMaxSize: a.cfg.Mount.CacheMaxSize,
		CacheMaxAge:  a.cfg.Mount.CacheMaxAge,
		VolName:      "CloudDrive",
		IconPath:     iconPath,
	})
	if err != nil {
		slog.Error("virtual drive mount failed", "err", err)
		a.setStatus("Mount error (see log)")
		return
	}
	slog.Info("virtual drive mounted", "drive", drive, "cache_max_size", a.cfg.Mount.CacheMaxSize, "cache_max_age", a.cfg.Mount.CacheMaxAge)
	if drive != a.cfg.Mount.DriveLetter {
		a.cfg.Mount.DriveLetter = drive
		_ = config.Save(a.configPath, a.cfg)
	}
	a.setStatus("Mounted " + drive)
}

func (a *trayApp) showAuthBalloon(title, message string) {
	a.statusMu.Lock()
	if a.authAlertShown || a.hwnd == 0 {
		a.statusMu.Unlock()
		return
	}
	a.authAlertShown = true
	hwnd := a.hwnd
	a.statusMu.Unlock()

	nid := makeNotifyIcon(hwnd, "CloudDrive - Perlu login ulang")
	nid.uFlags |= nifInfo
	nid.dwInfoFlags = niifWarning
	if u16Title, err := syscall.UTF16FromString(title); err == nil {
		copy(nid.szInfoTitle[:len(nid.szInfoTitle)-1], u16Title)
	}
	if u16Msg, err := syscall.UTF16FromString(message); err == nil {
		copy(nid.szInfo[:len(nid.szInfo)-1], u16Msg)
	}
	procShellNotifyIconW.Call(nimModify, uintptr(unsafe.Pointer(&nid)))
}

func (a *trayApp) applyNewCredentials(cfg config.Config, token string) {
	a.statusMu.Lock()
	a.cfg = cfg
	a.token = token
	a.authAlertShown = false
	a.statusMu.Unlock()

	a.mounter.Unmount()
	go a.mountVirtualDrive()
	select {
	case a.syncNowCh <- struct{}{}:
	default:
	}
}

func (a *trayApp) setStatus(status string) {
	a.statusMu.Lock()
	a.statusText = status
	hwnd := a.hwnd
	a.statusMu.Unlock()

	if hwnd != 0 {
		nid := makeNotifyIcon(hwnd, "CloudDrive — "+status)
		procShellNotifyIconW.Call(nimModify, uintptr(unsafe.Pointer(&nid)))
	}
}

func (a *trayApp) getStatus() (string, bool) {
	a.statusMu.Lock()
	defer a.statusMu.Unlock()
	return a.statusText, a.paused
}

func (a *trayApp) togglePause() {
	a.statusMu.Lock()
	a.paused = !a.paused
	paused := a.paused
	a.statusMu.Unlock()

	if paused {
		a.setStatus("Paused")
		slog.Info("sync paused by user")
	} else {
		a.setStatus("Idle")
		slog.Info("sync resumed by user")
		select {
		case a.syncNowCh <- struct{}{}:
		default:
		}
	}
}

func (a *trayApp) runSyncLoop(ctx context.Context) {
	if a.token == "" || a.cfg.SyncDir == "" {
		return
	}

	if err := os.MkdirAll(a.cfg.SyncDir, 0o755); err != nil {
		slog.Error("create sync dir failed", "err", err)
		a.setStatus("Error: sync dir")
		return
	}
	dbPath := config.DefaultStateDBPath(a.cfg.ClientID)
	_ = config.MigrateLegacyLocalFile(filepath.Join(a.cfg.SyncDir, ".clouddrive-state.db"), dbPath, true)
	ignorePath := config.DefaultIgnorePath()
	_ = config.MigrateLegacyLocalFile(filepath.Join(a.cfg.SyncDir, ".syncignore"), ignorePath, false)
	hideLocalSystemFiles(a.cfg.SyncDir)

	store, err := db.Open(dbPath)
	if err != nil {
		slog.Error("open client db failed", "err", err)
		a.setStatus("Error: local db")
		return
	}
	defer func() { _ = store.Close() }()

	ignore, _ := watcher.LoadIgnoreFileMerged(ignorePath)

	eng := syncer.NewEngine(syncer.Config{
		ClientID:         a.cfg.ClientID,
		SyncDir:          a.cfg.SyncDir,
		ChunkSize:        a.cfg.ChunkSizeBytes,
		MaxDeletePercent: a.cfg.SafetyGuard.MaxDeletePercent,
		MaxDeleteCount:   a.cfg.SafetyGuard.MaxDeleteCount,
		MaxUploadCount:   a.cfg.SafetyGuard.MaxUploadCount,
	}, api.NewClient(a.cfg.ServerURL, a.token, a.cfg.ClientID), store, ignore)

	w, err := watcher.New(a.cfg.SyncDir, time.Duration(a.cfg.DebounceMS)*time.Millisecond, ignore)
	if err != nil {
		slog.Error("watcher init failed", "err", err)
		a.setStatus("Error: watcher")
		return
	}
	defer func() { _ = w.Close() }()
	go w.Run(ctx)

	ticker := time.NewTicker(time.Duration(a.cfg.PollIntervalSeconds) * time.Second)
	defer ticker.Stop()

	slog.Info("clouddrive-tray started", "version", appVersion, "dir", a.cfg.SyncDir, "server", a.cfg.ServerURL)
	a.setStatus("Idle")

	for {
		_, paused := a.getStatus()
		if !paused {
			a.setStatus("Syncing...")
			rep, err := eng.SyncOnce(ctx)
			if err != nil {
				slog.Warn("sync cycle error", "err", err)
				var apiErr *api.APIError
				if errors.As(err, &apiErr) && apiErr.StatusCode == http.StatusUnauthorized {
					a.setStatus("Perlu login ulang (401)")
					a.showAuthBalloon("Password CloudDrive berubah", "Klik di sini untuk memperbarui kredensial Anda.")
				} else {
					a.setStatus("Error (see log)")
				}
			} else {
				a.statusMu.Lock()
				a.authAlertShown = false
				a.statusMu.Unlock()
				if rep.Pulled+rep.Uploaded+rep.Renamed+rep.Deleted+rep.Conflicts > 0 {
					slog.Info("sync cycle", "pulled", rep.Pulled, "uploaded", rep.Uploaded, "renamed", rep.Renamed, "deleted", rep.Deleted, "conflicts", rep.Conflicts)
					stamp := time.Now().Format("15:04")
					var parts []string
					if rep.Uploaded > 0 {
						parts = append(parts, fmt.Sprintf("↑ %d tersimpan", rep.Uploaded))
					}
					if rep.Pulled > 0 {
						parts = append(parts, fmt.Sprintf("↓ %d diunduh", rep.Pulled))
					}
					if rep.Renamed > 0 {
						parts = append(parts, fmt.Sprintf("⇄ %d diubah nama", rep.Renamed))
					}
					if rep.Deleted > 0 {
						parts = append(parts, fmt.Sprintf("× %d dihapus", rep.Deleted))
					}
					if rep.Conflicts > 0 {
						parts = append(parts, fmt.Sprintf("! %d konflik", rep.Conflicts))
					}
					if len(parts) > 0 {
						entry := strings.Join(parts, ", ") + " · " + stamp
						a.statusMu.Lock()
						a.recentSync = append([]string{entry}, a.recentSync...)
						if len(a.recentSync) > 5 {
							a.recentSync = a.recentSync[:5]
						}
						a.statusMu.Unlock()
					}
				}
				a.setStatus("Tersinkron")
			}
		}

		select {
		case <-ctx.Done():
			slog.Info("clouddrive-tray stopped")
			return
		case <-a.syncNowCh:
		case <-w.Events():
		case <-ticker.C:
		}
	}
}

func (a *trayApp) runWindow() error {
	hInst, _, _ := procGetModuleHandleW.Call(0)
	className, _ := syscall.UTF16PtrFromString("CloudDriveTrayClass")

	wc := wndClassExW{
		cbSize:        uint32(unsafe.Sizeof(wndClassExW{})),
		lpfnWndProc:   syscall.NewCallback(wndProc),
		hInstance:     hInst,
		lpszClassName: className,
	}
	if r, _, err := procRegisterClassExW.Call(uintptr(unsafe.Pointer(&wc))); r == 0 {
		return err
	}

	title, _ := syscall.UTF16PtrFromString("CloudDrive Tray")
	hwnd, _, err := procCreateWindowExW.Call(
		0,
		uintptr(unsafe.Pointer(className)),
		uintptr(unsafe.Pointer(title)),
		0,
		0, 0, 0, 0,
		0, 0, hInst, 0,
	)
	if hwnd == 0 {
		return err
	}
	a.hwnd = hwnd

	nid := makeNotifyIcon(hwnd, "CloudDrive — "+a.statusText)
	procShellNotifyIconW.Call(nimAdd, uintptr(unsafe.Pointer(&nid)))
	defer procShellNotifyIconW.Call(nimDelete, uintptr(unsafe.Pointer(&nid)))

	var m msg
	for {
		ret, _, _ := procGetMessageW.Call(uintptr(unsafe.Pointer(&m)), 0, 0, 0)
		if int32(ret) <= 0 {
			break
		}
		procTranslateMessage.Call(uintptr(unsafe.Pointer(&m)))
		procDispatchMessageW.Call(uintptr(unsafe.Pointer(&m)))
	}
	return nil
}

func loadTrayIcon() uintptr {
	const (
		imageIcon      = 1
		lrLoadFromFile = 0x0010
		lrDefaultSize  = 0x0040
	)
	if exe, err := os.Executable(); err == nil {
		icoPath := filepath.Join(filepath.Dir(exe), "clouddrive.ico")
		if _, err := os.Stat(icoPath); err == nil {
			ptr, _ := syscall.UTF16PtrFromString(icoPath)
			if h, _, _ := procLoadImageW.Call(0, uintptr(unsafe.Pointer(ptr)), imageIcon, 0, 0, lrLoadFromFile|lrDefaultSize); h != 0 {
				return h
			}
		}
	}
	icon, _, _ := procLoadIconW.Call(0, idiApplication)
	return icon
}

func makeNotifyIcon(hwnd uintptr, tip string) notifyIconDataW {
	icon := loadTrayIcon()
	var nid notifyIconDataW
	nid.cbSize = uint32(unsafe.Sizeof(nid))
	nid.hWnd = hwnd
	nid.uID = 1
	nid.uFlags = nifMessage | nifIcon | nifTip
	nid.uCallbackMessage = wmTray
	nid.hIcon = icon

	utf16Tip, _ := syscall.UTF16FromString(tip)
	copy(nid.szTip[:len(nid.szTip)-1], utf16Tip)
	return nid
}

func (a *trayApp) showMenu() {
	menu, _, _ := procCreatePopupMenu.Call()
	if menu == 0 {
		return
	}
	defer procDestroyMenu.Call(menu)

	status, paused := a.getStatus()
	appendMenu := func(flags uint32, id uintptr, text string) {
		if flags&mfSeparator != 0 {
			procAppendMenuW.Call(menu, uintptr(flags), 0, 0)
			return
		}
		ptr, _ := syscall.UTF16PtrFromString(text)
		procAppendMenuW.Call(menu, uintptr(flags), id, uintptr(unsafe.Pointer(ptr)))
	}

	activeDrive := a.mounter.ActiveDrive()
	appendMenu(mfString|mfGrayed, 0, "Status: "+status)
	a.statusMu.Lock()
	recent := append([]string(nil), a.recentSync...)
	a.statusMu.Unlock()
	for _, r := range recent {
		appendMenu(mfString|mfGrayed, 0, "  • "+r)
	}
	appendMenu(mfSeparator, 0, "")
	if activeDrive != "" {
		appendMenu(mfString, idOpenDrive, "Open Virtual Drive ("+activeDrive+`\)`)
		appendMenu(mfString, idToggleMnt, "Unmount Drive ("+activeDrive+")")
	} else {
		pref := a.cfg.Mount.DriveLetter
		if pref == "" {
			pref = "E:"
		}
		appendMenu(mfString, idToggleMnt, "Mount Virtual Drive ("+pref+")")
	}
	appendMenu(mfSeparator, 0, "")
	appendMenu(mfString, idOpenFolder, "Open Sync Folder")
	appendMenu(mfString, idSyncNow, "Sync Now")
	if paused {
		appendMenu(mfString, idPause, "Resume Sync")
	} else {
		appendMenu(mfString, idPause, "Pause Sync")
	}
	appendMenu(mfSeparator, 0, "")
	appendMenu(mfString, idSettings, "Pengaturan Akun...")
	appendMenu(mfString, idCheckUpd, "Cek Pembaruan...")
	appendMenu(mfString, idOpenConfig, "Open Config")
	appendMenu(mfString, idViewLog, "View Log")
	appendMenu(mfSeparator, 0, "")
	appendMenu(mfString, idQuit, "Quit")

	var pt point
	procGetCursorPos.Call(uintptr(unsafe.Pointer(&pt)))
	procSetForegroundWin.Call(a.hwnd)
	cmd, _, _ := procTrackPopupMenu.Call(menu, tpmRightBtn|tpmReturnCmd, uintptr(pt.x), uintptr(pt.y), 0, a.hwnd, 0)
	procPostMessageW.Call(a.hwnd, 0, 0, 0)

	switch cmd {
	case idOpenDrive:
		if d := a.mounter.ActiveDrive(); d != "" {
			_ = exec.Command("explorer.exe", d+`\`).Start()
		}
	case idToggleMnt:
		if a.mounter.ActiveDrive() != "" {
			a.mounter.Unmount()
			a.setStatus("Unmounted")
		} else {
			go a.mountVirtualDrive()
		}
	case idOpenFolder:
		if a.cfg.SyncDir != "" {
			_ = exec.Command("explorer.exe", a.cfg.SyncDir).Start()
		}
	case idSyncNow:
		select {
		case a.syncNowCh <- struct{}{}:
		default:
		}
	case idPause:
		a.togglePause()
	case idSettings:
		st, _ := a.getStatus()
		openSettingsWindow(a.configPath, a.cfg, "Status: "+st, false, a.applyNewCredentials)
	case idCheckUpd:
		go func() {
			res, err := updater.CheckLatest(context.Background(), appVersion, updater.DefaultRepo)
			a.statusMu.Lock()
			a.authAlertShown = false
			a.statusMu.Unlock()
			if err != nil {
				a.showAuthBalloon("CloudDrive Update", "Gagal memeriksa pembaruan: "+err.Error())
				return
			}
			if res.HasUpdate && res.ReleaseURL != "" {
				a.showAuthBalloon("Pembaruan tersedia: "+res.LatestVersion, "Membuka halaman rilis GitHub...")
				_ = exec.Command("rundll32", "url.dll,FileProtocolHandler", res.ReleaseURL).Start()
			} else {
				a.showAuthBalloon("CloudDrive", "Aplikasi sudah versi terbaru ("+appVersion+").")
			}
		}()
	case idOpenConfig:
		_ = exec.Command("notepad.exe", a.configPath).Start()
	case idViewLog:
		_ = exec.Command("notepad.exe", a.logPath).Start()
	case idQuit:
		procDestroyWindow.Call(a.hwnd)
	}
}

func wndProc(hwnd uintptr, message uint32, wParam, lParam uintptr) uintptr {
	switch message {
	case wmTray:
		if globalTray != nil {
			switch lParam {
			case wmRButtonUp:
				globalTray.showMenu()
			case wmLBtnDbl, wmBalloonClick:
				st, _ := globalTray.getStatus()
				openSettingsWindow(globalTray.configPath, globalTray.cfg, "Status: "+st, false, globalTray.applyNewCredentials)
			}
		}
		return 0
	case wmCommand:
		return 0
	case wmDestroy:
		procPostQuitMessage.Call(0)
		return 0
	}
	ret, _, _ := procDefWindowProcW.Call(hwnd, uintptr(message), wParam, lParam)
	return ret
}

func init() {
	_ = fmt.Sprintf
}
