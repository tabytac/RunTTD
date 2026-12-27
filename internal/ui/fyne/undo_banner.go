package fyne

import (
	"slices"
	"time"

	"fyne.io/fyne/v2"

	"fyne.io/fyne/v2/widget"

	"runttd/internal/domain"
	"runttd/internal/messages"
)

// deleteRepeatGap is how long after a Delete press or tap another one is ignored.
// Holding the key auto-repeats and a double-click taps twice, but undo covers only
// the newest deletion. It is longer than the usual key-repeat delay.
const deleteRepeatGap = time.Second

const undoDuration = 10 * time.Second

// deleteSelected removes the selected profile without asking, since the undo offer
// covers mistakes. It refuses the last profile; updateButtonStates already
// disables Delete there.
func (mv *mainView) deleteSelected() {
	um := mv.um
	now := time.Now()
	repeat := now.Sub(mv.lastDelete) < deleteRepeatGap
	mv.lastDelete = now // an ignored repeat still counts, so a held key never deletes again
	if repeat || mv.selectedIdx < 0 {
		return
	}
	if len(um.Config.Profiles) <= 1 {
		um.showError(messages.Text("profiles.cannot_delete_the_last_profile"))
		return
	}
	mv.performDelete()
}

// Deleting the startup profile turns startup off, or a later namesake would inherit it.
func (mv *mainView) performDelete() {
	um := mv.um
	deleted, deletedIdx := um.Config.Profiles[mv.selectedIdx], mv.selectedIdx
	next := um.snapshotConfig()
	wasStartup := next.AutoLaunchProfile != "" && deleted.Name == next.AutoLaunchProfile
	wasLast := next.LastProfile != "" && deleted.Name == next.LastProfile
	next.Profiles = slices.Delete(next.Profiles, deletedIdx, deletedIdx+1)
	if wasStartup {
		next.AutoLaunchProfile = ""
	}
	if wasLast {
		next.LastProfile = ""
	}
	neighbour := next.Profiles[min(deletedIdx, len(next.Profiles)-1)].Name
	if !mv.matchesFilter(neighbour) {
		neighbour = "" // a hidden selection could be run or deleted unseen
	}
	um.saveConfigOrWarn(next, neighbour, func() {
		mv.lastDelete = time.Now() // key repeats during the save never reached deleteSelected
		if indexOfProfileByName(um.Config.Profiles, deleted.Name) >= 0 {
			return
		}
		um.armUndo(deleted, deletedIdx, wasStartup, wasLast)
		mv.refreshUndoBanner()
	})
}

func (um *UIManager) armUndo(deleted domain.Profile, idx int, wasStartup, wasLast bool) {
	um.undoProfile = &deleted
	um.undoIdx = idx
	um.undoStartup = wasStartup
	um.undoLast = wasLast
	um.undoGen++
	um.undoDeadline = time.Now().Add(undoDuration)
	gen := um.undoGen
	um.startDebounce(undoDuration, func() {
		fyne.Do(func() {
			if gen == um.undoGen {
				um.undoProfile = nil
				if um.mainView != nil {
					um.mainView.undoBand.Hide()
				}
			}
		})
	})
}

func (um *UIManager) canUndo() bool {
	// The deadline can pass while the timer callback waits for the UI thread.
	return um.undoProfile != nil && time.Now().Before(um.undoDeadline)
}

func (mv *mainView) refreshUndoBanner() {
	if !mv.um.canUndo() {
		mv.undoBand.Hide()
		return
	}
	mv.undoLabel.SetText(messages.Text("profiles.deleted", messages.Values{
		"Name": mv.um.undoProfile.Name, "Modifier": modifierName(fyne.KeyModifierShortcutDefault),
	}))
	mv.undoBand.Show()
	mv.undoBand.Refresh()
}

// A newer choice of startup profile takes precedence over Undo.
func (mv *mainView) undoDelete() {
	um := mv.um
	if !um.canUndo() {
		return
	}
	restored := *um.undoProfile
	restored.Name = restoredProfileName(um.Config.Profiles, restored.Name)
	next := um.snapshotConfig()
	next.Profiles = restoreProfileAt(next.Profiles, restored, um.undoIdx)
	if um.undoStartup && next.AutoLaunchProfile == "" {
		next.AutoLaunchProfile = restored.Name
	}
	if um.undoLast && next.LastProfile == "" {
		next.LastProfile = restored.Name
	}
	um.saveConfigOrWarn(next, restored.Name, func() {
		um.undoProfile = nil
		mv.undoBand.Hide()
		if mv.displayPos(mv.selectedIdx) < 0 {
			name := um.SelectedProfileName
			mv.filterText = ""
			mv.searchEntry.SetText("")
			mv.recomputeVisible()
			mv.selectProfile(indexOfProfileByName(um.Config.Profiles, name))
			if d := mv.displayPos(mv.selectedIdx); d >= 0 {
				mv.profileList.Select(widget.ListItemID(d))
			}
			mv.updateEmptyState()
		}
	})
}

// restoreProfileAt returns a new slice with p inserted at idx, clamped to the ends.
// It leaves profiles unchanged so a caller can roll back to it.
func restoreProfileAt(profiles []domain.Profile, p domain.Profile, idx int) []domain.Profile {
	if idx < 0 {
		idx = 0
	}
	if idx > len(profiles) {
		idx = len(profiles)
	}
	out := make([]domain.Profile, 0, len(profiles)+1)
	out = append(out, profiles[:idx]...)
	out = append(out, p)
	out = append(out, profiles[idx:]...)
	return out
}
