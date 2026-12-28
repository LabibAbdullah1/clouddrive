//go:build !windows

package mount

func SetDriveIcon(_, _ string) error { return nil }
func RemoveDriveIcon(_ string)       {}
