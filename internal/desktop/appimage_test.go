package desktop

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestInstallAppImageDesktopEntry(t *testing.T) {
	tmp := t.TempDir()
	appDir := filepath.Join(tmp, "mount")
	dataHome := filepath.Join(tmp, "xdg-data")
	iconSrc := filepath.Join(appDir, "usr", "share", "icons", "hicolor", "256x256", "apps", "anime-watcher.png")
	if err := os.MkdirAll(filepath.Dir(iconSrc), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(iconSrc, []byte("fakepng"), 0o644); err != nil {
		t.Fatal(err)
	}

	appImagePath := filepath.Join(tmp, "My Apps", "anime-watcher-1.0.0-linux-x86_64.AppImage")
	changed, desktopPath, err := InstallAppImageDesktopEntry(appImagePath, appDir, dataHome)
	if err != nil || !changed {
		t.Fatalf("first install failed: changed=%v err=%v", changed, err)
	}

	raw, err := os.ReadFile(desktopPath)
	if err != nil {
		t.Fatal(err)
	}
	content := string(raw)
	if !strings.Contains(content, "Name=Anime Watcher\n") ||
		!strings.Contains(content, `Exec="`+appImagePath+`"`) ||
		!strings.Contains(content, "Icon=anime-watcher\n") ||
		!strings.Contains(content, "StartupWMClass=anime-watcher\n") ||
		!strings.Contains(content, "Categories=AudioVideo;Video;Player;\n") {
		t.Fatalf("unexpected desktop entry:\n%s", content)
	}

	// Verify icon was installed into hicolor theme.
	dstIcon := filepath.Join(dataHome, "icons", "hicolor", "256x256", "apps", "anime-watcher.png")
	if b, err := os.ReadFile(dstIcon); err != nil || string(b) != "fakepng" {
		t.Fatalf("expected installed hicolor icon, got %q err=%v", string(b), err)
	}

	// Second call with identical AppImage path is a clean idempotent no-op.
	changed2, _, err := InstallAppImageDesktopEntry(appImagePath, appDir, dataHome)
	if err != nil || changed2 {
		t.Fatalf("expected idempotent no-op, got changed=%v err=%v", changed2, err)
	}

	// Moving the AppImage updates the Exec= path cleanly.
	movedPath := filepath.Join(tmp, "anime-watcher-1.0.1-linux-x86_64.AppImage")
	changed3, _, err := InstallAppImageDesktopEntry(movedPath, appDir, dataHome)
	if err != nil || !changed3 {
		t.Fatalf("expected update after move, got changed=%v err=%v", changed3, err)
	}
	raw2, _ := os.ReadFile(desktopPath)
	if !strings.Contains(string(raw2), "Exec="+movedPath+"\n") {
		t.Fatalf("expected updated Exec path:\n%s", string(raw2))
	}
}
