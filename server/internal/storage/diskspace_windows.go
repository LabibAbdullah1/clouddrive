//go:build windows

package storage

import (
	"syscall"
	"unsafe"
)

var (
	kernel32                 = syscall.NewLazyDLL("kernel32.dll")
	procGetDiskFreeSpaceExW  = kernel32.NewProc("GetDiskFreeSpaceExW")
)

// DiskUsage returns real filesystem capacity (total, used, free bytes) for dir.
func DiskUsage(dir string) (total, used, free uint64, err error) {
	ptr, err := syscall.UTF16PtrFromString(dir)
	if err != nil {
		return 0, 0, 0, err
	}
	var freeAvail, totalBytes, totalFree uint64
	r1, _, callErr := procGetDiskFreeSpaceExW.Call(
		uintptr(unsafe.Pointer(ptr)),
		uintptr(unsafe.Pointer(&freeAvail)),
		uintptr(unsafe.Pointer(&totalBytes)),
		uintptr(unsafe.Pointer(&totalFree)),
	)
	if r1 == 0 {
		return 0, 0, 0, callErr
	}
	used = 0
	if totalBytes >= freeAvail {
		used = totalBytes - freeAvail
	}
	return totalBytes, used, freeAvail, nil
}
