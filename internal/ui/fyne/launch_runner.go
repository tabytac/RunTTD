package fyne

import (
	"context"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/widget"

	apppkg "runttd/internal/app"
	"runttd/internal/domain"
	"runttd/internal/messages"
	"runttd/internal/platform"
)

type launchPipelineFunc func(ctx context.Context, profile domain.Profile, updateStatus func(string), onProgress platform.ProgressFunc) apppkg.LaunchResult

// startLaunch runs the pipeline for the profile at idx. It owns the guard, cancel,
// status and completion because a launch outlives the view that starts it; onStatus
// and onProgress may be nil. It returns false when a launch is already running.
func (um *UIManager) startLaunch(idx int, onStatus func(string), onProgress platform.ProgressFunc) bool {
	if um.launchInProgress || idx < 0 || idx >= len(um.Config.Profiles) {
		return false
	}
	um.launchInProgress = true
	profile := um.Config.Profiles[idx]
	um.activeLaunchProfile = &profile

	ctx, cancel := context.WithCancel(context.Background())
	um.launchCancel = cancel

	emit := func(status string) {
		um.publishLaunchStatus(status)
		if onStatus != nil {
			onStatus(status)
		}
	}
	emit(messages.Text("launch.starting_profile", messages.Values{"Name": profile.Name}))

	pipeline := um.launchPipeline
	if pipeline == nil {
		pipeline = um.launchProfile
	}
	um.startAsync(func() {
		result := apppkg.LaunchStartError
		defer fyne.Do(func() {
			um.launchInProgress = false
			um.activeLaunchProfile = nil
			cancel()
			um.launchCancel = nil
			um.hideLaunchCancel() // a log view opened over this launch has its own Cancel showing
			um.finishLaunch(result, profile.Name)
		})
		result = pipeline(ctx, profile,
			func(status string) { fyne.Do(func() { emit(status) }) },
			func(done, total int64) {
				// The pipeline sends no status when extraction starts, so emit one; extraction cannot be cancelled.
				if total > 0 && done >= total {
					fyne.Do(func() {
						emit(messages.Text("launch.extracting"))
						um.hideLaunchCancel()
					})
				}
				if onProgress != nil {
					onProgress(done, total)
				}
			},
		)
	})
	return true
}

// publishLaunchStatus shows a launch's progress on the current view. A launch
// survives a view rebuild, such as saving an edit, so it cannot write to the
// widgets of the view that started it.
func (um *UIManager) publishLaunchStatus(status string) {
	um.launchStatus = status
	if um.mainView != nil {
		um.mainView.launchPhase.SetText(status)
	}
}

// finishLaunch settles the band and buttons on the current view once a launch
// ends, for the same reason publishLaunchStatus does not use captured widgets.
func (um *UIManager) finishLaunch(result apppkg.LaunchResult, profileName string) {
	um.launchStatus = ""
	if um.mainView != nil {
		um.mainView.finishLaunch(result, profileName)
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
	// um.launchInProgress guards both paths; mv.launchInProgress holds this view's band
	// state, kept apart because AutoOpenLog can change mid-launch.
	if um.launchInProgress {
		return // the visible band is the feedback; a toast overlay would block Cancel for 3s
	}
	mv.launchInProgress = true
	mv.launchGen++

	// Reset the band to the marquee before startLaunch publishes its first status.
	mv.launchLogsBtn.Hide()
	mv.launchBar.Hide()
	mv.launchSpin.Show()
	mv.launchPhase.Importance = widget.MediumImportance
	mv.launchPhase.TextStyle = fyne.TextStyle{}

	lastPct := -1
	um.startLaunch(idx, nil, func(done, total int64) {
		if total <= 0 {
			return // unknown size, so stay on the marquee
		}
		if done >= total {
			fyne.Do(func() {
				mv.launchBar.Hide()
				mv.launchSpin.Show()
				mv.cancelBtn.Hide() // extraction cannot be cancelled
			})
			return
		}
		pct := int(done * 100 / total)
		if pct == lastPct {
			return // throttle to whole-percent steps
		}
		lastPct = pct
		fyne.Do(func() {
			mv.launchSpin.Hide()
			mv.launchBar.Show()
			mv.launchBar.SetValue(float64(done) / float64(total))
		})
	})

	mv.launchBand.Show()
	mv.launchBand.Refresh()
	mv.runBtn.Disable()
	if um.launchCancel != nil {
		mv.launchCancel = um.launchCancel
		mv.cancelBtn.Show()
	}
}

// finishLaunch settles the band and buttons once a launch ends. It runs on the
// current view, which may not be the one that started the launch.
func (mv *mainView) finishLaunch(result apppkg.LaunchResult, profileName string) {
	um := mv.um
	mv.launchInProgress = false
	mv.launchCancel = nil
	mv.cancelBtn.Hide()
	mv.launchSpin.Hide()
	mv.launchBar.Hide()
	mv.runBtn.Enable()
	mv.updateButtonStates()
	if result != apppkg.LaunchStarted {
		if result != apppkg.LaunchCancelled {
			mv.launchPhase.Importance = widget.DangerImportance
			mv.launchLogsBtn.Show()
		}
		mv.launchPhase.Refresh()
		return
	}
	mv.launchPhase.Importance = widget.MediumImportance
	mv.launchPhase.TextStyle = fyne.TextStyle{Bold: true}
	mv.launchPhase.SetText(messages.Text("launch.launched_profile", messages.Values{"Name": profileName}))
	mv.launchPhase.Refresh()
	if um.profileListRefresh != nil {
		um.profileListRefresh() // launchProfile already invalidated the disk cache on a fresh download
	}
	gen := mv.launchGen
	go func() {
		time.Sleep(6000 * time.Millisecond)
		fyne.Do(func() {
			if mv.shouldAutoHide(gen) {
				mv.launchBand.Hide()
			}
		})
	}()
}

// adoptLaunch shows a running launch in a newly built view: the band, its Cancel
// and a disabled Run. Without it the view offers an enabled Run that does nothing
// and no way to cancel the download.
func (mv *mainView) adoptLaunch() {
	um := mv.um
	mv.launchInProgress = true
	mv.launchPhase.Importance = widget.MediumImportance
	mv.launchPhase.SetText(um.launchStatus)
	// Stay on the marquee; download progress reports to the view that started the launch.
	mv.launchLogsBtn.Hide()
	mv.launchBar.Hide()
	mv.launchSpin.Show()
	mv.launchBand.Show()
	if um.launchCancel != nil {
		mv.launchCancel = um.launchCancel
		mv.cancelBtn.Show()
	}
	mv.runBtn.Disable()
}

// shouldAutoHide reports whether the success timer for gen may still hide the
// band; a newer or running launch keeps it shown.
func (mv *mainView) shouldAutoHide(gen int) bool {
	return gen == mv.launchGen && !mv.launchInProgress
}
