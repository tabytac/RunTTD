package fyne

import (
	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/layout"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"
)

// showHelp opens the status legend and shortcut list in a popover with its top
// left at pos.
func (um *UIManager) showHelp(pos fyne.Position) {
	mark := func(s DotState) fyne.CanvasObject {
		d := newStatusDot()
		d.SetState(s)
		return d
	}
	status := container.New(layout.NewFormLayout(),
		mark(DotGreen), widget.NewLabel("Ready: installed and current"),
		mark(DotOrange), widget.NewLabel("Update available: Run downloads it first"),
		mark(DotRed), widget.NewLabel("Not installed: Run downloads it"),
		mark(DotGrey), widget.NewLabel("Checking what is installed"),
		newStartupMarker(), widget.NewLabel("Launches when RunTTD opens"),
		newSetupWarning(), widget.NewLabel("Setup issue: see the profile's details"),
	)

	key := func(k string) fyne.CanvasObject {
		l := widget.NewLabel(k)
		l.TextStyle = fyne.TextStyle{Monospace: true}
		return l
	}
	keys := container.New(layout.NewFormLayout(),
		key("1-9, 0"), widget.NewLabel("Launch that profile"),
		key("Enter"), widget.NewLabel("Run the selected profile"),
		key("Up, Down"), widget.NewLabel("Select a profile"),
		key("Alt+Up/Down"), widget.NewLabel("Move the selected profile"),
		key("Delete"), widget.NewLabel("Delete it. Ctrl+Z restores it"),
		key("Ctrl+N"), widget.NewLabel("New profile"),
		key("Ctrl+D"), widget.NewLabel("Duplicate profile"),
		key("Ctrl+F"), widget.NewLabel("Search profiles"),
		key("Ctrl+,"), widget.NewLabel("Settings"),
		key("F5"), widget.NewLabel("Check installs and updates again"),
		key("Esc"), widget.NewLabel("Clear the search, or go back"),
		key("F1"), widget.NewLabel("This help"),
	)

	content := container.NewVBox(
		container.NewGridWithColumns(2,
			container.NewVBox(NewSectionHeader("Profile status"), status),
			container.NewVBox(NewSectionHeader("Keyboard"), keys),
		),
		mutedLabel("Right-click a profile to edit it. Drag rows to reorder them."),
	)
	c := um.Window.Canvas()
	pop := widget.NewPopUp(container.NewPadded(content), c)
	// Keep it inside the window: it opens under a button at the far right.
	size, pad := pop.MinSize(), theme.Padding()
	pos.X = max(pad, min(pos.X, c.Size().Width-size.Width-pad))
	pos.Y = max(pad, min(pos.Y, c.Size().Height-size.Height-pad))
	pop.ShowAtPosition(pos)
}
