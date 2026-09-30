//go:build !windows

package platform

// WorkAreaSize is only implemented on Windows; elsewhere the window manager
// already keeps a new window on screen.
func WorkAreaSize() (w, h float32, ok bool) {
	return 0, 0, false
}
