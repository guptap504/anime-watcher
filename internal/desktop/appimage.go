package desktop

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
)

const (
	appSlug        = "anime-watcher"
	appDisplayName = "Anime Watcher"
	appComment     = "Native Netflix-style anime streaming app with embedded mpv and Chromecast"
	appCategories  = "AudioVideo;Video;Player;"
)

// RenderDesktopEntry produces a freedesktop.org compliant .desktop file pointing at appImagePath.
func RenderDesktopEntry(appImagePath string) string {
	execVal := quoteDesktopExecArg(appImagePath)
	var b strings.Builder
	b.WriteString("[Desktop Entry]\n")
	b.WriteString("Type=Application\n")
	b.WriteString("Version=1.0\n")
	b.WriteString("Name=" + appDisplayName + "\n")
	b.WriteString("Comment=" + appComment + "\n")
	b.WriteString("Exec=" + execVal + "\n")
	b.WriteString("TryExec=" + appImagePath + "\n")
	b.WriteString("Icon=" + appSlug + "\n")
	b.WriteString("Categories=" + appCategories + "\n")
	b.WriteString("Terminal=false\n")
	b.WriteString("StartupNotify=true\n")
	b.WriteString("StartupWMClass=" + appSlug + "\n")
	return b.String()
}

// InstallAppImageDesktopEntry installs or updates ~/.local/share/applications/anime-watcher.desktop
// and copies hicolor PNG icons from appDir into dataHome/icons/hicolor when running as an AppImage.
// Returns (changed, desktopFilePath, error).
func InstallAppImageDesktopEntry(appImagePath, appDir, dataHome string) (bool, string, error) {
	appImagePath = strings.TrimSpace(appImagePath)
	if appImagePath == "" {
		return false, "", nil
	}
	if abs, err := filepath.Abs(appImagePath); err == nil {
		appImagePath = abs
	}
	if dataHome == "" {
		return false, "", fmt.Errorf("empty XDG data home")
	}

	// Copy icons from the mounted AppDir into the user's hicolor icon theme.
	if appDir != "" {
		installIconsFromAppDir(appDir, dataHome)
	}

	appsDir := filepath.Join(dataHome, "applications")
	if err := os.MkdirAll(appsDir, 0o755); err != nil {
		return false, "", err
	}
	desktopPath := filepath.Join(appsDir, appSlug+".desktop")
	want := RenderDesktopEntry(appImagePath)

	if existing, err := os.ReadFile(desktopPath); err == nil && string(existing) == want {
		return false, desktopPath, nil
	}

	tmp := desktopPath + ".tmp"
	if err := os.WriteFile(tmp, []byte(want), 0o644); err != nil {
		return false, "", err
	}
	if err := os.Rename(tmp, desktopPath); err != nil {
		_ = os.Remove(tmp)
		return false, "", err
	}
	return true, desktopPath, nil
}

func installIconsFromAppDir(appDir, dataHome string) {
	// MyGo places hicolor icons under usr/share/icons/hicolor/<size>/apps/<slug>.png
	// and a fallback icon at <appDir>/<slug>.png.
	sizes := []string{"512x512", "256x256", "128x128", "64x64", "48x48", "32x32", "16x16"}
	copiedAny := false
	for _, sz := range sizes {
		src := filepath.Join(appDir, "usr", "share", "icons", "hicolor", sz, "apps", appSlug+".png")
		if _, err := os.Stat(src); err != nil {
			continue
		}
		dstDir := filepath.Join(dataHome, "icons", "hicolor", sz, "apps")
		dst := filepath.Join(dstDir, appSlug+".png")
		if copyFileIfDifferent(src, dst) {
			copiedAny = true
		}
	}
	if !copiedAny {
		rootIcon := filepath.Join(appDir, appSlug+".png")
		if _, err := os.Stat(rootIcon); err == nil {
			dst := filepath.Join(dataHome, "icons", "hicolor", "256x256", "apps", appSlug+".png")
			copyFileIfDifferent(rootIcon, dst)
		}
	}
}

func copyFileIfDifferent(src, dst string) bool {
	srcBytes, err := os.ReadFile(src)
	if err != nil || len(srcBytes) == 0 {
		return false
	}
	if existing, err := os.ReadFile(dst); err == nil && string(existing) == string(srcBytes) {
		return true
	}
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		return false
	}
	tmp := dst + ".tmp"
	f, err := os.OpenFile(tmp, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o644)
	if err != nil {
		return false
	}
	_, wErr := io.Copy(f, strings.NewReader(string(srcBytes)))
	cErr := f.Close()
	if wErr != nil || cErr != nil {
		_ = os.Remove(tmp)
		return false
	}
	return os.Rename(tmp, dst) == nil
}

// quoteDesktopExecArg follows the freedesktop.org Desktop Entry Exec quoting rules.
func quoteDesktopExecArg(arg string) string {
	needsQuote := strings.ContainsAny(arg, " \t\n\"'\\><~|&;$*?#()`")
	if !needsQuote {
		return arg
	}
	var b strings.Builder
	b.Grow(len(arg) + 4)
	b.WriteByte('"')
	for i := 0; i < len(arg); i++ {
		ch := arg[i]
		switch ch {
		case '"', '`', '$', '\\':
			b.WriteByte('\\')
			b.WriteByte(ch)
		default:
			b.WriteByte(ch)
		}
	}
	b.WriteByte('"')
	return b.String()
}
