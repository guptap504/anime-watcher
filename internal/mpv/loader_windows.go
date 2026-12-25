//go:build windows

package mpv

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"syscall"
)

func setLocaleNumericC() {
	// Windows CRT defaults to "C" locale; no POSIX setlocale call needed.
}

func openLibmpv() (uintptr, error) {
	exeDir := ""
	if exe, err := os.Executable(); err == nil {
		exeDir = filepath.Dir(exe)
	}

	var candidates []string
	if env := os.Getenv("ANIWATCH_LIBMPV"); env != "" {
		candidates = append(candidates, env)
	}
	if exeDir != "" {
		candidates = append(candidates,
			filepath.Join(exeDir, "libmpv-2.dll"),
			filepath.Join(exeDir, "mpv-2.dll"),
			filepath.Join(exeDir, "resources", "libmpv-2.dll"),
		)
	}
	candidates = append(candidates, "libmpv-2.dll", "mpv-2.dll", "mpv-1.dll")

	var lastErr error
	for _, p := range candidates {
		if p == "" {
			continue
		}
		h, err := syscall.LoadLibrary(p)
		if err == nil && h != 0 {
			return uintptr(h), nil
		}
		if err != nil {
			lastErr = err
		}
	}
	if lastErr != nil {
		return 0, fmt.Errorf("failed to load libmpv-2.dll: %w", lastErr)
	}
	return 0, errors.New("failed to load libmpv-2.dll")
}

// InstallHint returns an OS-appropriate hint when libmpv cannot be loaded.
func InstallHint() string {
	return "Ensure libmpv-2.dll is installed next to Anime Watcher or reinstall the app"
}
