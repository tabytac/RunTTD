package fyne

import (
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"
)

const toastTime = 3 * time.Second

// toastLayer draws notifications inside the window content rather than as an
// overlay, since Fyne hands an overlay the next click anywhere in the window.
type toastLayer struct {
	host    *fyne.Container
	box     *fyne.Container
	bg      *canvas.Rectangle
	text    *widget.Label
	natural fyne.Size // the box with the whole message showing
	shown   int       // counts toasts, so an older one's timer can't hide a newer one
}

func newToastLayer() *toastLayer {
	t := &toastLayer{bg: canvas.NewRectangle(nil), text: widget.NewLabel("")}
	t.bg.CornerRadius = theme.InputRadiusSize()
	t.bg.StrokeWidth = 1
	t.text.Alignment = fyne.TextAlignCenter
	t.box = container.NewStack(t.bg, container.NewPadded(t.text))
	t.box.Hide()
	t.host = container.New(t, t.box)
	return t
}

// Layout puts the toast at the bottom centre, no wider than the window. It only
// truncates when the window is too narrow: a label exactly its text's width
// truncates anyway.
func (t *toastLayer) Layout(_ []fyne.CanvasObject, size fyne.Size) {
	room := size.Width - 2*theme.InnerPadding()
	truncation := fyne.TextTruncateOff
	if t.natural.Width > room {
		truncation = fyne.TextTruncateEllipsis
	}
	if t.text.Truncation != truncation {
		t.text.Truncation = truncation
		t.text.Refresh()
	}
	w := min(t.natural.Width, room)
	t.box.Resize(fyne.NewSize(w, t.natural.Height))
	t.box.Move(fyne.NewPos((size.Width-w)/2, size.Height-60))
}

func (t *toastLayer) MinSize([]fyne.CanvasObject) fyne.Size { return fyne.Size{} }

// setView shows view in the window under the toast layer.
func (um *UIManager) setView(view fyne.CanvasObject) {
	if um.toast == nil {
		um.toast = newToastLayer()
	}
	um.view = view
	um.viewRoot = container.NewStack(view, um.toast.host)
	um.Window.SetContent(um.viewRoot)
	// A list scrolls only once it is laid out, and a rebuilt main view starts at the top.
	if mv := um.mainView; mv != nil && mv.selectionSurvivesFilter() {
		mv.profileList.ScrollTo(mv.displayPos(mv.selectedIdx))
	}
}

// shownView is the view on screen, looking through the toast layer.
func (um *UIManager) shownView() fyne.CanvasObject {
	c := um.Window.Content()
	if um.viewRoot != nil && c == um.viewRoot {
		return um.view
	}
	return c
}

func (um *UIManager) showToast(message string) {
	if um.toast == nil {
		um.toast = newToastLayer()
	}
	t := um.toast
	// Measured untruncated, since the shown label truncates to fit a narrow window.
	t.natural = container.NewPadded(widget.NewLabel(message)).MinSize()
	t.text.SetText(message)
	t.bg.FillColor = theme.Color(theme.ColorNameOverlayBackground)
	t.bg.StrokeColor = theme.Color(theme.ColorNameInputBorder)
	t.box.Show()
	t.host.Refresh()

	t.shown++
	shown := t.shown
	um.startDebounce(toastTime, func() {
		fyne.Do(func() {
			if t.shown == shown {
				t.box.Hide()
			}
		})
	})
}
