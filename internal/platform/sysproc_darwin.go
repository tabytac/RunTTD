package platform

import "syscall"

// GetDetachedSysProcAttr returns nil: the game stays in RunTTD's session.
func GetDetachedSysProcAttr() *syscall.SysProcAttr {
	return nil
}

func keepRunningWithoutReader() {}

// MissingExecutePermission is only checked on Linux.
func MissingExecutePermission(string) bool { return false }
