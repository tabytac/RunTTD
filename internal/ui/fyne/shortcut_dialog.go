package fyne

import (
	"errors"
	"path/filepath"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/widget"

	apppkg "runttd/internal/app"
	"runttd/internal/domain"
	"runttd/internal/messages"
	"runttd/internal/platform"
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
		if popup != nil && popup.Visible() {
			popup.Hide()
			um.shortcutOverlay, um.shortcutOnEscape = nil, nil
		}
	}

	var createBtn *dialogButton
	var create func()
	titleEntry := newDialogEntry(dismiss, func() { create() })
	titleEntry.SetText(profile.Name)
	titleEntry.SetPlaceHolder(messages.Text("shortcut.shortcut_name"))

	hintID := "shortcut.hint_portable"
	if apppkg.ShortcutOnDesktop() {
		hintID = "shortcut.hint_desktop"
	}
	hint := NewSectionDescription(messages.Text(hintID, messages.Values{"Profile": profile.Name}))

	var write func(title string, replace bool)
	write = func(title string, replace bool) {
		createBtn.Disable()
		um.startAsync(func() {
			path, err := apppkg.GenerateProfileShortcut(profile, title, replace)
			fyne.Do(func() {
				createBtn.Enable()
				switch {
				case errors.Is(err, platform.ErrShortcutExists):
					if popup.Visible() {
						um.confirmReplaceShortcut(path, func() { write(title, true) })
					}
				case err != nil:
					um.showErrorDialog(messages.Wrap("shortcut.create_failed", err, nil))
				default:
					um.Logger.Append(messages.Text("logs.shortcut_created", messages.Values{"Path": path}))
					// Hiding this would also drop a dialog above it, and a launch may be
					// waiting for that answer.
					if um.activeOverlay() == popup {
						dismiss()
					}
					um.showToast(messages.Text("shortcut.created", messages.Values{"Name": filepath.Base(path)}))
				}
			})
		})
	}
	create = func() {
		if !createBtn.Disabled() {
			write(titleEntry.Text, false)
		}
	}

	createBtn = newDialogButton(messages.Text("action.create"), create, dismiss)
	createBtn.Importance = widget.HighImportance
	cancelBtn := newDialogButton(messages.Text("action.cancel"), dismiss, dismiss)

	content := container.NewVBox(titleEntry, hint)
	popup = NewModalDialog(um.Window.Canvas(), messages.Text("shortcut.title"), content, cancelBtn, createBtn)
	popup.Resize(fyne.NewSize(shortcutDialogWidth, 0))
	um.shortcutOverlay, um.shortcutOnEscape = popup, dismiss
	popup.Show()
	um.Window.Canvas().Focus(titleEntry)
}

// confirmReplaceShortcut asks before a new shortcut overwrites the file at path. Enter
// answers Cancel, unlike in other confirms, so pressing it twice can't lose a shortcut.
func (um *UIManager) confirmReplaceShortcut(path string, replace func()) {
	confirm := um.newConfirmDialog(messages.Text("shortcut.replace_title"), messages.Text("shortcut.replace"), messages.Text("action.cancel"),
		messages.Text("shortcut.replace_prompt", messages.Values{"Name": filepath.Base(path)}), func(ok bool) {
			if ok {
				replace()
			}
		})
	confirm.SetConfirmImportance(widget.DangerImportance)
	confirm.Show()
	um.armEnter(confirm.Hide)
}
