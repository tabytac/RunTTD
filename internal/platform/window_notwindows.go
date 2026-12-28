//go:build !windows

package platform

// RestoreWindow does nothing here: only Windows gives RunTTD a window handle to restore.
func RestoreWindow(uintptr) {}
