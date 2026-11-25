//go:build !windows

package platform

// WorkAreaSize reports ok=false outside Windows, where the window manager keeps a
// new window on screen.
func WorkAreaSize() (w, h float32, ok bool) {
	return 0, 0, false
}
