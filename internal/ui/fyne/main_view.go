package fyne

import (
	"image/color"
	"strconv"
	"strings"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/driver/desktop"
	"fyne.io/fyne/v2/layout"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"

	apppkg "runttd/internal/app"
	"runttd/internal/messages"
	"runttd/internal/platform"
)

// mainView holds one profile view's state and widgets.
type mainView struct {
	um      *UIManager
	content fyne.CanvasObject

	// selectedIdx is the real Config.Profiles index of the selection, or -1.
	selectedIdx int
	// visibleIdx maps a displayed row to its real Config.Profiles index.
	// Quick-launch uses the real index, so filtering only changes the display.
	visibleIdx []int
	filterText string

	// Launch-band state.
	launchInProgress bool
	launchGen        int // bumped per launch so a stale success auto-hide does nothing

	lastDelete time.Time // the last Delete press or tap, for deleteRepeatGap

	detailsContainer *fyne.Container
	profileList      *profileList
	launchPhase      *widget.Label
	launchBar        *widget.ProgressBar
	launchSpin       *widget.ProgressBarInfinite
	launchLogsBtn    *viewButton
	cancelBtn        *viewButton
	launchBand       *ThemedBox
	runBtn           *viewButton
	editBtn          *viewButton
	duplicateBtn     *viewButton
	deleteBtn        *viewButton
	seeLogsBtn       *viewButton
	searchEntry      *searchEntry
	noResults        *fyne.Container
	firstRun         *fyne.Container
	undoBand         *ThemedBox
	undoLabel        *widget.Label
	detailsFor       int // the profile index the details pane shows, or -1
	statusMark       *statusDot
	statusText       *widget.Label
	startupBtn       *viewButton
}

// displayPos returns the filtered row position of a real index, or -1 if hidden.
func (mv *mainView) displayPos(real int) int {
	for d, r := range mv.visibleIdx {
		if r == real {
			return d
		}
	}
	return -1
}

// selectionSurvivesFilter reports whether the selection is still visible under the
// active filter, so typing a search doesn't clear a selection that still matches.
func (mv *mainView) selectionSurvivesFilter() bool {
	return mv.selectedIdx >= 0 && mv.displayPos(mv.selectedIdx) >= 0
}

// digitLaunchIndex maps a quick-launch key, '1'-'9' or '0' for the 10th, to a
// profile index. It returns -1 if no such profile exists or the search filter
// hides it, so a key never launches a profile the user can't see.
func (mv *mainView) digitLaunchIndex(digit byte) int {
	idx := int(digit - '1')
	if digit == '0' {
		idx = 9
	}
	if idx < 0 || idx >= len(mv.um.Config.Profiles) {
		return -1
	}
	if mv.displayPos(idx) < 0 {
		return -1
	}
	return idx
}

func (mv *mainView) recomputeVisible() {
	needle := strings.ToLower(strings.TrimSpace(mv.filterText))
	mv.visibleIdx = mv.visibleIdx[:0]
	for i, p := range mv.um.Config.Profiles {
		if needle == "" || strings.Contains(strings.ToLower(p.Name), needle) {
			mv.visibleIdx = append(mv.visibleIdx, i)
		}
	}
}

func (mv *mainView) selectProfile(idx int) {
	um := mv.um
	if idx < 0 || idx >= len(um.Config.Profiles) {
		mv.selectedIdx = -1
		um.SelectedProfileName = ""
		return
	}

	mv.selectedIdx = idx
	um.SelectedProfileName = um.Config.Profiles[mv.selectedIdx].Name
	mv.refreshDetails()
}

func (mv *mainView) handleRowTap(idx int) {
	um := mv.um
	now := time.Now()
	if idx == mv.selectedIdx && idx == um.LastListSelectID && now.Sub(um.LastListSelectAt) < 450*time.Millisecond {
		um.LastListSelectAt = time.Time{}
		mv.runSelected()
		return
	}

	um.LastListSelectID = idx
	um.LastListSelectAt = now
	if d := mv.displayPos(idx); d >= 0 {
		mv.profileList.Select(widget.ListItemID(d))
	} else {
		mv.profileList.UnselectAll()
	}
}

func (mv *mainView) runSelected() {
	mv.launchIndex(mv.selectedIdx)
}

// clearSearch drops the filter, then unfocuses the Entry so quick-launch keys work
// again. Fyne sends keys to the focused widget or the canvas, never both. Escape
// calls it from the Entry and, through viewEscape, from the rest of the view.
func (mv *mainView) clearSearch() {
	if mv.searchEntry.Text != "" {
		mv.searchEntry.SetText("") // triggers OnChanged, which resets the filter
	}
	mv.um.Window.Canvas().Unfocus()
}

func (mv *mainView) updateButtonStates() {
	if mv.selectedIdx >= 0 {
		if mv.launchInProgress {
			mv.runBtn.Disable() // stays disabled for the whole launch, whatever triggers this refresh
		} else {
			mv.runBtn.Enable()
		}
		mv.editBtn.Enable()
		mv.duplicateBtn.Enable()
		if len(mv.um.Config.Profiles) <= 1 {
			mv.deleteBtn.Disable() // the last profile can't be deleted
		} else {
			mv.deleteBtn.Enable()
		}
	} else {
		mv.runBtn.Disable()
		mv.editBtn.Disable()
		mv.duplicateBtn.Disable()
		mv.deleteBtn.Disable()
	}

	// seeLogsBtn stays enabled. Nothing re-enables it once the log is empty, so
	// disabling it would lock the user out of the log view.
}

func (mv *mainView) refreshDetails() {
	um := mv.um
	mv.updateButtonStates()

	// A rebuild detaches every widget in the pane, but the canvas keeps focus on the
	// old one, whose action would then fire for the previous profile.
	cv := um.Window.Canvas()
	if f, ok := cv.Focused().(fyne.CanvasObject); ok && containsObject(mv.detailsContainer, f) {
		defer cv.Unfocus()
	}
	mv.detailsContainer.Objects = nil
	mv.detailsFor = mv.selectedIdx

	if mv.selectedIdx < 0 || mv.selectedIdx >= len(um.Config.Profiles) {
		mv.detailsContainer.Add(mutedCenteredLabel(messages.Text("profiles.no_selection")))
		mv.statusMark, mv.statusText, mv.startupBtn = nil, nil, nil
		mv.refreshStatus()
		mv.detailsContainer.Refresh()
		return
	}

	profile := um.Config.Profiles[mv.selectedIdx]

	name := widget.NewRichText(&widget.TextSegment{
		Text: profile.Name,
		Style: widget.RichTextStyle{
			SizeName:  theme.SizeNameHeadingText,
			TextStyle: fyne.TextStyle{Bold: true},
			ColorName: theme.ColorNameForeground,
		},
	})
	// Unwrapped, its MinSize is its full width, and a vertical Scroll passes that
	// up, so a long name would widen the window past the screen.
	name.Wrapping = fyne.TextWrapWord
	shortcutBtn := um.newViewButton(messages.Text("shortcut.title"), func() {
		um.showShortcutDialog(profile)
	})
	shortcutBtn.Importance = widget.LowImportance

	// Low importance, because Run is the one accent action in this pane.
	isStartup := profile.Name == um.Config.AutoLaunchProfile && um.Config.AutoLaunchProfile != ""
	startupText := messages.Text("profiles.launch_on_startup")
	if isStartup {
		startupText = messages.Text("profiles.launches_on_startup")
	}
	mv.startupBtn = um.newViewIconButton(startupText, startupIcon(isStartup), func() {
		next := profile.Name
		if isStartup {
			next = ""
		}
		if um.setAutoLaunchProfile(next) {
			mv.refreshDetails() // the list marker is refreshed by the helper
		}
	})
	mv.startupBtn.Importance = widget.LowImportance
	mv.startupBtn.Alignment = widget.ButtonAlignLeading

	const targetMarker = "\x00"
	caption, target := profileIntent(profile, targetMarker)
	var intentSegs []widget.RichTextSegment
	for i, text := range strings.Split(caption, targetMarker) {
		if i > 0 {
			intentSegs = append(intentSegs, &widget.TextSegment{
				Text:  target,
				Style: widget.RichTextStyle{Inline: true, ColorName: theme.ColorNameForeground, TextStyle: fyne.TextStyle{Bold: true}},
			})
		}
		if text != "" {
			intentSegs = append(intentSegs, &widget.TextSegment{
				Text:  text,
				Style: widget.RichTextStyle{Inline: true, ColorName: theme.ColorNamePlaceHolder},
			})
		}
	}
	intent := widget.NewRichText(intentSegs...)
	intent.Wrapping = fyne.TextWrapWord

	mv.statusMark = newStatusDot()
	mv.statusText = widget.NewLabel("")
	mv.statusText.Wrapping = fyne.TextWrapWord
	markPad := container.New(layout.NewCustomPaddedLayout(0, 0, theme.InnerPadding(), 0), container.NewCenter(mv.statusMark))
	statusRow := container.NewBorder(nil, nil, markPad, nil, mv.statusText)

	header := container.NewVBox(
		name,
		intent,
		statusRow,
		container.NewHBox(mv.startupBtn, shortcutBtn),
	)
	mv.detailsContainer.Add(NewThemedBox(ColorNameDetailHeader, container.NewPadded(header)))
	mv.refreshStatus()

	// setupIssueFor reads the async cache, so this path does no disk I/O.
	if issue := um.setupIssueFor(profile); issue != "" {
		wl := widget.NewLabel(issue)
		wl.Importance = widget.WarningImportance
		mv.detailsContainer.Add(container.NewHBox(newSetupWarning(), wl))
	}

	launch := um.newSection()
	saveTarget := platform.ResolveProfileSavePath(um.Config.DocsBasePath, profile.SavePath)
	if profile.LaunchMode == "file" {
		um.addPathField(launch, messages.Text("profiles.save_file"), profile.SavePath, saveTarget, true)
	} else if profile.LaunchMode == "folder" {
		um.addPathField(launch, messages.Text("profiles.save_folder"), profile.SavePath, saveTarget, false)
		label, value := filterDisplay(profile.AutoLatestFilter)
		if profile.SaveSearchSubfolders {
			value = messages.Text("profile.filter_recursive", messages.Values{"Filter": value})
		}
		launch.addField(label, value, false)
	}
	if profile.LaunchMode == "multiplayer" || profile.ServerIpPort != "" {
		launch.addCopyField(messages.Text("profile.server"), profile.ServerIpPort)
		launch.addField(messages.Text("profile.company_number"), profile.ServerCompanyNumber, false)
		launch.addReveal(messages.Text("profile.server_password"), profile.ServerPassword)
		effClient := apppkg.EffectiveClient(profile.Client, um.Config.DefaultClient)
		if apppkg.ClientSupportsCompanyPassword(effClient) {
			launch.addReveal(messages.Text("profile.company_password"), profile.ServerCompanyPassword)
		}
	}
	launch.emit(messages.Text("profile.launch"), mv.detailsContainer)

	client := um.newSection()
	effective := apppkg.EffectiveClient(profile.Client, um.Config.DefaultClient)
	client.addField(messages.Text("profile.client"), clientDisplayName(effective), false)
	if effective == "custom" {
		folder := strings.TrimSpace(profile.CustomExecutablePath)
		um.addPathField(client, messages.Text("profile.executable_folder"), folder, folder, false)
	} else {
		client.addField(messages.Text("profile.version"), displayVersion(effective, profile.Version), false)
	}
	client.emit(messages.Text("profile.client"), mv.detailsContainer)

	adv := um.newSection()
	if profile.NoConfigSave {
		adv.addField(messages.Text("profiles.no_config_save"), messages.Text("profiles.enabled"), false)
	}
	adv.addField(messages.Text("profiles.newgrf_loading"), newGRFDesc(profile.NewGRFScanMode), false)
	configTarget := platform.ResolveProfileConfigOverride(um.Config.DocsBasePath, profile.ConfigFilePath)
	um.addPathField(adv, messages.Text("profiles.config"), profile.ConfigFilePath, configTarget, true)
	if profile.ExtraArgsDisabled {
		adv.addMutedLongField(messages.Text("profiles.arguments_disabled"), profile.ExtraArgs, true)
	} else {
		adv.addLongField(messages.Text("profiles.arguments"), profile.ExtraArgs, true)
	}
	adv.emit(messages.Text("profile.advanced"), mv.detailsContainer)

	mv.detailsContainer.Refresh()
}

// refreshStatus relabels Run and the header status line from the status caches.
// It runs on every async status result, so it must stay cheap and I/O-free.
func (mv *mainView) refreshStatus() {
	um := mv.um
	if mv.selectedIdx < 0 || mv.selectedIdx >= len(um.Config.Profiles) {
		mv.runBtn.SetText(messages.Text("action.run"))
		return
	}
	profile := um.Config.Profiles[mv.selectedIdx]
	st := um.resolveProfileStatus(profile)
	mv.runBtn.SetText(runLabel(profile, st))
	if mv.statusMark != nil {
		mv.statusMark.SetState(st.state)
		mv.statusText.SetText(statusSentence(profile, st))
	}
}

// applyReorder moves the profile at from to the drag destination to, saves the
// config, and keeps the same profile selected. A failed save keeps the old order.
func (mv *mainView) applyReorder(from, to int) {
	um := mv.um
	if from == to {
		return
	}
	before := um.Config.Profiles
	um.Config.Profiles = reorderProfiles(before, from, to)
	if !um.saveConfigOrWarn() {
		um.Config.Profiles = before
		mv.profileList.Refresh() // a drag has already moved the row on screen
		return
	}

	// Re-resolve by name, since a drag across the selection shifts its index.
	mv.selectedIdx = indexOfProfileByName(um.Config.Profiles, um.SelectedProfileName)
	mv.recomputeVisible()
	mv.profileList.Refresh()
	if d := mv.displayPos(mv.selectedIdx); d >= 0 {
		mv.profileList.Select(widget.ListItemID(d))
	} else {
		mv.profileList.UnselectAll()
	}
	mv.refreshDetails()
}

// moveSelected is the keyboard form of drag-to-reorder. Like dragging, it does
// nothing while a search filter is active.
func (mv *mainView) moveSelected(delta int) {
	from := mv.selectedIdx
	if from < 0 || strings.TrimSpace(mv.filterText) != "" {
		return
	}
	to := from + delta
	if to < 0 || to >= len(mv.um.Config.Profiles) {
		return
	}
	if delta > 0 {
		to++ // reorderProfiles inserts before the destination row
	}
	mv.applyReorder(from, to)
}

// stepSelection moves the selection up or down the visible rows.
func (mv *mainView) stepSelection(delta int) {
	if len(mv.visibleIdx) == 0 {
		return
	}
	d := mv.displayPos(mv.selectedIdx)
	switch {
	case d < 0 && delta > 0:
		d = 0
	case d < 0:
		d = len(mv.visibleIdx) - 1
	default:
		d = min(max(d+delta, 0), len(mv.visibleIdx)-1)
	}
	mv.profileList.Select(widget.ListItemID(d))
}

// newEmptyState centres placeholder widgets in the list panel with spacers, not
// NewCenter. A wrapping label's MinSize is only its padding, so a MinSize-based
// layout would wrap the message one character wide.
func newEmptyState(objects ...fyne.CanvasObject) *fyne.Container {
	return container.NewVBox(
		layout.NewSpacer(),
		container.NewPadded(container.NewVBox(objects...)),
		layout.NewSpacer(),
	)
}

func (mv *mainView) updateEmptyState() {
	switch {
	case len(mv.um.Config.Profiles) == 0:
		mv.firstRun.Show()
		mv.noResults.Hide()
		mv.searchEntry.Hide()
	case len(mv.visibleIdx) == 0 && strings.TrimSpace(mv.filterText) != "":
		mv.noResults.Show()
		mv.firstRun.Hide()
		mv.searchEntry.Show()
	default:
		mv.firstRun.Hide()
		mv.noResults.Hide()
		mv.searchEntry.Show()
	}
}

// duplicateSelected copies the selected profile and selects the copy.
func (mv *mainView) duplicateSelected() {
	um := mv.um
	if mv.selectedIdx < 0 {
		um.showError(messages.Text("profiles.select_a_profile_to_duplicate"))
		return
	}
	dup := um.Config.Profiles[mv.selectedIdx]
	dup.Name = uniqueProfileName(um.Config.Profiles, dup.Name)
	before := um.Config.Profiles
	um.Config.Profiles = append(before, dup)
	if !um.saveConfigOrWarn() {
		um.Config.Profiles = before
		return
	}

	mv.selectedIdx = len(um.Config.Profiles) - 1
	um.SelectedProfileName = um.Config.Profiles[mv.selectedIdx].Name
	mv.recomputeVisible()
	mv.profileList.Refresh()
	if d := mv.displayPos(mv.selectedIdx); d >= 0 {
		mv.profileList.Select(widget.ListItemID(d))
	} else {
		mv.profileList.UnselectAll()
	}
	mv.refreshDetails()
	mv.updateEmptyState()
}

// startupMarkerSVG and setupWarningSVG are drawn SVGs because Windows renders
// "▶" and "⚠" labels with the emoji font.
var startupMarkerSVG = fyne.NewStaticResource("startup-marker.svg",
	[]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 10 10"><path d="M1 0 L9 5 L1 10 Z"/></svg>`))

// setupWarningSVG cuts the exclamation mark out by winding against the triangle,
// because theme recolouring repaints every fill and would flood a separate mark.
var setupWarningSVG = fyne.NewStaticResource("setup-warning.svg",
	[]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 10 10"><path d="M5 0 L10 10 L0 10 Z M4.35 3.4 L4.35 6.7 L5.65 6.7 L5.65 3.4 Z M4.35 7.8 L4.35 9.1 L5.65 9.1 L5.65 7.8 Z"/></svg>`))

// markerIcon sizes a themed icon to the status mark, since widget.Icon's own
// minimum is the much larger inline icon size.
func markerIcon(res fyne.Resource) fyne.CanvasObject {
	return container.NewCenter(container.NewGridWrap(fyne.NewSize(dotDiameter, dotDiameter), widget.NewIcon(res)))
}

// newStartupMarker returns the accent-coloured flag shown on the auto-launch profile's row.
func newStartupMarker() fyne.CanvasObject {
	return markerIcon(theme.NewPrimaryThemedResource(startupMarkerSVG))
}

// newSetupWarning returns the warning flag for rows whose launch would miss the
// profile's configured intent, as app.ProfileSetupIssue reports it.
func newSetupWarning() fyne.CanvasObject {
	return markerIcon(theme.NewWarningThemedResource(setupWarningSVG))
}

// buildProfileList creates the profile list and wires its row and drag callbacks.
func (mv *mainView) buildProfileList() {
	um := mv.um
	mv.profileList = &profileList{onKey: um.routeViewKey, onStep: mv.stepSelection, onActivate: func() {
		if mv.selectedIdx >= 0 {
			mv.runSelected()
		}
	}}
	mv.profileList.Length = func() int { return len(mv.visibleIdx) }
	mv.profileList.CreateItem = func() fyne.CanvasObject {
		btn := newRightClickButton(nil, nil)
		btn.onKey = func(ev *fyne.KeyEvent) {
			um.routeViewKey(ev)
			if ev.Name == fyne.KeyUp || ev.Name == fyne.KeyDown {
				// The list's highlight follows the selection; this button's would not.
				um.Window.Canvas().Focus(mv.profileList)
			}
		}

		badge := widget.NewLabel("")
		badge.TextStyle = fyne.TextStyle{Monospace: true}
		badge.Importance = widget.LowImportance

		nameLabel := widget.NewLabel("")
		nameLabel.TextStyle = fyne.TextStyle{Bold: true}
		nameLabel.Truncation = fyne.TextTruncateEllipsis

		versionLabel := widget.NewLabel("")
		versionLabel.Importance = widget.LowImportance
		versionLabel.SizeName = theme.SizeNameCaptionText
		versionLabel.Truncation = fyne.TextTruncateEllipsis

		pad := theme.Padding()
		text := container.New(layout.NewCustomPaddedVBoxLayout(-pad/2), nameLabel, versionLabel)
		warn := container.New(layout.NewCustomPaddedLayout(0, 0, 0, pad/2), newSetupWarning())
		warn.Hide() // shown only on rows with a setup issue
		marker := container.New(layout.NewCustomPaddedLayout(0, 0, 0, pad/2), newStartupMarker())
		marker.Hide() // shown only on the startup row
		dot := newStatusDot()
		dotWrap := container.New(layout.NewCustomPaddedLayout(0, 0, 0, pad), dot)
		right := container.NewHBox(warn, marker, dotWrap)
		row := container.NewBorder(nil, nil, badge, right, text)
		return container.NewStack(btn, container.New(layout.NewCustomPaddedLayout(0, 0, pad, pad), row))
	}
	mv.profileList.UpdateItem = func(i widget.ListItemID, o fyne.CanvasObject) {
		stack := o.(*fyne.Container)
		btn := stack.Objects[0].(*rightClickButton)
		padding := stack.Objects[1].(*fyne.Container)
		row := padding.Objects[0].(*fyne.Container)
		text := row.Objects[0].(*fyne.Container)
		badge := row.Objects[1].(*widget.Label)
		right := row.Objects[2].(*fyne.Container) // the HBox
		warn := right.Objects[0].(*fyne.Container)
		marker := right.Objects[1].(*fyne.Container)
		dot := right.Objects[2].(*fyne.Container).Objects[0].(*statusDot) // the dot inside dotWrap
		nameLabel := text.Objects[0].(*widget.Label)
		versionLabel := text.Objects[1].(*widget.Label)

		if int(i) < len(mv.visibleIdx) {
			real := mv.visibleIdx[i]
			profile := um.Config.Profiles[real]
			st := um.resolveProfileStatus(profile)
			if real < 10 {
				badge.SetText(strconv.Itoa((real + 1) % 10))
			} else {
				badge.SetText(" ")
			}
			nameLabel.SetText(profile.Name)
			versionLabel.SetText(rowCaption(profile, st, um.Config.DefaultClient))
			dot.SetState(st.state)
			if um.setupIssueFor(profile) != "" {
				warn.Show()
			} else {
				warn.Hide()
			}
			if profile.Name == um.Config.AutoLaunchProfile && um.Config.AutoLaunchProfile != "" {
				marker.Show()
			} else {
				marker.Hide()
			}
			row.Refresh() // a recycled row keeps its old layout, but the markers change its right-hand width
			idx := real
			btn.OnTapped = func() {
				mv.handleRowTap(idx)
			}
			btn.onSecondaryTapped = func() {
				um.showProfileEditor(idx, false)
			}
			btn.onLaunch = func() {
				if d := mv.displayPos(idx); d >= 0 {
					mv.profileList.Select(widget.ListItemID(d))
				}
				mv.launchIndex(idx)
			}
			btn.onSelect = func() {
				if d := mv.displayPos(idx); d >= 0 {
					mv.profileList.Select(widget.ListItemID(d))
				}
			}
		}
	}
	mv.profileList.ExtendBaseWidget(mv.profileList)

	mv.profileList.EnableDragging = true
	mv.profileList.OnDragEnd = func(draggedFrom, draggedTo widget.ListItemID) {
		mv.applyReorder(int(draggedFrom), int(draggedTo))
	}
	mv.profileList.OnSelected = func(id widget.ListItemID) {
		if int(id) >= len(mv.visibleIdx) {
			return
		}
		mv.profileList.moveFocusRow(id)
		// A search re-selects a surviving row on every keystroke; skip the rebuild
		// when the pane already shows it.
		if real := mv.visibleIdx[id]; real != mv.selectedIdx || mv.detailsFor != real {
			mv.selectProfile(real)
		}
	}
	mv.profileList.OnUnselected = func(_ widget.ListItemID) {
		mv.selectProfile(-1)
		mv.refreshDetails()
	}
	um.profileListRefresh = func() {
		mv.profileList.Refresh()
		mv.refreshStatus() // async status results arrive here, and Run's label depends on them
	}
	um.detailsRefresh = func() { mv.refreshDetails() }
}

func (um *UIManager) makeMainView() fyne.CanvasObject {
	mv := &mainView{
		um:               um,
		selectedIdx:      indexOfProfileByName(um.Config.Profiles, um.SelectedProfileName),
		detailsFor:       -1,
		detailsContainer: container.NewVBox(),
	}

	mv.visibleIdx = make([]int, len(um.Config.Profiles))
	for i := range mv.visibleIdx {
		mv.visibleIdx[i] = i
	}

	selectionHint := widget.NewLabel(messages.Text("profiles.keyboard_hint"))
	selectionHint.Importance = widget.LowImportance
	selectionHint.Alignment = fyne.TextAlignCenter
	selectionHint.Wrapping = fyne.TextWrapWord

	// The launch band shows background launch progress. It stays hidden until a launch
	// runs and keeps the View logs row's height, so it never resizes between phases.
	mv.launchPhase = widget.NewLabel("")
	mv.launchPhase.Wrapping = fyne.TextWrapWord
	mv.launchBar = widget.NewProgressBar()
	mv.launchSpin = widget.NewProgressBarInfinite()
	// -1 shows the logs; a profile index would launch that profile again.
	mv.launchLogsBtn = um.newViewButton(messages.Text("profiles.view_logs"), func() { um.showLogView(-1) })
	mv.launchLogsBtn.Importance = widget.LowImportance
	mv.cancelBtn = um.newViewButton(messages.Text("action.cancel"), func() {
		if um.mainView == mv && mv.cancelBtn.Visible() {
			um.cancelLaunch()
		}
	})
	mv.cancelBtn.Importance = widget.DangerImportance
	mv.cancelBtn.Hide()

	launchBars := container.NewStack(mv.launchSpin, mv.launchBar)
	// Border puts Cancel beside the bar; a Stack layer would draw it over the bar.
	// Border gives a hidden Right widget no space, so the bar fills the row once Cancel hides.
	barsWithCancel := container.NewBorder(nil, nil, nil, mv.cancelBtn, launchBars)
	barsCentered := container.NewVBox(layout.NewSpacer(), barsWithCancel, layout.NewSpacer())
	logsRow := container.NewHBox(layout.NewSpacer(), mv.launchLogsBtn)
	rowPin := canvas.NewRectangle(color.Transparent)
	rowPin.SetMinSize(fyne.NewSize(1, mv.launchLogsBtn.MinSize().Height))
	launchSecondRow := container.NewStack(rowPin, barsCentered, logsRow)
	mv.launchBand = NewThemedBox(ColorNameDetailHeader, container.NewPadded(container.NewVBox(
		mv.launchPhase,
		launchSecondRow,
	)))
	mv.launchBand.Hide()

	mv.recomputeVisible()
	mv.buildProfileList()

	newBtn := um.newViewIconButton(messages.Text("profiles.new"), theme.ContentAddIcon(), func() {
		um.showProfileEditor(-1, true)
	})
	newBtn.Importance = widget.HighImportance

	mv.editBtn = um.newViewButton(messages.Text("action.edit"), func() {
		if mv.selectedIdx >= 0 {
			um.showProfileEditor(mv.selectedIdx, false)
		} else {
			um.showError(messages.Text("profiles.select_a_profile_to_edit"))
		}
	})
	mv.duplicateBtn = um.newViewButton(messages.Text("action.duplicate"), mv.duplicateSelected)
	mv.deleteBtn = um.newViewButton(messages.Text("action.delete"), mv.deleteSelected)

	mv.runBtn = um.newViewButton(messages.Text("action.run"), mv.runSelected)
	mv.runBtn.Importance = widget.HighImportance

	mv.seeLogsBtn = um.newViewIconButton(messages.Text("profiles.logs"), theme.DocumentIcon(), func() {
		um.showLogView(-1)
	})
	mv.seeLogsBtn.Importance = widget.LowImportance

	manageInstallsBtn := um.newViewIconButton(messages.Text("profiles.installs"), theme.StorageIcon(), func() {
		um.showLibraryView()
	})
	manageInstallsBtn.Importance = widget.LowImportance

	settingsBtn := um.newViewIconButton(messages.Text("settings.title"), theme.SettingsIcon(), func() {
		um.showSettingsView()
	})
	settingsBtn.Importance = widget.LowImportance

	actionsContent := container.NewVBox(
		mv.runBtn,
		container.NewGridWithColumns(3, mv.editBtn, mv.duplicateBtn, mv.deleteBtn),
	)

	mv.searchEntry = newSearchEntry()
	mv.searchEntry.SetPlaceHolder(messages.Text("profiles.search_profiles"))

	title := widget.NewRichText(&widget.TextSegment{
		Text: messages.Text("profiles.title"),
		Style: widget.RichTextStyle{
			SizeName:  theme.SizeNameSubHeadingText,
			TextStyle: fyne.TextStyle{Bold: true},
			ColorName: theme.ColorNameForeground,
		},
	})
	headerRow := container.NewBorder(nil, nil, title, newBtn)
	headerBand := NewThemedBox(ColorNameDetailHeader, container.NewPadded(headerRow))

	mv.noResults = newEmptyState(
		centeredLabel(messages.Text("profiles.no_profiles_match_your_search")),
		mutedCenteredLabel(messages.Text("profiles.press_esc_to_clear")),
	)
	mv.noResults.Hide()

	firstRunBtn := um.newViewIconButton(messages.Text("profile.new"), theme.ContentAddIcon(), func() {
		um.showProfileEditor(-1, true)
	})
	firstRunBtn.Importance = widget.HighImportance
	mv.firstRun = newEmptyState(
		centeredLabel(messages.Text("profiles.no_profiles_yet")),
		mutedCenteredLabel(messages.Text("profiles.get_started")),
		container.NewCenter(firstRunBtn),
	)
	mv.firstRun.Hide()

	// Undo is an in-panel band, not a toast, because an overlay would take the click meant for Undo.
	mv.undoLabel = widget.NewLabel("")
	mv.undoLabel.Wrapping = fyne.TextWrapWord
	undoBtn := um.newViewButton(messages.Text("profiles.undo"), mv.undoDelete)
	undoBtn.Importance = widget.HighImportance
	mv.undoBand = NewThemedBox(ColorNameDetailHeader, container.NewPadded(
		container.NewBorder(nil, nil, nil, undoBtn, mv.undoLabel),
	))
	mv.refreshUndoBanner()

	mv.searchEntry.OnChanged = func(s string) {
		mv.filterText = s
		mv.recomputeVisible()
		// Reordering a filtered subset is ambiguous, so drag works only with no filter.
		mv.profileList.EnableDragging = strings.TrimSpace(s) == ""
		mv.profileList.Refresh()
		if mv.selectionSurvivesFilter() {
			// Keep a still-visible selection rather than clearing it on every keystroke.
			mv.profileList.Select(widget.ListItemID(mv.displayPos(mv.selectedIdx)))
		} else {
			mv.profileList.UnselectAll()
			mv.selectProfile(-1)
			mv.refreshDetails()
		}
		mv.updateEmptyState()
	}
	// clearSearch unfocuses the Entry so quick-launch keys reach the canvas again.
	mv.searchEntry.onEscape = mv.clearSearch
	mv.searchEntry.onStep = mv.stepSelection
	// The hint under the list promises Enter runs the selection, so it must work while filtering too.
	mv.searchEntry.onEnter = func() {
		if mv.selectionSurvivesFilter() {
			mv.runSelected()
		}
	}
	mv.updateEmptyState()

	footer := container.NewVBox(
		widget.NewSeparator(),
		container.NewPadded(container.NewGridWithColumns(3, mv.seeLogsBtn, manageInstallsBtn, settingsBtn)),
	)

	listArea := container.NewStack(mv.profileList, mv.noResults, mv.firstRun)
	top := container.NewVBox(headerBand, container.NewPadded(mv.searchEntry))
	leftPanelObj := container.NewBorder(top, container.NewVBox(mv.undoBand, footer), nil, nil, listArea)
	leftPanel := NewThemedBox(ColorNameSidebar, leftPanelObj)

	detailsContent := container.NewVScroll(container.NewPadded(mv.detailsContainer))

	rightPanelObj := container.NewBorder(
		nil,
		container.NewVBox(widget.NewSeparator(), mv.launchBand, actionsContent, container.NewPadded(selectionHint)),
		nil,
		nil,
		detailsContent,
	)
	rightPanel := NewThemedBox(ColorNameContent, rightPanelObj)

	if mv.selectedIdx >= 0 && mv.selectedIdx < len(um.Config.Profiles) {
		if d := mv.displayPos(mv.selectedIdx); d >= 0 {
			mv.profileList.Select(widget.ListItemID(d))
		}
	}
	// A launch outlives the view that started it, so the newest view renders and
	// settles it. Assign it only after the widgets it touches exist.
	um.mainView = mv
	um.viewEscape = mv.clearSearch
	um.viewScroll = nil
	if um.launchInProgress {
		mv.adoptLaunch()
	} else if outcome := um.unseenLaunch; outcome != nil {
		um.unseenLaunch = nil
		mv.finishLaunch(*outcome)
	}
	mv.updateButtonStates()
	mv.refreshDetails()

	split := container.NewHSplit(leftPanel, rightPanel)
	split.Offset = 0.35

	headerLabel := widget.NewLabel(messages.Text("product.runttd"))
	headerLabel.TextStyle = fyne.TextStyle{Bold: true}
	titleBox := container.NewHBox(headerLabel, mutedLabel(versionCaption(um.Version)))
	var themeToggleBtn *viewButton
	themeToggleBtn = um.newViewIconButton("", theme.ColorPaletteIcon(), func() {
		pos := fyne.CurrentApp().Driver().AbsolutePositionForObject(themeToggleBtn)
		pos.Y += themeToggleBtn.Size().Height
		um.showThemeCustomizer(pos)
	})

	themeToggleBtn.Importance = widget.LowImportance

	var helpBtn *viewButton
	showHelp := func() {
		pos := fyne.CurrentApp().Driver().AbsolutePositionForObject(helpBtn)
		pos.Y += helpBtn.Size().Height
		um.showHelp(pos)
	}
	helpBtn = um.newViewIconButton("", theme.HelpIcon(), showHelp)
	helpBtn.Importance = widget.LowImportance

	headerRight := container.NewHBox(helpBtn, themeToggleBtn)
	headerContent := container.NewBorder(nil, nil, nil, headerRight, titleBox)
	header := NewThemedBox(ColorNameHeader, container.NewPadded(headerContent))

	um.startUpdateCheck(headerRight)

	mainContent := container.NewBorder(header, nil, nil, nil, split)
	mv.content = mainContent
	handleKey := func(event *fyne.KeyEvent) {
		if event.Name == fyne.KeyEscape {
			if action := um.escapeAction(); action != nil {
				action()
			}
			return
		}

		// Fyne's confirm dialogs build plain buttons that ignore Enter and take no
		// focus, so this handler answers the default action.
		if event.Name == fyne.KeyReturn || event.Name == fyne.KeyEnter {
			if action := um.enterAction(); action != nil {
				action()
				return
			}
		}

		// The library view's F5 runs before the mainContent guard. Bare keys never
		// reach Canvas.AddShortcut, so F5 and Delete live in this handler.
		if event.Name == fyne.KeyF5 && um.libraryRescan != nil {
			um.runLibraryRescan()
			return
		}
		if um.viewScroll != nil && um.viewScroll(event) {
			return
		}

		if um.shownView() != mainContent || um.activeOverlay() != nil {
			return
		}

		if event.Name == fyne.KeyDelete {
			mv.deleteSelected()
			return
		}
		if event.Name == fyne.KeyF1 {
			showHelp()
			return
		}
		if event.Name == fyne.KeyF5 {
			um.recheckStatuses()
			return
		}

		if event.Name == fyne.KeyUp || event.Name == fyne.KeyDown {
			delta := 1
			if event.Name == fyne.KeyUp {
				delta = -1
			}
			mv.stepSelection(delta)
			return
		}

		if len(event.Name) == 1 && event.Name[0] >= '0' && event.Name[0] <= '9' {
			if idx := mv.digitLaunchIndex(event.Name[0]); idx >= 0 {
				mv.profileList.Select(widget.ListItemID(mv.displayPos(idx)))
				mv.launchIndex(idx)
				return
			}
		}

		if event.Name == fyne.KeyReturn || event.Name == fyne.KeyEnter {
			if mv.selectedIdx >= 0 {
				mv.runSelected()
			}
		}
	}
	um.Window.Canvas().SetOnTypedKey(handleKey)
	um.viewKeys = handleKey // a focused viewButton hands back what it did not use

	// Canvas.AddShortcut fires these combos while any non-Shortcutable widget has
	// focus. A focused Entry is Shortcutable and keeps them, which is expected.
	mainViewGuard := func() bool {
		return um.shownView() == mainContent && um.activeOverlay() == nil
	}
	um.Window.Canvas().AddShortcut(&desktop.CustomShortcut{KeyName: fyne.KeyN, Modifier: fyne.KeyModifierShortcutDefault}, func(fyne.Shortcut) {
		if mainViewGuard() {
			um.showProfileEditor(-1, true)
		}
	})
	um.Window.Canvas().AddShortcut(&desktop.CustomShortcut{KeyName: fyne.KeyF, Modifier: fyne.KeyModifierShortcutDefault}, func(fyne.Shortcut) {
		if mainViewGuard() {
			um.Window.Canvas().Focus(mv.searchEntry)
		}
	})
	um.Window.Canvas().AddShortcut(&desktop.CustomShortcut{KeyName: fyne.KeyD, Modifier: fyne.KeyModifierShortcutDefault}, func(fyne.Shortcut) {
		// Match the disabled Duplicate button so the shortcut can't reach an error dialog.
		if mainViewGuard() && mv.selectedIdx >= 0 {
			mv.duplicateSelected()
		}
	})
	um.Window.Canvas().AddShortcut(&desktop.CustomShortcut{KeyName: fyne.KeyComma, Modifier: fyne.KeyModifierShortcutDefault}, func(fyne.Shortcut) {
		if mainViewGuard() {
			um.showSettingsView()
		}
	})
	// Fyne makes a shortcut of any key held with Alt, so handleKey never sees these.
	for key, delta := range map[fyne.KeyName]int{fyne.KeyUp: -1, fyne.KeyDown: 1} {
		um.Window.Canvas().AddShortcut(&desktop.CustomShortcut{KeyName: key, Modifier: fyne.KeyModifierAlt}, func(fyne.Shortcut) {
			if mainViewGuard() {
				mv.moveSelected(delta)
			}
		})
	}
	// Fyne sends this combo as its own type, never as a CustomShortcut.
	um.Window.Canvas().AddShortcut(&fyne.ShortcutUndo{}, func(fyne.Shortcut) {
		if mainViewGuard() {
			mv.undoDelete()
		}
	})

	return mainContent
}

// runPendingLaunch starts the launch armed by the startup setting, --profile or
// Save & run, through the normal path with AutoOpenLog and the launch band. Call
// it once the profile view is on screen, since AutoOpenLog then replaces that view.
func (um *UIManager) runPendingLaunch() {
	if um.pendingLaunchIdx < 0 || um.mainView == nil {
		return
	}
	idx := um.pendingLaunchIdx
	um.pendingLaunchIdx = -1
	um.mainView.launchIndex(idx)
}
