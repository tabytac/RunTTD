//go:build !windows

package platform

import "os/exec"

func extractZip(archivePath, destDir string, logger *Logger) error {
	cmd := exec.Command("unzip", "-q", archivePath, "-d", destDir)
	return runExtractor("unzip", archivePath, cmd, logger)
}
