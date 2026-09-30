//go:build windows

package platform

import (
	"syscall"
	"unsafe"
)

var (
	user32               = syscall.NewLazyDLL("user32.dll")
	procSystemParamsInfo = user32.NewProc("SystemParametersInfoW")
	procGetDpiForSystem  = user32.NewProc("GetDpiForSystem")
)

// WorkAreaSize returns the primary monitor's usable area (the screen minus the
// taskbar) in logical pixels at the system scale, or ok=false if unreadable.
func WorkAreaSize() (w, h float32, ok bool) {
	var r struct{ Left, Top, Right, Bottom int32 }
	const spiGetWorkArea = 0x0030
	if ret, _, _ := procSystemParamsInfo.Call(spiGetWorkArea, 0, uintptr(unsafe.Pointer(&r)), 0); ret == 0 {
		return 0, 0, false
	}
	scale := float32(1)
	if procGetDpiForSystem.Find() == nil { // Windows 10 1607+
		if dpi, _, _ := procGetDpiForSystem.Call(); dpi > 0 {
			scale = float32(dpi) / 96
		}
	}
	return float32(r.Right-r.Left) / scale, float32(r.Bottom-r.Top) / scale, true
}
