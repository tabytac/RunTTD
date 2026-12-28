package platform

import "syscall"

// GetDetachedSysProcAttr returns nil: the game stays in RunTTD's session.
func GetDetachedSysProcAttr() *syscall.SysProcAttr {
	return nil
}

// MissingExecutePermission is only checked on Linux.
func MissingExecutePermission(string) bool { return false }
