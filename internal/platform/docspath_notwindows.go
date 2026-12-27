//go:build !windows

package platform

import (
	"os"
	"path/filepath"
)

// GetDocumentsDir returns ~/Documents on macOS and ~/.local/share on other Unix systems.
func GetDocumentsDir() string {
	homeDir, _ := os.UserHomeDir()
	return filepath.Join(homeDir, documentsSubdir)
}
