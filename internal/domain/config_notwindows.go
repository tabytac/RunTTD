//go:build !windows

package domain

import "os"

// renameConfig replaces the config. Unix renames over an open file freely.
func renameConfig(from, to string) error {
	return os.Rename(from, to)
}
