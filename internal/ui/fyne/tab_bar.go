package fyne

import (
	"image/color"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/layout"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"
)

type dialogTab struct {
	title string
	icon  fyne.Resource
	body  fyne.CanvasObject
}

// tabButton is one tab of a dialogTabs bar: a focusable button whose Left and
// Right arrows step to the neighbouring tab.
type tabButton struct {
	dialogButton
	onStep func(delta int)
}

func (b *tabButton) TypedKey(key *fyne.KeyEvent) {
	switch key.Name {
	case fyne.KeyLeft:
		b.onStep(-1)
	case fyne.KeyRight:
		b.onStep(1)
	default:
		b.dialogButton.TypedKey(key)
	}
}

// newDialogTabs is AppTabs rebuilt from focusable buttons. Fyne's own tab buttons
// take no keyboard focus and hidden tabs are skipped by Tab traversal, so with
// AppTabs a keyboard user could never leave the first tab.
func newDialogTabs(tabs []dialogTab, onEscape func()) fyne.CanvasObject {
	buttons := make([]*tabButton, len(tabs))
	marks := make([]*ThemedBox, len(tabs))
	bodies := make([]fyne.CanvasObject, len(tabs))
	items := make([]fyne.CanvasObject, len(tabs))
	body := container.NewStack()

	selectTab := func(n int) {
		for i := range tabs {
			if i == n {
				bodies[i].Show()
				marks[i].ColorName = theme.ColorNamePrimary
			} else {
				bodies[i].Hide()
				marks[i].ColorName = ColorNameTransparent
			}
			marks[i].Refresh()
		}
		body.Refresh()
	}

	for i, t := range tabs {
		idx := i
		b := &tabButton{}
		b.Text = t.title
		b.Icon = t.icon
		b.Importance = widget.LowImportance
		b.onEscape = onEscape
		b.OnTapped = func() { selectTab(idx) }
		b.onStep = func(delta int) {
			next := (idx + delta + len(tabs)) % len(tabs)
			selectTab(next)
			if c := fyne.CurrentApp().Driver().CanvasForObject(b); c != nil {
				c.Focus(buttons[next])
			}
		}
		b.ExtendBaseWidget(b)
		buttons[i] = b

		underline := canvas.NewRectangle(color.Transparent)
		underline.SetMinSize(fyne.NewSize(1, 3))
		marks[i] = NewThemedBox(ColorNameTransparent, underline)
		items[i] = container.New(layout.NewCustomPaddedVBoxLayout(0), b, marks[i])

		bodies[i] = t.body
		body.Add(t.body)
	}
	selectTab(0)

	bar := container.NewVBox(container.NewHBox(items...), widget.NewSeparator())
	// Bar first in the object list, so Tab reaches the tabs before the content.
	return container.New(layout.NewBorderLayout(bar, nil, nil, nil), bar, body)
}
