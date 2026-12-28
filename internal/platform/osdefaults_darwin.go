//go:build darwin

package platform

import "path/filepath"

// foldsPathCase is whether the usual file systems ignore letter case in a path.
const foldsPathCase = true

func documentsDir(home string) string { return filepath.Join(home, "Documents") }

// LegacyGameDir is only looked for on Linux.
func LegacyGameDir() string { return "" }

func separateConfigDir(string) string { return "" }

// DefaultOSType returns the release asset OS tag for the running platform.
func DefaultOSType() string {
	return "macos-universal"
}
