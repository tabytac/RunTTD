//go:build !windows

package platform

import (
	"os"
	"path/filepath"
	"runtime"
)

// GetDocumentsDir returns ~/Documents on macOS and ~/.local/share on other Unix systems.
func GetDocumentsDir() string {
	homeDir, _ := os.UserHomeDir()
	if runtime.GOOS == "darwin" {
		return filepath.Join(homeDir, "Documents")
	}
	return filepath.Join(homeDir, ".local", "share")
}
