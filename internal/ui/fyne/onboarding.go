package fyne

import (
	"os"
	"path/filepath"
	"strings"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"

	"runttd/internal/domain"
)

func (um *UIManager) makeOnboardingView() fyne.CanvasObject {
	welcomeLabel := widget.NewLabel("Set up RunTTD · " + versionCaption(um.Version))
	welcomeLabel.TextStyle = fyne.TextStyle{Bold: true, Italic: false}
	welcomeLabel.Alignment = fyne.TextAlignCenter

	subtitle := NewSectionDescription("Confirm your installation folders and preferences to get started.")
	subtitle.Alignment = fyne.TextAlignCenter

	// Every field's Enter calls tryContinue, which is assigned once the widgets it reads exist.
	var tryContinue func()
	onEnter := func() { tryContinue() }

	parentDirEntry := newDialogEntry(nil, onEnter)
	parentDirEntry.SetText(um.Config.ParentDir)
	parentDirEntry.SetPlaceHolder("Folder where RunTTD installs game clients")

	var parentDirBtn *dialogButton
	parentDirBtn = newDialogButton("Browse…", func() {
		parentDirBtn.Disable()
		um.browseDirectory(&parentDirEntry.Entry, "Select the parent folder", "parent folder", parentDirBtn.Enable)
	}, nil)

	docsBasePathEntry := newDialogEntry(nil, onEnter)
	docsBasePathEntry.SetText(um.Config.DocsBasePath)
	docsBasePathEntry.SetPlaceHolder("Folder that holds your saves and openttd.cfg")

	validationIcon := widget.NewIcon(theme.CancelIcon())
	validationIcon.Hide()
	validationLabel := mutedLabel("")
	validationLabel.Hide()

	var docsBasePathBtn *dialogButton
	docsBasePathBtn = newDialogButton("Browse…", func() {
		docsBasePathBtn.Disable()
		um.browseDirectory(&docsBasePathEntry.Entry, "Select the documents folder", "documents folder", docsBasePathBtn.Enable)
	}, nil)

	// The default client is required; it starts unselected unless the config has one.
	clients := clientOptions()
	defaultClientSelect := newDialogSelect(clients.labels(), func(string) {}, nil, onEnter)
	if label := clients.label(um.Config.DefaultClient); label != "" {
		defaultClientSelect.SetSelected(label)
	}

	subfolderCheck, subfolderGroup := NewLabeledCheckWithDescription(
		"Organise downloaded clients into per-client subfolders",
		"Keeps each client's downloads in its own folder instead of sharing the parent folder. "+
			"This is easiest to choose now, before anything is downloaded. You can change it later in Settings.",
		um.Config.SubfolderPerClient, nil, nil,
	)

	autoCloseCheck, autoCloseGroup := NewLabeledCheckWithDescription(
		"Auto-close RunTTD when OpenTTD starts",
		"Closes RunTTD once the game opens. You can change this later in Settings.",
		um.Config.AutoCloseOnStart, nil, nil,
	)

	statusLabel := widget.NewLabel("")
	statusLabel.Wrapping = fyne.TextWrapWord

	// validate backs up the Continue handler; updateState's disabled button and hint are the main guard.
	validate := func() bool {
		return strings.TrimSpace(parentDirEntry.Text) != "" &&
			strings.TrimSpace(docsBasePathEntry.Text) != "" &&
			defaultClientSelect.Selected != ""
	}

	continueBtn := newDialogButton("Continue", func() {
		if !validate() {
			return
		}

		um.Config.ParentDir = strings.TrimSpace(parentDirEntry.Text)
		um.Config.DocsBasePath = strings.TrimSpace(docsBasePathEntry.Text)
		um.Config.SubfolderPerClient = subfolderCheck.Checked
		um.Config.AutoCloseOnStart = autoCloseCheck.Checked
		// validate() guarantees a selection, so this lookup always hits.
		if mapped, ok := clients.code(defaultClientSelect.Selected); ok {
			um.Config.DefaultClient = mapped
		}
		// First write of the config; a failure here means setup runs again next launch.
		if err := domain.SaveConfig(um.ConfigPath, um.Config); err != nil {
			// Stay on setup with FirstRun intact; clearing it before a failed save
			// would let a later window-close write skip setup for good.
			um.showErrorf("could not save your settings to %s: %w", um.ConfigPath, err)
			return
		}
		um.Config.FirstRun = false

		um.Window.SetContent(um.makeMainView())
	}, nil)
	continueBtn.Importance = widget.HighImportance
	// The canvas handler makes Enter work with nothing focused, which is how the view opens.
	tryContinue = func() {
		if !continueBtn.Disabled() {
			continueBtn.OnTapped()
		}
	}
	um.Window.Canvas().SetOnTypedKey(func(ev *fyne.KeyEvent) {
		// A dialog on top, such as the failed-save error, takes the keys. Enter
		// answers it rather than re-running the save and stacking a second dialog.
		if top := um.activeOverlay(); top != nil {
			switch ev.Name {
			case fyne.KeyReturn, fyne.KeyEnter:
				if action := um.enterAction(); action != nil {
					action()
				}
			case fyne.KeyEscape:
				delete(um.enterActions, top)
				top.Hide()
			}
			return
		}
		if ev.Name == fyne.KeyReturn || ev.Name == fyne.KeyEnter {
			tryContinue()
		}
	})

	// docsCheckTimer stats off the UI thread once typing pauses, since the path can be an unreachable share.
	// docsCheckGuard drops a check that Timer.Stop could not cancel, so it can't overwrite a newer result.
	var docsCheckTimer *time.Timer
	var docsCheckGuard debounceGuard
	updateDocsValidation := func(path string) {
		if docsCheckTimer != nil {
			docsCheckTimer.Stop()
		}
		if path == "" {
			docsCheckGuard.next() // drop any running check; there is nothing to show
			validationIcon.Hide()
			validationLabel.Hide()
			return
		}
		gen := docsCheckGuard.next()
		docsCheckTimer = time.AfterFunc(300*time.Millisecond, func() {
			cfgPath := filepath.Join(path, "openttd.cfg")
			_, statErr := os.Stat(cfgPath)
			fyne.Do(func() {
				if !docsCheckGuard.current(gen) {
					return // superseded by a newer check
				}
				if statErr == nil {
					validationIcon.SetResource(theme.ConfirmIcon())
					validationLabel.SetText("openttd.cfg found")
				} else {
					validationIcon.SetResource(theme.CancelIcon())
					validationLabel.SetText("No openttd.cfg here")
				}
				validationIcon.Show()
				validationLabel.Show()
			})
		})
	}

	// updateState gates Continue on the required inputs, and the hint names what is missing.
	updateState := func(_ string) {
		switch {
		case strings.TrimSpace(parentDirEntry.Text) == "":
			statusLabel.SetText("Enter a parent folder to continue.")
			continueBtn.Disable()
		case strings.TrimSpace(docsBasePathEntry.Text) == "":
			statusLabel.SetText("Enter a documents folder to continue.")
			continueBtn.Disable()
		case defaultClientSelect.Selected == "":
			statusLabel.SetText("Choose a default client to continue.")
			continueBtn.Disable()
		default:
			statusLabel.SetText("")
			continueBtn.Enable()
		}
	}
	parentDirEntry.OnChanged = updateState
	docsBasePathEntry.OnChanged = func(s string) {
		updateState(s)
		updateDocsValidation(s)
	}
	defaultClientSelect.OnChanged = updateState
	updateState("")
	updateDocsValidation(docsBasePathEntry.Text)

	form := container.NewVBox(
		welcomeLabel,
		subtitle,
		NewSectionHeader("Folders"),
		NewLabeledField(
			"Parent folder (required)",
			"RunTTD downloads, installs and removes game clients here.",
			container.NewBorder(nil, nil, nil, parentDirBtn, parentDirEntry),
		),
		NewLabeledField(
			"Documents folder (required)",
			"Where your saves and openttd.cfg live. RunTTD reads from here but never changes your files.",
			container.NewBorder(nil, nil, nil, container.NewHBox(validationIcon, validationLabel, docsBasePathBtn), docsBasePathEntry),
		),
		NewSectionHeader("Preferences"),
		NewLabeledField(
			"Default client (required)",
			"The client new profiles use by default. You can change it per profile.",
			defaultClientSelect,
		),
		subfolderGroup,
		autoCloseGroup,
	)

	um.initialFocus = parentDirEntry
	onboardingScroll := container.NewVScroll(form)
	return container.NewBorder(
		nil,
		container.NewPadded(container.NewVBox(statusLabel, container.NewHBox(continueBtn))),
		nil,
		nil,
		container.NewPadded(onboardingScroll),
	)
}
