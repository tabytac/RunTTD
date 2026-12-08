package fyne

import (
	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/driver/desktop"
)

// altHeld reports whether Alt is down. fyne.KeyEvent carries no modifiers, so
// this asks the desktop driver, as the multiline entry's Tab handling does.
func altHeld() bool {
	if dd, ok := fyne.CurrentApp().Driver().(desktop.Driver); ok {
		return dd.CurrentKeyModifiers()&fyne.KeyModifierAlt != 0
	}
	return false
}

// routeViewKey passes a key a focused widget declined to the view's own
// handler, which otherwise runs only when nothing has focus.
func (um *UIManager) routeViewKey(key *fyne.KeyEvent) {
	if um.viewKeys != nil {
		um.viewKeys(key)
	}
}

// escapeOverlayAction returns what Escape does for the top overlay, or nil when
// there is nothing to dismiss. Scoped overlays route through their own dismiss
// so their callbacks fire; a raw Hide would skip them.
func (um *UIManager) escapeOverlayAction(top fyne.CanvasObject) func() {
	switch {
	case top == nil:
		return nil
	case top == um.settingsOverlay && um.settingsOnEscape != nil:
		return um.settingsOnEscape
	case top == um.editorOverlay && um.editorOnEscape != nil:
		return um.editorOnEscape
	case top == um.shortcutOverlay && um.shortcutOnEscape != nil:
		return um.shortcutOnEscape
	case top == um.blockingConfirm && um.blockingConfirmHide != nil:
		return um.blockingConfirmHide
	default:
		// A raw Hide skips the dialog's callback, which would drop its Enter answer.
		return func() {
			delete(um.enterActions, top)
			top.Hide()
		}
	}
}

// armEnter makes action the Enter answer of the overlay just shown, and returns
// that overlay. Keyed by overlay, a dialog stacked on another can close without
// disarming the one beneath.
func (um *UIManager) armEnter(action func()) fyne.CanvasObject {
	top := um.Window.Canvas().Overlays().Top()
	if um.enterActions == nil {
		um.enterActions = map[fyne.CanvasObject]func(){}
	}
	um.enterActions[top] = action
	return top
}

// enterAction is the active overlay's Enter answer, or nil.
func (um *UIManager) enterAction() func() {
	return um.enterActions[um.activeOverlay()]
}

// activeOverlay is the topmost overlay that owns the keys, or nil. It skips
// toasts, so a notification can't freeze the view's keys for 3s.
func (um *UIManager) activeOverlay() fyne.CanvasObject {
	list := um.Window.Canvas().Overlays().List()
	for i := len(list) - 1; i >= 0; i-- {
		if !um.toasts[list[i]] {
			return list[i]
		}
	}
	return nil
}

// escapeAction resolves Escape. An open overlay wins over the full-screen
// view's Back action.
func (um *UIManager) escapeAction() func() {
	if action := um.escapeOverlayAction(um.activeOverlay()); action != nil {
		return action
	}
	return um.viewEscape
}

// runViewEscape fires the active full-screen view's Back action; a focused
// button would otherwise swallow Escape.
func (um *UIManager) runViewEscape() {
	if um.viewEscape != nil {
		um.viewEscape()
	}
}

// runLibraryRescan fires the library view's Refresh action from the canvas F5
// handler or a focused library button. An open overlay suppresses it, as it
// does the main view's other accelerators.
func (um *UIManager) runLibraryRescan() {
	if um.libraryRescan != nil && um.activeOverlay() == nil {
		um.libraryRescan()
	}
}
