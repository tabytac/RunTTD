package fyne

import (
	"context"
	"image/color"
	"path/filepath"
	"runtime/debug"
	"sort"
	"strings"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"

	apppkg "runttd/internal/app"
	"runttd/internal/domain"
	"runttd/internal/messages"
	"runttd/internal/platform"
)

// osDisplayLabel maps an OS and arch tag to a display label, or returns an unknown
// tag unchanged. A Linux distro build keeps its name, as in "Linux x64 (debian)".
func osDisplayLabel(tag string) string {
	switch tag {
	case "windows-win64":
		return messages.Text("library.windows_64_bit")
	case "windows-win32":
		return messages.Text("library.windows_32_bit")
	case "windows-arm64":
		return messages.Text("library.windows_arm64")
	case "mingw-win64":
		return messages.Text("library.windows_64_bit")
	case "mingw-win32":
		return messages.Text("library.windows_32_bit")
	case "macos-universal":
		return messages.Text("library.macos")
	case "macosx-universal":
		return messages.Text("library.macos")
	}
	if strings.HasPrefix(tag, "linux-") {
		arch := "x64"
		switch {
		case strings.HasSuffix(tag, "-arm64"):
			arch = messages.Text("library.arm64")
		case strings.HasSuffix(tag, "-i386"):
			arch = messages.Text("library.arch_32bit")
		}
		variant := strings.TrimPrefix(tag, "linux-")
		variant = strings.TrimSuffix(strings.TrimSuffix(strings.TrimSuffix(variant, "-amd64"), "-arm64"), "-i386")
		switch {
		case variant == "" || variant == "generic":
			return messages.Text("library.linux_build", messages.Values{"Arch": arch})
		case variant == "dedicated":
			return messages.Text("library.linux_dedicated_server") // headless, not a playable client
		}
		if i := strings.IndexByte(variant, '-'); i > 0 {
			variant = variant[:i] // "debian-bookworm" becomes "debian"
		}
		return messages.Text("library.linux_variant", messages.Values{"Arch": arch, "Variant": variant})
	}
	return tag
}

// clientDisplayName labels a library group from the client registry, the one
// table of client names, so the labels cannot drift from it.
func clientDisplayName(client string) string {
	if name := apppkg.ClientDisplayName(client); name != "" {
		return name
	}
	return messages.Text("library.unrecognised")
}

// shortClientLabel returns a compact client tag for tight spaces like the
// profile list row. An empty client resolves to the configured default.
func shortClientLabel(client, defaultClient string) string {
	switch apppkg.EffectiveClient(client, defaultClient) {
	case "jgrpp":
		return messages.Text("client.jgrpp_short")
	case "vanilla":
		return messages.Text("library.vanilla")
	case "vanilla-nightly":
		return messages.Text("client.nightly_short")
	case "custom":
		return messages.Text("library.custom")
	default:
		return client
	}
}

func humanSize(b int64) string {
	const unit = 1024
	if b < unit {
		return messages.Text("library.size_bytes", messages.Values{"Bytes": b})
	}
	div, exp := int64(unit), 0
	for n := b / unit; n >= unit; n /= unit {
		div *= unit
		exp++
	}
	return messages.Text("library.size_scaled", messages.Values{"Size": float64(b) / float64(div), "Prefix": "KMGTPE"[exp]})
}

// Status colours shared by the library chips and the profile status marks. Chips
// use dark text, which reaches 4.5:1 contrast on all three fills.
var (
	libGreen    = color.NRGBA{R: 61, G: 153, B: 61, A: 255}   // #3D993D
	libAmber    = color.NRGBA{R: 230, G: 167, B: 0, A: 255}   // #E6A700
	libGrey     = color.NRGBA{R: 120, G: 125, B: 130, A: 255} // #787D82, the "checking" mark
	libChipGrey = color.NRGBA{R: 154, G: 159, B: 164, A: 255} // #9A9FA4, the "unrecognised" pill
)

// inUseNames lists up to two profile names for an IN USE chip, then a count.
func inUseNames(names []string) string {
	const maxNames, maxRunes = 2, 24
	shown := make([]string, 0, maxNames)
	for _, n := range names[:min(len(names), maxNames)] {
		if r := []rune(n); len(r) > maxRunes {
			n = string(r[:maxRunes-1]) + "…"
		}
		shown = append(shown, n)
	}
	out := strings.Join(shown, messages.Text("list.separator"))
	if extra := len(names) - len(shown); extra > 0 {
		out = messages.Plural("library.profiles_more", extra, messages.Values{"Count": extra, "Profiles": out})
	}
	return out
}

func statusChip(text string, fill, fg color.Color) fyne.CanvasObject {
	label := canvas.NewText(text, fg)
	label.TextStyle = fyne.TextStyle{Bold: true}
	label.TextSize = theme.CaptionTextSize()
	bg := canvas.NewRectangle(fill)
	bg.CornerRadius = 8
	return container.New(statusChipLayout{text: text}, bg, label)
}

type statusChipLayout struct {
	text string
}

func (l statusChipLayout) MinSize(objects []fyne.CanvasObject) fyne.Size {
	return fyne.NewSize(0, objects[1].MinSize().Height+2*theme.Padding())
}

func (l statusChipLayout) Layout(objects []fyne.CanvasObject, size fyne.Size) {
	bg, label := objects[0], objects[1].(*canvas.Text)
	pad := theme.Padding()
	available := max(0, size.Width-2*pad)
	widthOf := func(text string) float32 {
		return fyne.MeasureText(text, label.TextSize, label.TextStyle).Width
	}
	text := l.text
	if widthOf(text) > available {
		const ellipsis = "…"
		if widthOf(ellipsis) > available {
			text = ""
		} else {
			runes := []rune(text)
			firstTooWide := sort.Search(len(runes), func(i int) bool {
				return widthOf(string(runes[:i+1])+ellipsis) > available
			})
			text = string(runes[:firstTooWide]) + ellipsis
		}
	}
	if label.Text != text {
		label.Text = text
		label.Refresh()
	}
	label.Move(fyne.NewPos(pad, pad))
	label.Resize(label.MinSize())
	bg.Resize(fyne.NewSize(min(size.Width, label.Size().Width+2*pad), size.Height))
}

// newLibraryButton returns a button that answers F5 and Escape. Buttons are the
// only focusable widgets in this view, and a focused one takes both keys before
// the canvas fallback in main_view.go sees them.
func (um *UIManager) newLibraryButton(label string, tapped func()) *dialogButton {
	b := newDialogButton(label, tapped, um.runViewEscape)
	b.onRefresh = um.runLibraryRescan
	return b
}

// showLibraryView shows the installed clients library and scans for its rows on a
// background goroutine.
func (um *UIManager) showLibraryView() {
	summary := widget.NewLabel(messages.Text("library.scanning_installed_clients"))
	summary.TextStyle = fyne.TextStyle{Bold: true}
	summary.Wrapping = fyne.TextWrapWord

	listBox := container.NewVBox()
	scroll := container.NewVScroll(container.NewPadded(listBox))

	scanGen := 0
	busyCount := 0
	hasUnused := false

	back := func() {
		scanGen++ // invalidate any in-flight scan render
		um.libraryRescan = nil
		um.viewEscape = nil
		um.setView(um.makeMainView())
	}
	backBtn := um.newLibraryButton(messages.Text("library.back"), back)

	var cleanupBtn *dialogButton
	var rescan func()
	var busyControls func(active bool) // disables the view's controls during a delete or one-off launch
	var busy func(active bool)         // busyControls plus the Removing… summary, for a delete

	render := func(entries []domain.LibraryEntry) {
		listBox.Objects = nil
		var total, unusedBytes int64
		versionCount, unusedCount := 0, 0
		var orphans []domain.LibraryEntry

		if len(entries) == 0 {
			summary.SetText(messages.Text("library.no_clients_installed_yet"))
			empty := widget.NewLabel(messages.Text("library.versions_you_download_will_appear_here"))
			empty.Alignment = fyne.TextAlignCenter
			empty.Wrapping = fyne.TextWrapWord
			listBox.Add(container.NewPadded(empty))
			cleanupBtn.SetText(messages.Text("library.clean_up_unused"))
			cleanupBtn.Disable()
			listBox.Refresh()
			return
		}

		// An orphan has no profile and a recognised client.
		for _, e := range entries {
			if e.Client == "" {
				continue
			}
			versionCount++
			total += e.SizeBytes
			if len(e.ReferencedBy) == 0 {
				unusedCount++
				unusedBytes += e.SizeBytes
				orphans = append(orphans, e)
			}
		}

		launch := func(e domain.LibraryEntry) { um.launchInstalledEntry(e, busyControls) }
		for _, g := range apppkg.GroupLibrary(entries, um.Config) {
			key := "library.version_group"
			if g.Client == "" {
				key = "library.folder_group"
			}
			head := NewSectionHeader(messages.Plural(key, len(g.Entries), messages.Values{
				"Client": clientDisplayName(g.Client), "Count": len(g.Entries),
			}))
			listBox.Add(head)
			for _, e := range g.Entries {
				listBox.Add(um.libraryRow(e, launch, busy, rescan))
			}
		}

		if unusedCount > 0 {
			hasUnused = true
			summary.SetText(messages.Plural("library.summary_unused", versionCount, messages.Values{"Count": versionCount, "Total": humanSize(total), "Unused": unusedCount, "Reclaimable": humanSize(unusedBytes)}))
			cleanupBtn.SetText(messages.Plural("library.cleanup_action", unusedCount, messages.Values{"Count": unusedCount, "Size": humanSize(unusedBytes)}))
			cleanupBtn.OnTapped = func() {
				um.confirmCleanup(orphans, busy, rescan)
			}
			if busyCount == 0 {
				cleanupBtn.Enable()
			}
		} else {
			summary.SetText(messages.Plural("library.summary_all_used", versionCount, messages.Values{"Count": versionCount, "Total": humanSize(total)}))
			cleanupBtn.SetText(messages.Text("library.clean_up_unused"))
			cleanupBtn.Disable()
		}
		listBox.Refresh()
		scroll.Refresh() // a shorter list would stay scrolled past its end
	}

	rescan = func() {
		scanGen++
		gen := scanGen
		hasUnused = false
		cleanupBtn.OnTapped = nil
		cleanupBtn.Disable()
		cleanupBtn.SetText(messages.Text("library.clean_up_unused"))
		summary.SetText(messages.Text("library.scanning_installed_clients"))
		// A focused row would keep answering Enter for a folder that may be gone.
		if f, ok := um.Window.Canvas().Focused().(fyne.CanvasObject); ok && containsObject(listBox, f) {
			um.Window.Canvas().Unfocus()
		}
		listBox.Objects = nil
		listBox.Refresh()
		cfg := um.snapshotConfig()
		um.startAsync(func() {
			entries := apppkg.BuildLibrary(context.Background(), cfg)
			fyne.Do(func() {
				if gen != scanGen {
					return // a newer scan or Back superseded this one
				}
				render(entries)
			})
		})
	}

	cleanupBtn = um.newLibraryButton(messages.Text("library.clean_up_unused"), nil)
	cleanupBtn.Importance = widget.DangerImportance
	cleanupBtn.Disable()

	refreshBtn := um.newLibraryButton(messages.Text("library.refresh"), func() { rescan() })
	refreshBtn.Icon = theme.ViewRefreshIcon()

	// Row actions can overlap. Only the last one to finish can restore the controls.
	busyControls = func(active bool) {
		if active {
			busyCount++
			um.viewEscape = nil // Escape also leaves the view, so it is disabled with Back
			backBtn.Disable()
			cleanupBtn.Disable()
			refreshBtn.Disable()
			return
		}
		busyCount--
		if busyCount != 0 {
			return
		}
		if hasUnused {
			cleanupBtn.Enable()
		}
		if um.libraryRescan != nil {
			um.viewEscape = back
		}
		backBtn.Enable()
		refreshBtn.Enable()
	}
	busy = func(active bool) {
		if active {
			summary.SetText(messages.Text("library.removing"))
		}
		hasUnused = false // a delete needs a fresh scan, a launch leaves the list intact
		busyControls(active)
	}

	header := container.NewBorder(nil, nil, nil, container.NewHBox(refreshBtn), summary)
	footer := container.NewBorder(nil, nil, backBtn, cleanupBtn)

	content := container.NewBorder(
		container.NewPadded(header),
		container.NewPadded(footer),
		nil, nil,
		scroll,
	)
	um.libraryRescan = func() {
		if busyCount == 0 {
			rescan()
		}
	}
	um.viewEscape = back
	um.setView(content)
	rescan()
}

// libraryRow builds one row: a status colour bar, the version title with a status
// chip, the size and date, and labelled actions.
func (um *UIManager) libraryRow(e domain.LibraryEntry, launch func(domain.LibraryEntry), busy func(bool), afterChange func()) fyne.CanvasObject {
	// The group header names the client, so the title is the version or folder name.
	titleText := e.Version
	if titleText == "" {
		titleText = filepath.Base(e.Path)
	}
	titleLabel := widget.NewLabel(titleText)
	titleLabel.TextStyle = fyne.TextStyle{Bold: true}

	var chipText string
	var barColor color.Color = color.Transparent
	var chipFill color.Color = libChipGrey
	light := isLightTheme()
	switch {
	case len(e.ReferencedBy) > 0:
		chipText = messages.Text("library.in_use", messages.Values{"Profiles": inUseNames(e.ReferencedBy)})
		barColor = dotColor(DotGreen, light)
		chipFill = libGreen
	case e.Client == "":
		chipText = messages.Text("library.unrecognised_badge")
	default:
		chipText = messages.Text("library.unused")
		barColor = dotColor(DotOrange, light)
		chipFill = libAmber
	}
	chip := statusChip(chipText, chipFill, inkOnColour)

	titleObjects := []fyne.CanvasObject{titleLabel}
	if e.OSTag != "" {
		osLabel := widget.NewLabel(osDisplayLabel(e.OSTag))
		osLabel.TextStyle = fyne.TextStyle{Italic: true}
		titleObjects = append(titleObjects, osLabel)
	}

	meta := widget.NewLabel(messages.Text("library.entry_metadata", messages.Values{"Size": humanSize(e.SizeBytes), "Date": e.ModTime.Format("2006-01-02")}))

	launchBtn := um.newLibraryButton(messages.Text("action.launch"), func() { launch(e) })
	launchBtn.Icon = theme.MediaPlayIcon()
	launchBtn.Importance = widget.LowImportance
	revealBtn := um.newLibraryButton(messages.Text("library.open"), nil)
	revealBtn.OnTapped = func() { um.revealPath(revealBtn, e.Path, revealFolder) }
	revealBtn.Icon = theme.FolderOpenIcon()
	revealBtn.Importance = widget.LowImportance
	actions := container.NewHBox(launchBtn, revealBtn)
	// An unrecognised folder may hold something else of the user's, such as another game.
	if e.Client != "" {
		deleteBtn := um.newLibraryButton(messages.Text("action.delete"), func() {
			um.confirmDeleteOne(e, busy, afterChange)
		})
		deleteBtn.Icon = theme.DeleteIcon()
		deleteBtn.Importance = widget.LowImportance // red is kept for the confirm dialog
		actions.Add(deleteBtn)
	}

	titleRow := container.NewHBox(titleObjects...)
	left := container.NewVBox(titleRow, meta)

	bar := canvas.NewRectangle(barColor)
	bar.SetMinSize(fyne.NewSize(4, 1))

	details := container.NewBorder(nil, nil, nil, actions, left)
	rowInner := container.NewBorder(nil, nil, bar, nil, container.NewPadded(container.NewVBox(details, chip)))
	return container.NewPadded(rowInner)
}

// confirmDeleteOne asks before deleting one folder and warns if a profile uses it.
// RemoveAll can be slow on a large or network-hosted folder, so the delete runs off
// the UI thread between busy(true) and busy(false).
func (um *UIManager) confirmDeleteOne(e domain.LibraryEntry, busy func(bool), afterChange func()) {
	values := messages.Values{"Path": e.Path, "Size": humanSize(e.SizeBytes)}
	msg := messages.Text("library.delete_prompt", values)
	if len(e.ReferencedBy) > 0 {
		values["Profiles"] = strings.Join(e.ReferencedBy, messages.Text("list.separator"))
		msg = messages.Text("library.delete_prompt_in_use", values)
	}
	confirmDlg := um.newConfirmDialog(messages.Text("library.delete_installed_version"), messages.Text("action.delete"), messages.Text("action.cancel"), msg, func(ok bool) {
		if !ok {
			return
		}
		busy(true)
		cfg := um.snapshotConfig()
		go func() {
			err := platform.DeleteInstalledVersion(cfg, e.Path)
			fyne.Do(func() {
				busy(false)
				if err != nil {
					um.showErrorDialog(messages.Wrap("library.delete_failed", err, nil))
				} else {
					um.Logger.Append(messages.Text("logs.installed_version_deleted", messages.Values{"Path": e.Path}))
				}
				um.diskLookups.invalidate() // a removed folder must not still read as installed
				// Rescan even on failure; busy(false) alone does not restore the summary or cleanupBtn.
				afterChange()
			})
		}()
	})
	confirmDlg.SetConfirmImportance(widget.DangerImportance)
	confirmDlg.Show()
}

// launchInstalledEntry starts an installed folder as it sits on disk, with no
// profile settings. busy covers the start window, so Back cannot reach adoptLaunch
// while the shared launch guard is set and no profile index exists to adopt.
func (um *UIManager) launchInstalledEntry(e domain.LibraryEntry, busy func(bool)) {
	if um.launchInProgress {
		um.showToast(messages.Text("launch.already_running"))
		return
	}
	um.launchInProgress = true
	um.autoClosePending = false
	busy(true)
	title := e.Version
	if title == "" {
		title = filepath.Base(e.Path)
	}
	cfg := um.snapshotConfig()
	um.startAsync(func() {
		result := apppkg.LaunchStartError
		defer func() {
			if r := recover(); r != nil {
				um.Logger.Append(messages.Text("logs.panic", messages.Values{"Error": r, "Stack": string(debug.Stack())}))
			}
			fyne.Do(func() {
				um.launchInProgress = false
				busy(false)
				if result == apppkg.LaunchStarted {
					um.showToast(messages.Text("launch.launched_profile", messages.Values{"Name": title}))
				} else {
					um.showError(messages.Text("library.start_failed", messages.Values{"Path": e.Path}))
				}
			})
		}()
		result = apppkg.LaunchInstalledFolder(e.Path, e.Client, apppkg.LaunchDeps{
			Config:   cfg,
			Logger:   um.Logger,
			Observer: um,
		})
	})
}

func widestLine(text string) (widest float32) {
	for line := range strings.SplitSeq(text, "\n") {
		widest = max(widest, fyne.MeasureText(line, theme.TextSize(), fyne.TextStyle{}).Width)
	}
	return widest
}

// breakPath starts new lines at the separators of a path wider than width, since
// Fyne wraps only at spaces and would split folder names anywhere.
func breakPath(text string, width float32) string {
	var done, line string
	for _, part := range strings.SplitAfter(text, string(filepath.Separator)) {
		if line != "" && widestLine(line+part) > width {
			done += line + "\n"
			line = "    "
		}
		line += part
	}
	return done + line
}

// confirmCleanup removes all orphan folders after a single confirm, off the UI thread.
func (um *UIManager) confirmCleanup(orphans []domain.LibraryEntry, busy func(bool), afterChange func()) {
	// The modal is clamped to the window, so a long list would push the buttons out of reach.
	const maxListed = 8
	room := min(confirmDialogMaxWidth, um.Window.Canvas().Size().Width) - confirmDialogChrome
	var list string
	var total int64
	for i, e := range orphans {
		if i < maxListed {
			item := messages.Text("library.cleanup_item", messages.Values{"Path": e.Path, "Size": humanSize(e.SizeBytes)})
			list += breakPath(item, room)
		}
		total += e.SizeBytes
	}
	if len(orphans) > maxListed {
		list += messages.Plural("library.cleanup_more", len(orphans)-maxListed, messages.Values{"Count": len(orphans) - maxListed})
	}
	msg := messages.Plural("library.cleanup_prompt", len(orphans), messages.Values{"Count": len(orphans), "Size": humanSize(total), "Folders": list})
	confirmDlg := um.newConfirmDialog(messages.Text("library.clean_up_unused_versions"), messages.Text("library.clean_up"), messages.Text("action.cancel"), msg, func(ok bool) {
		if !ok {
			return
		}
		busy(true)
		cfg := um.snapshotConfig()
		go func() {
			var failed int
			for _, e := range orphans {
				if err := platform.DeleteInstalledVersion(cfg, e.Path); err != nil {
					failed++
					um.Logger.Append(messages.Text("logs.cleanup_failed", messages.Values{"Path": e.Path, "Cause": err}))
				} else {
					um.Logger.Append(messages.Text("logs.cleanup_removed", messages.Values{"Path": e.Path}))
				}
			}
			fyne.Do(func() {
				busy(false)
				if failed > 0 {
					um.showError(messages.Plural("library.cleanup_failed", failed, messages.Values{"Count": failed}))
				}
				um.diskLookups.invalidate() // removed folders must not still read as installed
				afterChange()
			})
		}()
	})
	confirmDlg.SetConfirmImportance(widget.DangerImportance)
	confirmDlg.message.Alignment = fyne.TextAlignLeading
	confirmDlg.Resize(fyne.NewSize(max(confirmDialogWidth, widestLine(msg)+confirmDialogChrome), 0))
	confirmDlg.Show()
}
