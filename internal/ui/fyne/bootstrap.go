package fyne

import (
	_ "embed"
	"os"
	"path/filepath"
	"sync"
	"sync/atomic"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/app"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"

	apppkg "runttd/internal/app"
	"runttd/internal/domain"
	"runttd/internal/messages"
	"runttd/internal/platform"
)

//go:embed app_icon.png
var appIconBytes []byte

// UIManager owns the Fyne app and window and renders every view.
type UIManager struct {
	App                   fyne.App
	Window                fyne.Window
	Config                *domain.Config
	Defaults              *domain.Config // factory defaults for Reset, set by cmd/runttd
	Logger                *platform.Logger
	ConfigPath            string
	agreed                *domain.Config
	lastStat              os.FileInfo
	saveOverlay           *fyne.Container
	afterSaveQuestion     func()
	runSave               func(func() func())
	refreshAppearance     func()
	accentChange          debounceGuard
	SetupReason           string // why a config that has its folders is back in setup, set by cmd/runttd
	Version               string
	updateChecked         bool            // set once the GitHub update check resolves
	updateCheckStarted    bool            // set while the check runs, so a rebuilt view doesn't start a second
	updateHeader          *fyne.Container // the current view's header, where a late check result puts its pill
	updateTag             string          // newer release tag; empty when none is known
	updateURL             string          // newer release page URL
	SelectedProfileName   string
	LastListSelectID      int
	LastListSelectAt      time.Time
	pendingLaunchIdx      int
	suppressNextAutoClose bool // armed with pendingLaunchIdx; startLaunch moves it to suppressAutoCloseOnce
	suppressAutoCloseOnce bool // skips auto-close for the running launch; set only for the startup auto-launch
	editsPending          func() bool
	askDiscard            func() // Cancel of the form that set editsPending
	discardQuestion       fyne.CanvasObject
	closeOnDiscard        bool
	autoClosePending      bool
	quit                  func()
	upstream              *upstreamCache
	setupIssues           *setupIssueCache
	diskLookups           *diskLookupCache
	versionLists          versionListCache
	runAsync              func(func())                            // spawns async cache fills and scans; nil means a fresh goroutine
	runAfter              func(time.Duration, func()) *time.Timer // delays the dialog debounces; nil means time.AfterFunc
	runPoll               func(time.Duration, func()) func()      // repeats the log view's poll until the returned stop; nil means a ticker goroutine
	profileListRefresh    func()                                  // set by the main view; safe from any goroutine, it goes through fyne.Do
	detailsRefresh        func()                                  // set by the main view; safe from any goroutine, it goes through fyne.Do
	settingsOverlay       *widget.PopUp                           // the open settings dialog, for the scoped Escape handler; nil when closed
	settingsOnEscape      func()                                  // Escape target for the settings overlay; a dirty form asks to discard
	blockingConfirm       *widget.PopUp                           // a confirm whose caller blocks on the answer; a raw Hide skips the callback and hangs the caller
	blockingConfirmHide   func()                                  // hides blockingConfirm through the dialog's own Hide, so Escape answers No
	enterActions          map[fyne.CanvasObject]func()            // each open dialog's Enter answer, by overlay; Fyne's dialog buttons ignore Enter and take no focus
	editorOverlay         *widget.PopUp                           // the open profile editor, for the scoped Escape handler; nil when closed
	editorOnEscape        func()                                  // Escape target for the editor overlay; a dirty form asks to discard
	shortcutOverlay       *widget.PopUp                           // the open create-shortcut dialog; nil when closed
	shortcutOnEscape      func()                                  // Escape target for the shortcut overlay; clears the handles above
	libraryRescan         func()                                  // F5 target while the library view is active; nil elsewhere
	viewEscape            func()                                  // Escape target for the view on screen; Back in the library and log views, clear search in the profile view
	undoProfile           *domain.Profile
	undoIdx               int
	undoStartup           bool // the deleted profile was the startup profile
	undoLast              bool // the deleted profile was the last one launched
	undoGen               int  // a later deletion supersedes the previous offer and its timer
	undoDeadline          time.Time
	launchInProgress      bool // the cross-path launch guard; mainView.launchInProgress is a per-view mirror
	launchSaves           sync.WaitGroup
	launchUnsaved         atomic.Bool // the last launched profile did not reach the disk, so the next save carries it
	launchReplaced        string      // the last launched profile on disk before the unsaved one
	launchCancel          func()
	launchPhase           apppkg.LaunchPhase
	launchPercent         int // -1 until transfer size is known
	launchStatus          string
	unseenLaunch          *launchOutcome
	launchCancelBtn       *dialogButton
	launchLogStatus       *widget.Label
	activeLaunchProfile   *domain.Profile
	mainView              *mainView                 // the newest profile view; a launch can outlive its view, so it reports here, not to captured widgets
	viewKeys              func(*fyne.KeyEvent)      // the profile view's bare-key handler, so a focused button can hand back keys it ignores
	launchPipeline        launchPipelineFunc        // tests substitute the network-bound pipeline; nil means um.launchProfile
	toast                 *toastLayer               // the notification layer setView puts over every view
	view                  fyne.CanvasObject         // the view setView last showed, inside viewRoot
	viewRoot              *fyne.Container           // the window content: view under the toast layer
	initialFocus          fyne.Focusable            // focused once the first view is on screen
	viewScroll            func(*fyne.KeyEvent) bool // the scrolling keys of the log view or the open help; reports whether it used the key
	verbose               atomic.Bool               // mirrors Config.Verbose for LogVerbose, which the game's output scanners call off the UI thread
}

// The UI and any pending save must have separate profile slices.
func (um *UIManager) snapshotConfig() *domain.Config {
	cfg := *um.Config
	cfg.Profiles = append([]domain.Profile(nil), um.Config.Profiles...)
	return &cfg
}

// NewUIManager builds the app and window and applies the saved theme.
func NewUIManager(config *domain.Config, configPath string, version string) *UIManager {
	fyneApp := app.New()
	appIcon := fyne.NewStaticResource("app_icon.png", appIconBytes)
	fyneApp.SetIcon(appIcon)
	window := fyneApp.NewWindow(messages.Text("product.runttd"))
	window.SetIcon(appIcon)
	window.Resize(fitWorkArea(config.WindowSize()))

	um := &UIManager{
		App:              fyneApp,
		Window:           window,
		Config:           config,
		Logger:           platform.NewLogger(config.LogToFile, filepath.Join(filepath.Dir(configPath), "log.txt")),
		ConfigPath:       configPath,
		Version:          version,
		LastListSelectID: -1,
		pendingLaunchIdx: -1,
		upstream:         newUpstreamCache(),
		setupIssues:      newSetupIssueCache(),
		diskLookups:      newDiskLookupCache(),
	}
	um.verbose.Store(config.Verbose)
	um.Logger.Append(messages.Text("logs.ui_started", messages.Values{"Version": versionCaption(version)}))

	normaliseTheme(um.Config)
	preset := ThemePresets[um.Config.AccentPreset]
	light, _ := ParseHexColor(preset.LightHex)
	dark, _ := ParseHexColor(preset.DarkHex)

	pt := &LauncherTheme{
		Theme:       theme.DefaultTheme(),
		AccentDark:  dark,
		AccentLight: light,
	}
	switch um.Config.ThemeVariant {
	case "light":
		v := theme.VariantLight
		pt.OverrideVariant = &v
	case "dark":
		v := theme.VariantDark
		pt.OverrideVariant = &v
	}

	um.agreed = um.snapshotConfig()
	um.App.Lifecycle().SetOnEnteredForeground(um.refreshConfig)
	um.quit = um.App.Quit
	um.Window.SetCloseIntercept(um.closeWindow)
	um.App.Settings().SetTheme(pt)

	return um
}

// fitWorkArea shrinks a saved window size to the screen's usable area, so a size
// saved on a bigger monitor or while maximised can't open past the screen.
func fitWorkArea(w, h float32) fyne.Size {
	if aw, ah, ok := platform.WorkAreaSize(); ok {
		const frameW, frameH = 16, 48 // window border and title bar, which the canvas size excludes
		w = min(w, aw-frameW)
		h = min(h, ah-frameH)
	}
	return fyne.NewSize(w, h)
}

// persistWindowSize sets the size on the config as it is on disk: other changes
// are saved when made, and the in-memory copy would drop hand edits. It writes
// nothing during onboarding, since creating the config would skip setup next time.
func (um *UIManager) persistWindowSize(w, h int) {
	if um.Config.FirstRun || (w == um.Config.WindowWidth && h == um.Config.WindowHeight) {
		return
	}
	before := *um.Config
	um.Config.WindowWidth = w
	um.Config.WindowHeight = h
	_, _, err := domain.SaveChanges(um.ConfigPath, &before, um.Config)
	if err != nil {
		um.Logger.Append(messages.Text("logs.window_size_save_failed", messages.Values{"Cause": err}))
	}
}

// startDebounce schedules fn through runAfter, or time.AfterFunc when it is nil.
// Tests substitute an inline runner because the test driver runs fyne.Do on the
// calling goroutine, so a timer would mutate widgets while the test renders.
func (um *UIManager) startDebounce(d time.Duration, fn func()) *time.Timer {
	if um.runAfter != nil {
		return um.runAfter(d, fn)
	}
	return time.AfterFunc(d, fn)
}

// startAsync runs fn through runAsync, or a fresh goroutine when it is nil.
// Tests substitute a runner because the test driver runs fyne.Do inline, so
// background work would mutate the widget tree mid-render.
func (um *UIManager) startAsync(fn func()) {
	if um.runAsync != nil {
		um.runAsync(fn)
		return
	}
	go fn()
}

// startPoll calls tick every d until stop is called, through runPoll when set.
// Tests substitute it for the same reason as runAsync.
func (um *UIManager) startPoll(d time.Duration, tick func()) (stop func()) {
	if um.runPoll != nil {
		return um.runPoll(d, tick)
	}
	done := make(chan struct{})
	go func() {
		ticker := time.NewTicker(d)
		defer ticker.Stop()
		for {
			select {
			case <-ticker.C:
				tick()
			case <-done:
				return
			}
		}
	}()
	var once sync.Once
	return func() { once.Do(func() { close(done) }) }
}

// LogVerbose appends msg only when verbose logging is on.
func (um *UIManager) LogVerbose(msg string) {
	if um.verbose.Load() {
		um.Logger.Append(msg)
	}
}

// LogImportant appends msg whatever the verbose setting.
func (um *UIManager) LogImportant(msg string) {
	um.Logger.Append(msg)
}

// ArmLaunchProfile queues the named profile to launch once the main view appears.
// suppressAutoClose keeps the window open afterwards. The startup setting needs
// it, or auto-close would lock the user out; a --profile run does not.
func (um *UIManager) ArmLaunchProfile(name string, suppressAutoClose bool) {
	for i, p := range um.Config.Profiles {
		if p.Name == name {
			um.pendingLaunchIdx = i
			um.suppressNextAutoClose = suppressAutoClose
			return
		}
	}
}

// armAutoLaunch queues the startup profile and suppresses auto-close for that launch.
func (um *UIManager) armAutoLaunch() {
	// An already-armed launch is a --profile request, which outranks the setting.
	if um.Config.AutoLaunchProfile == "" || um.pendingLaunchIdx >= 0 {
		return
	}
	um.ArmLaunchProfile(um.Config.AutoLaunchProfile, true)
}

// Show renders onboarding on first run, otherwise the profile view, and runs the app.
func (um *UIManager) Show() {
	um.showFirstView()
	if um.initialFocus != nil {
		um.Window.Canvas().Focus(um.initialFocus)
	}
	// A size-only save can wait on another process. Let the window close first.
	initial := um.Window.Canvas().Size()
	var size fyne.Size
	um.Window.SetOnClosed(func() { size = um.Window.Canvas().Size() })
	um.Window.ShowAndRun()
	um.launchSaves.Wait()
	if size.Width > 0 && size.Height > 0 && size != initial {
		if size.Width == initial.Width && um.Config.WindowWidth > 0 {
			size.Width = float32(um.Config.WindowWidth)
		}
		if size.Height == initial.Height && um.Config.WindowHeight > 0 {
			size.Height = float32(um.Config.WindowHeight)
		}
		um.persistWindowSize(int(size.Width), int(size.Height))
	}
}

func (um *UIManager) showFirstView() {
	if um.Config.FirstRun {
		um.setView(um.makeOnboardingView())
		return
	}
	um.armAutoLaunch()
	um.SelectedProfileName = um.Config.LastProfile
	if um.pendingLaunchIdx >= 0 {
		um.SelectedProfileName = um.Config.Profiles[um.pendingLaunchIdx].Name
	}
	um.setView(um.makeMainView())
	um.runPendingLaunch()
}

// OnOpenTTDStarted quits the launcher when auto-close is on, except after the startup auto-launch.
// The launch goroutine calls it, so the work runs on the UI thread.
func (um *UIManager) OnOpenTTDStarted() {
	fyne.Do(func() {
		if um.suppressAutoCloseOnce {
			um.suppressAutoCloseOnce = false
			return
		}
		if um.Config.AutoCloseOnStart {
			um.autoClosePending = true
			um.tryAutoClose()
		}
	})
}

func (um *UIManager) tryAutoClose() {
	if um.saveOverlay == nil && um.autoClosePending && (um.editsPending == nil || !um.editsPending()) {
		um.autoClosePending = false
		if um.Config.AutoCloseOnStart {
			um.quit()
		}
	}
}
