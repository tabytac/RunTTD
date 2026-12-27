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
	"runttd/internal/messages"
)

func (um *UIManager) makeOnboardingView() fyne.CanvasObject {
	welcomeLabel := widget.NewLabel(messages.Text("onboarding.title", messages.Values{"Version": versionCaption(um.Version)}))
	welcomeLabel.TextStyle = fyne.TextStyle{Bold: true, Italic: false}
	welcomeLabel.Alignment = fyne.TextAlignCenter

	subtitle := NewSectionDescription(messages.Text("onboarding.intro"))
	subtitle.Alignment = fyne.TextAlignCenter

	// Every field's Enter calls tryContinue, which is assigned once the widgets it reads exist.
	var tryContinue func()
	var updateState func(string)
	onEnter := func() { tryContinue() }

	parentDirEntry := newDialogEntry(nil, onEnter)
	parentDirEntry.SetText(um.Config.ParentDir)
	parentDirEntry.SetPlaceHolder(messages.Text("settings.parent_folder_placeholder"))

	var parentDirBtn *dialogButton
	parentDirBtn = newDialogButton(messages.Text("action.browse"), func() {
		parentDirBtn.Disable()
		um.browseDirectory(&parentDirEntry.Entry, messages.Text("settings.select_the_parent_folder"), messages.Text("logs.picker_parent_folder"), parentDirBtn.Enable)
	}, nil)

	docsBasePathEntry := newDialogEntry(nil, onEnter)
	docsBasePathEntry.SetText(um.Config.DocsBasePath)
	docsBasePathEntry.SetPlaceHolder(messages.Text("settings.docs_folder_placeholder"))

	validationIcon := widget.NewIcon(theme.CancelIcon())
	validationIcon.Hide()
	validationLabel := mutedLabel("")
	validationLabel.Hide()

	var docsBasePathBtn *dialogButton
	docsBasePathBtn = newDialogButton(messages.Text("action.browse"), func() {
		docsBasePathBtn.Disable()
		um.browseDirectory(&docsBasePathEntry.Entry, messages.Text("settings.select_the_documents_folder"), messages.Text("logs.picker_docs_folder"), docsBasePathBtn.Enable)
	}, nil)

	// The default client is required; it starts unselected unless the config has one.
	clients := clientOptions()
	defaultClientSelect := newDialogSelect(clients.labels(), func(string) {}, nil, onEnter)
	if label := clients.label(um.Config.DefaultClient); label != "" {
		defaultClientSelect.SetSelected(label)
	}

	subfolderCheck, subfolderGroup := NewLabeledCheckWithDescription(
		messages.Text("settings.organise_downloaded_clients_into_per_client"),
		messages.Text("onboarding.subfolders_help"),
		um.Config.SubfolderPerClient, nil, nil,
	)

	autoCloseCheck, autoCloseGroup := NewLabeledCheckWithDescription(
		messages.Text("settings.auto_close_runttd_when_openttd_starts"),
		messages.Text("onboarding.closes_runttd_once_the_game_opens"),
		um.Config.AutoCloseOnStart, nil, nil,
	)

	statusLabel := widget.NewLabel("")
	statusLabel.Wrapping = fyne.TextWrapWord

	folders := um.newFolderCheck(func() { updateState("") })
	checkFolders := func() {
		folders.start(parentDirEntry.Text, docsBasePathEntry.Text, subfolderCheck.Checked)
	}

	// validate backs up the Continue handler; updateState's disabled button and hint are the main guard.
	validate := func() bool {
		return strings.TrimSpace(parentDirEntry.Text) != "" &&
			strings.TrimSpace(docsBasePathEntry.Text) != "" &&
			!folders.same &&
			defaultClientSelect.Selected != ""
	}

	continueBtn := newDialogButton(messages.Text("action.continue"), func() {
		if !validate() {
			return
		}
		if !folders.settled(tryContinue) {
			statusLabel.SetText(messages.Text("settings.checking_the_folders"))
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
			um.showErrorDialog(messages.Wrap("settings.save_initial_failed", err, messages.Values{"Path": um.ConfigPath}))
			return
		}
		um.Config.FirstRun = false

		um.setView(um.makeMainView())
		um.runPendingLaunch()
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
		docsCheckTimer = um.startDebounce(300*time.Millisecond, func() {
			cfgPath := filepath.Join(path, "openttd.cfg")
			_, statErr := os.Stat(cfgPath)
			fyne.Do(func() {
				if !docsCheckGuard.current(gen) {
					return // superseded by a newer check
				}
				if statErr == nil {
					validationIcon.SetResource(theme.ConfirmIcon())
					validationLabel.SetText(messages.Text("settings.openttd_cfg_found"))
				} else {
					validationIcon.SetResource(theme.CancelIcon())
					validationLabel.SetText(messages.Text("settings.no_openttd_cfg_here"))
				}
				validationIcon.Show()
				validationLabel.Show()
			})
		})
	}

	// updateState gates Continue on the required inputs, and the hint names what is missing.
	updateState = func(_ string) {
		switch {
		case strings.TrimSpace(parentDirEntry.Text) == "":
			statusLabel.SetText(messages.Text("settings.enter_a_parent_folder_to_continue"))
			continueBtn.Disable()
		case strings.TrimSpace(docsBasePathEntry.Text) == "":
			statusLabel.SetText(messages.Text("settings.enter_a_documents_folder_to_continue"))
			continueBtn.Disable()
		case folders.same:
			statusLabel.SetText(messages.Text("settings.choose_a_different_parent_folder"))
			continueBtn.Disable()
		case defaultClientSelect.Selected == "":
			statusLabel.SetText(messages.Text("onboarding.choose_a_default_client_to_continue"))
			continueBtn.Disable()
		default:
			statusLabel.SetText("")
			continueBtn.Enable()
		}
	}
	parentDirEntry.OnChanged = func(s string) {
		checkFolders()
		updateState(s)
	}
	subfolderCheck.OnChanged = func(bool) {
		checkFolders()
		updateState("")
	}
	docsBasePathEntry.OnChanged = func(s string) {
		checkFolders()
		updateState(s)
		updateDocsValidation(s)
	}
	defaultClientSelect.OnChanged = updateState
	checkFolders()
	updateState("")
	updateDocsValidation(docsBasePathEntry.Text)

	var intro fyne.CanvasObject = subtitle
	if um.SetupReason != "" {
		intro = newWarningLine(um.SetupReason)
	}

	form := container.NewVBox(
		welcomeLabel,
		intro,
		NewSectionHeader(messages.Text("settings.folders")),
		NewLabeledField(
			messages.Text("settings.parent_folder_required"),
			messages.Text("settings.parent_folder_description"),
			container.NewBorder(nil, nil, nil, parentDirBtn, parentDirEntry),
		),
		folders.warning,
		NewLabeledField(
			messages.Text("settings.documents_folder_required"),
			messages.Text("settings.docs_folder_description"),
			container.NewBorder(nil, nil, nil, container.NewHBox(validationIcon, validationLabel, docsBasePathBtn), docsBasePathEntry),
		),
		NewSectionHeader(messages.Text("onboarding.preferences")),
		NewLabeledField(
			messages.Text("onboarding.default_client_required"),
			messages.Text("settings.default_client_description"),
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
