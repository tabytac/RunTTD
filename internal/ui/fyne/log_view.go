package fyne

import (
	"context"
	"fmt"
	"strings"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/data/binding"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"

	apppkg "runttd/internal/app"
	"runttd/internal/domain"
	"runttd/internal/platform"
)

// OnStarted implements ProcessObserver.
func (um *UIManager) OnStarted() {
	um.OnOpenTTDStarted()
}

func (um *UIManager) showToast(message string) {
	toast := widget.NewLabel(message)
	toast.Alignment = fyne.TextAlignCenter
	toast.Truncation = fyne.TextTruncateEllipsis

	content := container.NewPadded(toast)
	pop := widget.NewPopUp(content, um.Window.Canvas())
	if um.toasts == nil {
		um.toasts = map[fyne.CanvasObject]bool{}
	}
	um.toasts[pop] = true

	// Cap the width at the window's, so a long message truncates instead of starting off the left edge.
	size := um.Window.Content().Size()
	textW := fyne.MeasureText(message, theme.TextSize(), toast.TextStyle).Width
	popWidth := min(textW+4*theme.InnerPadding(), size.Width-2*theme.InnerPadding())
	pop.Resize(fyne.NewSize(popWidth, pop.MinSize().Height))
	pop.ShowAtPosition(fyne.NewPos((size.Width-popWidth)/2, size.Height-60))

	go func() {
		time.Sleep(3 * time.Second)
		fyne.Do(func() {
			delete(um.toasts, pop)
			pop.Hide()
		})
	}()
}

// hideLaunchCancel hides the Cancel button of the log view on screen, if any.
func (um *UIManager) hideLaunchCancel() {
	if um.launchCancelBtn != nil {
		um.launchCancelBtn.Hide()
		um.launchCancelBtn = nil
	}
}

// openingLaunchStatus is the status a log view opens on. Opening the view does not
// restart a launch in flight, so it shows that launch's progress, not a fixed line.
func (um *UIManager) openingLaunchStatus(isLaunch bool) string {
	if isLaunch && um.launchInProgress && um.launchStatus != "" {
		return um.launchStatus
	}
	return "Preparing launch"
}

// launchViewProfileIdx redirects a log view request to the launch in flight. The
// view will not start the requested profile, so describing it would label one
// launch's logs with another launch's details.
func (um *UIManager) launchViewProfileIdx(requested int) int {
	if requested >= 0 && um.launchInProgress && um.launchProfileIdx >= 0 && um.launchProfileIdx < len(um.Config.Profiles) {
		return um.launchProfileIdx
	}
	return requested
}

// showLogView shows live logs, and launches the profile when profileIdx is not negative.
func (um *UIManager) showLogView(profileIdx int) {
	var profile domain.Profile
	isLaunch := profileIdx >= 0
	profileIdx = um.launchViewProfileIdx(profileIdx)
	if isLaunch {
		profile = um.Config.Profiles[profileIdx]
	}

	statusBinding := binding.NewString()
	_ = statusBinding.Set(um.openingLaunchStatus(isLaunch))

	var summaryObj fyne.CanvasObject
	if isLaunch {
		summary := widget.NewLabel(fmt.Sprintf("Profile: %s\nVersion: %s\nSave path: %s\nServer: %s", profile.Name, valueOrDefault(profile.Version, "latest"), valueOrDefault(profile.SavePath, "(none)"), valueOrDefault(profile.ServerIpPort, "(none)")))
		summary.Wrapping = fyne.TextWrapWord
		summaryObj = widget.NewCard("Launching", "Current launch context", summary)
	}

	statusLabel := widget.NewLabelWithData(statusBinding)
	statusLabel.Wrapping = fyne.TextWrapWord
	statusObj := widget.NewCard("Status", "Background operations", statusLabel)
	if !isLaunch {
		statusObj.Hide()
	}

	logBox := newLogList(um.routeViewKey)

	// Poll the logger's change counter; an unchanged buffer costs nothing, and a full
	// fixed-length one still shows new lines.
	var lastSeq uint64
	updateLogDisplay := func() {
		seq := um.Logger.Seq()
		if seq == lastSeq {
			return
		}
		lastSeq = seq
		logs := um.Logger.GetAll()
		fyne.Do(func() { logBox.setLines(logs) })
	}
	updateLogDisplay()

	done := make(chan struct{})
	go func() {
		ticker := time.NewTicker(500 * time.Millisecond)
		defer ticker.Stop()
		for {
			select {
			case <-ticker.C:
				updateLogDisplay()
			case <-done:
				return
			}
		}
	}()

	// Leaving mid-launch is allowed: the launch goroutine outlives this view.
	back := func() {
		select {
		case <-done:
		default:
			close(done)
		}
		um.viewEscape = nil
		um.viewScroll = nil
		um.Window.SetContent(um.makeMainView())
	}
	closeBtn := newDialogButton("Back to profiles", back, um.runViewEscape)

	var copyBtn *dialogButton
	copyBtn = newDialogButton("Copy to clipboard", func() {
		um.App.Clipboard().SetContent(strings.Join(um.Logger.GetAll(), "\n"))
		um.showCopied(&copyBtn.Button)
	}, um.runViewEscape)
	copyBtn.Icon = theme.ContentCopyIcon()

	clearBtn := newDialogButton("Clear logs", func() {
		confirmDlg := um.newConfirmDialog("Clear logs?", "Clear", "Cancel",
			"Remove all messages from this view? Any log file on disk stays as it is.",
			func(ok bool) {
				if !ok {
					return
				}
				um.Logger.Clear()
				logBox.setLines(nil) // at once, rather than on the next poll
				um.showToast("Logs cleared")
			})
		confirmDlg.SetConfirmImportance(widget.DangerImportance)
		confirmDlg.Show()
	}, um.runViewEscape)
	clearBtn.Icon = theme.ContentClearIcon()

	cancelBtn := newDialogButton("Cancel", func() {
		if um.launchCancel != nil {
			um.launchCancel()
		}
	}, um.runViewEscape)
	cancelBtn.Importance = widget.DangerImportance
	cancelBtn.Hide()

	top := container.NewVBox()
	if isLaunch {
		top.Add(summaryObj)
		top.Add(statusObj)
	}

	content := container.NewBorder(
		top,
		container.NewHBox(closeBtn, copyBtn, clearBtn, cancelBtn),
		nil,
		nil,
		logBox,
	)

	um.viewEscape = back
	um.viewScroll = func(ev *fyne.KeyEvent) bool {
		page := logBox.Size().Height * 0.9
		switch ev.Name {
		case fyne.KeyPageUp:
			logBox.scrollBy(-page)
		case fyne.KeyPageDown:
			logBox.scrollBy(page)
		case fyne.KeyHome:
			logBox.ScrollToTop()
		case fyne.KeyEnd:
			logBox.pinBottom()
		default:
			return false
		}
		return true
	}
	um.Window.SetContent(content)

	// Launch through the shared runner, as the profile view does; only the status binding is this view's own.
	if isLaunch {
		lastPct := -1
		started := um.startLaunch(profileIdx, func(status string) {
			// binding.String.Set is documented safe from any goroutine.
			_ = statusBinding.Set(status)
		}, func(done, total int64) {
			if total <= 0 || done >= total {
				return // unknown size or extracting; the status callback reports those
			}
			pct := int(done * 100 / total)
			if pct == lastPct {
				return // throttle to whole-percent steps
			}
			lastPct = pct
			_ = statusBinding.Set(fmt.Sprintf("Downloading… %d%%", pct))
		})
		if !started {
			// um.launchCancel still targets the running launch, so Cancel works here though its progress does not show.
			um.showToast("A launch is already running")
		}
		um.launchCancelBtn = cancelBtn
		cancelBtn.Show()
	}
}

// launchProfile adapts the app-layer pipeline to this UIManager. Cancelling ctx,
// which the Cancel button does, stops only the version check, download and extract.
func (um *UIManager) launchProfile(ctx context.Context, profile domain.Profile, updateStatus func(status string), onProgress platform.ProgressFunc, onError func()) {
	apppkg.LaunchProfile(ctx, profile, apppkg.LaunchDeps{
		Config:           um.snapshotConfig(),
		Logger:           um.Logger,
		Observer:         um,
		UpdateStatus:     updateStatus,
		OnProgress:       onProgress,
		OnError:          onError,
		InvalidateCaches: func() { um.diskLookups.invalidate() },
		Confirm:          um.confirmVeryOldVersion,
	})
}

// confirmVeryOldVersion asks whether to download a build that needs manual setup
// and blocks until the user answers. Callers run on background goroutines, so
// fyne.Do raises the dialog.
func (um *UIManager) confirmVeryOldVersion(message string) bool {
	proceed := make(chan bool, 1)
	fyne.Do(func() {
		confirm := um.newConfirmDialog("Very old OpenTTD version", "Continue", "Cancel", message, func(ok bool) {
			um.blockingConfirm, um.blockingConfirmHide = nil, nil
			proceed <- ok
		})
		confirm.Show()
		// Escape reaches only the raw overlay, whose Hide() skips this callback;
		// route it through the dialog's own Hide() so proceed always gets a value.
		if top, ok := um.Window.Canvas().Overlays().Top().(*widget.PopUp); ok {
			um.blockingConfirm = top
			um.blockingConfirmHide = confirm.Hide
		}
	})
	return <-proceed
}
