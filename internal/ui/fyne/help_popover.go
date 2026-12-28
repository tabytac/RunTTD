package fyne

import (
	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/layout"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"

	"runttd/internal/messages"
)

// modifierName is what the keyboard calls the modifier of the view's shortcuts.
func modifierName(m fyne.KeyModifier) string {
	if m == fyne.KeyModifierSuper {
		return messages.Text("key.command")
	}
	return messages.Text("key.control")
}

// onCanvasResize is the layout of an empty container inside a popover. Fyne reports a
// window resize to a popover only by refreshing its content, which lays this out.
type onCanvasResize struct {
	canvas fyne.Canvas
	size   fyne.Size
	run    func()
}

func (r *onCanvasResize) MinSize([]fyne.CanvasObject) fyne.Size { return fyne.Size{} }

func (r *onCanvasResize) Layout([]fyne.CanvasObject, fyne.Size) {
	if size := r.canvas.Size(); r.run != nil && size != r.size {
		r.size = size // first, because run lays this out again
		r.run()
	}
}

// showHelp opens the status legend and shortcut list in a popover with its top
// left at pos.
func (um *UIManager) showHelp(pos fyne.Position) {
	mark := func(s DotState) fyne.CanvasObject {
		d := newStatusDot()
		d.SetState(s)
		return d
	}
	status := container.New(layout.NewFormLayout(),
		mark(DotGreen), widget.NewLabel(messages.Text("help.ready_installed_and_current")),
		mark(DotOrange), widget.NewLabel(messages.Text("help.update_available_run_downloads_it_first")),
		mark(DotRed), widget.NewLabel(messages.Text("help.not_installed_run_downloads_it")),
		mark(DotMissing), widget.NewLabel(messages.Text("help.custom_game_not_found")),
		mark(DotGrey), widget.NewLabel(messages.Text("help.checking_or_could_not_check")),
		newStartupMarker(), widget.NewLabel(messages.Text("help.launches_when_runttd_opens")),
		newSetupWarning(), widget.NewLabel(messages.Text("help.setup_issue_see_the_profiles_details")),
	)

	modifier := messages.Values{"Modifier": modifierName(fyne.KeyModifierShortcutDefault)}
	key := func(k string) fyne.CanvasObject {
		l := widget.NewLabel(k)
		l.TextStyle = fyne.TextStyle{Monospace: true}
		return l
	}
	keys := container.New(layout.NewFormLayout(),
		key(messages.Text("key.digits")), widget.NewLabel(messages.Text("help.launch_that_profile")),
		key(messages.Text("key.enter")), widget.NewLabel(messages.Text("help.run_the_selected_profile")),
		key(messages.Text("key.arrows")), widget.NewLabel(messages.Text("help.select_a_profile")),
		key(messages.Text("key.reorder")), widget.NewLabel(messages.Text("help.move_the_selected_profile")),
		key(messages.Text("key.delete")), widget.NewLabel(messages.Text("help.delete_it_undo_restores_it", modifier)),
		key(messages.Text("key.new", modifier)), widget.NewLabel(messages.Text("profile.new")),
		key(messages.Text("key.duplicate", modifier)), widget.NewLabel(messages.Text("help.duplicate_profile")),
		key(messages.Text("key.find", modifier)), widget.NewLabel(messages.Text("help.search_profiles")),
		key(messages.Text("key.settings", modifier)), widget.NewLabel(messages.Text("settings.title")),
		key(messages.Text("key.refresh")), widget.NewLabel(messages.Text("help.check_installs_and_updates_again")),
		key(messages.Text("key.escape")), widget.NewLabel(messages.Text("help.clear_the_search_or_go_back")),
		key(messages.Text("key.help")), widget.NewLabel(messages.Text("help.this_help")),
	)

	columns := container.NewGridWithColumns(2,
		container.NewVBox(NewSectionHeader(messages.Text("help.profile_status")), status),
		container.NewVBox(NewSectionHeader(messages.Text("help.keyboard")), keys),
	)
	scroll := container.NewVScroll(container.NewVBox(columns, mutedLabel(messages.Text("help.right_click_a_profile_to_edit"))))
	c := um.Window.Canvas()
	refit := &onCanvasResize{canvas: c}
	pop := widget.NewPopUp(container.NewStack(container.NewPadded(scroll), container.New(refit)), c)
	// Keep it inside the window: it opens under a button at the far right.
	fit := func() {
		pad := theme.Padding()
		limit := c.Size().Subtract(fyne.NewSquareSize(2 * pad))
		columns.Layout = layout.NewGridLayoutWithColumns(2)
		if pop.MinSize().Width > limit.Width {
			columns.Layout = layout.NewVBoxLayout()
		}
		size := pop.MinSize()
		size.Height += scroll.Content.MinSize().Height - scroll.MinSize().Height
		size = size.Min(limit)
		pop.Resize(size)
		pop.Move(fyne.NewPos(
			max(pad, min(pos.X, c.Size().Width-size.Width-pad)),
			max(pad, min(pos.Y, c.Size().Height-size.Height-pad)),
		))
	}
	fit()
	refit.size, refit.run = c.Size(), fit
	pop.Show()

	um.viewScroll = func(ev *fyne.KeyEvent) bool {
		if um.activeOverlay() != pop {
			return false
		}
		const line = 40
		y, page := scroll.Offset.Y, scroll.Size().Height*0.9
		switch ev.Name {
		case fyne.KeyUp:
			y -= line
		case fyne.KeyDown:
			y += line
		case fyne.KeyPageUp:
			y -= page
		case fyne.KeyPageDown:
			y += page
		case fyne.KeyHome:
			y = 0
		case fyne.KeyEnd:
			y = scroll.Content.MinSize().Height
		default:
			return false
		}
		scroll.ScrollToOffset(fyne.NewPos(0, y)) // clamps to the content
		return true
	}
}
