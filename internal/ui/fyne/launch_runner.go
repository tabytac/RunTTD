package fyne

import (
	"context"
	"runtime/debug"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/widget"

	apppkg "runttd/internal/app"
	"runttd/internal/domain"
	"runttd/internal/messages"
	"runttd/internal/platform"
)

type launchPipelineFunc func(ctx context.Context, cfg *domain.Config, profile domain.Profile, updateStatus func(string), onProgress platform.ProgressFunc, onPhase func(apppkg.LaunchPhase, string)) apppkg.LaunchResult

// startLaunch owns the feedback and cancellation state because a launch outlives its views.
func (um *UIManager) startLaunch(idx int) bool {
	if um.launchInProgress || idx < 0 || idx >= len(um.Config.Profiles) {
		return false
	}
	um.launchInProgress = true
	um.autoClosePending = false
	um.unseenLaunch = nil
	// Set here, past the guard, so a refused launch cannot touch the running one's flag.
	um.suppressAutoCloseOnce = um.suppressNextAutoClose
	um.suppressNextAutoClose = false
	profile := um.Config.Profiles[idx]
	um.activeLaunchProfile = &profile
	um.rememberLaunch(profile.Name)

	ctx, cancel := context.WithCancel(context.Background())
	um.launchCancel = cancel
	um.launchPhase = apppkg.LaunchPreparing
	um.publishLaunchStatus(messages.Text("launch.starting_profile", messages.Values{"Name": profile.Name}))
	if um.mainView != nil {
		um.mainView.adoptLaunch()
	}

	pipeline := um.launchPipeline
	if pipeline == nil {
		pipeline = um.launchProfile
	}
	cfg := um.snapshotConfig()
	um.startAsync(func() {
		result := apppkg.LaunchStartError
		defer func() {
			r := recover()
			if r != nil {
				um.Logger.Append(messages.Text("logs.panic", messages.Values{"Error": r, "Stack": string(debug.Stack())}))
			}
			fyne.Do(func() {
				if r != nil {
					um.publishLaunchStatus(messages.Text("launch.start_failed"))
				}
				um.finishLaunch(result, profile.Name)
			})
		}()
		defer cancel()
		lastPct := -1
		result = pipeline(ctx, cfg, profile,
			func(status string) { fyne.Do(func() { um.publishLaunchStatus(status) }) },
			func(done, total int64) {
				if total <= 0 {
					return
				}
				pct := int(done * 100 / total)
				if pct == lastPct {
					return
				}
				lastPct = pct
				fyne.Do(func() {
					um.launchPercent = pct
					um.refreshLaunchFeedback()
				})
			},
			func(phase apppkg.LaunchPhase, status string) {
				lastPct = -1
				// Close the Cancel gate on the UI thread before the worker can extract or start the game.
				fyne.DoAndWait(func() {
					um.launchPhase = phase
					um.publishLaunchStatus(status)
				})
			},
		)
	})
	return true
}

// rememberLaunch saves name as the profile to select next time. It builds on the
// last config agreed with disk, so nothing unsaved in this window is written too.
func (um *UIManager) rememberLaunch(name string) {
	if um.agreed == nil {
		um.agreed = um.snapshotConfig()
	}
	if !um.launchUnsaved.Load() {
		um.launchReplaced = um.agreed.LastProfile
	}
	path, base, local := um.ConfigPath, *um.agreed, *um.agreed
	// The merge skips a name that matches its base, but another window may have replaced it on disk.
	base.LastProfile, local.LastProfile = "", name
	um.Config.LastProfile = name
	um.agreed = &local // a save may still be reading the old one
	um.launchSaves.Add(1)
	um.startAsync(func() {
		defer um.launchSaves.Done()
		_, _, err := domain.SaveChanges(path, &base, &local)
		um.launchUnsaved.Store(err != nil)
		if err != nil {
			um.Logger.Append(messages.Text("logs.last_profile_save_failed", messages.Values{"Cause": err}))
		}
	})
}

func (um *UIManager) publishLaunchStatus(status string) {
	um.launchStatus = status
	um.launchPercent = -1
	um.refreshLaunchFeedback()
}

func (um *UIManager) canCancelLaunch() bool {
	return um.launchCancel != nil && um.launchPhase.Cancellable()
}

func (um *UIManager) cancelLaunch() {
	if um.canCancelLaunch() {
		um.launchCancel()
		um.launchCancel = nil
		um.refreshLaunchFeedback()
	}
}

func (um *UIManager) refreshLaunchFeedback() {
	if mv := um.mainView; mv != nil && mv.launchInProgress {
		mv.refreshLaunchFeedback()
	}
	if um.launchLogStatus != nil {
		status := um.launchStatus
		if um.launchPhase == apppkg.LaunchDownloading && um.launchPercent >= 0 {
			status = messages.Text("logs.downloading_progress", messages.Values{"Percent": um.launchPercent})
		}
		um.launchLogStatus.SetText(status)
	}
	if um.launchCancelBtn != nil {
		if um.canCancelLaunch() {
			um.launchCancelBtn.Show()
		} else {
			um.launchCancelBtn.Hide()
		}
	}
}

type launchOutcome struct {
	result apppkg.LaunchResult
	status string
}

func (um *UIManager) finishLaunch(result apppkg.LaunchResult, profileName string) {
	um.launchInProgress = false
	outcome := launchOutcome{result: result, status: um.launchStatus}
	if result == apppkg.LaunchStarted {
		outcome.status = messages.Text("launch.launched_profile", messages.Values{"Name": profileName})
	} else {
		um.suppressAutoCloseOnce = false // no game start will consume it
		if um.mainView == nil || um.shownView() != um.mainView.content || um.editorOverlay != nil {
			um.unseenLaunch = &outcome
		}
	}
	um.activeLaunchProfile = nil
	um.launchCancel = nil
	um.hideLaunchCancel()
	um.launchLogStatus = nil
	um.launchStatus = ""
	if um.mainView != nil {
		um.mainView.finishLaunch(outcome)
	}
}

// launchIndex starts the profile at idx, in the log view when AutoOpenLog is set.
// Run, Enter and the digit keys all go through it.
func (mv *mainView) launchIndex(idx int) {
	um := mv.um
	if idx < 0 || idx >= len(um.Config.Profiles) {
		um.showError(messages.Text("launch.select_a_profile_to_launch"))
		return
	}
	if um.Config.AutoOpenLog {
		um.showLogView(idx)
		return
	}
	if !um.startLaunch(idx) {
		um.showToast(messages.Text("launch.already_running"))
	}
}

func (mv *mainView) finishLaunch(outcome launchOutcome) {
	um := mv.um
	mv.launchInProgress = false
	mv.launchBand.Show()
	mv.launchPhase.SetText(outcome.status)
	mv.cancelBtn.Hide()
	mv.launchSpin.Hide()
	mv.launchBar.Hide()
	mv.launchLogsBtn.Hide()
	mv.updateButtonStates()
	if um.profileListRefresh != nil {
		um.profileListRefresh() // launchProfile already invalidated the disk cache on a fresh download
	}
	if outcome.result != apppkg.LaunchStarted {
		if outcome.result != apppkg.LaunchCancelled {
			mv.launchPhase.Importance = widget.DangerImportance
			mv.launchLogsBtn.Show()
		}
		mv.launchPhase.Refresh()
		return
	}
	mv.launchPhase.Importance = widget.MediumImportance
	mv.launchPhase.TextStyle = fyne.TextStyle{Bold: true}
	mv.launchPhase.Refresh()
	gen := mv.launchGen
	um.startDebounce(6*time.Second, func() {
		fyne.Do(func() {
			if mv.shouldAutoHide(gen) {
				mv.launchBand.Hide()
			}
		})
	})
}

func (mv *mainView) adoptLaunch() {
	mv.launchGen++
	mv.launchInProgress = true
	mv.launchPhase.Importance = widget.MediumImportance
	mv.launchPhase.TextStyle = fyne.TextStyle{}
	mv.launchLogsBtn.Hide()
	mv.launchBand.Show()
	mv.runBtn.Disable()
	mv.refreshLaunchFeedback()
}

func (mv *mainView) refreshLaunchFeedback() {
	um := mv.um
	mv.launchPhase.SetText(um.launchStatus)
	if um.launchPhase == apppkg.LaunchDownloading && um.launchPercent >= 0 {
		mv.launchSpin.Hide()
		mv.launchBar.Show()
		mv.launchBar.SetValue(float64(um.launchPercent) / 100)
	} else {
		mv.launchBar.Hide()
		mv.launchSpin.Show()
	}
	if um.canCancelLaunch() {
		mv.cancelBtn.Show()
	} else {
		mv.cancelBtn.Hide()
	}
	mv.launchBand.Refresh()
}

// shouldAutoHide reports whether the success timer for gen may still hide the
// band; a newer or running launch keeps it shown.
func (mv *mainView) shouldAutoHide(gen int) bool {
	return gen == mv.launchGen && !mv.launchInProgress
}
