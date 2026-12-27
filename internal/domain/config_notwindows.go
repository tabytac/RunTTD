//go:build !windows

package domain

import (
	"errors"
	"os"

	"golang.org/x/sys/unix"
)

func tryConfigLock(path string) (*os.File, error) {
	f, err := os.OpenFile(path, os.O_CREATE|os.O_RDWR, 0600)
	if err != nil {
		return nil, err
	}
	if err := unix.Flock(int(f.Fd()), unix.LOCK_EX|unix.LOCK_NB); err != nil {
		f.Close()
		if err == unix.EWOULDBLOCK {
			return nil, nil
		}
		// An NFS mount without a lock service.
		if err == unix.ENOLCK {
			return nil, errors.ErrUnsupported
		}
		return nil, err
	}
	return f, nil
}

func readConfig(filename string) ([]byte, error) {
	return os.ReadFile(filename)
}

// renameConfig replaces the config. Unix renames over an open file freely.
func renameConfig(from, to string) error {
	return os.Rename(from, to)
}
