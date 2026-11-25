//go:build !windows && !darwin && !linux

package platform

import (
	"fmt"
	"runtime"
)

// CreateShortcut returns an error; RunTTD writes shortcuts only on its three release targets.
func CreateShortcut(destDir string, spec ShortcutSpec) (string, error) {
	return "", fmt.Errorf("creating shortcuts is not supported on %s", runtime.GOOS)
}
