//go:build !windows && !darwin

package platform

import (
	"os/signal"
	"syscall"

	"golang.org/x/sys/unix"
)

// GetDetachedSysProcAttr gives the child its own session, so Ctrl+C in the terminal that
// started RunTTD, or closing it, does not end the game.
func GetDetachedSysProcAttr() *syscall.SysProcAttr {
	return &syscall.SysProcAttr{Setsid: true}
}

// keepRunningWithoutReader makes the game inherit an ignored SIGPIPE. Otherwise a wrapper
// script is killed when it prints after RunTTD, which reads its output, has exited.
func keepRunningWithoutReader() {
	signal.Ignore(syscall.SIGPIPE)
}

// MissingExecutePermission reports whether path exists but may not be run.
func MissingExecutePermission(path string) bool {
	return unix.Access(path, unix.X_OK) == unix.EACCES
}
