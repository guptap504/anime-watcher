//go:build darwin || linux

package mpv

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"

	"github.com/ebitengine/purego"
)

const lcNumericLinux int32 = 1

func setLocaleNumericC() {
	switch runtime.GOOS {
	case "darwin":
		sysLib, err := purego.Dlopen("/usr/lib/libSystem.B.dylib", purego.RTLD_LAZY|purego.RTLD_LOCAL)
		if err != nil {
			return
		}
		var fn func(category int32, locale *byte) uintptr
		purego.RegisterLibFunc(&fn, sysLib, "setlocale")
		cLoc := cstr("C")
		fn(lcNumericDarwin, &cLoc[0])
		runtime.KeepAlive(cLoc)
	case "linux":
		sysLib, err := purego.Dlopen("libc.so.6", purego.RTLD_LAZY|purego.RTLD_LOCAL)
		if err != nil {
			return
		}
		var fn func(category int32, locale *byte) uintptr
		purego.RegisterLibFunc(&fn, sysLib, "setlocale")
		cLoc := cstr("C")
		fn(lcNumericLinux, &cLoc[0])
		runtime.KeepAlive(cLoc)
	}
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

	switch runtime.GOOS {
	case "darwin":
		if exeDir != "" {
			candidates = append(candidates,
				filepath.Join(exeDir, "..", "Frameworks", "libmpv.2.dylib"),
				filepath.Join(exeDir, "..", "Resources", "libmpv.2.dylib"),
			)
		}
		candidates = append(candidates,
			"/opt/homebrew/lib/libmpv.2.dylib",
			"/usr/local/lib/libmpv.2.dylib",
			"/Applications/IINA.app/Contents/Frameworks/libmpv.2.dylib",
			"libmpv.2.dylib",
		)
	default: // linux
		if exeDir != "" {
			candidates = append(candidates,
				filepath.Join(exeDir, "libmpv.so.2"),
				filepath.Join(exeDir, "..", "lib", "libmpv.so.2"),
			)
		}
		candidates = append(candidates,
			"libmpv.so.2",
			"libmpv.so.1",
			"libmpv.so",
			"/usr/lib/x86_64-linux-gnu/libmpv.so.2",
			"/usr/lib/aarch64-linux-gnu/libmpv.so.2",
			"/usr/lib64/libmpv.so.2",
			"/usr/lib/libmpv.so.2",
		)
	}

	var lastErr error
	for _, p := range candidates {
		if p == "" {
			continue
		}
		h, err := purego.Dlopen(p, purego.RTLD_NOW|purego.RTLD_LOCAL)
		if err == nil {
			return h, nil
		}
		lastErr = err
	}
	if lastErr != nil {
		return 0, fmt.Errorf("failed to load libmpv: %w", lastErr)
	}
	return 0, errors.New("failed to load libmpv")
}

// InstallHint returns an OS-appropriate hint when libmpv cannot be loaded.
func InstallHint() string {
	if runtime.GOOS == "darwin" {
		return "Install mpv via: brew install mpv"
	}
	return "Install libmpv via your package manager (e.g. sudo apt install libmpv2)"
}
