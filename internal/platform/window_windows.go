//go:build windows

package platform

var (
	procIsIconic   = user32.NewProc("IsIconic")
	procShowWindow = user32.NewProc("ShowWindow")
)

// RestoreWindow brings a minimised window back at its previous size and activates it.
func RestoreWindow(hwnd uintptr) {
	if minimised, _, _ := procIsIconic.Call(hwnd); minimised != 0 {
		const swRestore = 9
		procShowWindow.Call(hwnd, swRestore)
	}
}
