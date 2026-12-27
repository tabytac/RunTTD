package fyne

import (
	"errors"
	"image/color"
	"os"
	"path/filepath"
	"strings"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"

	"runttd/internal/domain"
	"runttd/internal/messages"
	"runttd/internal/platform"
)

// An empty stored OSType means auto-detect, resolved per machine by
// platform.DefaultOSType, so a shared config works on any PC. The other values
// are explicit overrides.
var osTypeValues = []string{
	"windows-win64", "windows-win32", "windows-arm64",
	"linux-generic-amd64", "linux-generic-arm64", "linux-generic-i386",
	"macos-universal",
}

func osAutoLabel(detected string) string {
	return messages.Text("settings.os_auto", messages.Values{"Target": osDisplayLabel(detected)})
}

// osTypeOptions keeps an unknown stored tag as an extra option, so a save
// doesn't drop it.
func osTypeOptions(detected, stored string) []string {
	opts := []string{osAutoLabel(detected)}
	for _, v := range osTypeValues {
		opts = append(opts, osDisplayLabel(v))
	}
	if stored != "" && !knownOSType(stored) {
		opts = append(opts, stored)
	}
	return opts
}

func knownOSType(value string) bool {
	for _, v := range osTypeValues {
		if v == value {
			return true
		}
	}
	return false
}

func osTypeValueToLabel(detected, value string) string {
	if value == "" {
		return osAutoLabel(detected)
	}
	if knownOSType(value) {
		return osDisplayLabel(value)
	}
	return value
}

func osTypeLabelToValue(detected, label string) string {
	if label == osAutoLabel(detected) {
		return ""
	}
	for _, v := range osTypeValues {
		if osDisplayLabel(v) == label {
			return v
		}
	}
	return label
}

var autoLaunchOffLabel = messages.Text("settings.off_dont_auto_launch")

// autoLaunchOptions puts the off sentinel first and numbers each profile, so a
// profile named like the sentinel can't collide with it. Fyne's Select keys on
// the option string alone.
func autoLaunchOptions(profiles []domain.Profile) ([]string, map[string]int) {
	opts := []string{autoLaunchOffLabel}
	labelToIdx := make(map[string]int, len(profiles))
	for i, p := range profiles {
		label := messages.Text("settings.numbered_profile", messages.Values{"Number": i + 1, "Name": p.Name})
		opts = append(opts, label)
		labelToIdx[label] = i
	}
	return opts, labelToIdx
}

// autoLaunchSelectedLabel returns the decorated label for the stored profile
// name, or the off sentinel when stored is empty or no longer matches.
func autoLaunchSelectedLabel(profiles []domain.Profile, stored string) string {
	if stored == "" {
		return autoLaunchOffLabel
	}
	for i, p := range profiles {
		if p.Name == stored {
			return messages.Text("settings.numbered_profile", messages.Values{"Number": i + 1, "Name": p.Name})
		}
	}
	return autoLaunchOffLabel
}

type mirrorField struct{ name, preSave, stored string }

// mirrorResetDiff returns the URL fields whose non-blank input sanitizeURLs
// rejected and reset. Blank input means the default, so it is never reported.
func mirrorResetDiff(fields []mirrorField) []string {
	var reset []string
	for _, f := range fields {
		if preSave := strings.TrimSpace(f.preSave); preSave != "" && preSave != f.stored {
			reset = append(reset, f.name)
		}
	}
	return reset
}

// buildAppearanceTab builds the settings Appearance pane. Its changes save on
// click through um.applyAppearance, so the dialog's dirty state ignores them.
func (um *UIManager) buildAppearanceTab() (fyne.CanvasObject, func()) {
	currentMode := themeModeLabel(um.Config.ThemeVariant)

	var updateButtons func()
	modeSelect := NewSegmentedRadio(themeModeOptions.labels(), currentMode, func(s string) {
		variant, _ := themeModeOptions.code(s)
		um.applyAppearance(variant, um.Config.AccentPreset)
		updateButtons()
	}, func() {
		// No local onEscape here; settingsOnEscape is set before Show and nil-checked.
		if um.settingsOnEscape != nil {
			um.settingsOnEscape()
		}
	})

	colorGrid := container.NewGridWithColumns(4)
	colorButtons := make([]*canvas.Rectangle, len(ThemePresets))

	// Fills are re-read on every update, so the swatches follow a Light/Dark switch.
	updateButtons = func() {
		light := isLightTheme()
		for i, rect := range colorButtons {
			hex := ThemePresets[i].DarkHex
			if light {
				hex = ThemePresets[i].LightHex
			}
			rect.FillColor, _ = ParseHexColor(hex)
			if i == um.Config.AccentPreset {
				rect.StrokeColor = theme.Color(theme.ColorNameForeground)
				rect.StrokeWidth = 3
			} else {
				rect.StrokeColor = color.Transparent
				rect.StrokeWidth = 0
			}
			rect.Refresh()
		}
	}

	for i := range ThemePresets {
		idx := i
		rect := canvas.NewRectangle(color.Transparent)
		rect.SetMinSize(fyne.NewSize(36, 36))
		rect.CornerRadius = 4
		colorButtons[idx] = rect

		// A bare button would swallow Escape while focused.
		btn := newDialogButton("", func() {
			um.applyAppearance(um.Config.ThemeVariant, idx)
			updateButtons()
		}, func() {
			if um.settingsOnEscape != nil {
				um.settingsOnEscape()
			}
		})
		btn.Importance = widget.LowImportance

		colorGrid.Add(container.NewStack(rect, btn))
	}

	updateButtons()

	content := container.NewVBox(
		NewSectionHeader(messages.Text("appearance.title")),
		NewLabeledField(messages.Text("appearance.theme"), messages.Text("settings.light_dark_or_follow_your_system"), modeSelect.Container),
		NewLabeledField(messages.Text("appearance.accent"), messages.Text("settings.colours_highlights_buttons_and_selections_changes"), colorGrid),
	)
	refresh := func() {
		modeSelect.SetSelected(themeModeLabel(um.Config.ThemeVariant))
		updateButtons()
	}
	return container.NewBorder(nil, nil, nil, nil, container.NewVScroll(content)), refresh
}

// findTitleLabel finds the modal's title label by text so refreshDirty can
// retitle it without depending on NewModalDialog's layout.
func findTitleLabel(root fyne.CanvasObject, text string) *widget.Label {
	switch o := root.(type) {
	case *widget.Label:
		if o.Text == text {
			return o
		}
	case *fyne.Container:
		for _, child := range o.Objects {
			if l := findTitleLabel(child, text); l != nil {
				return l
			}
		}
	}
	return nil
}

func (um *UIManager) showSettingsView() {
	// The dialog wrappers below need Escape and Enter targets before these exist;
	// onEscape and onEnter close over the vars, so they resolve once assigned.
	var cancelOrConfirm func()
	var commitSave func()
	var updateState func(string)
	onEscape := func() {
		if cancelOrConfirm != nil {
			cancelOrConfirm()
		}
	}
	onEnter := func() {
		if commitSave != nil {
			commitSave()
		}
	}

	parentDirEntry := newDialogEntry(onEscape, onEnter)
	parentDirEntry.SetText(um.Config.ParentDir)
	parentDirEntry.SetPlaceHolder(messages.Text("settings.parent_folder_placeholder"))
	parentDirEntry.Validator = func(s string) error {
		if typedPath(s) == "" {
			return errors.New("required")
		}
		return nil
	}
	parentDirEntry.AlwaysShowValidationError = true
	parentDirEntry.Validate()

	var parentDirBtn *dialogButton
	parentDirBtn = newDialogButton(messages.Text("action.browse"), func() {
		parentDirBtn.Disable()
		um.browseDirectory(&parentDirEntry.Entry, messages.Text("settings.select_the_parent_folder"), messages.Text("logs.picker_settings_parent"), parentDirBtn.Enable)
	}, onEscape)

	docsBasePathEntry := newDialogEntry(onEscape, onEnter)
	docsBasePathEntry.SetText(um.Config.DocsBasePath)
	docsBasePathEntry.SetPlaceHolder(messages.Text("settings.docs_folder_placeholder"))
	docsBasePathEntry.Validator = func(s string) error {
		if typedPath(s) == "" {
			return errors.New("required")
		}
		return nil
	}
	docsBasePathEntry.AlwaysShowValidationError = true
	docsBasePathEntry.Validate()

	validationIcon := widget.NewIcon(theme.CancelIcon())
	validationIcon.Hide()
	validationLabel := mutedLabel("")
	validationLabel.Hide()

	var docsBasePathBtn *dialogButton
	docsBasePathBtn = newDialogButton(messages.Text("action.browse"), func() {
		docsBasePathBtn.Disable()
		um.browseDirectory(&docsBasePathEntry.Entry, messages.Text("settings.select_the_documents_folder"), messages.Text("logs.picker_settings_docs"), docsBasePathBtn.Enable)
	}, onEscape)

	// os.Stat runs off the UI thread 300ms after typing stops, since the path may
	// be an unreachable network share. Timer.Stop can't cancel a started callback,
	// so docsCheckGuard drops a superseded result by generation.
	var docsCheckTimer *time.Timer
	var docsCheckGuard debounceGuard
	updateDocsValidation := func(path string) {
		path = typedPath(path)
		if docsCheckTimer != nil {
			docsCheckTimer.Stop()
		}
		if path == "" {
			docsCheckGuard.next() // supersede any running check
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
					return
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

	updateDocsValidation(docsBasePathEntry.Text)

	// Blank means the default; domain.IsValidHTTPSURL also guards the stored config.
	httpsOrBlankValidator := func(s string) error {
		if strings.TrimSpace(s) == "" || domain.IsValidHTTPSURL(s) {
			return nil
		}
		return errors.New(messages.Text("settings.must_be_a_valid_https_url"))
	}

	jgrppApiUrlEntry := newDialogEntry(onEscape, onEnter)
	jgrppApiUrlEntry.SetText(um.Config.JgrppApiUrl)
	jgrppApiUrlEntry.SetPlaceHolder("https://api.github.com/repos/JGRennison/OpenTTD-patches")
	jgrppApiUrlEntry.Validator = httpsOrBlankValidator
	jgrppApiUrlEntry.AlwaysShowValidationError = true
	jgrppApiUrlEntry.Validate()

	osDetected := platform.DefaultOSType()
	osTypeSelect := newDialogSelect(osTypeOptions(osDetected, um.Config.OSType), func(string) {}, onEscape, onEnter)
	osTypeSelect.SetSelected(osTypeValueToLabel(osDetected, um.Config.OSType))

	vanillaMirrorEntry := newDialogEntry(onEscape, onEnter)
	vanillaMirrorEntry.SetText(um.Config.VanillaMirror)
	vanillaMirrorEntry.SetPlaceHolder("https://cdn.openttd.org/openttd-releases/")
	vanillaMirrorEntry.Validator = httpsOrBlankValidator
	vanillaMirrorEntry.AlwaysShowValidationError = true
	vanillaMirrorEntry.Validate()

	nightlyMirrorEntry := newDialogEntry(onEscape, onEnter)
	nightlyMirrorEntry.SetText(um.Config.NightlyMirror)
	nightlyMirrorEntry.SetPlaceHolder("https://cdn.openttd.org/openttd-nightlies/")
	nightlyMirrorEntry.Validator = httpsOrBlankValidator
	nightlyMirrorEntry.AlwaysShowValidationError = true
	nightlyMirrorEntry.Validate()

	// An unknown or empty stored client leaves the dropdown unselected; the default
	// client is always set, so there is no none option.
	clients := clientOptions()
	defaultClientSelect := newDialogSelect(clients.labels(), func(string) {}, onEscape, onEnter)
	if label := clients.label(um.Config.DefaultClient); label != "" {
		defaultClientSelect.SetSelected(label)
	}

	autoCloseCheck, autoCloseGroup := NewLabeledCheckWithDescription(
		messages.Text("settings.auto_close_runttd_when_openttd_starts"),
		messages.Text("settings.closes_runttd_once_the_game_opens"),
		um.Config.AutoCloseOnStart, onEscape, onEnter,
	)

	autoOpenLogCheck, autoOpenLogGroup := NewLabeledCheckWithDescription(
		messages.Text("settings.auto_open_the_log_view_when"),
		messages.Text("settings.opens_the_log_view_so_you"),
		um.Config.AutoOpenLog, onEscape, onEnter,
	)

	verboseCheck, verboseGroup := NewLabeledCheckWithDescription(
		messages.Text("settings.verbose_logging"),
		messages.Text("settings.shows_every_message_in_the_log"),
		um.Config.Verbose, onEscape, onEnter,
	)

	autoLaunchOpts, autoLaunchLabelToIdx := autoLaunchOptions(um.Config.Profiles)
	autoLaunchSelect := newDialogSelect(autoLaunchOpts, func(string) {}, onEscape, onEnter)
	autoLaunchSelect.SetSelected(autoLaunchSelectedLabel(um.Config.Profiles, um.Config.AutoLaunchProfile))

	subfolderCheck, subfolderGroup := NewLabeledCheckWithDescription(
		messages.Text("settings.organise_downloaded_clients_into_per_client"),
		messages.Text("settings.subfolders_help"),
		um.Config.SubfolderPerClient, onEscape, onEnter,
	)

	// Dirty state compares widget values to a baseline, since Entry.OnChanged also
	// fires on SetText. Appearance saves on click, so the snapshot leaves it out.
	type settingsSnapshot struct {
		parentDir, docsBasePath                    string
		subfolder, autoClose, autoOpenLog, verbose bool
		defaultClient, autoLaunch, osType          string
		vanillaMirror, nightlyMirror, jgrppApiURL  string
	}
	current := func() settingsSnapshot {
		return settingsSnapshot{
			parentDir: parentDirEntry.Text, docsBasePath: docsBasePathEntry.Text,
			subfolder: subfolderCheck.Checked, autoClose: autoCloseCheck.Checked,
			autoOpenLog: autoOpenLogCheck.Checked, verbose: verboseCheck.Checked,
			defaultClient: defaultClientSelect.Selected, autoLaunch: autoLaunchSelect.Selected,
			osType:        osTypeSelect.Selected,
			vanillaMirror: vanillaMirrorEntry.Text, nightlyMirror: nightlyMirrorEntry.Text, jgrppApiURL: jgrppApiUrlEntry.Text,
		}
	}
	baseline := current()
	isDirty := func() bool { return current() != baseline }

	folders := um.newFolderCheck(func() { updateState("") })
	checkFolders := func() {
		folders.start(parentDirEntry.Text, docsBasePathEntry.Text, subfolderCheck.Checked)
	}

	filesContent := container.NewVBox(
		NewSectionHeader(messages.Text("settings.folders")),
		NewLabeledField(messages.Text("settings.parent_folder_required"),
			messages.Text("settings.parent_folder_description"),
			container.NewBorder(nil, nil, nil, parentDirBtn, parentDirEntry)),
		folders.warning,
		NewLabeledField(messages.Text("settings.documents_folder_required"),
			messages.Text("settings.docs_folder_description"),
			container.NewBorder(nil, nil, nil, container.NewHBox(validationIcon, validationLabel, docsBasePathBtn), docsBasePathEntry)),
		subfolderGroup,
	)
	// The scroll is the Border centre, so its 32px MinSize can't grow the modal.
	filesBody := container.NewBorder(nil, nil, nil, nil, container.NewVScroll(filesContent))

	launchingContent := container.NewVBox(
		NewSectionHeader(messages.Text("settings.profile_defaults")),
		NewLabeledField(messages.Text("settings.default_client_for_new_profiles"),
			messages.Text("settings.default_client_description"),
			defaultClientSelect),
		NewSectionHeader(messages.Text("settings.launch_behaviour")),
		NewLabeledField(messages.Text("settings.auto_launch_profile_on_startup"),
			messages.Text("settings.launches_the_chosen_profile_when_runttd"),
			autoLaunchSelect),
		autoCloseGroup,
		autoOpenLogGroup,
		verboseGroup,
	)
	launchingBody := container.NewBorder(nil, nil, nil, nil, container.NewVScroll(launchingContent))

	mirrorBanner := widget.NewLabel(messages.Text("settings.mirror_hint"))
	mirrorBanner.Wrapping = fyne.TextWrapWord
	mirrorBanner.Importance = widget.LowImportance

	networkContent := container.NewVBox(
		NewSectionHeader(messages.Text("settings.download_sources")),
		mirrorBanner,
		NewLabeledField(messages.Text("settings.vanilla_releases_cdn_base_url"),
			messages.Text("settings.runttd_downloads_vanilla_releases_including_betas"), vanillaMirrorEntry),
		NewLabeledField(messages.Text("settings.vanilla_nightly_cdn_base_url"), messages.Text("settings.runttd_downloads_nightly_builds_from_here"), nightlyMirrorEntry),
		NewLabeledField(messages.Text("settings.jgrpp_github_api_url"), messages.Text("settings.runttd_looks_up_jgrs_patchpack_releases"), jgrppApiUrlEntry),
		NewSectionHeader(messages.Text("settings.system")),
		NewLabeledField(messages.Text("settings.build_target"),
			messages.Text("settings.auto_detect_is_recommended_and_lets"),
			osTypeSelect),
	)
	networkBody := container.NewBorder(nil, nil, nil, nil, container.NewVScroll(networkContent))

	appearanceBody, refreshAppearance := um.buildAppearanceTab()
	tabs := newDialogTabs([]dialogTab{
		{messages.Text("settings.files_storage"), theme.FolderIcon(), filesBody},
		{messages.Text("launch.title"), theme.MediaPlayIcon(), launchingBody},
		{messages.Text("appearance.title"), theme.ColorPaletteIcon(), appearanceBody},
		{messages.Text("settings.network_system"), theme.ComputerIcon(), networkBody},
	}, onEscape)

	var settingsDialog *widget.PopUp
	var refreshDirty func() // assigned once the dialog exists; resetBtn captures it first

	// hideSettings clears the scoped Escape refs so a stale one can't misroute a
	// later Escape, and drops the pending path checks, whose dialog is gone.
	hideSettings := func() {
		if docsCheckTimer != nil {
			docsCheckTimer.Stop()
		}
		docsCheckGuard.next()
		folders.stop()
		um.settingsOverlay = nil
		um.settingsOnEscape = nil
		um.editsPending = nil
		settingsDialog.Hide()
		um.tryAutoClose()
	}

	statusLabel := widget.NewLabel("")
	statusLabel.Wrapping = fyne.TextWrapWord
	statusLabel.Importance = widget.LowImportance

	saveSettings := func() {
		if typedPath(parentDirEntry.Text) == "" || typedPath(docsBasePathEntry.Text) == "" || folders.same {
			return // backstop; the disabled button is the main guard
		}
		now := current()
		foldersChanged := now.parentDir != baseline.parentDir || now.docsBasePath != baseline.docsBasePath || now.subfolder != baseline.subfolder
		// Unchanged folders don't wait, so an unreachable drive can't hold back other settings.
		if foldersChanged && !folders.settled(func() {
			// Hiding Settings would also drop a dialog above it, and a launch may be
			// waiting for that answer.
			if um.activeOverlay() == settingsDialog {
				commitSave()
			}
		}) {
			statusLabel.SetText(messages.Text("settings.checking_the_folders"))
			return
		}
		// A failed save reverts to this copy, including what sanitizeURLs rewrites in
		// place. The shared Profiles slice is safe, since this handler never writes it.
		prevConfig := *um.Config
		prevSubfolderPerClient := um.Config.SubfolderPerClient
		preVanilla, preNightly, preJgrpp := vanillaMirrorEntry.Text, nightlyMirrorEntry.Text, jgrppApiUrlEntry.Text

		um.Config.ParentDir = typedPath(parentDirEntry.Text)
		um.Config.DocsBasePath = typedPath(docsBasePathEntry.Text)
		um.Config.JgrppApiUrl = jgrppApiUrlEntry.Text
		um.Config.OSType = osTypeLabelToValue(osDetected, osTypeSelect.Selected)
		um.Config.AutoCloseOnStart = autoCloseCheck.Checked
		um.Config.AutoOpenLog = autoOpenLogCheck.Checked
		um.Config.Verbose = verboseCheck.Checked
		um.Config.SubfolderPerClient = subfolderCheck.Checked
		um.Config.VanillaMirror = vanillaMirrorEntry.Text
		um.Config.NightlyMirror = nightlyMirrorEntry.Text

		if sel := defaultClientSelect.Selected; sel != "" {
			if mapped, ok := clients.code(sel); ok {
				um.Config.DefaultClient = mapped
			}
		}

		if sel := autoLaunchSelect.Selected; sel == autoLaunchOffLabel || sel == "" {
			um.Config.AutoLaunchProfile = ""
		} else if idx, ok := autoLaunchLabelToIdx[sel]; ok {
			um.Config.AutoLaunchProfile = um.Config.Profiles[idx].Name
		}

		if !um.saveConfigOrWarn() {
			*um.Config = prevConfig
			return // keep the dialog open so the user can retry
		}
		um.verbose.Store(um.Config.Verbose)
		// The folder settings move where installs are searched, and a URL change
		// stales the cached upstream tags, so invalidate everything.
		um.diskLookups.invalidate()
		um.upstream.invalidate()
		um.versionLists.invalidate()
		if um.profileListRefresh != nil {
			um.profileListRefresh() // moves the startup marker if AutoLaunchProfile changed
		}
		if settingsDialog != nil {
			hideSettings()
		}
		if um.detailsRefresh != nil && (um.Config.AutoLaunchProfile != prevConfig.AutoLaunchProfile ||
			um.Config.DefaultClient != prevConfig.DefaultClient) {
			um.detailsRefresh()
		}

		if um.Config.SubfolderPerClient != prevSubfolderPerClient {
			um.showInfo(
				messages.Text("settings.install_location_changed"),
				messages.Text("settings.runttd_now_looks_for_clients_in"),
			)
		}

		// SaveConfig's sanitizeURLs resets invalid URLs and reports nothing, so tell the user.
		reset := mirrorResetDiff([]mirrorField{
			{messages.Text("settings.vanilla_releases_cdn_base_url"), preVanilla, um.Config.VanillaMirror},
			{messages.Text("settings.vanilla_nightly_cdn_base_url"), preNightly, um.Config.NightlyMirror},
			{messages.Text("settings.jgrpp_github_api_url"), preJgrpp, um.Config.JgrppApiUrl},
		})
		if len(reset) > 0 {
			vanillaMirrorEntry.SetText(um.Config.VanillaMirror)
			nightlyMirrorEntry.SetText(um.Config.NightlyMirror)
			jgrppApiUrlEntry.SetText(um.Config.JgrppApiUrl)
			um.showInfo(messages.Text("settings.download_sources_reset"),
				messages.Text("settings.sources_reset_detail", messages.Values{"Sources": strings.Join(reset, "\n  - ")}))
		}
	}
	commitSave = saveSettings
	saveBtn := newDialogButton(messages.Text("settings.save_settings"), saveSettings, onEscape)

	// updateState gates Save; Fyne validates only Entry, so wire new required fields in here.
	updateState = func(string) {
		switch {
		case typedPath(parentDirEntry.Text) == "":
			statusLabel.SetText(messages.Text("settings.enter_a_parent_folder_to_continue"))
			saveBtn.Disable()
		case typedPath(docsBasePathEntry.Text) == "":
			statusLabel.SetText(messages.Text("settings.enter_a_documents_folder_to_continue"))
			saveBtn.Disable()
		case folders.same:
			statusLabel.SetText(messages.Text("settings.choose_a_different_parent_folder"))
			saveBtn.Disable()
		default:
			statusLabel.SetText("")
			saveBtn.Enable()
		}
	}
	cancelOrConfirm = func() {
		if !isDirty() {
			hideSettings()
			return
		}
		folders.retry = nil // a save still waiting for the folder check must not land behind the question
		um.newConfirmDialog(messages.Text("dialog.discard.title"), messages.Text("action.discard"), messages.Text("action.keep_editing"),
			messages.Text("settings.you_have_unsaved_changes_theme_and"),
			func(discard bool) {
				if discard {
					hideSettings()
				}
			}).Show()
	}
	cancelBtn := newDialogButton(messages.Text("action.cancel"), cancelOrConfirm, onEscape)

	// Reset fills the widgets with defaults that save only on Save; theme and
	// accent save at once through applyAppearance.
	resetBtn := newDialogButton(messages.Text("settings.reset_to_defaults"), func() {
		um.newConfirmDialog(messages.Text("settings.reset_to_defaults_badge"), messages.Text("settings.reset"), messages.Text("action.cancel"),
			messages.Text("settings.reset_all_settings_to_their_defaults"),
			func(ok bool) {
				if !ok {
					return
				}
				parentDirEntry.SetText(um.Defaults.ParentDir)
				docsBasePathEntry.SetText(um.Defaults.DocsBasePath)
				subfolderCheck.SetChecked(um.Defaults.SubfolderPerClient)
				vanillaMirrorEntry.SetText("")
				nightlyMirrorEntry.SetText("")
				jgrppApiUrlEntry.SetText("")
				osTypeSelect.SetSelected(osTypeValueToLabel(osDetected, ""))
				autoCloseCheck.SetChecked(false)
				autoOpenLogCheck.SetChecked(false)
				verboseCheck.SetChecked(false)
				autoLaunchSelect.SetSelected(autoLaunchOffLabel)
				// DefaultClient keeps its value.
				um.applyAppearance("dark", 0) // saves immediately
				refreshAppearance()
				updateState("")
				refreshDirty()
			}).Show()
	}, onEscape)
	resetBtn.Importance = widget.LowImportance // its confirm carries the warning; a filled button would outrank Save

	// statusLabel sits below the tabs so the blocking hint shows on every tab.
	content := container.NewBorder(nil, statusLabel, nil, nil, tabs)
	settingsDialog = NewModalDialog(um.Window.Canvas(), messages.Text("settings.global_settings"), content, resetBtn, cancelBtn, saveBtn)
	// ModalPopUp isn't resizable; the Border-centred scrolls hold this size.
	settingsDialog.Resize(fyne.NewSize(760, 560))

	um.settingsOverlay = settingsDialog
	um.settingsOnEscape = cancelOrConfirm
	um.editsPending = isDirty

	titleLabel := findTitleLabel(settingsDialog.Content, messages.Text("settings.global_settings"))
	refreshDirty = func() {
		dirty := isDirty()
		if dirty {
			saveBtn.Importance = widget.HighImportance
		} else {
			saveBtn.Importance = widget.MediumImportance
		}
		saveBtn.Refresh()
		if titleLabel != nil {
			if dirty {
				titleLabel.SetText(messages.Text("dialog.unsaved_title", messages.Values{"Title": messages.Text("settings.global_settings")}))
			} else {
				titleLabel.SetText(messages.Text("settings.global_settings"))
			}
		}
	}

	parentDirEntry.OnChanged = func(s string) { checkFolders(); updateState(s); refreshDirty() }
	docsBasePathEntry.OnChanged = func(s string) {
		updateDocsValidation(s)
		checkFolders()
		updateState(s)
		refreshDirty()
	}
	dirtyOnChanged := func(string) { refreshDirty() }
	subfolderCheck.OnChanged = func(bool) { checkFolders(); updateState(""); refreshDirty() }
	autoCloseCheck.OnChanged = func(bool) { refreshDirty() }
	autoOpenLogCheck.OnChanged = func(bool) { refreshDirty() }
	verboseCheck.OnChanged = func(bool) { refreshDirty() }
	defaultClientSelect.OnChanged = dirtyOnChanged
	autoLaunchSelect.OnChanged = dirtyOnChanged
	osTypeSelect.OnChanged = dirtyOnChanged
	vanillaMirrorEntry.OnChanged = dirtyOnChanged
	nightlyMirrorEntry.OnChanged = dirtyOnChanged
	jgrppApiUrlEntry.OnChanged = dirtyOnChanged
	checkFolders()
	updateState("")
	refreshDirty()

	settingsDialog.Show()
	um.Window.Canvas().Focus(parentDirEntry)
}
