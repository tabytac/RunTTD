//go:build !windows && !darwin

package main

import (
	"bytes"
	"log"
	"strings"
)

// noDisplay runs open, which opens the window, and reports whether there was no display
// for it. GLFW only logs that, and the panic it causes later doesn't mention it.
func noDisplay(open func()) (missing bool) {
	var logged bytes.Buffer
	out := log.Writer()
	log.SetOutput(&logged)
	defer func() {
		log.SetOutput(out)
		text := logged.String()
		if strings.Contains(text, "X11: The DISPLAY environment variable is missing") || strings.Contains(text, "X11: Failed to open display") {
			_ = recover()
			missing = true
			return
		}
		_, _ = out.Write(logged.Bytes())
	}()
	open()
	return false
}
