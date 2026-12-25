//go:build !linux

package desktop

// EnsureAppImageDesktopEntry is a no-op outside Linux AppImage builds.
func EnsureAppImageDesktopEntry() {}
