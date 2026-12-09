//go:build darwin

package platform

import (
	"os"
	"path/filepath"
)

// bundleConfigDir returns ~/Library/Application Support/RunTTD when running inside an
// app bundle, which must not be written to: it may be read-only and is signed.
func bundleConfigDir() (string, bool) {
	exe, err := os.Executable()
	if err != nil {
		return "", false
	}
	if exe, err = filepath.EvalSymlinks(exe); err != nil {
		return "", false
	}
	if _, ok := AppBundlePath(exe); !ok {
		return "", false
	}
	dir, err := os.UserConfigDir()
	if err != nil {
		return "", false
	}
	return filepath.Join(dir, "RunTTD"), true
}
