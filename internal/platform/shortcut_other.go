//go:build !windows && !darwin && !linux

package platform

import (
	"errors"
	"runtime"

	"runttd/internal/messages"
)

// CreateShortcut returns an error; RunTTD writes shortcuts only on its three release targets.
func CreateShortcut(destDir string, spec ShortcutSpec) (string, error) {
	return "", errors.New(messages.Text("shortcut.unsupported", messages.Values{"OS": runtime.GOOS}))
}
