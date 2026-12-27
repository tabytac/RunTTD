//go:build darwin

package platform

import (
	"os"
	"path/filepath"
	"strings"
	"syscall"
)

// mntReadOnly is MNT_RDONLY from <sys/mount.h>, which package syscall omits on darwin.
const mntReadOnly = 0x1

// onReadOnlyVolume reports whether p is on a read-only volume, such as a mounted disk image.
func onReadOnlyVolume(p string) bool {
	var st syscall.Statfs_t
	if err := syscall.Statfs(p, &st); err != nil {
		return false
	}
	return st.Flags&mntReadOnly != 0
}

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

const missingGameMessage = "logs.executable_missing_mac"

// findBundledGame returns the OpenTTD executable inside an .app bundle in folder, or "".
func findBundledGame(folder string) string {
	entries, _ := os.ReadDir(folder)
	for _, entry := range entries {
		if !strings.HasSuffix(entry.Name(), ".app") {
			continue
		}
		exe := filepath.Join(folder, entry.Name(), "Contents", "MacOS", gameExeName)
		if info, err := os.Stat(exe); err == nil && !info.IsDir() {
			return exe
		}
	}
	return ""
}
