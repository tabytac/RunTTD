package fyne

import (
	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/layout"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"

	"runttd/internal/messages"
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
		mark(DotGreen), widget.NewLabel(messages.Text("help.ready_installed_and_current")),
		mark(DotOrange), widget.NewLabel(messages.Text("help.update_available_run_downloads_it_first")),
		mark(DotRed), widget.NewLabel(messages.Text("help.not_installed_run_downloads_it")),
		mark(DotGrey), widget.NewLabel(messages.Text("help.checking_or_could_not_check")),
		newStartupMarker(), widget.NewLabel(messages.Text("help.launches_when_runttd_opens")),
		newSetupWarning(), widget.NewLabel(messages.Text("help.setup_issue_see_the_profiles_details")),
	)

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
		key(messages.Text("key.delete")), widget.NewLabel(messages.Text("help.delete_it_ctrl_z_restores_it")),
		key(messages.Text("key.new")), widget.NewLabel(messages.Text("profile.new")),
		key(messages.Text("key.duplicate")), widget.NewLabel(messages.Text("help.duplicate_profile")),
		key(messages.Text("key.find")), widget.NewLabel(messages.Text("help.search_profiles")),
		key(messages.Text("key.settings")), widget.NewLabel(messages.Text("settings.title")),
		key(messages.Text("key.refresh")), widget.NewLabel(messages.Text("help.check_installs_and_updates_again")),
		key(messages.Text("key.escape")), widget.NewLabel(messages.Text("help.clear_the_search_or_go_back")),
		key(messages.Text("key.help")), widget.NewLabel(messages.Text("help.this_help")),
	)

	content := container.NewVBox(
		container.NewGridWithColumns(2,
			container.NewVBox(NewSectionHeader(messages.Text("help.profile_status")), status),
			container.NewVBox(NewSectionHeader(messages.Text("help.keyboard")), keys),
		),
		mutedLabel(messages.Text("help.right_click_a_profile_to_edit")),
	)
	c := um.Window.Canvas()
	pop := widget.NewPopUp(container.NewPadded(content), c)
	// Keep it inside the window: it opens under a button at the far right.
	size, pad := pop.MinSize(), theme.Padding()
	pos.X = max(pad, min(pos.X, c.Size().Width-size.Width-pad))
	pos.Y = max(pad, min(pos.Y, c.Size().Height-size.Height-pad))
	pop.ShowAtPosition(pos)
}
