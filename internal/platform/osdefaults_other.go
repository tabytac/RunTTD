//go:build !windows && !darwin

package platform

import (
	"os"
	"path/filepath"
)

// foldsPathCase is whether the usual file systems ignore letter case in a path.
const foldsPathCase = false

// documentsDir matches where OpenTTD looks for its data.
func documentsDir(home string) string { return xdgDir("XDG_DATA_HOME", home, ".local/share") }

// xdgDir ignores a relative path in the variable, as the XDG specification asks.
func xdgDir(variable, home, fallback string) string {
	if dir := os.Getenv(variable); filepath.IsAbs(dir) {
		return dir
	}
	return filepath.Join(home, fallback)
}

// separateConfigDir returns the folder OpenTTD keeps its config in while its saves are in
// docsBase, or "" when docsBase isn't OpenTTD's own data folder.
func separateConfigDir(docsBase string) string {
	if filepath.Clean(docsBase) != filepath.Join(GetDocumentsDir(), "openttd") {
		return ""
	}
	home, _ := os.UserHomeDir()
	return filepath.Join(xdgDir("XDG_CONFIG_HOME", home, ".config"), "openttd")
}

// DefaultOSType returns the release asset OS tag for the running platform.
func DefaultOSType() string {
	return "linux-generic-amd64"
}
