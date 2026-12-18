//go:build !windows

package platform

import (
	"os"

	"golang.org/x/sys/unix"
)

// Lock the directory itself so removal of a lock file cannot split ownership.
func tryDownloadLock(dir string) (*os.File, error) {
	f, err := os.Open(dir)
	if err != nil {
		return nil, err
	}
	if err := unix.Flock(int(f.Fd()), unix.LOCK_EX|unix.LOCK_NB); err != nil {
		f.Close()
		if err == unix.EWOULDBLOCK {
			return nil, nil
		}
		return nil, err
	}
	return f, nil
}
