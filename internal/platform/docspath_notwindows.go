//go:build !windows

package platform

import "os"

// GetDocumentsDir returns ~/Documents on macOS, and $XDG_DATA_HOME or ~/.local/share on
// other Unix systems.
func GetDocumentsDir() string {
	homeDir, _ := os.UserHomeDir()
	return documentsDir(homeDir)
}
