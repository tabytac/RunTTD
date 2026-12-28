//go:build !windows && !darwin

package platform

import (
	"syscall"

	"golang.org/x/sys/unix"
)

// GetDetachedSysProcAttr gives the child its own session, so Ctrl+C in the terminal that
// started RunTTD, or closing it, does not end the game.
func GetDetachedSysProcAttr() *syscall.SysProcAttr {
	return &syscall.SysProcAttr{Setsid: true}
}

// MissingExecutePermission reports whether path exists but may not be run.
func MissingExecutePermission(path string) bool {
	return unix.Access(path, unix.X_OK) == unix.EACCES
}
