package fyne

import (
	"path/filepath"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/widget"

	apppkg "runttd/internal/app"
	"runttd/internal/domain"
	"runttd/internal/messages"
)

// shortcutDialogWidth replaces the popup's content-sized width, which for a lone
// entry is barely wider than the buttons. The zero height in the Resize call
// leaves the height to the content.
const shortcutDialogWidth = 560

// showShortcutDialog asks for a title, then writes a shortcut that launches
// profile headlessly. The command line is fixed; the profile carries everything
// else the launch needs.
func (um *UIManager) showShortcutDialog(profile domain.Profile) {
	var popup *widget.PopUp
	dismiss := func() {
		if popup != nil {
			popup.Hide()
			um.shortcutOverlay, um.shortcutOnEscape = nil, nil
		}
	}

	var create func()
	titleEntry := newDialogEntry(dismiss, func() { create() })
	titleEntry.SetText(profile.Name)
	titleEntry.SetPlaceHolder(messages.Text("shortcut.shortcut_name"))

	hintID := "shortcut.hint_portable"
	if apppkg.ShortcutOnDesktop() {
		hintID = "shortcut.hint_desktop"
	}
	hint := NewSectionDescription(messages.Text(hintID, messages.Values{"Profile": profile.Name}))

	create = func() {
		path, err := apppkg.GenerateProfileShortcut(profile, titleEntry.Text)
		if err != nil {
			um.showErrorDialog(messages.Wrap("shortcut.create_failed", err, nil))
			return
		}
		um.Logger.Append(messages.Text("logs.shortcut_created", messages.Values{"Path": path}))
		dismiss()
		um.showToast(messages.Text("shortcut.created", messages.Values{"Name": filepath.Base(path)}))
	}

	createBtn := newDialogButton(messages.Text("action.create"), create, dismiss)
	createBtn.Importance = widget.HighImportance
	cancelBtn := newDialogButton(messages.Text("action.cancel"), dismiss, dismiss)

	content := container.NewVBox(titleEntry, hint)
	popup = NewModalDialog(um.Window.Canvas(), messages.Text("shortcut.title"), content, cancelBtn, createBtn)
	popup.Resize(fyne.NewSize(shortcutDialogWidth, 0))
	um.shortcutOverlay, um.shortcutOnEscape = popup, dismiss
	popup.Show()
	um.Window.Canvas().Focus(titleEntry)
}
