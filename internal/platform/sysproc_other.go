//go:build !windows && !darwin

package platform

import "syscall"

// GetDetachedSysProcAttr gives the child its own session, so Ctrl+C in the terminal that
// started RunTTD, or closing it, does not end the game.
func GetDetachedSysProcAttr() *syscall.SysProcAttr {
	return &syscall.SysProcAttr{Setsid: true}
}
