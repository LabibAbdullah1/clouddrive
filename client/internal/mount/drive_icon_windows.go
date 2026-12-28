//go:build windows

package mount

import (
	"os"
	"strings"
	"syscall"

	"golang.org/x/sys/windows/registry"
)

var (
	shell32DLL        = syscall.NewLazyDLL("shell32.dll")
	procSHChangeNotify = shell32DLL.NewProc("SHChangeNotify")
)

const shcneAssocChanged = 0x08000000

func driveIconLetter(driveLetter string) string {
	clean := strings.TrimSpace(driveLetter)
	clean = strings.TrimRight(clean, `\/:`)
	if len(clean) != 1 {
		return ""
	}
	return strings.ToUpper(clean)
}

// SetDriveIcon registers a per-user (no admin required) Explorer drive icon and label
// for the mounted CloudDrive virtual drive letter.
func SetDriveIcon(driveLetter, iconPath string) error {
	letter := driveIconLetter(driveLetter)
	if letter == "" || strings.TrimSpace(iconPath) == "" {
		return nil
	}
	if _, err := os.Stat(iconPath); err != nil {
		return err
	}
	base := `Software\Microsoft\Windows\CurrentVersion\Explorer\DriveIcons\` + letter
	iconKey, _, err := registry.CreateKey(registry.CURRENT_USER, base+`\DefaultIcon`, registry.SET_VALUE)
	if err != nil {
		return err
	}
	_ = iconKey.SetStringValue("", iconPath+",0")
	_ = iconKey.Close()

	labelKey, _, err := registry.CreateKey(registry.CURRENT_USER, base+`\DefaultLabel`, registry.SET_VALUE)
	if err == nil {
		_ = labelKey.SetStringValue("", "CloudDrive")
		_ = labelKey.Close()
	}

	procSHChangeNotify.Call(shcneAssocChanged, 0, 0, 0)
	return nil
}

// RemoveDriveIcon removes the per-user Explorer drive icon key for driveLetter.
func RemoveDriveIcon(driveLetter string) {
	letter := driveIconLetter(driveLetter)
	if letter == "" {
		return
	}
	base := `Software\Microsoft\Windows\CurrentVersion\Explorer\DriveIcons\` + letter
	_ = registry.DeleteKey(registry.CURRENT_USER, base+`\DefaultIcon`)
	_ = registry.DeleteKey(registry.CURRENT_USER, base+`\DefaultLabel`)
	_ = registry.DeleteKey(registry.CURRENT_USER, base)
	procSHChangeNotify.Call(shcneAssocChanged, 0, 0, 0)
}
