//go:build !windows

package mount

import "syscall"

func setHideWindow(_ *syscall.SysProcAttr) {}
