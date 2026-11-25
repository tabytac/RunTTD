package fyne

import (
	"errors"
	"fmt"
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
	"runttd/internal/platform"
)

// Default client options for onboarding and the settings dialog. defaultClientMap
// maps label to config value and revDefaultClientMap is the inverse. The default
// client is always set, so there is no none option.
var (
	defaultClientOptions = []string{"Vanilla OpenTTD (Releases)", "Vanilla OpenTTD (Nightly)", "JGRPP", "Custom Executable"}
	defaultClientMap     = map[string]string{"Vanilla OpenTTD (Releases)": "vanilla", "Vanilla OpenTTD (Nightly)": "vanilla-nightly", "JGRPP": "jgrpp", "Custom Executable": "custom"}
	revDefaultClientMap  = map[string]string{"vanilla": "Vanilla OpenTTD (Releases)", "vanilla-nightly": "Vanilla OpenTTD (Nightly)", "jgrpp": "JGRPP", "custom": "Custom Executable"}
)

// An empty stored OSType means auto-detect, resolved per machine by
// platform.DefaultOSType, so a shared config works on any PC. The other values
// are explicit overrides.
const osAutoLabelPrefix = "Auto-detect"

var osTypeValues = []string{
	"windows-win64", "windows-win32", "windows-arm64",
	"linux-generic-amd64", "linux-generic-arm64", "linux-generic-i386",
	"macos-universal",
}

func osAutoLabel(detected string) string {
	return fmt.Sprintf("%s (this PC: %s)", osAutoLabelPrefix, osDisplayLabel(detected))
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
	if label == osAutoLabel(detected) || strings.HasPrefix(label, osAutoLabelPrefix) {
		return ""
	}
	for _, v := range osTypeValues {
		if osDisplayLabel(v) == label {
			return v
		}
	}
	return label
}

const autoLaunchOffLabel = "Off (don't auto-launch)"

// autoLaunchOptions puts the off sentinel first and numbers each profile, so a
// profile named like the sentinel can't collide with it. Fyne's Select keys on
// the option string alone.
func autoLaunchOptions(profiles []domain.Profile) ([]string, map[string]int) {
	opts := []string{autoLaunchOffLabel}
	labelToIdx := make(map[string]int, len(profiles))
	for i, p := range profiles {
		label := fmt.Sprintf("%d. %s", i+1, p.Name)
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
			return fmt.Sprintf("%d. %s", i+1, p.Name)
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
		if strings.TrimSpace(f.preSave) != "" && f.preSave != f.stored {
			reset = append(reset, f.name)
		}
	}
	return reset
}

// buildAppearanceTab builds the settings Appearance pane. Its changes save on
// click through um.applyAppearance, so the dialog's dirty state ignores them.
func (um *UIManager) buildAppearanceTab() fyne.CanvasObject {
	currentMode := themeModeLabel(um.Config.ThemeVariant)

	var updateButtons func()
	modeSelect := NewSegmentedRadio(themeModes, currentMode, func(s string) {
		um.applyAppearance(strings.ToLower(s), um.Config.AccentPreset)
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
				rect.StrokeColor = theme.Color(theme.ColorNamePrimary)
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
		NewSectionHeader("Appearance"),
		NewLabeledField("Theme", "Light, dark, or follow your system setting. Changes apply instantly.", modeSelect.Container),
		NewLabeledField("Accent colour", "Colours highlights, buttons and selections. Changes apply instantly.", colorGrid),
	)
	return container.NewBorder(nil, nil, nil, nil, container.NewVScroll(content))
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
	parentDirEntry.SetPlaceHolder("Folder where RunTTD installs game clients")
	parentDirEntry.Validator = func(s string) error {
		if strings.TrimSpace(s) == "" {
			return errors.New("required")
		}
		return nil
	}
	parentDirEntry.AlwaysShowValidationError = true
	parentDirEntry.Validate()

	var parentDirBtn *dialogButton
	parentDirBtn = newDialogButton("Browse…", func() {
		parentDirBtn.Disable()
		um.browseDirectory(&parentDirEntry.Entry, "Select the parent folder", "Settings parent folder", parentDirBtn.Enable)
	}, onEscape)

	docsBasePathEntry := newDialogEntry(onEscape, onEnter)
	docsBasePathEntry.SetText(um.Config.DocsBasePath)
	docsBasePathEntry.SetPlaceHolder("Folder that holds your saves and openttd.cfg")
	docsBasePathEntry.Validator = func(s string) error {
		if strings.TrimSpace(s) == "" {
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
	docsBasePathBtn = newDialogButton("Browse…", func() {
		docsBasePathBtn.Disable()
		um.browseDirectory(&docsBasePathEntry.Entry, "Select the documents folder", "Settings documents folder", docsBasePathBtn.Enable)
	}, onEscape)

	// os.Stat runs off the UI thread 300ms after typing stops, since the path may
	// be an unreachable network share. Timer.Stop can't cancel a started callback,
	// so docsCheckGuard drops a superseded result by generation.
	var docsCheckTimer *time.Timer
	var docsCheckGuard debounceGuard
	updateDocsValidation := func(path string) {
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

	updateDocsValidation(docsBasePathEntry.Text)

	// Blank means the default; domain.IsValidHTTPSURL also guards the stored config.
	httpsOrBlankValidator := func(s string) error {
		if strings.TrimSpace(s) == "" || domain.IsValidHTTPSURL(s) {
			return nil
		}
		return errors.New("must be a valid https:// URL or blank")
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

	// An unknown or empty stored client leaves the dropdown unselected.
	defaultClientSelect := newDialogSelect(defaultClientOptions, func(string) {}, onEscape, onEnter)
	if label, ok := revDefaultClientMap[um.Config.DefaultClient]; ok {
		defaultClientSelect.SetSelected(label)
	}

	autoCloseCheck, autoCloseGroup := NewLabeledCheckWithDescription(
		"Auto-close RunTTD when OpenTTD starts",
		"Closes RunTTD once the game opens.",
		um.Config.AutoCloseOnStart, onEscape, onEnter,
	)

	autoOpenLogCheck, autoOpenLogGroup := NewLabeledCheckWithDescription(
		"Auto-open the log view when a launch starts",
		"Opens the log view so you can watch the download and start-up progress.",
		um.Config.AutoOpenLog, onEscape, onEnter,
	)

	verboseCheck, verboseGroup := NewLabeledCheckWithDescription(
		"Verbose logging",
		"Shows every message in the log view, including debug messages. Useful for troubleshooting.",
		um.Config.Verbose, onEscape, onEnter,
	)

	autoLaunchOpts, autoLaunchLabelToIdx := autoLaunchOptions(um.Config.Profiles)
	autoLaunchSelect := newDialogSelect(autoLaunchOpts, func(string) {}, onEscape, onEnter)
	autoLaunchSelect.SetSelected(autoLaunchSelectedLabel(um.Config.Profiles, um.Config.AutoLaunchProfile))

	subfolderCheck, subfolderGroup := NewLabeledCheckWithDescription(
		"Organise downloaded clients into per-client subfolders",
		"Keeps each client's downloads in its own folder instead of sharing the parent folder. "+
			"If you change this later, RunTTD downloads existing clients again.",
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

	filesContent := container.NewVBox(
		NewSectionHeader("Folders"),
		NewLabeledField("Parent folder (required)",
			"RunTTD downloads, installs and removes game clients here.",
			container.NewBorder(nil, nil, nil, parentDirBtn, parentDirEntry)),
		NewLabeledField("Documents folder (required)",
			"Where your saves and openttd.cfg live. RunTTD reads from here but never changes your files.",
			container.NewBorder(nil, nil, nil, container.NewHBox(validationIcon, validationLabel, docsBasePathBtn), docsBasePathEntry)),
		subfolderGroup,
	)
	// The scroll is the Border centre, so its 32px MinSize can't grow the modal.
	filesBody := container.NewBorder(nil, nil, nil, nil, container.NewVScroll(filesContent))

	launchingContent := container.NewVBox(
		NewSectionHeader("Profile defaults"),
		NewLabeledField("Default client for new profiles",
			"The client new profiles use by default. You can change it per profile.",
			defaultClientSelect),
		NewSectionHeader("Launch behaviour"),
		NewLabeledField("Auto-launch profile on startup",
			"Launches the chosen profile when RunTTD opens. RunTTD stays open after this startup launch, even if auto-close is on.",
			autoLaunchSelect),
		autoCloseGroup,
		autoOpenLogGroup,
		verboseGroup,
	)
	launchingBody := container.NewBorder(nil, nil, nil, nil, container.NewVScroll(launchingContent))

	mirrorBanner := widget.NewLabel("Expert overrides. RunTTD resets any value that isn't a valid https:// address to the official default. Leave a field blank to use the default.")
	mirrorBanner.Wrapping = fyne.TextWrapWord
	mirrorBanner.Importance = widget.LowImportance

	networkContent := container.NewVBox(
		NewSectionHeader("Download sources"),
		mirrorBanner,
		NewLabeledField("Vanilla releases CDN base URL",
			"RunTTD downloads vanilla releases, including betas and release candidates, from here.", vanillaMirrorEntry),
		NewLabeledField("Vanilla nightly CDN base URL", "RunTTD downloads nightly builds from here.", nightlyMirrorEntry),
		NewLabeledField("JGRPP GitHub API URL", "RunTTD looks up JGR's Patchpack releases here.", jgrppApiUrlEntry),
		NewSectionHeader("System"),
		NewLabeledField("Build target",
			"Auto-detect is recommended and lets a shared config work on any PC. Override it only to download builds for a different system.",
			osTypeSelect),
	)
	networkBody := container.NewBorder(nil, nil, nil, nil, container.NewVScroll(networkContent))

	tabs := newDialogTabs([]dialogTab{
		{"Files & storage", theme.FolderIcon(), filesBody},
		{"Launching", theme.MediaPlayIcon(), launchingBody},
		{"Appearance", theme.ColorPaletteIcon(), um.buildAppearanceTab()},
		{"Network & system", theme.ComputerIcon(), networkBody},
	}, onEscape)

	var settingsDialog *widget.PopUp
	var refreshDirty func() // assigned once the dialog exists; resetBtn captures it first

	// hideSettings clears the scoped Escape refs so a stale one can't misroute a
	// later Escape, and drops the pending path check, whose dialog is gone.
	hideSettings := func() {
		if docsCheckTimer != nil {
			docsCheckTimer.Stop()
		}
		docsCheckGuard.next()
		um.settingsOverlay = nil
		um.settingsOnEscape = nil
		settingsDialog.Hide()
	}

	saveSettings := func() {
		if strings.TrimSpace(parentDirEntry.Text) == "" || strings.TrimSpace(docsBasePathEntry.Text) == "" {
			return // backstop; the disabled button is the main guard
		}
		// A failed save reverts to this copy, including what sanitizeURLs rewrites in
		// place. The shared Profiles slice is safe, since this handler never writes it.
		prevConfig := *um.Config
		prevSubfolderPerClient := um.Config.SubfolderPerClient
		preVanilla, preNightly, preJgrpp := vanillaMirrorEntry.Text, nightlyMirrorEntry.Text, jgrppApiUrlEntry.Text

		um.Config.ParentDir = strings.TrimSpace(parentDirEntry.Text)
		um.Config.DocsBasePath = strings.TrimSpace(docsBasePathEntry.Text)
		um.Config.JgrppApiUrl = jgrppApiUrlEntry.Text
		um.Config.OSType = osTypeLabelToValue(osDetected, osTypeSelect.Selected)
		um.Config.AutoCloseOnStart = autoCloseCheck.Checked
		um.Config.AutoOpenLog = autoOpenLogCheck.Checked
		um.Config.Verbose = verboseCheck.Checked
		um.Config.SubfolderPerClient = subfolderCheck.Checked
		um.Config.VanillaMirror = vanillaMirrorEntry.Text
		um.Config.NightlyMirror = nightlyMirrorEntry.Text

		if sel := defaultClientSelect.Selected; sel != "" {
			if mapped, ok := defaultClientMap[sel]; ok {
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

		if um.Config.SubfolderPerClient != prevSubfolderPerClient {
			um.showInfo(
				"Install location changed",
				"RunTTD now looks for clients in the new location and may download them again. It leaves existing downloads where they are, so move or delete them yourself if you no longer need them.",
			)
		}

		// SaveConfig's sanitizeURLs resets invalid URLs and reports nothing, so tell the user.
		reset := mirrorResetDiff([]mirrorField{
			{"Vanilla releases CDN base URL", preVanilla, um.Config.VanillaMirror},
			{"Vanilla nightly CDN base URL", preNightly, um.Config.NightlyMirror},
			{"JGRPP GitHub API URL", preJgrpp, um.Config.JgrppApiUrl},
		})
		if len(reset) > 0 {
			vanillaMirrorEntry.SetText(um.Config.VanillaMirror)
			nightlyMirrorEntry.SetText(um.Config.NightlyMirror)
			jgrppApiUrlEntry.SetText(um.Config.JgrppApiUrl)
			um.showInfo("Download sources reset",
				"RunTTD restored these to their official defaults because they weren't valid https URLs:\n  - "+strings.Join(reset, "\n  - "))
		}
	}
	commitSave = saveSettings
	saveBtn := newDialogButton("Save settings", saveSettings, onEscape)

	statusLabel := widget.NewLabel("")
	statusLabel.Wrapping = fyne.TextWrapWord
	statusLabel.Importance = widget.LowImportance

	// updateState gates Save; Fyne validates only Entry, so wire new required fields in here.
	updateState := func(string) {
		switch {
		case strings.TrimSpace(parentDirEntry.Text) == "":
			statusLabel.SetText("Enter a parent folder to continue.")
			saveBtn.Disable()
		case strings.TrimSpace(docsBasePathEntry.Text) == "":
			statusLabel.SetText("Enter a documents folder to continue.")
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
		um.newConfirmDialog("Discard changes?", "Discard", "Keep editing",
			"You have unsaved changes. Theme and accent changes stay, because they apply immediately.",
			func(discard bool) {
				if discard {
					hideSettings()
				}
			}).Show()
	}
	cancelBtn := newDialogButton("Cancel", cancelOrConfirm, onEscape)

	// Reset fills the widgets with defaults that save only on Save; theme and
	// accent save at once through applyAppearance.
	resetBtn := newDialogButton("Reset to defaults", func() {
		um.newConfirmDialog("Reset to defaults?", "Reset", "Cancel",
			"Reset all settings to their defaults? Your profiles are not affected.",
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
				updateState("")
				refreshDirty()
			}).Show()
	}, onEscape)
	resetBtn.Importance = widget.LowImportance // its confirm carries the warning; a filled button would outrank Save

	// statusLabel sits below the tabs so the blocking hint shows on every tab.
	content := container.NewBorder(nil, statusLabel, nil, nil, tabs)
	settingsDialog = NewModalDialog(um.Window.Canvas(), "Global settings", content, resetBtn, cancelBtn, saveBtn)
	// ModalPopUp isn't resizable; the Border-centred scrolls hold this size.
	settingsDialog.Resize(fyne.NewSize(760, 560))

	um.settingsOverlay = settingsDialog
	um.settingsOnEscape = cancelOrConfirm

	titleLabel := findTitleLabel(settingsDialog.Content, "Global settings")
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
				titleLabel.SetText("Global settings *")
			} else {
				titleLabel.SetText("Global settings")
			}
		}
	}

	parentDirEntry.OnChanged = func(s string) { updateState(s); refreshDirty() }
	docsBasePathEntry.OnChanged = func(s string) { updateDocsValidation(s); updateState(s); refreshDirty() }
	dirtyOnChanged := func(string) { refreshDirty() }
	subfolderCheck.OnChanged = func(bool) { refreshDirty() }
	autoCloseCheck.OnChanged = func(bool) { refreshDirty() }
	autoOpenLogCheck.OnChanged = func(bool) { refreshDirty() }
	verboseCheck.OnChanged = func(bool) { refreshDirty() }
	defaultClientSelect.OnChanged = dirtyOnChanged
	autoLaunchSelect.OnChanged = dirtyOnChanged
	osTypeSelect.OnChanged = dirtyOnChanged
	vanillaMirrorEntry.OnChanged = dirtyOnChanged
	nightlyMirrorEntry.OnChanged = dirtyOnChanged
	jgrppApiUrlEntry.OnChanged = dirtyOnChanged
	updateState("")
	refreshDirty()

	settingsDialog.Show()
	um.Window.Canvas().Focus(parentDirEntry)
}
