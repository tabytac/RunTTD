//go:build !windows

package platform

import "syscall"

const gameExeName = "openttd"

// GetDetachedSysProcAttr returns nil; only Windows needs detach flags.
func GetDetachedSysProcAttr() *syscall.SysProcAttr {
	return nil
}

// GetNoWindowSysProcAttr returns nil; only Windows opens a console window for the child.
func GetNoWindowSysProcAttr() *syscall.SysProcAttr {
	return nil
}
