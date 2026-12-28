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

// LegacyGameDir returns ~/.openttd when OpenTTD keeps everything there, or "". An
// openttd.cfg in the XDG data folder comes first, and one in the XDG config folder last.
func LegacyGameDir() string {
	if _, err := os.Stat(filepath.Join(GetDocumentsDir(), "openttd", "openttd.cfg")); err == nil {
		return ""
	}
	home, _ := os.UserHomeDir()
	dir := filepath.Join(home, ".openttd")
	if _, err := os.Stat(filepath.Join(dir, "openttd.cfg")); err != nil {
		return ""
	}
	return dir
}

// separateConfigDir returns the folder OpenTTD keeps its config in while its saves are in
// docsBase, or "" when docsBase isn't the data folder OpenTTD uses.
func separateConfigDir(docsBase string) string {
	if filepath.Clean(docsBase) != filepath.Join(GetDocumentsDir(), "openttd") || LegacyGameDir() != "" {
		return ""
	}
	home, _ := os.UserHomeDir()
	return filepath.Join(xdgDir("XDG_CONFIG_HOME", home, ".config"), "openttd")
}

// DefaultOSType returns the release asset OS tag for the running platform.
func DefaultOSType() string {
	return "linux-generic-amd64"
}
