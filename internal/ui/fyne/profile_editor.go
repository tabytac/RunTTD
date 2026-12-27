package fyne

import (
	"context"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/layout"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"

	"runttd/internal/app"
	"runttd/internal/domain"
	"runttd/internal/messages"
)

// valueOrDefault returns def if val is empty or whitespace
func valueOrDefault(val, def string) string {
	if strings.TrimSpace(val) == "" {
		return def
	}
	return val
}

// typedPath cleans a path from a field. Explorer's "Copy as path" wraps it in quotes.
func typedPath(s string) string {
	s = strings.TrimSpace(s)
	if len(s) > 1 && s[0] == '"' && s[len(s)-1] == '"' {
		s = strings.TrimSpace(s[1 : len(s)-1])
	}
	return s
}

// trimSavePrefix strips leading save/ or save\ segments. The launch path joins
// SavePath to docs/save, so a stored "save/" prefix would appear twice.
func trimSavePrefix(p string) string {
	for {
		lowered := strings.ToLower(p)
		if strings.HasPrefix(lowered, "save/") || strings.HasPrefix(lowered, "save\\") {
			p = p[5:]
			continue
		}
		return p
	}
}

// pathExistsWarning renders the supplied warning if raw resolves to a
// missing path, or "" if raw is empty or exists. Relative paths resolve against
// base, as they do at launch, so the warning matches the launch.
func pathExistsWarning(messageID, raw, base string) string {
	p := strings.TrimSpace(raw)
	if p == "" {
		return ""
	}
	if !filepath.IsAbs(p) && base != "" {
		p = filepath.Join(base, p)
	}
	if _, err := os.Stat(p); err != nil {
		return messages.Text(messageID, messages.Values{"Path": p})
	}
	return ""
}

// carryForwardAutoLaunch updates the stored auto-launch name when its profile is renamed.
func carryForwardAutoLaunch(oldName, newName, stored string) string {
	if stored != "" && stored == oldName {
		return newName
	}
	return stored
}

var inviteCodeRe = regexp.MustCompile(`^\+[0-9A-Za-z]+$`)

// showProfileEditor opens the editor modal; isNew creates a profile instead of editing profileIdx.
func (um *UIManager) showProfileEditor(profileIdx int, isNew bool) {
	var profile domain.Profile
	if !isNew {
		profile = um.Config.Profiles[profileIdx]
	}

	// cancelOrConfirm and commitSave need widgets built below, but the dialog wrappers
	// need Escape and Enter targets now, so onEscape and onEnter call them through the vars.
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

	nameEntry := newDialogEntry(onEscape, onEnter)
	nameEntry.SetText(profile.Name)
	nameEntry.SetPlaceHolder(messages.Text("editor.profile_name"))

	versionEntryPlaceholder := messages.Text("editor.version_placeholder", messages.Values{"Stable": stableLabel, "Testing": testingLabel})
	versionFetchFailedPlaceholder := messages.Text("editor.version_fetch_failed_placeholder")
	versionFetchFailedHint := messages.Text("editor.version_fetch_failed_hint")
	currentClient := app.EffectiveClient(profile.Client, um.Config.DefaultClient)
	versionEntry := newDialogSelectEntry(defaultVersionOptions(currentClient), onEscape, onEnter)
	versionEntry.PlaceHolder = versionEntryPlaceholder

	customFolderEntry := newDialogEntry(onEscape, onEnter)
	customFolderEntry.SetText(profile.CustomExecutablePath)
	customFolderEntry.SetPlaceHolder(messages.Text("editor.folder_that_contains_the_openttd_executable"))

	var customFolderBtn *dialogButton
	customFolderBtn = newDialogButton(messages.Text("action.browse"), func() {
		customFolderBtn.Disable()
		um.browseDirectory(&customFolderEntry.Entry, messages.Text("editor.select_the_custom_executable_folder"), messages.Text("logs.picker_custom_folder"), customFolderBtn.Enable)
	}, onEscape)
	customFolderRow := container.NewBorder(nil, nil, nil, customFolderBtn, customFolderEntry)

	// applyVersionHint sets the text per client; a failed fetch replaces it until the client changes.
	versionTrackHint := NewSectionDescription("")
	versionTrackHint.Hide()

	versionGroup := container.NewVBox(widget.NewLabel(messages.Text("profile.version")), versionEntry, versionTrackHint)
	customFolderGroup := container.NewVBox(widget.NewLabel(messages.Text("profile.executable_folder")), customFolderRow)

	applyVersionHint := func(clientID string) {
		if hint := versionTrackHintText(clientID); hint != "" {
			versionTrackHint.SetText(hint)
			versionTrackHint.Show()
		} else {
			versionTrackHint.Hide()
		}
	}

	updateClientFields := func(clientID string) {
		if clientID == "custom" {
			versionGroup.Hide()
			customFolderGroup.Show()
		} else {
			versionGroup.Show()
			customFolderGroup.Hide()
		}
		applyVersionHint(clientID)
	}

	// versionFetchGuard drops a slow fetch's result once a newer fetch has started,
	// so a quick client switch can't overwrite the options with a stale list.
	var versionFetchGuard debounceGuard
	fetchVersionsForClient := func(clientID string) {
		gen := versionFetchGuard.next()
		cached, cacheGen, ok := um.versionLists.get(clientID)
		if ok {
			versionEntry.SetOptions(versionOptionsFor(clientID, cached))
			versionEntry.PlaceHolder = versionEntryPlaceholder
			versionEntry.Refresh()
			return
		}
		versionEntry.PlaceHolder = messages.Text("editor.loading_versions")
		versionEntry.Refresh()
		cfg := um.snapshotConfig() // settings can write um.Config while this runs
		um.startAsync(func() {
			versions, err := app.ClientFetchVersions(context.Background(), clientID, cfg)
			if err == nil && !um.versionLists.put(clientID, versions, cacheGen) {
				return
			}
			fyne.Do(func() {
				if !versionFetchGuard.current(gen) || !um.versionLists.current(cacheGen) {
					return // the client selection or Settings changed
				}
				if err != nil {
					um.Logger.Append(messages.Text("logs.version_list_failed", messages.Values{"Client": clientID, "Cause": err}))
					// The placeholder only paints on an empty field, so the hint carries this.
					versionEntry.PlaceHolder = versionFetchFailedPlaceholder
					versionTrackHint.SetText(versionFetchFailedHint)
					versionTrackHint.Show()
				} else {
					versionEntry.SetOptions(versionOptionsFor(clientID, versions))
					versionEntry.PlaceHolder = versionEntryPlaceholder
					applyVersionHint(clientID)
				}
				versionEntry.Refresh()
			})
		})
	}
	// updateState is defined later, but the client radio callback may need to call it.
	var updateState func()
	var setCompanyPasswordVisible func(visible bool)
	// hideEditor is defined later (it needs editDialog), but saveProfile below must call it.
	var hideEditor func()
	// refreshDirty needs editDialog's title label, so it is defined later; nil checks
	// let the radios below call it before then.
	var refreshDirty func()
	clients := clientOptions()
	clientSelect := NewSegmentedRadio(clients.labels(), clients.label(currentClient), func(s string) {
		cli, _ := clients.code(s)
		updateClientFields(cli)
		setCompanyPasswordVisible(app.ClientSupportsCompanyPassword(companyPasswordClientID(cli)))
		versionEntry.SetText(displayVersion(cli, ""))
		versionEntry.SetOptions(defaultVersionOptions(cli))
		versionEntry.Refresh()
		fetchVersionsForClient(cli)
		if updateState != nil {
			updateState()
		}
	}, onEscape)
	clientSelect.Container.Layout = layout.NewGridLayoutWithColumns(2)
	versionEntry.SetText(displayVersion(currentClient, profile.Version))
	updateClientFields(currentClient)
	fetchVersionsForClient(currentClient)

	// Infer the launch mode for legacy configs that don't store one.
	if profile.LaunchMode == "" {
		if profile.ServerIpPort != "" {
			profile.LaunchMode = "multiplayer"
		} else if profile.SavePath != "" {
			abs := profile.SavePath
			if !filepath.IsAbs(abs) && um.Config.DocsBasePath != "" {
				abs = filepath.Join(um.Config.DocsBasePath, "save", abs)
			}
			if info, err := os.Stat(abs); err == nil && info.IsDir() {
				profile.LaunchMode = "folder"
			} else {
				profile.LaunchMode = "file"
			}
		}
	}

	folderInstructions := widget.NewLabel("")
	folderInstructions.Wrapping = fyne.TextWrapWord
	updateFolderInstructions := func(filter string) {
		switch filter {
		case "sav":
			folderInstructions.SetText(messages.Text("editor.folder_save_instructions"))
		case "scn":
			folderInstructions.SetText(messages.Text("editor.folder_scenario_instructions"))
		default: // both
			folderInstructions.SetText(messages.Text("editor.folder_instructions"))
		}
	}

	fileOption := container.NewVBox()
	folderOption := container.NewVBox()
	multiplayerOption := container.NewVBox()
	pathManualOption := container.NewVBox()
	folderFilterOption := container.NewVBox()
	normalOption := widget.NewLabel(messages.Text("editor.the_game_opens_at_the_main"))
	optionsStack := container.NewVBox(normalOption, fileOption, folderOption, multiplayerOption, pathManualOption, folderFilterOption)

	updateVisibility := func(mode string) {
		normalOption.Hide()
		fileOption.Hide()
		folderOption.Hide()
		multiplayerOption.Hide()
		pathManualOption.Hide()
		folderFilterOption.Hide()
		switch mode {
		case "":
			normalOption.Show()
		case "file":
			fileOption.Show()
			pathManualOption.Show()
		case "folder":
			folderOption.Show()
			pathManualOption.Show()
			folderFilterOption.Show()
		case "multiplayer":
			multiplayerOption.Show()
		}
		optionsStack.Refresh()
	}

	modeSelect := NewSegmentedRadio(launchModeOptions.labels(), launchModeOptions.label(profile.LaunchMode), func(s string) {
		mode, _ := launchModeOptions.code(s)
		updateVisibility(mode)
		updateState()
	}, onEscape)

	ipPortEntry := newDialogEntry(onEscape, onEnter)
	ipPortEntry.SetText(profile.ServerIpPort)
	ipPortEntry.SetPlaceHolder(messages.Text("editor.server_placeholder"))

	serverPassEntry := newDialogEntry(onEscape, onEnter)
	serverPassEntry.Password = true
	serverPassEntry.SetText(profile.ServerPassword)
	serverPassEntry.SetPlaceHolder(messages.Text("editor.optional_password"))

	companyPassEntry := newDialogEntry(onEscape, onEnter)
	companyPassEntry.Password = true
	companyPassEntry.SetText(profile.ServerCompanyPassword)
	companyPassEntry.SetPlaceHolder(messages.Text("editor.optional_company_password"))

	companyNumEntry := newDialogEntry(onEscape, onEnter)
	companyNumEntry.SetText(profile.ServerCompanyNumber)
	companyNumEntry.SetPlaceHolder(messages.Text("editor.optional_company_number"))

	savePathEntry := newDialogEntry(onEscape, onEnter)
	savePathEntry.SetText(profile.SavePath)
	savePathEntry.SetPlaceHolder(messages.Text("editor.path_to_file_or_folder"))

	extraArgsEntry := newDialogMultiLineEntry(onEscape)
	extraArgsEntry.SetText(profile.ExtraArgs)
	extraArgsEntry.SetPlaceHolder(messages.Text("editor.arguments_placeholder"))
	extraArgsEntry.Wrapping = fyne.TextWrapWord

	configFileEntry := newDialogEntry(onEscape, onEnter)
	configFileEntry.SetText(profile.ConfigFilePath)
	configFileEntry.SetPlaceHolder(messages.Text("editor.optional_path_to_an_openttd_cfg"))

	noConfigSaveCheck := newDialogCheck(messages.Text("editor.do_not_save_config_changes_on"), func(bool) {
		if refreshDirty != nil {
			refreshDirty()
		}
	}, onEscape, onEnter)
	noConfigSaveCheck.SetChecked(profile.NoConfigSave)

	// The stored field, ExtraArgsDisabled, is the inverse of this check, so an old
	// profile without the field still applies its arguments.
	applyExtraArgsCheck := newDialogCheck(messages.Text("editor.apply_custom_arguments_at_launch"), func(bool) {
		if refreshDirty != nil {
			refreshDirty()
		}
	}, onEscape, onEnter)
	applyExtraArgsCheck.SetChecked(!profile.ExtraArgsDisabled)

	// browseConfigBtn is declared first so its own callback can disable and re-enable it.
	var browseConfigBtn *dialogButton
	browseConfigBtn = newDialogButton(messages.Text("action.browse"), func() {
		browseConfigBtn.Disable() // stops a second picker opening on top of this one
		// Read widgets and config on the UI thread; both can change during the pick.
		docsBase := um.Config.DocsBasePath
		startPath := typedPath(configFileEntry.Text)
		if startPath == "" && docsBase != "" {
			startPath = filepath.Join(docsBase, "openttd.cfg")
		} else if startPath != "" && !filepath.IsAbs(startPath) && docsBase != "" {
			startPath = filepath.Join(docsBase, startPath)
		}
		go func() {
			defer fyne.Do(browseConfigBtn.Enable)
			defer func() {
				if r := recover(); r != nil {
					um.Logger.Append(messages.Text("logs.config_picker_panic", messages.Values{"Cause": r}))
				}
			}()
			path, err := um.browseConfigPath(docsBase, startPath)
			if err != nil {
				fyne.Do(func() { um.showErrorDialog(messages.Wrap("pickers.config_failed", err, nil)) })
				return
			}
			if path == "" {
				return
			}
			fyne.Do(func() { configFileEntry.SetText(path) })
		}()
	}, onEscape)
	browseConfigBtn.Icon = theme.FileIcon()

	newgrfRadio := NewSegmentedRadio(newgrfOptions.labels(), newgrfOptions.label(strings.ToUpper(strings.TrimSpace(profile.NewGRFScanMode))), func(s string) {
		if refreshDirty != nil { // selection itself is read on save
			refreshDirty()
		}
	}, onEscape)

	initialFilter := profile.AutoLatestFilter
	if initialFilter == "" {
		initialFilter = "both"
	}

	autoLatestFilterRadio := NewSegmentedRadio(fileFilterOptions.labels(), fileFilterOptions.label(initialFilter), func(s string) {
		filter, _ := fileFilterOptions.code(s)
		updateFolderInstructions(filter)
		if refreshDirty != nil {
			refreshDirty()
		}
	}, onEscape)
	updateFolderInstructions(initialFilter)

	includeSubfoldersCheck := newDialogCheck(messages.Text("editor.include_subfolders"), func(bool) {
		if refreshDirty != nil {
			refreshDirty()
		}
	}, onEscape, onEnter)
	includeSubfoldersCheck.SetChecked(profile.SaveSearchSubfolders)

	var browseFileBtn *dialogButton
	browseFileBtn = newDialogButton(messages.Text("editor.browse_file"), func() {
		browseFileBtn.Disable()
		docsBase, startPath := um.Config.DocsBasePath, typedPath(savePathEntry.Text)
		if startPath == "" {
			if docsBase != "" {
				startPath = filepath.Join(docsBase, "save")
			}
		} else if !filepath.IsAbs(startPath) && docsBase != "" {
			startPath = filepath.Join(docsBase, "save", startPath)
		}
		go func() {
			defer fyne.Do(browseFileBtn.Enable)
			defer func() {
				if r := recover(); r != nil {
					um.Logger.Append(messages.Text("logs.file_picker_panic", messages.Values{"Cause": r}))
				}
			}()
			path, err := um.browseSavePath(docsBase, startPath, messages.Text("editor.select_a_save_or_scenario"), false)
			if err != nil {
				fyne.Do(func() { um.showErrorDialog(messages.Wrap("pickers.save_failed", err, nil)) })
				return
			}
			if path == "" {
				return
			}
			fyne.Do(func() { savePathEntry.SetText(path) })
		}()
	}, onEscape)
	browseFileBtn.Icon = theme.FileIcon()

	var browseFolderBtn *dialogButton
	browseFolderBtn = newDialogButton(messages.Text("editor.browse_folder"), func() {
		browseFolderBtn.Disable()
		docsBase, startPath := um.Config.DocsBasePath, typedPath(savePathEntry.Text)
		if startPath == "" {
			if docsBase != "" {
				startPath = filepath.Join(docsBase, "save")
			}
		} else if !filepath.IsAbs(startPath) && docsBase != "" {
			startPath = filepath.Join(docsBase, "save", startPath)
		}
		go func() {
			defer fyne.Do(browseFolderBtn.Enable)
			defer func() {
				if r := recover(); r != nil {
					um.Logger.Append(messages.Text("logs.folder_picker_panic", messages.Values{"Cause": r}))
				}
			}()
			path, err := um.browseSavePath(docsBase, startPath, messages.Text("editor.select_a_save_folder"), true)
			if err != nil {
				fyne.Do(func() { um.showErrorDialog(messages.Wrap("pickers.folder_failed", err, nil)) })
				return
			}
			if path == "" {
				return
			}
			fyne.Do(func() { savePathEntry.SetText(path) })
		}()
	}, onEscape)
	browseFolderBtn.Icon = theme.FolderIcon()

	fileOption.Objects = []fyne.CanvasObject{
		widget.NewLabel(messages.Text("editor.select_a_specific_save_or_scenario")),
		browseFileBtn,
	}
	folderOption.Objects = []fyne.CanvasObject{
		folderInstructions,
		browseFolderBtn,
	}
	folderFilterOption.Objects = []fyne.CanvasObject{
		widget.NewSeparator(),
		widget.NewLabel(messages.Text("editor.file_type_filter")),
		container.NewHBox(autoLatestFilterRadio.Container),
		includeSubfoldersCheck,
	}
	pathManualOption.Objects = []fyne.CanvasObject{
		widget.NewSeparator(),
		widget.NewLabel(messages.Text("editor.path_relative_or_absolute")),
		savePathEntry,
	}
	companyNumGroup := container.NewVBox(widget.NewLabel(messages.Text("profile.company_number")), companyNumEntry)
	companyPassGroup := container.NewVBox(widget.NewLabel(messages.Text("profile.company_password")), companyPassEntry)
	companyDetailsRow := container.NewStack()

	// Rebuild as one column when -P is unsupported; hiding alone leaves Company number in a half-width grid.
	setCompanyPasswordVisible = func(visible bool) {
		companyDetailsRow.Objects = nil
		if visible {
			companyDetailsRow.Add(container.NewGridWithColumns(2, companyNumGroup, companyPassGroup))
		} else {
			companyDetailsRow.Add(container.NewGridWithColumns(1, companyNumGroup))
		}
		companyDetailsRow.Refresh()
	}
	// The helper and both company entries now exist, so set the initial visibility here.
	setCompanyPasswordVisible(app.ClientSupportsCompanyPassword(companyPasswordClientID(currentClient)))

	multiplayerOption.Objects = []fyne.CanvasObject{
		NewSectionTitle(messages.Text("editor.server_connection")),
		widget.NewLabel(messages.Text("editor.server_ip_port")), ipPortEntry,
		widget.NewLabel(messages.Text("profile.server_password")), serverPassEntry,
		widget.NewSeparator(),
		NewSectionTitle(messages.Text("editor.company_details")),
		companyDetailsRow,
	}

	updateVisibility(profile.LaunchMode)

	statusLabel := widget.NewLabel("")
	statusLabel.Wrapping = fyne.TextWrapWord
	showStatus := func(message string) {
		statusLabel.SetText(message)
		if message == "" {
			statusLabel.Hide()
		} else {
			statusLabel.Show()
		}
	}
	var editDialog *widget.PopUp

	validate := func() (bool, string) {
		name := strings.TrimSpace(nameEntry.Text)
		if name == "" {
			return false, messages.Text("editor.profile_name_is_required")
		}

		for i, p := range um.Config.Profiles {
			if i != profileIdx && strings.EqualFold(strings.TrimSpace(p.Name), name) {
				return false, messages.Text("editor.a_profile_with_this_name_already")
			}
		}

		cli, ok := clients.code(clientSelect.Selected)
		if !ok {
			return false, messages.Text("editor.choose_a_client")
		}

		if cli == "custom" {
			if typedPath(customFolderEntry.Text) == "" {
				return false, messages.Text("editor.a_custom_client_needs_an_executable")
			}
		} else if strings.TrimSpace(versionEntry.Text) == "" {
			return false, messages.Text("editor.enter_a_version_number_or_use")
		}

		if mode, _ := launchModeOptions.code(modeSelect.Selected); mode != "multiplayer" {
			return true, ""
		}
		server := strings.TrimSpace(ipPortEntry.Text)
		if strings.HasPrefix(server, "+") {
			if !inviteCodeRe.MatchString(server) {
				return false, messages.Text("editor.invite_code_invalid")
			}
		} else if server != "" && !strings.Contains(server, ":") {
			return false, messages.Text("editor.server_ip_port_should_look_like")
		}

		if strings.TrimSpace(companyNumEntry.Text) != "" {
			if n, err := strconv.Atoi(strings.TrimSpace(companyNumEntry.Text)); err != nil || n < 0 {
				return false, messages.Text("editor.company_number_must_be_a_number")
			}
		}

		return true, ""
	}

	// pathCheckTimer delays the disk stats until typing pauses, since a stat on an unreachable share is slow.
	// pathCheckGuard drops a check that Timer.Stop could not cancel, so it can't overwrite a newer message.
	var pathCheckTimer *time.Timer
	var pathCheckGuard debounceGuard
	setStatus := func(ok bool, message string) {
		if pathCheckTimer != nil {
			pathCheckTimer.Stop()
		}
		gen := pathCheckGuard.next()
		showStatus(message)
		if !ok {
			return
		}

		// Read widgets now, on the UI thread; the timer callback runs off it and uses only these strings.
		configPath := typedPath(configFileEntry.Text)
		docsBase := um.Config.DocsBasePath
		// Only file and folder modes use the save path; resolve it as launch does.
		mode, _ := launchModeOptions.code(modeSelect.Selected)
		checkSave := mode == "file" || mode == "folder"
		rawSave := trimSavePrefix(typedPath(savePathEntry.Text))
		saveBase := filepath.Join(docsBase, "save")

		pathCheckTimer = um.startDebounce(300*time.Millisecond, func() {
			warn := pathExistsWarning("editor.config_missing", configPath, docsBase)
			if warn == "" && checkSave {
				warn = pathExistsWarning("editor.save_missing", rawSave, saveBase)
			}
			fyne.Do(func() {
				if !pathCheckGuard.current(gen) {
					return // superseded by a newer check
				}
				showStatus(warn)
			})
		})
	}

	var saveBtn *dialogButton
	var saveAndRunBtn *dialogButton

	oldProfileName := profile.Name
	saveProfile := func(runAfter bool) {
		if ok, message := validate(); !ok {
			showStatus(message)
			return
		}

		profile.Name = strings.TrimSpace(nameEntry.Text)

		selectedClient, _ := clients.code(clientSelect.Selected)
		profile.Client = selectedClient
		if selectedClient == "custom" {
			profile.Version = ""
			profile.CustomExecutablePath = typedPath(customFolderEntry.Text)
		} else {
			profile.Version = storedVersion(selectedClient, versionEntry.Text)
			profile.CustomExecutablePath = ""
		}

		profile.SavePath = trimSavePrefix(typedPath(savePathEntry.Text))
		profile.ServerIpPort = strings.TrimSpace(ipPortEntry.Text)
		profile.ServerPassword = serverPassEntry.Text
		profile.ServerCompanyNumber = strings.TrimSpace(companyNumEntry.Text)
		profile.ServerCompanyPassword = companyPassEntry.Text
		profile.LaunchMode, _ = launchModeOptions.code(modeSelect.Selected)
		profile.AutoLatestFilter, _ = fileFilterOptions.code(autoLatestFilterRadio.Selected)
		profile.SaveSearchSubfolders = includeSubfoldersCheck.Checked
		profile.ExtraArgs = strings.TrimSpace(extraArgsEntry.Text)

		profile.NewGRFScanMode, _ = newgrfOptions.code(newgrfRadio.Selected)

		configPath := typedPath(configFileEntry.Text)
		if configPath != "" && um.Config.DocsBasePath != "" && filepath.IsAbs(configPath) {
			if rel, err := filepath.Rel(um.Config.DocsBasePath, configPath); err == nil && !strings.HasPrefix(rel, "..") {
				configPath = rel
			}
		}
		profile.ConfigFilePath = configPath
		profile.NoConfigSave = noConfigSaveCheck.Checked
		profile.ExtraArgsDisabled = !applyExtraArgsCheck.Checked

		switch profile.LaunchMode {
		case "":
			profile.SavePath = ""
			profile.ServerIpPort = ""
		case "multiplayer":
			profile.SavePath = ""
		default:
			profile.ServerIpPort = ""
		}

		// Snapshot what the save overwrites so a failed write can be undone in full;
		// otherwise a later, unrelated save would persist the discarded edit.
		var prevProfile domain.Profile
		if !isNew {
			prevProfile = um.Config.Profiles[profileIdx]
		}
		prevAutoLaunch := um.Config.AutoLaunchProfile
		prevSelected := um.SelectedProfileName

		savedIdx := profileIdx
		if isNew {
			um.Config.Profiles = append(um.Config.Profiles, profile)
			savedIdx = len(um.Config.Profiles) - 1
		} else {
			um.Config.Profiles[profileIdx] = profile
		}
		um.Config.AutoLaunchProfile = carryForwardAutoLaunch(oldProfileName, profile.Name, um.Config.AutoLaunchProfile)
		um.SelectedProfileName = profile.Name

		if !um.saveConfigOrWarn() {
			if isNew {
				um.Config.Profiles = um.Config.Profiles[:savedIdx]
			} else {
				um.Config.Profiles[profileIdx] = prevProfile
			}
			um.Config.AutoLaunchProfile = prevAutoLaunch
			um.SelectedProfileName = prevSelected
			return
		}
		hideEditor()
		if runAfter {
			// Launch through the rebuilt main view so it honours AutoOpenLog and shows the launch band.
			um.pendingLaunchIdx = savedIdx
		}
		um.setView(um.makeMainView())
		um.runPendingLaunch()
		// Save & run gives the new launch its own auto-close decision.
		um.tryAutoClose()
	}
	commitSave = func() { saveProfile(false) }

	generalScroll := container.NewVScroll(container.NewVBox(
		NewSectionTitle(messages.Text("editor.identity")),
		widget.NewLabel(messages.Text("editor.name")), nameEntry,
		widget.NewLabel(messages.Text("profile.client")), clientSelect.Container,
		versionGroup,
		customFolderGroup,
	))

	launchScroll := container.NewVScroll(container.NewVBox(
		NewSectionTitle(messages.Text("editor.how_should_the_game_start")),
		modeSelect.Container,
		widget.NewSeparator(),
		optionsStack,
	))

	advancedScroll := container.NewVScroll(container.NewVBox(
		NewSectionTitle(messages.Text("editor.openttd_config_behaviour")),
		widget.NewLabel(messages.Text("editor.config_file_override_optional")),
		container.NewBorder(nil, nil, nil, browseConfigBtn, configFileEntry),
		noConfigSaveCheck,
		widget.NewSeparator(),
		NewSectionTitle(messages.Text("editor.newgrf_scan_behaviour")),
		widget.NewLabel(messages.Text("editor.how_openttd_scans_and_loads_newgrfs")),
		container.NewHBox(newgrfRadio.Container),
		widget.NewSeparator(),
		NewSectionTitle(messages.Text("editor.custom_command_line_arguments")),
		applyExtraArgsCheck,
		widget.NewLabel(messages.Text("editor.extra_flags_to_pass_to_the")),
		extraArgsEntry,
	))

	tabs := newDialogTabs([]dialogTab{
		{messages.Text("editor.general"), theme.InfoIcon(), generalScroll},
		{messages.Text("profile.launch"), theme.MediaPlayIcon(), launchScroll},
		{messages.Text("profile.advanced"), theme.SettingsIcon(), advancedScroll},
	}, onEscape)

	form := container.NewBorder(statusLabel, nil, nil, nil, tabs)

	saveBtn = newDialogButton(messages.Text("action.save"), func() { saveProfile(false) }, onEscape)
	saveAndRunBtn = newDialogButton(messages.Text("editor.save_run"), func() { saveProfile(true) }, onEscape)
	if isNew {
		saveBtn.SetText(messages.Text("action.create"))
		saveAndRunBtn.SetText(messages.Text("editor.create_run"))
	}

	// Dirty state compares live widget values to a baseline, as the settings dialog
	// does, so Cancel and Escape can ask before discarding edits.
	type profileSnapshot struct {
		name, client, version, customFolder, mode                 string
		ipPort, serverPass, companyNum, companyPass               string
		savePath, extraArgs, configFile, newgrf, autoLatestFilter string
		noConfigSave, applyExtraArgs, includeSubfolders           bool
	}
	current := func() profileSnapshot {
		return profileSnapshot{
			name: nameEntry.Text, client: clientSelect.Selected, version: versionEntry.Text,
			customFolder: customFolderEntry.Text, mode: modeSelect.Selected,
			ipPort: ipPortEntry.Text, serverPass: serverPassEntry.Text,
			companyNum: companyNumEntry.Text, companyPass: companyPassEntry.Text,
			savePath: savePathEntry.Text, extraArgs: extraArgsEntry.Text, configFile: configFileEntry.Text,
			newgrf: newgrfRadio.Selected, autoLatestFilter: autoLatestFilterRadio.Selected,
			noConfigSave: noConfigSaveCheck.Checked, applyExtraArgs: applyExtraArgsCheck.Checked,
			includeSubfolders: includeSubfoldersCheck.Checked,
		}
	}
	baseline := current()
	isDirty := func() bool { return current() != baseline }

	hideEditor = func() {
		// Stop the pending path check; its result would land in widgets that are gone.
		if pathCheckTimer != nil {
			pathCheckTimer.Stop()
		}
		pathCheckGuard.next()
		um.editorOverlay = nil
		um.editorOnEscape = nil
		um.editsPending = nil
		editDialog.Hide()
	}
	cancelEdit := func() {
		hideEditor()
		um.unseenLaunch = nil // cancelling reveals the settled band without rebuilding the view
		um.tryAutoClose()
	}
	cancelOrConfirm = func() {
		if !isDirty() {
			cancelEdit()
			return
		}
		um.newConfirmDialog(messages.Text("dialog.discard.title"), messages.Text("action.discard"), messages.Text("action.keep_editing"),
			messages.Text("editor.you_have_unsaved_changes_to_this"),
			func(discard bool) {
				if discard {
					cancelEdit()
				}
			}).Show()
	}
	cancelBtn := newDialogButton(messages.Text("action.cancel"), cancelOrConfirm, onEscape)

	updateState = func() {
		ok, message := validate()
		if ok {
			saveBtn.Enable()
			saveAndRunBtn.Enable()
		} else {
			saveBtn.Disable()
			saveAndRunBtn.Disable()
		}
		setStatus(ok, message)
		if refreshDirty != nil {
			refreshDirty()
		}
	}
	for _, entry := range []*dialogEntry{nameEntry, savePathEntry, ipPortEntry, serverPassEntry, companyNumEntry, companyPassEntry, configFileEntry, customFolderEntry} {
		entry.OnChanged = func(string) {
			updateState()
		}
	}
	extraArgsEntry.OnChanged = func(string) {
		updateState()
	}
	versionEntry.OnChanged = func(string) {
		updateState()
	}
	updateState()

	dialogTitle := messages.Text("editor.edit_profile")
	if isNew {
		dialogTitle = messages.Text("editor.create_profile")
	}
	editDialog = NewModalDialog(um.Window.Canvas(), dialogTitle, form, cancelBtn, saveBtn, saveAndRunBtn)
	editDialog.Resize(fyne.NewSize(850, 600))

	// Scope the Escape handler to this overlay by identity; hideEditor clears it.
	um.editorOverlay = editDialog
	um.editorOnEscape = cancelOrConfirm
	um.editsPending = isDirty

	titleLabel := findTitleLabel(editDialog.Content, dialogTitle)
	refreshDirty = func() {
		dirty := isDirty()
		if dirty {
			saveBtn.Importance = widget.HighImportance // one accent action per dialog; Save & run stays secondary
			saveAndRunBtn.Importance = widget.MediumImportance
		} else {
			saveBtn.Importance = widget.MediumImportance
			saveAndRunBtn.Importance = widget.MediumImportance
		}
		saveBtn.Refresh()
		saveAndRunBtn.Refresh()
		if titleLabel != nil {
			if dirty {
				titleLabel.SetText(messages.Text("dialog.unsaved_title", messages.Values{"Title": dialogTitle}))
			} else {
				titleLabel.SetText(dialogTitle)
			}
		}
	}
	refreshDirty()

	editDialog.Show()
	um.Window.Canvas().Focus(nameEntry)
}
