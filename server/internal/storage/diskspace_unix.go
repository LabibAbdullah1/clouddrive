//go:build !windows

package storage

import "syscall"

// DiskUsage returns real filesystem capacity (total, used, free bytes) for dir.
func DiskUsage(dir string) (total, used, free uint64, err error) {
	var st syscall.Statfs_t
	if err := syscall.Statfs(dir, &st); err != nil {
		return 0, 0, 0, err
	}
	bsize := uint64(st.Bsize)
	total = st.Blocks * bsize
	free = st.Bavail * bsize
	if total >= free {
		used = total - free
	}
	return total, used, free, nil
}
