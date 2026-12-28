//go:build !windows

package platform

import "syscall"

const gameExeName = "openttd"

// GetNoWindowSysProcAttr returns nil; only Windows opens a console window for the child.
func GetNoWindowSysProcAttr() *syscall.SysProcAttr {
	return nil
}
