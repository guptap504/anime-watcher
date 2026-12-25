//go:build linux

package desktop

import (
	"os"
	"os/exec"
	"path/filepath"
)

// EnsureAppImageDesktopEntry installs or updates the user's .desktop file and icon
// when Anime Watcher is launched from a Linux AppImage.
func EnsureAppImageDesktopEntry() {
	if os.Getenv("ANIWATCH_NO_DESKTOP_INSTALL") != "" {
		return
	}
	appImage := os.Getenv("APPIMAGE")
	if appImage == "" {
		return
	}
	appDir := os.Getenv("APPDIR")
	dataHome := os.Getenv("XDG_DATA_HOME")
	if dataHome == "" {
		home, err := os.UserHomeDir()
		if err != nil || home == "" {
			return
		}
		dataHome = filepath.Join(home, ".local", "share")
	}

	changed, _, err := InstallAppImageDesktopEntry(appImage, appDir, dataHome)
	if err != nil || !changed {
		return
	}

	// Best-effort refresh of desktop menus and icon caches in background.
	go func() {
		appsDir := filepath.Join(dataHome, "applications")
		if bin, err := exec.LookPath("update-desktop-database"); err == nil {
			_ = exec.Command(bin, appsDir).Run()
		}
		iconsDir := filepath.Join(dataHome, "icons", "hicolor")
		if bin, err := exec.LookPath("gtk-update-icon-cache"); err == nil {
			_ = exec.Command(bin, "-f", "-t", iconsDir).Run()
		}
	}()
}
