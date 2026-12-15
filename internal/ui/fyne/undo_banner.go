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

// performDelete removes the selected profile, selects a neighbour, and arms the
// undo offer. A delete that can't be saved is rolled back, so memory matches disk.
func (mv *mainView) performDelete() {
	um := mv.um
	deleted, deletedIdx := um.Config.Profiles[mv.selectedIdx], mv.selectedIdx
	before := um.Config.Profiles
	um.Config.Profiles = slices.Concat(before[:deletedIdx], before[deletedIdx+1:]) // a copy, so before stays intact
	if !um.saveConfigOrWarn() {
		um.Config.Profiles = before
		return
	}

	nextIdx := mv.selectedIdx
	if nextIdx >= len(um.Config.Profiles) {
		nextIdx = len(um.Config.Profiles) - 1
	}

	mv.selectedIdx = nextIdx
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
	mv.armUndo(deleted, deletedIdx)
	mv.showUndoBanner(deleted)
}

func (mv *mainView) showUndoBanner(deleted domain.Profile) {
	mv.undoLabel.SetText(messages.Text("profiles.deleted", messages.Values{"Name": deleted.Name}))
	mv.undoBand.Show()
	mv.undoBand.Refresh()

	// startAsync lets tests drive a delete without leaving a timer running.
	gen := mv.undoGen
	mv.um.startAsync(func() {
		time.Sleep(10 * time.Second)
		fyne.Do(func() {
			if mv.shouldAutoHideUndo(gen) {
				mv.hideUndoBanner()
			}
		})
	})
}

// armUndo records the pending restore; a later deletion replaces it.
func (mv *mainView) armUndo(deleted domain.Profile, idx int) {
	mv.undoProfile = &deleted
	mv.undoIdx = idx
	mv.undoGen++
}

// shouldAutoHideUndo reports whether the timer started for gen may still hide the
// banner, which holds only while no later deletion has bumped undoGen.
func (mv *mainView) shouldAutoHideUndo(gen int) bool {
	return gen == mv.undoGen
}

func (mv *mainView) hideUndoBanner() {
	mv.undoProfile = nil
	mv.undoBand.Hide()
}

// undoDelete puts the pending profile back at its old index and reselects it. A
// failed save rolls the restore back, so memory matches disk while the banner
// still offers the undo.
func (mv *mainView) undoDelete() {
	um := mv.um
	if mv.undoProfile == nil {
		return
	}
	restored := *mv.undoProfile
	restored.Name = restoredProfileName(um.Config.Profiles, restored.Name)
	before := um.Config.Profiles
	um.Config.Profiles = restoreProfileAt(before, restored, mv.undoIdx)
	if !um.saveConfigOrWarn() {
		um.Config.Profiles = before
		return
	}
	mv.hideUndoBanner()

	um.SelectedProfileName = restored.Name
	mv.selectedIdx = indexOfProfileByName(um.Config.Profiles, restored.Name)
	mv.recomputeVisible()
	// The filter may have changed since the delete; clear it so the restored profile is visible.
	if mv.displayPos(mv.selectedIdx) < 0 {
		mv.filterText = ""
		mv.searchEntry.SetText("")
		mv.recomputeVisible()
	}
	mv.profileList.Refresh()
	if d := mv.displayPos(mv.selectedIdx); d >= 0 {
		mv.profileList.Select(widget.ListItemID(d))
	} else {
		mv.profileList.UnselectAll()
	}
	mv.refreshDetails()
	mv.updateEmptyState()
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
