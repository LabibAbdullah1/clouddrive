//go:build windows

package mount

import "syscall"

const createNoWindow = 0x08000000

func setHideWindow(attr *syscall.SysProcAttr) {
	attr.HideWindow = true
	attr.CreationFlags = createNoWindow
}
