//go:build windows

package platform

import "syscall"

const gameExeName = "openttd.exe"

// GetDetachedSysProcAttr returns attributes that detach the child so it outlives the launcher.
func GetDetachedSysProcAttr() *syscall.SysProcAttr {
	return &syscall.SysProcAttr{
		CreationFlags: 0x00000008, // DETACHED_PROCESS
	}
}

// GetNoWindowSysProcAttr returns attributes that hide the child's console window.
func GetNoWindowSysProcAttr() *syscall.SysProcAttr {
	return &syscall.SysProcAttr{
		HideWindow:    true,
		CreationFlags: 0x08000000, // CREATE_NO_WINDOW
	}
}

func keepRunningWithoutReader() {}

// MissingExecutePermission is only checked on Linux.
func MissingExecutePermission(string) bool { return false }
