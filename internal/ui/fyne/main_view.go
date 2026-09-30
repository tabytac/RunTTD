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
	"runttd/internal/domain"
)

// mainView owns one profile-view instance's state and widgets; a fresh one per makeMainView call keeps launch/selection/filter state isolated.
type mainView struct {
	um *UIManager

	// selectedIdx is the real Config.Profiles index of the selection, or -1.
	selectedIdx int
	// visibleIdx maps a displayed row to the real Config.Profiles index (identity
	// when unfiltered); quick-launch always uses the real index, so filtering is
	// visual. filterText is the current search needle.
	visibleIdx []int
	filterText string

	// Launch-band state.
	launchLogsIdx    int
	launchInProgress bool
	launchGen        int    // bumped per launch; guards the stale success auto-hide
	launchCancel     func() // cancels the in-flight launch's download context, if any

	// Undo-banner state. undoProfile is nil unless a restore is pending; only the
	// newest deletion is recoverable, so a second one supersedes any older offer.
	undoProfile *domain.Profile
	undoIdx     int
	undoGen     int // bumped per deletion; guards the stale banner auto-hide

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

// selectionSurvivesFilter reports whether the current selection is still visible
// under the active filter, so typing a search needle doesn't clear a selection
// that still matches.
func (mv *mainView) selectionSurvivesFilter() bool {
	return mv.selectedIdx >= 0 && mv.displayPos(mv.selectedIdx) >= 0
}

// digitLaunchIndex maps a quick-launch key ('1'-'9', '0' for the 10th) to a
// profile index, or -1 if there's no such profile or it's hidden by the
// active search filter (its badge digit isn't shown on any visible row, so
// launching it would silently start a profile the user can't currently see).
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
	mv.um.suppressAutoCloseOnce = false
	mv.launchIndex(mv.selectedIdx)
}

// clearSearch drops the filter and returns to the full list, then blurs so
// quick-launch (digits, Enter) works again immediately rather than staying dead
// until the user clicks elsewhere: Fyne routes keys to the focused widget OR the
// canvas, never both, so the search Entry keeping focus would swallow every
// later key. It answers Escape both from the Entry itself and, via viewEscape,
// from anywhere else on the profile view, which is what the empty state promises.
func (mv *mainView) clearSearch() {
	if mv.searchEntry.Text != "" {
		mv.searchEntry.SetText("") // triggers OnChanged, which resets the filter
	}
	mv.um.Window.Canvas().Unfocus()
}

func (mv *mainView) updateButtonStates() {
	if mv.selectedIdx >= 0 {
		if mv.launchInProgress {
			mv.runBtn.Disable() // stay disabled mid-launch no matter what else triggers this refresh
		} else {
			mv.runBtn.Enable()
		}
		mv.editBtn.Enable()
		mv.duplicateBtn.Enable()
		if len(mv.um.Config.Profiles) <= 1 {
			mv.deleteBtn.Disable() // the last profile can't be deleted; don't even let the click happen
		} else {
			mv.deleteBtn.Enable()
		}
	} else {
		mv.runBtn.Disable()
		mv.editBtn.Disable()
		mv.duplicateBtn.Disable()
		mv.deleteBtn.Disable()
	}

	// Always enabled: an empty log view is still a valid view (e.g. right after
	// Clear Logs), and disabling it there would lock the user out of ever
	// reopening it, since nothing else re-enables it once the log is empty.
}

func (mv *mainView) refreshDetails() {
	um := mv.um
	mv.updateButtonStates()

	// A rebuild (e.g. an arrow key changing the selection) detaches every widget in
	// the pane, but the canvas keeps focus on the old one, whose action would then
	// fire for the previous profile.
	cv := um.Window.Canvas()
	if f, ok := cv.Focused().(fyne.CanvasObject); ok && containsObject(mv.detailsContainer, f) {
		defer cv.Unfocus()
	}
	mv.detailsContainer.Objects = nil
	mv.detailsFor = mv.selectedIdx

	if mv.selectedIdx < 0 || mv.selectedIdx >= len(um.Config.Profiles) {
		mv.detailsContainer.Add(mutedCenteredLabel("Select a profile to view its details and launch."))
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
	// Unwrapped, this reports its full width as a minimum, and a vertical Scroll
	// passes that straight out: a long name would push the whole window past the
	// screen rather than being given two lines.
	name.Wrapping = fyne.TextWrapWord
	shortcutBtn := um.newViewButton("Create shortcut", func() {
		um.showShortcutDialog(profile)
	})
	shortcutBtn.Importance = widget.LowImportance

	// Low weight on purpose: Run is the one accent action in this pane.
	isStartup := profile.Name == um.Config.AutoLaunchProfile && um.Config.AutoLaunchProfile != ""
	startupText := "Launch on startup"
	if isStartup {
		startupText = "Launches on startup"
	}
	mv.startupBtn = um.newViewIconButton(startupText, startupIcon(isStartup), func() {
		if isStartup {
			um.setAutoLaunchProfile("")
		} else {
			um.setAutoLaunchProfile(profile.Name)
		}
		mv.refreshDetails() // the list marker is refreshed by the helper
	})
	mv.startupBtn.Importance = widget.LowImportance
	mv.startupBtn.Alignment = widget.ButtonAlignLeading

	verb, target := intentParts(profile)
	intentSegs := []widget.RichTextSegment{&widget.TextSegment{
		Text:  verb,
		Style: widget.RichTextStyle{Inline: true, ColorName: theme.ColorNamePlaceHolder},
	}}
	if target != "" {
		intentSegs = append(intentSegs, &widget.TextSegment{
			Text: "  " + target,
			Style: widget.RichTextStyle{
				Inline:    true,
				ColorName: theme.ColorNameForeground,
				TextStyle: fyne.TextStyle{Bold: true},
			},
		})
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

	// Echo of the row's warning, from the async cache (setupIssueFor); no disk I/O on this path.
	if issue := um.setupIssueFor(profile); issue != "" {
		wl := widget.NewLabel(issue)
		wl.Importance = widget.WarningImportance
		mv.detailsContainer.Add(container.NewHBox(newSetupWarning(), wl))
	}

	launch := um.newSection()
	if profile.LaunchMode == "file" {
		um.addPathField(launch, "Save File", profile.SavePath, true)
	} else if profile.LaunchMode == "folder" {
		um.addPathField(launch, "Save Folder", profile.SavePath, false)
		label, value := filterDisplay(profile.AutoLatestFilter)
		if profile.SaveSearchSubfolders {
			value += " (including subfolders)"
		}
		launch.addField(label, value, false)
	}
	if profile.LaunchMode == "multiplayer" || profile.ServerIpPort != "" {
		launch.addCopyField("Server", profile.ServerIpPort)
		launch.addField("Company Number", profile.ServerCompanyNumber, false)
		launch.addReveal("Server Password", profile.ServerPassword)
		effClient := apppkg.EffectiveClient(profile.Client, um.Config.DefaultClient)
		if apppkg.ClientSupportsCompanyPassword(effClient) {
			launch.addReveal("Company Password", profile.ServerCompanyPassword)
		}
	}
	launch.emit("Launch", mv.detailsContainer)

	client := um.newSection()
	effective := apppkg.EffectiveClient(profile.Client, um.Config.DefaultClient)
	client.addField("Client", clientDisplayName(effective), false)
	if effective == "custom" {
		um.addPathField(client, "Executable Folder", strings.TrimSpace(profile.CustomExecutablePath), false)
	} else {
		client.addField("Version", displayVersion(effective, profile.Version), false)
	}
	client.emit("Client", mv.detailsContainer)

	adv := um.newSection()
	if profile.NoConfigSave {
		adv.addField("No config save", "Enabled", false)
	}
	adv.addField("NewGRF Loading", newGRFDesc(profile.NewGRFScanMode), false)
	um.addPathField(adv, "Config", profile.ConfigFilePath, true)
	if profile.ExtraArgsDisabled {
		adv.addMutedLongField("Arguments (disabled)", profile.ExtraArgs, true)
	} else {
		adv.addLongField("Arguments", profile.ExtraArgs, true)
	}
	adv.emit("Advanced", mv.detailsContainer)

	mv.detailsContainer.Refresh()
}

// refreshStatus relabels Run and the header status line from the status caches.
// It runs on every async status result, so it must stay cheap and I/O-free.
func (mv *mainView) refreshStatus() {
	um := mv.um
	if mv.selectedIdx < 0 || mv.selectedIdx >= len(um.Config.Profiles) {
		mv.runBtn.SetText("Run")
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

// applyReorder moves the profile at from to the drag destination to (see
// reorderProfiles), persists, and keeps the same profile selected.
func (mv *mainView) applyReorder(from, to int) {
	um := mv.um
	if from == to {
		return
	}
	um.Config.Profiles = reorderProfiles(um.Config.Profiles, from, to)
	um.saveConfigOrWarn()

	// Re-resolve by name: the splice shifts mv.selectedIdx onto a different
	// profile whenever the drag crosses it, even if the dragged row wasn't the selection.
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

// moveSelected is drag-to-reorder for the keyboard (Alt+Up/Down). Like dragging,
// it is off while a search filter is active.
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

// newEmptyState stacks placeholder widgets down the middle of the list panel.
// Spacers rather than NewCenter: a word-wrapping label's MinSize is only its own
// padding, so a MinSize-based layout wraps the message one character wide.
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

// duplicateSelected copies the selected profile, selects the copy, and refreshes.
func (mv *mainView) duplicateSelected() {
	um := mv.um
	if mv.selectedIdx < 0 {
		um.showError("select a profile to duplicate")
		return
	}
	dup := um.Config.Profiles[mv.selectedIdx]
	dup.Name = uniqueProfileName(um.Config.Profiles, dup.Name)
	um.Config.Profiles = append(um.Config.Profiles, dup)
	um.saveConfigOrWarn()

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

// Drawn SVGs, not "▶"/"⚠" labels: Windows renders those glyphs via the emoji font.
var startupMarkerSVG = fyne.NewStaticResource("startup-marker.svg",
	[]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 10 10"><path d="M1 0 L9 5 L1 10 Z"/></svg>`))

// The exclamation mark is cut out by winding against the triangle, because theme
// recolouring repaints every fill and would flood a separately filled mark.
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

// newSetupWarning returns the warning flag shown on rows whose launch would
// silently miss the profile's configured intent (see app.ProfileSetupIssue).
func newSetupWarning() fyne.CanvasObject {
	return markerIcon(theme.NewWarningThemedResource(setupWarningSVG))
}

// buildProfileList creates the profile list widget and wires its row template,
// row binding, drag-reorder, and selection callbacks.
func (mv *mainView) buildProfileList() {
	um := mv.um
	mv.profileList = &profileList{onKey: um.routeViewKey, onActivate: func() {
		if mv.selectedIdx >= 0 {
			mv.runSelected()
		}
	}}
	mv.profileList.Length = func() int { return len(mv.visibleIdx) }
	mv.profileList.CreateItem = func() fyne.CanvasObject {
		btn := newRightClickButton(nil, nil)
		btn.onKey = um.routeViewKey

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
		dot := right.Objects[2].(*fyne.Container).Objects[0].(*statusDot) // dotWrap -> dot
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
			row.Refresh() // a recycled row keeps its old layout; the markers' visibility changes its right-hand width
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
				mv.um.suppressAutoCloseOnce = false // a manual launch must clear a stale startup-suppression flag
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
		// Typing a search re-selects a surviving row on every keystroke; the pane
		// already shows it, so skip the rebuild.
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
		mv.refreshStatus() // async status results land here, and Run's label depends on them
	}
	um.detailsRefresh = func() { mv.refreshDetails() }
}

// makeMainView creates the main profile selection view
func (um *UIManager) makeMainView() fyne.CanvasObject {
	mv := &mainView{
		um:               um,
		selectedIdx:      indexOfProfileByName(um.Config.Profiles, um.SelectedProfileName),
		launchLogsIdx:    -1,
		detailsFor:       -1,
		detailsContainer: container.NewVBox(),
	}

	mv.visibleIdx = make([]int, len(um.Config.Profiles))
	for i := range mv.visibleIdx {
		mv.visibleIdx[i] = i
	}

	selectionHint := widget.NewLabel("Press 1–9 (0 for 10th) to quick-launch · Enter or double-click to launch selected · Right-click to edit")
	selectionHint.Importance = widget.LowImportance
	selectionHint.Alignment = fyne.TextAlignCenter
	selectionHint.Wrapping = fyne.TextWrapWord

	// Launch status band: feedback for background launches (log auto-open off).
	// Hidden until a launch runs; kept a constant height (sized to the View Logs
	// row) so it never resizes as it moves through phases.
	mv.launchPhase = widget.NewLabel("")
	mv.launchPhase.Wrapping = fyne.TextWrapWord
	mv.launchBar = widget.NewProgressBar()
	mv.launchSpin = widget.NewProgressBarInfinite()
	mv.launchLogsBtn = um.newViewButton("View logs", func() {
		if mv.launchLogsIdx >= 0 {
			um.showLogView(mv.launchLogsIdx)
		}
	})
	mv.launchLogsBtn.Importance = widget.LowImportance
	mv.cancelBtn = um.newViewButton("Cancel", func() {
		if mv.launchCancel != nil {
			mv.launchCancel()
		}
	})
	mv.cancelBtn.Importance = widget.DangerImportance
	mv.cancelBtn.Hide()

	launchBars := container.NewStack(mv.launchSpin, mv.launchBar)
	// Cancel shares the bar's row via Border (bar takes the remaining space, Cancel
	// pins right) rather than another full-width Stack layer, which would draw the
	// button on top of the bar instead of beside it: Border skips a hidden Right
	// widget's space entirely, so the bar still spans the full row once Cancel hides.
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

	newBtn := um.newViewIconButton("New", theme.ContentAddIcon(), func() {
		um.showProfileEditor(-1, true)
	})
	newBtn.Importance = widget.HighImportance

	mv.editBtn = um.newViewButton("Edit", func() {
		if mv.selectedIdx >= 0 {
			um.showProfileEditor(mv.selectedIdx, false)
		} else {
			um.showError("select a profile to edit")
		}
	})
	mv.duplicateBtn = um.newViewButton("Duplicate", mv.duplicateSelected)
	mv.deleteBtn = um.newViewButton("Delete", mv.deleteSelected)

	mv.runBtn = um.newViewButton("Run", mv.runSelected)
	mv.runBtn.Importance = widget.HighImportance

	mv.seeLogsBtn = um.newViewIconButton("Logs", theme.DocumentIcon(), func() {
		um.showLogView(-1)
	})
	mv.seeLogsBtn.Importance = widget.LowImportance

	manageInstallsBtn := um.newViewIconButton("Installs", theme.StorageIcon(), func() {
		um.showLibraryView()
	})
	manageInstallsBtn.Importance = widget.LowImportance

	settingsBtn := um.newViewIconButton("Settings", theme.SettingsIcon(), func() {
		um.showSettingsView()
	})
	settingsBtn.Importance = widget.LowImportance

	actionsContent := container.NewVBox(
		mv.runBtn,
		container.NewGridWithColumns(3, mv.editBtn, mv.duplicateBtn, mv.deleteBtn),
	)

	mv.searchEntry = newSearchEntry()
	mv.searchEntry.SetPlaceHolder("Search profiles…")

	// Header band: title, live total count, and the primary New action.
	title := widget.NewRichText(&widget.TextSegment{
		Text: "Profiles",
		Style: widget.RichTextStyle{
			SizeName:  theme.SizeNameSubHeadingText,
			TextStyle: fyne.TextStyle{Bold: true},
			ColorName: theme.ColorNameForeground,
		},
	})
	headerRow := container.NewBorder(nil, nil, title, newBtn)
	headerBand := NewThemedBox(ColorNameDetailHeader, container.NewPadded(headerRow))

	mv.noResults = newEmptyState(
		centeredLabel("No profiles match your search."),
		mutedCenteredLabel("Press Esc to clear."),
	)
	mv.noResults.Hide()

	// First-run state (no profiles exist yet).
	firstRunBtn := um.newViewIconButton("New profile", theme.ContentAddIcon(), func() {
		um.showProfileEditor(-1, true)
	})
	firstRunBtn.Importance = widget.HighImportance
	mv.firstRun = newEmptyState(
		centeredLabel("No profiles yet."),
		mutedCenteredLabel("Create your first profile to get started."),
		container.NewCenter(firstRunBtn),
	)
	mv.firstRun.Hide()

	// Undo affordance: an in-panel band, not a toast, since an overlay would
	// swallow the click that has to reach Undo.
	mv.undoLabel = widget.NewLabel("")
	mv.undoLabel.Wrapping = fyne.TextWrapWord
	undoBtn := um.newViewButton("Undo", mv.undoDelete)
	undoBtn.Importance = widget.HighImportance
	mv.undoBand = NewThemedBox(ColorNameDetailHeader, container.NewPadded(
		container.NewBorder(nil, nil, nil, undoBtn, mv.undoLabel),
	))
	mv.undoBand.Hide()

	mv.searchEntry.OnChanged = func(s string) {
		mv.filterText = s
		mv.recomputeVisible()
		// Reordering a filtered subset is ambiguous; only allow drag with no filter.
		mv.profileList.EnableDragging = strings.TrimSpace(s) == ""
		mv.profileList.Refresh()
		if mv.selectionSurvivesFilter() {
			// Still visible under the new filter: keep it selected instead of clearing on every keystroke.
			mv.profileList.Select(widget.ListItemID(mv.displayPos(mv.selectedIdx)))
		} else {
			mv.profileList.UnselectAll()
			mv.selectProfile(-1)
			mv.refreshDetails()
		}
		mv.updateEmptyState()
	}
	// Esc clears the filter and returns to the full list, then blurs so quick-launch
	// (digits, Enter) works again immediately rather than staying dead until the user
	// clicks elsewhere: Fyne routes keys to the focused widget OR the canvas, never
	// both, so this Entry keeping focus would otherwise swallow every later key.
	mv.searchEntry.onEscape = mv.clearSearch
	// The hint under the list promises Enter launches the selection; typing a
	// filter should not be the one place that stops being true.
	mv.searchEntry.onEnter = func() {
		if mv.selectionSurvivesFilter() {
			mv.runSelected()
		}
	}
	mv.updateEmptyState()

	dragHint := widget.NewLabel("Drag rows or press Alt+Up/Down to reorder")
	dragHint.Importance = widget.LowImportance
	dragHint.Alignment = fyne.TextAlignCenter

	legendItem := func(s DotState, label string) fyne.CanvasObject {
		d := newStatusDot()
		d.SetState(s)
		txt := widget.NewLabel(label)
		txt.Importance = widget.LowImportance
		txt.SizeName = theme.SizeNameCaptionText
		return container.New(layout.NewCustomPaddedHBoxLayout(0), d, txt) // no dot-to-label gap; the label's own padding spaces them
	}
	// Marker entries are glyphs, not status dots, so they get their own swatches.
	glyphLegend := func(glyph fyne.CanvasObject, label string) fyne.CanvasObject {
		txt := widget.NewLabel(label)
		txt.Importance = widget.LowImportance
		txt.SizeName = theme.SizeNameCaptionText
		return container.New(layout.NewCustomPaddedHBoxLayout(0), glyph, txt)
	}
	// Content-sized columns packed tight and centered: small gaps, spare space at the ends, dots aligned per column.
	legendCol := func(top, bottom fyne.CanvasObject) fyne.CanvasObject {
		return container.New(layout.NewCustomPaddedVBoxLayout(-theme.Padding()), top, bottom)
	}
	legend := container.NewCenter(container.New(layout.NewCustomPaddedHBoxLayout(theme.Padding()*2),
		legendCol(legendItem(DotGreen, "Ready"), legendItem(DotGrey, "Checking")),
		legendCol(legendItem(DotOrange, "Update"), glyphLegend(newStartupMarker(), "Startup")),
		legendCol(legendItem(DotRed, "Uninstalled"), glyphLegend(newSetupWarning(), "Invalid")),
	))

	// Separator marks the list/footer boundary; the top group is tightened so it lines up with the one above Run Selected.
	footerTop := container.New(layout.NewCustomPaddedVBoxLayout(-theme.Padding()),
		widget.NewSeparator(),
		container.New(layout.NewCustomPaddedVBoxLayout(-theme.Padding()-2), dragHint, legend),
	)
	footer := container.NewPadded(container.NewVBox(
		footerTop,
		container.NewGridWithColumns(3, mv.seeLogsBtn, manageInstallsBtn, settingsBtn),
	))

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
	// A launch outlives the view that started it, so the newest view is always the
	// one that renders and settles it. This has to follow the widgets it touches.
	um.mainView = mv
	um.viewEscape = mv.clearSearch
	um.viewScroll = nil
	if um.launchInProgress {
		mv.adoptLaunch()
	}
	mv.updateButtonStates()
	mv.refreshDetails()

	split := container.NewHSplit(leftPanel, rightPanel)
	split.Offset = 0.35

	headerLabel := widget.NewLabel("RunTTD")
	headerLabel.TextStyle = fyne.TextStyle{Bold: true}
	titleBox := container.NewHBox(headerLabel, mutedLabel(versionCaption(um.Version)))
	var themeToggleBtn *viewButton
	themeToggleBtn = um.newViewIconButton("", theme.ColorPaletteIcon(), func() {
		pos := fyne.CurrentApp().Driver().AbsolutePositionForObject(themeToggleBtn)
		pos.Y += themeToggleBtn.Size().Height
		um.showThemeCustomizer(pos)
	})

	themeToggleBtn.Importance = widget.LowImportance

	headerRight := container.NewHBox(themeToggleBtn)
	headerContent := container.NewBorder(nil, nil, nil, headerRight, titleBox)
	header := NewThemedBox(ColorNameHeader, container.NewPadded(headerContent))

	um.startUpdateCheck(headerRight)

	mainContent := container.NewBorder(header, nil, nil, nil, split)
	handleKey := func(event *fyne.KeyEvent) {
		if event.Name == fyne.KeyEscape {
			if action := um.escapeAction(); action != nil {
				action()
			}
			return
		}

		// Fyne's confirm dialogs build plain buttons that ignore Enter and take no
		// focus, so the default action has to be answered from here.
		if event.Name == fyne.KeyReturn || event.Name == fyne.KeyEnter {
			if um.confirmAction != nil && um.activeOverlay() != nil {
				um.confirmAction()
				return
			}
		}

		// F5 targets the library view (a separate full-screen view, not mainContent),
		// so it's checked before the mainContent guard below. Bare keys (no modifier,
		// like Escape/Enter/digits) never reach Canvas.AddShortcut, so this and Delete
		// have to live in this same plain-key fallback.
		if event.Name == fyne.KeyF5 {
			um.runLibraryRescan()
			return
		}
		if um.viewScroll != nil && um.activeOverlay() == nil && um.viewScroll(event) {
			return
		}

		if um.Window.Content() != mainContent || um.activeOverlay() != nil {
			return
		}

		if event.Name == fyne.KeyDelete {
			mv.deleteSelected()
			return
		}

		if event.Name == fyne.KeyUp || event.Name == fyne.KeyDown {
			delta := 1
			if event.Name == fyne.KeyUp {
				delta = -1
			}
			if altHeld() {
				mv.moveSelected(delta)
			} else {
				mv.stepSelection(delta)
			}
			return
		}

		if len(event.Name) == 1 && event.Name[0] >= '0' && event.Name[0] <= '9' {
			if idx := mv.digitLaunchIndex(event.Name[0]); idx >= 0 {
				mv.profileList.Select(widget.ListItemID(mv.displayPos(idx)))
				mv.um.suppressAutoCloseOnce = false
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

	// Modifier-combo accelerators: Canvas.AddShortcut fires regardless of focus for
	// any focused widget that isn't Shortcutable (Button/Select/Check/List all
	// qualify), unlike the bare-key handler above. While an Entry has focus these
	// stay silent, matching Fyne's own built-in shortcuts (e.g. Ctrl+Z inside an
	// Entry only undoes text) rather than reaching here: expected, not a bug.
	mainViewGuard := func() bool {
		return um.Window.Content() == mainContent && um.activeOverlay() == nil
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
		// Duplicate's button is disabled with nothing selected; guard the accelerator
		// the same way so it doesn't bypass that into an unexpected error dialog.
		if mainViewGuard() && mv.selectedIdx >= 0 {
			mv.duplicateSelected()
		}
	})
	um.Window.Canvas().AddShortcut(&desktop.CustomShortcut{KeyName: fyne.KeyComma, Modifier: fyne.KeyModifierShortcutDefault}, func(fyne.Shortcut) {
		if mainViewGuard() {
			um.showSettingsView()
		}
	})

	// A "Save & run" from the editor defers its launch to here, so it goes through
	// the normal path (AutoOpenLog + launch band) once this view is live.
	if um.pendingLaunchIdx >= 0 {
		idx := um.pendingLaunchIdx
		um.pendingLaunchIdx = -1
		fyne.Do(func() { mv.launchIndex(idx) })
	}

	return mainContent
}
