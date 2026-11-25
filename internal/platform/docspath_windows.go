//go:build windows

package platform

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

// GetDocumentsDir returns the user's Documents folder, honouring folder redirection.
func GetDocumentsDir() string {
	cmd := exec.Command("powershell", "-NoProfile", "-Command", "[Environment]::GetFolderPath('MyDocuments')")
	// Runs on every GUI startup; without this the child flashes a console window.
	cmd.SysProcAttr = GetNoWindowSysProcAttr()
	out, err := cmd.Output()
	if err == nil {
		dir := strings.TrimSpace(string(out))
		if dir != "" {
			return dir
		}
	}
	homeDir, _ := os.UserHomeDir()
	return filepath.Join(homeDir, "Documents")
}
