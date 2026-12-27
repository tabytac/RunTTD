//go:build !windows

package platform

import (
	"errors"
	"io/fs"
	"os"

	"runttd/internal/messages"
)

// writeShortcutFile writes an executable text file and returns its path. Without
// replace, creating the file is also the check that the name is free.
func writeShortcutFile(path, content string, replace bool) (string, error) {
	flags := os.O_WRONLY | os.O_CREATE | os.O_EXCL
	if replace {
		flags = os.O_WRONLY | os.O_CREATE | os.O_TRUNC
	}
	f, err := os.OpenFile(path, flags, 0o755)
	if !replace && errors.Is(err, fs.ErrExist) {
		return path, ErrShortcutExists
	}
	if err == nil {
		_, err = f.WriteString(content)
		err = errors.Join(err, f.Close())
	}
	if err != nil {
		return "", messages.Wrap("shortcut.write_failed", err, messages.Values{"Path": path})
	}
	return path, nil
}
