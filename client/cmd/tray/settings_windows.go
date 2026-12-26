//go:build windows

package main

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"time"
	"unsafe"

	"clouddrive/client/internal/api"
	"clouddrive/client/internal/config"
	"clouddrive/client/internal/credentials"
)

const (
	wsOverlapped   = 0x00000000
	wsCaption      = 0x00C00000
	wsSysMenu      = 0x00080000
	wsMinimizeBox  = 0x00020000
	wsVisible      = 0x10000000
	wsChild        = 0x40000000
	wsTabStop      = 0x00010000
	wsBorder       = 0x00800000
	wsExClientEdge = 0x00000200

	esAutoHScroll = 0x0080
	esPassword    = 0x0020
	emSetPassChar = 0x00CC
	bsDefPushBtn  = 0x0001
	bsAutoCheck   = 0x0003
	bmGetCheck    = 0x00F0
	bstChecked    = 1

	wmCreate   = 0x0001
	wmSetFont  = 0x0030
	wmClose    = 0x0010
	wmKeyDown  = 0x0100
	wmCtlColor = 0x0138
	vkEscape   = 0x1B
	swShow     = 5
	colorBtnFace = 15

	idSetServer  = 2001
	idSetUser    = 2002
	idSetPass    = 2003
	idSetDrive   = 2004
	idSetShowPw  = 2005
	idSetStatus  = 2006
	idSetSaveBtn = 2007
	idSetClose   = 2008
	wmSetResult  = wmApp + 10
)

var (
	gdi32 = syscall.NewLazyDLL("gdi32.dll")

	procCreateFontW       = gdi32.NewProc("CreateFontW")
	procDeleteObject      = gdi32.NewProc("DeleteObject")
	procSendMessageW      = user32.NewProc("SendMessageW")
	procGetWindowTextLenW = user32.NewProc("GetWindowTextLengthW")
	procGetWindowTextW    = user32.NewProc("GetWindowTextW")
	procSetWindowTextW    = user32.NewProc("SetWindowTextW")
	procEnableWindow      = user32.NewProc("EnableWindow")
	procShowWindow        = user32.NewProc("ShowWindow")
	procGetSystemMetrics  = user32.NewProc("GetSystemMetrics")
	procInvalidateRect    = user32.NewProc("InvalidateRect")
	procGetSysColorBrush  = user32.NewProc("GetSysColorBrush")
	procSetFocus          = user32.NewProc("SetFocus")
	procIsWindow          = user32.NewProc("IsWindow")
	procSetBkMode         = gdi32.NewProc("SetBkMode")
)

type settingsState struct {
	mu          sync.Mutex
	hwnd        uintptr
	font        uintptr
	hServer     uintptr
	hUser       uintptr
	hPass       uintptr
	hDrive      uintptr
	hShowPw     uintptr
	hStatus     uintptr
	hSaveBtn    uintptr
	configPath  string
	cfg         config.Config
	initialText string
	busy        bool
	standalone  bool
	pendingMsg  string
	pendingOK   bool
	onSaved     func(cfg config.Config, token string)
}

var (
	activeSettings *settingsState
	settingsClassOnce sync.Once
)

func openSettingsWindow(cfgPath string, cfg config.Config, initialStatus string, standalone bool, onSaved func(cfg config.Config, token string)) {
	if activeSettings != nil && activeSettings.hwnd != 0 {
		if r, _, _ := procIsWindow.Call(activeSettings.hwnd); r != 0 {
			procShowWindow.Call(activeSettings.hwnd, swShow)
			procSetForegroundWin.Call(activeSettings.hwnd)
			if initialStatus != "" {
				setWinText(activeSettings.hStatus, initialStatus)
			}
			return
		}
	}

	st := &settingsState{
		configPath:  cfgPath,
		cfg:         cfg,
		initialText: initialStatus,
		standalone:  standalone,
		onSaved:     onSaved,
	}
	activeSettings = st

	hInst, _, _ := procGetModuleHandleW.Call(0)
	className, _ := syscall.UTF16PtrFromString("CloudDriveAccountSettings")
	settingsClassOnce.Do(func() {
		bgBrush, _, _ := procGetSysColorBrush.Call(colorBtnFace)
		wc := wndClassExW{
			cbSize:        uint32(unsafe.Sizeof(wndClassExW{})),
			lpfnWndProc:   syscall.NewCallback(settingsWndProc),
			hInstance:     hInst,
			hIcon:         loadTrayIcon(),
			hIconSm:       loadTrayIcon(),
			hbrBackground: bgBrush,
			lpszClassName: className,
		}
		procRegisterClassExW.Call(uintptr(unsafe.Pointer(&wc)))
	})

	const winW, winH = 440, 352
	sw, _, _ := procGetSystemMetrics.Call(0)
	sh, _, _ := procGetSystemMetrics.Call(1)
	posX := (int(sw) - winW) / 2
	posY := (int(sh) - winH) / 2
	if posX < 0 {
		posX = 40
	}
	if posY < 0 {
		posY = 40
	}

	title, _ := syscall.UTF16PtrFromString("CloudDrive - Pengaturan Akun")
	hwnd, _, _ := procCreateWindowExW.Call(
		0,
		uintptr(unsafe.Pointer(className)),
		uintptr(unsafe.Pointer(title)),
		wsOverlapped|wsCaption|wsSysMenu|wsMinimizeBox|wsVisible,
		uintptr(posX), uintptr(posY), winW, winH,
		0, 0, hInst, 0,
	)
	if hwnd == 0 {
		return
	}
	st.hwnd = hwnd
	procSetForegroundWin.Call(hwnd)

	if standalone {
		var m msg
		for {
			ret, _, _ := procGetMessageW.Call(uintptr(unsafe.Pointer(&m)), 0, 0, 0)
			if int32(ret) <= 0 {
				break
			}
			if m.message == wmKeyDown && m.wParam == vkEscape {
				procDestroyWindow.Call(hwnd)
				continue
			}
			procTranslateMessage.Call(uintptr(unsafe.Pointer(&m)))
			procDispatchMessageW.Call(uintptr(unsafe.Pointer(&m)))
		}
	}
}

func makeCtrl(parent uintptr, class, text string, style uintptr, exStyle uintptr, x, y, w, h int, id uintptr, font uintptr) uintptr {
	clsPtr, _ := syscall.UTF16PtrFromString(class)
	txtPtr, _ := syscall.UTF16PtrFromString(text)
	hwnd, _, _ := procCreateWindowExW.Call(
		exStyle,
		uintptr(unsafe.Pointer(clsPtr)),
		uintptr(unsafe.Pointer(txtPtr)),
		wsChild|wsVisible|style,
		uintptr(x), uintptr(y), uintptr(w), uintptr(h),
		parent, id, 0, 0,
	)
	if font != 0 && hwnd != 0 {
		procSendMessageW.Call(hwnd, wmSetFont, font, 1)
	}
	return hwnd
}

func getWinText(hwnd uintptr) string {
	n, _, _ := procGetWindowTextLenW.Call(hwnd)
	buf := make([]uint16, n+2)
	procGetWindowTextW.Call(hwnd, uintptr(unsafe.Pointer(&buf[0])), n+1)
	return syscall.UTF16ToString(buf)
}

func setWinText(hwnd uintptr, text string) {
	if hwnd == 0 {
		return
	}
	ptr, _ := syscall.UTF16PtrFromString(text)
	procSetWindowTextW.Call(hwnd, uintptr(unsafe.Pointer(ptr)))
}

func settingsWndProc(hwnd uintptr, message uint32, wParam, lParam uintptr) uintptr {
	st := activeSettings
	switch message {
	case wmCreate:
		if st != nil {
			face, _ := syscall.UTF16PtrFromString("Segoe UI")
			st.font, _, _ = procCreateFontW.Call(
				uintptr(^uint32(14)+1), 0, 0, 0, 400, 0, 0, 0, 0, 0, 0, 0, 0,
				uintptr(unsafe.Pointer(face)),
			)
			serverVal := st.cfg.ServerURL
			if serverVal == "" {
				serverVal = "https://drive.example.com"
			}
			userVal := st.cfg.Mount.Username
			driveVal := st.cfg.Mount.DriveLetter
			if driveVal == "" {
				driveVal = "E:"
			}

			makeCtrl(hwnd, "STATIC", "Server URL (Domain HTTPS):", 0, 0, 20, 16, 384, 20, 0, st.font)
			st.hServer = makeCtrl(hwnd, "EDIT", serverVal, wsTabStop|wsBorder|esAutoHScroll, wsExClientEdge, 20, 38, 384, 26, idSetServer, st.font)

			makeCtrl(hwnd, "STATIC", "Username:", 0, 0, 20, 74, 240, 20, 0, st.font)
			st.hUser = makeCtrl(hwnd, "EDIT", userVal, wsTabStop|wsBorder|esAutoHScroll, wsExClientEdge, 20, 96, 260, 26, idSetUser, st.font)

			makeCtrl(hwnd, "STATIC", "Drive:", 0, 0, 294, 74, 110, 20, 0, st.font)
			st.hDrive = makeCtrl(hwnd, "EDIT", driveVal, wsTabStop|wsBorder|esAutoHScroll, wsExClientEdge, 294, 96, 110, 26, idSetDrive, st.font)

			makeCtrl(hwnd, "STATIC", "Password baru / aktif:", 0, 0, 20, 132, 384, 20, 0, st.font)
			st.hPass = makeCtrl(hwnd, "EDIT", "", wsTabStop|wsBorder|esAutoHScroll|esPassword, wsExClientEdge, 20, 154, 384, 26, idSetPass, st.font)

			st.hShowPw = makeCtrl(hwnd, "BUTTON", "Tampilkan password", wsTabStop|bsAutoCheck, 0, 20, 186, 200, 22, idSetShowPw, st.font)

			statusInit := st.initialText
			if statusInit == "" {
				statusInit = "Status: siap. Isi password lalu klik Simpan."
			}
			st.hStatus = makeCtrl(hwnd, "STATIC", statusInit, 0, 0, 20, 218, 384, 40, idSetStatus, st.font)

			st.hSaveBtn = makeCtrl(hwnd, "BUTTON", "Simpan && Hubungkan Ulang", wsTabStop|bsDefPushBtn, 0, 110, 268, 200, 32, idSetSaveBtn, st.font)
			makeCtrl(hwnd, "BUTTON", "Tutup", wsTabStop, 0, 320, 268, 84, 32, idSetClose, st.font)
			procSetFocus.Call(st.hPass)
		}
		return 0

	case wmCtlColor:
		bgBrush, _, _ := procGetSysColorBrush.Call(colorBtnFace)
		procSetBkMode.Call(wParam, 1)
		return bgBrush

	case wmCommand:
		if st == nil {
			return 0
		}
		id := wParam & 0xFFFF
		switch id {
		case idSetShowPw:
			checked, _, _ := procSendMessageW.Call(st.hShowPw, bmGetCheck, 0, 0)
			if checked == bstChecked {
				procSendMessageW.Call(st.hPass, emSetPassChar, 0, 0)
			} else {
				procSendMessageW.Call(st.hPass, emSetPassChar, '*', 0)
			}
			procInvalidateRect.Call(st.hPass, 0, 1)
		case idSetClose:
			procDestroyWindow.Call(hwnd)
		case idSetSaveBtn:
			st.startSave()
		}
		return 0

	case wmSetResult:
		if st != nil {
			st.mu.Lock()
			msgText := st.pendingMsg
			ok := st.pendingOK
			st.busy = false
			st.mu.Unlock()

			procEnableWindow.Call(st.hSaveBtn, 1)
			setWinText(st.hStatus, msgText)
			if ok {
				setWinText(st.hPass, "")
			}
		}
		return 0

	case wmClose:
		procDestroyWindow.Call(hwnd)
		return 0

	case wmDestroy:
		if st != nil {
			if st.font != 0 {
				procDeleteObject.Call(st.font)
				st.font = 0
			}
			st.hwnd = 0
			if st.standalone {
				procPostQuitMessage.Call(0)
			}
		}
		return 0
	}
	ret, _, _ := procDefWindowProcW.Call(hwnd, uintptr(message), wParam, lParam)
	return ret
}

func (st *settingsState) startSave() {
	st.mu.Lock()
	if st.busy {
		st.mu.Unlock()
		return
	}
	st.busy = true
	st.mu.Unlock()

	serverURL := strings.TrimRight(strings.TrimSpace(getWinText(st.hServer)), "/")
	username := strings.TrimSpace(getWinText(st.hUser))
	password := getWinText(st.hPass)
	drive := strings.ToUpper(strings.TrimSpace(getWinText(st.hDrive)))
	if drive != "" && !strings.HasSuffix(drive, ":") {
		drive += ":"
	}

	if serverURL == "" || username == "" || password == "" {
		st.mu.Lock()
		st.busy = false
		st.mu.Unlock()
		setWinText(st.hStatus, "Error: Server URL, username, dan password wajib diisi.")
		return
	}

	procEnableWindow.Call(st.hSaveBtn, 0)
	setWinText(st.hStatus, "Memeriksa kredensial ke server...")

	go func() {
		cfg := st.cfg
		cfg.ServerURL = serverURL
		if cfg.ClientID == "" {
			host, _ := os.Hostname()
			if host == "" {
				host = "windows-pc"
			}
			cfg.ClientID = strings.ToLower(host)
		}
		if cfg.SyncDir == "" {
			if home, err := os.UserHomeDir(); err == nil {
				cfg.SyncDir = filepath.Join(home, "CloudDrive")
			}
		}
		cfg.Mount.Enabled = true
		cfg.Mount.AutoMount = true
		cfg.Mount.Username = username
		if drive != "" {
			cfg.Mount.DriveLetter = drive
		}
		cfg.ApplyDefaults()

		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()

		client := api.NewClient(cfg.ServerURL, "", cfg.ClientID)
		loginResp, err := client.Login(ctx, username, password, cfg.ClientID, cfg.ClientID)
		if err != nil {
			st.finish("Gagal login: "+err.Error(), false)
			return
		}

		if err := credentials.Save(credentials.DefaultPath(cfg.ClientID), loginResp.AccessToken); err != nil {
			st.finish("Gagal simpan token DPAPI: "+err.Error(), false)
			return
		}
		if err := credentials.Save(credentials.WebDAVPasswordPath(cfg.ClientID), password); err != nil {
			st.finish("Gagal simpan password WebDAV: "+err.Error(), false)
			return
		}
		if err := config.Save(st.configPath, cfg); err != nil {
			st.finish("Gagal simpan config.json: "+err.Error(), false)
			return
		}

		st.cfg = cfg
		if st.onSaved != nil {
			st.onSaved(cfg, loginResp.AccessToken)
		}
		st.finish("Berhasil! Kredensial tersimpan & drive sedang disambungkan.", true)
	}()
}

func (st *settingsState) finish(msgText string, ok bool) {
	st.mu.Lock()
	st.pendingMsg = msgText
	st.pendingOK = ok
	hwnd := st.hwnd
	st.mu.Unlock()
	if hwnd != 0 {
		procPostMessageW.Call(hwnd, wmSetResult, 0, 0)
	}
}
