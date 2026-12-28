package fyne

import (
	"os"
	"slices"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/driver"
	"fyne.io/fyne/v2/widget"

	"runttd/internal/domain"
	"runttd/internal/messages"
	"runttd/internal/platform"
)

func (um *UIManager) saveConfigOrWarn(next *domain.Config, selected string, saved func()) {
	base := um.agreed
	if base == nil {
		base = um.snapshotConfig()
	}
	path := um.ConfigPath
	closeAfter := false
	um.Window.SetCloseIntercept(func() { closeAfter = true })
	stack := um.Window.Canvas().Overlays()
	// The top overlay takes input. Keep it empty so quick saves don't flash.
	blocker := container.NewStack()
	um.saveOverlay = blocker
	stack.Add(blocker)
	timer := um.startDebounce(300*time.Millisecond, func() {
		fyne.Do(func() {
			if um.saveOverlay == blocker {
				blocker.Resize(um.Window.Canvas().Size())
				blocker.Add(container.NewCenter(widget.NewCard("", "", widget.NewLabel(messages.Text("config.saving")))))
			}
		})
	})
	write := func() func() {
		// A launch saved after a rename could no longer find its profile.
		um.launchSaves.Wait()
		from := *base
		if um.launchUnsaved.Load() {
			from.LastProfile = "" // makes the launch one of this save's changes
		}
		merged, positions, err := domain.SaveChanges(path, &from, next)
		if err == nil {
			um.launchUnsaved.Store(false)
		}
		return func() {
			if timer != nil {
				timer.Stop()
			}
			// Fyne also removes the overlays above this one, including launch errors.
			overlays := stack.List()
			var above []fyne.CanvasObject
			if i := slices.Index(overlays, fyne.CanvasObject(blocker)); i >= 0 {
				above = slices.Clone(overlays[i+1:])
				stack.Remove(blocker)
			}
			um.saveOverlay = nil
			um.Window.SetCloseIntercept(um.closeWindow)
			if err != nil {
				msg := "settings.save_failed"
				if um.Config.FirstRun {
					msg = "settings.save_initial_failed"
				}
				um.showErrorDialog(messages.Wrap(msg, err, messages.Values{"Path": path}))
				if um.refreshAppearance != nil {
					um.refreshAppearance()
				}
			} else {
				um.adoptConfig(next, merged, positions, selected)
				if saved != nil {
					saved()
				}
				if closeAfter {
					um.closeWindow()
				}
			}
			for _, overlay := range above {
				stack.Add(overlay)
			}
			if ask := um.afterSaveQuestion; ask != nil {
				um.afterSaveQuestion = nil
				ask()
			}
			if err == nil {
				um.tryAutoClose()
			}
		}
	}
	if um.runSave != nil {
		um.runSave(write)
	} else {
		go func() { fyne.Do(write()) }()
	}
}

// closeWindow is the close button's handler. Unsaved edits ask first.
func (um *UIManager) closeWindow() {
	if um.editsPending == nil || !um.editsPending() {
		um.Window.Close()
		return
	}
	// The taskbar can close a minimised window, which would hide the question.
	if w, ok := um.Window.(driver.NativeWindow); ok {
		w.RunNative(func(context any) {
			if c, ok := context.(driver.WindowsWindowContext); ok {
				platform.RestoreWindow(c.HWND)
			}
		})
	}
	// Escape can hide the question without an answer, so look for it on screen.
	if !slices.Contains(um.Window.Canvas().Overlays().List(), um.discardQuestion) {
		um.askDiscard()
	}
	um.closeOnDiscard = true
}

// confirmDiscard asks before losing a form's edits. After the close button,
// discarding also closes the window.
func (um *UIManager) confirmDiscard(msg string, discard func()) {
	um.closeOnDiscard = false
	um.newConfirmDialog(messages.Text("dialog.discard.title"), messages.Text("action.discard"), messages.Text("action.keep_editing"), msg,
		func(ok bool) {
			switch {
			case ok && um.closeOnDiscard:
				um.Window.Close()
			case ok:
				discard()
			}
		}).Show()
	um.discardQuestion = um.Window.Canvas().Overlays().Top()
}

func (um *UIManager) refreshConfig() {
	if um.Config.FirstRun || um.saveOverlay != nil {
		return
	}
	base, path, prev := um.agreed, um.ConfigPath, um.lastStat
	if base == nil {
		base = um.snapshotConfig()
		um.agreed = base
	}
	um.startAsync(func() {
		info, err := os.Stat(path)
		if err != nil || prev != nil && prev.Size() == info.Size() && prev.ModTime() == info.ModTime() {
			return
		}
		disk, err := domain.LoadConfig(path)
		if err != nil {
			return
		}
		fyne.Do(func() {
			if um.agreed != base || um.saveOverlay != nil {
				return
			}
			normaliseTheme(disk)
			local := um.snapshotConfig()
			// Any other name on disk is a newer launch from another window.
			if um.launchUnsaved.Load() && disk.LastProfile == um.launchReplaced {
				disk.LastProfile = local.LastProfile
			}
			merged, positions := domain.MergeConfig(base, local, disk)
			um.adoptConfig(local, merged, positions, um.SelectedProfileName)
			// Keeping a valid folder over a blank isn't a local edit.
			if disk.FirstRun {
				disk.ParentDir, disk.DocsBasePath = merged.ParentDir, merged.DocsBasePath
			}
			um.agreed = disk
			um.lastStat = info
		})
	})
}

func (um *UIManager) adoptConfig(local, merged *domain.Config, positions []int, selected string) {
	remap := func(i int) int {
		if i < 0 || i >= len(positions) {
			return -1
		}
		return positions[i]
	}
	idx := remap(indexOfProfileByName(local.Profiles, selected))
	um.SelectedProfileName = ""
	if idx >= 0 {
		um.SelectedProfileName = merged.Profiles[idx].Name
	}
	if um.pendingLaunchIdx >= 0 {
		um.pendingLaunchIdx = remap(um.pendingLaunchIdx)
		if um.pendingLaunchIdx < 0 {
			um.suppressNextAutoClose = false
		}
	}
	if um.undoProfile != nil && um.undoIdx < len(positions) && remap(um.undoIdx) >= 0 {
		um.undoIdx = positions[um.undoIdx]
	}
	old := *um.Config
	*um.Config = *merged
	// A theme change redraws the list at once, so its rows must match first.
	if um.mainView != nil {
		um.mainView.recomputeVisible()
	}
	um.lastStat = nil
	um.verbose.Store(merged.Verbose)
	normaliseTheme(um.Config)
	um.agreed = um.snapshotConfig()
	if old.ThemeVariant != um.Config.ThemeVariant || old.AccentPreset != um.Config.AccentPreset {
		if theme, ok := um.App.Settings().Theme().(*LauncherTheme); ok {
			theme.UpdateAccent(um.Config.AccentPreset, um.Config.ThemeVariant)
		}
	}
	if um.refreshAppearance != nil {
		um.refreshAppearance()
	}
	if old.ParentDir != merged.ParentDir || old.SubfolderPerClient != merged.SubfolderPerClient ||
		old.OSType != merged.OSType || old.JgrppApiUrl != merged.JgrppApiUrl ||
		old.VanillaMirror != merged.VanillaMirror || old.NightlyMirror != merged.NightlyMirror {
		um.diskLookups.invalidate()
		um.upstream.invalidate()
		um.versionLists.invalidate()
	}
	if mv := um.mainView; mv != nil {
		if !slices.Equal(old.Profiles, merged.Profiles) {
			um.LastListSelectID = -1
			um.LastListSelectAt = time.Time{}
		}
		mv.selectedIdx = idx
		mv.profileList.Refresh()
		if d := mv.displayPos(idx); d >= 0 {
			mv.profileList.Select(widget.ListItemID(d))
		} else {
			mv.profileList.UnselectAll()
			mv.selectedIdx = idx
			if idx >= 0 {
				um.SelectedProfileName = merged.Profiles[idx].Name
			}
		}
		mv.refreshDetails()
		mv.updateEmptyState()
	}
}

func normaliseTheme(cfg *domain.Config) {
	if cfg.AccentPreset < 0 || cfg.AccentPreset >= len(ThemePresets) {
		cfg.AccentPreset = 0
	}
	if cfg.ThemeVariant == "" {
		cfg.ThemeVariant = "dark"
	}
}
