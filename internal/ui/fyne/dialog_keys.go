package fyne

import "fyne.io/fyne/v2"

// handleDialogKey runs onEscape or onEnter and reports whether it used the key.
// Multiline fields use a wrapper that never sets onEnter, so Enter submits from
// a plain Entry and adds a newline in a multiline one.
func handleDialogKey(ev *fyne.KeyEvent, onEscape, onEnter func()) bool {
	switch ev.Name {
	case fyne.KeyEscape:
		if onEscape != nil {
			onEscape()
			return true
		}
	case fyne.KeyReturn, fyne.KeyEnter:
		if onEnter != nil {
			onEnter()
			return true
		}
	}
	return false
}
