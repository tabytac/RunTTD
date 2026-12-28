package fyne

import (
	"context"
	"image/color"
	"os"
	"strings"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"

	apppkg "runttd/internal/app"
	"runttd/internal/domain"
	"runttd/internal/messages"
	"runttd/internal/platform"
)

// DotState is a profile's install and update status, drawn as the mark on its row.
type DotState int

const (
	DotGrey    DotState = iota // checking, fetch failed, or unknown client
	DotGreen                   // installed and current
	DotRed                     // not installed; launch will download
	DotOrange                  // installed but a newer version is available
	DotMissing                 // a custom game that can't be found or run, so launch will fail
)

// dotFill is a state's colour per theme. Green and amber wash out on the
// near-white light rows, so light mode uses darker shades that reach 3:1 contrast.
type dotFill struct{ dark, light color.Color }

// dotFills holds the status colours. DotRed has no entry; it draws as a download
// arrow in the muted text colour, because not installed is a normal state, not an error.
var dotFills = map[DotState]dotFill{
	DotGreen:   {dark: libGreen, light: color.NRGBA{R: 47, G: 138, B: 47, A: 255}}, // #2F8A2F
	DotOrange:  {dark: libAmber, light: color.NRGBA{R: 179, G: 107, B: 0, A: 255}}, // #B36B00
	DotGrey:    {dark: libGrey, light: libGrey},
	DotMissing: {dark: errorDark, light: errorLight},
}

// dotColor falls back to the placeholder colour for a state without a fill.
func dotColor(s DotState, light bool) color.Color {
	f, ok := dotFills[s]
	if !ok {
		return theme.Color(theme.ColorNamePlaceHolder)
	}
	if light {
		return f.light
	}
	return f.dark
}

// isLightTheme reports whether the active theme, override included, is light.
// Dark foreground text means a light background.
func isLightTheme() bool {
	fg := theme.Color(theme.ColorNameForeground)
	r, g, b, _ := fg.RGBA()
	return (r>>8)+(g>>8)+(b>>8) < 3*128
}

// upstreamState is the lifecycle of a per-track upstream-latest lookup.
type upstreamState int

const (
	noUpstream      upstreamState = iota // no entry or expired; the caller enqueues a fetch
	pendingUpstream                      // a fetch is in flight
	okUpstream                           // fetch succeeded
	failedUpstream                       // offline, rate-limited or timed out
)

// dotInput holds the inputs to dotState. Each disk-derived field has a *Known flag;
// false means its async lookup is unresolved, so dotState shows Grey rather than
// guessing Red or Green from a zero value.
type dotInput struct {
	clientKnown bool

	isCustom        bool
	customPathKnown bool
	customExeFound  bool

	isLatest             bool
	installedFolderKnown bool
	installedFolder      string

	cacheState           upstreamState
	latestTagFolderKnown bool
	latestTagFolder      string
}

// dotState resolves the profile's dot. Each branch checks its *Known flag first,
// so an unresolved lookup always reads as Grey.
func dotState(in dotInput) DotState {
	if !in.clientKnown {
		return DotGrey
	}
	if in.isCustom {
		if !in.customPathKnown {
			return DotGrey
		}
		if in.customExeFound {
			return DotGreen
		}
		return DotMissing
	}
	if !in.installedFolderKnown {
		return DotGrey
	}
	if in.installedFolder == "" {
		return DotRed
	}
	if !in.isLatest {
		return DotGreen // pinned and installed
	}
	switch in.cacheState {
	case okUpstream:
		if !in.latestTagFolderKnown {
			return DotGrey
		}
		// Test latestTagFolder, not installedFolder; that scan is track-blind, so a higher off-track beta would read as an update.
		if in.latestTagFolder != "" {
			return DotGreen
		}
		return DotOrange
	default: // pending, failed, none
		return DotGrey
	}
}

const dotDiameter = 10

// statusDot is the profile status mark. Each state also has its own shape, so it
// reads without colour: a filled dot, a ring, a download arrow, a cross or a small dot.
type statusDot struct {
	widget.BaseWidget
	state DotState
}

func newStatusDot() *statusDot {
	d := &statusDot{state: DotGrey}
	d.ExtendBaseWidget(d)
	return d
}

func (d *statusDot) SetState(s DotState) {
	if s == d.state {
		return
	}
	d.state = s
	d.Refresh()
}

func (d *statusDot) CreateRenderer() fyne.WidgetRenderer {
	r := &statusDotRenderer{dot: d, circle: canvas.NewCircle(color.Transparent)}
	for i := range r.lines {
		r.lines[i] = canvas.NewLine(color.Transparent)
		r.lines[i].StrokeWidth = 1.5
	}
	r.Refresh()
	return r
}

type statusDotRenderer struct {
	dot    *statusDot
	circle *canvas.Circle
	lines  [4]*canvas.Line // the arrow's shaft, head strokes and base, or the cross's two strokes
	size   fyne.Size
}

func (r *statusDotRenderer) Layout(size fyne.Size) {
	r.size = size
	d := float32(dotDiameter)
	x, y := (size.Width-d)/2, (size.Height-d)/2
	switch r.dot.state {
	case DotGrey:
		const small = 6
		r.circle.Move(fyne.NewPos(x+(d-small)/2, y+(d-small)/2))
		r.circle.Resize(fyne.NewSize(small, small))
	case DotOrange:
		// Inset by half the stroke so the ring's outer edge matches the filled dot.
		r.circle.Move(fyne.NewPos(x+1, y+1))
		r.circle.Resize(fyne.NewSize(d-2, d-2))
	default:
		r.circle.Move(fyne.NewPos(x, y))
		r.circle.Resize(fyne.NewSize(d, d))
	}
	at := func(l *canvas.Line, x1, y1, x2, y2 float32) {
		l.Position1 = fyne.NewPos(x+x1, y+y1)
		l.Position2 = fyne.NewPos(x+x2, y+y2)
	}
	if r.dot.state == DotMissing {
		at(r.lines[0], 1.5, 1.5, 8.5, 8.5)
		at(r.lines[1], 1.5, 8.5, 8.5, 1.5)
		return
	}
	at(r.lines[0], 5, 0.5, 5, 7)
	at(r.lines[1], 2, 4, 5, 7)
	at(r.lines[2], 8, 4, 5, 7)
	at(r.lines[3], 1, 9.5, 9, 9.5)
}

func (r *statusDotRenderer) MinSize() fyne.Size {
	return fyne.NewSize(dotDiameter, dotDiameter)
}

func (r *statusDotRenderer) Refresh() {
	state := r.dot.state
	c := dotColor(state, isLightTheme())
	r.circle.FillColor, r.circle.StrokeColor, r.circle.StrokeWidth = c, color.Transparent, 0
	if state == DotOrange {
		r.circle.FillColor, r.circle.StrokeColor, r.circle.StrokeWidth = color.Transparent, c, 2
	}
	shown := map[DotState]int{DotRed: 4, DotMissing: 2}[state]
	for i, l := range r.lines {
		l.StrokeColor = c
		l.Hidden = i >= shown
	}
	r.circle.Hidden = shown > 0
	r.Layout(r.size)
	r.circle.Refresh()
	for _, l := range r.lines {
		l.Refresh()
	}
}

func (r *statusDotRenderer) Objects() []fyne.CanvasObject {
	return []fyne.CanvasObject{r.circle, r.lines[0], r.lines[1], r.lines[2], r.lines[3]}
}

func (r *statusDotRenderer) Destroy() {}

// profileStatus is the dot state and the versions behind it. A version stays ""
// until its lookup resolves.
type profileStatus struct {
	state     DotState
	client    string // effective client ID
	installed string // version of the folder a launch would use
	upstream  string // newest upstream tag on a "latest" profile's track

	customExeMissing bool // the custom path exists but holds no executable
	customExeBlocked bool // the custom executable has no execute permission

	checkFailed bool // the last lookup of a "latest" profile's newest version failed
}

// blockedExe is the disk lookup's answer for a custom executable without execute
// permission. No path can hold a NUL.
const blockedExe = "\x00"

// resolveDotState is resolveProfileStatus for callers that only need the dot.
func (um *UIManager) resolveDotState(profile domain.Profile) DotState {
	return um.resolveProfileStatus(profile).state
}

// resolveProfileStatus reads only the disk and upstream caches, and enqueues a
// background compute for any input not yet cached. It must stay free of I/O;
// every disk read and network call runs in a goroutine started from here.
func (um *UIManager) resolveProfileStatus(profile domain.Profile) profileStatus {
	client := apppkg.EffectiveClient(profile.Client, um.Config.DefaultClient)
	st := profileStatus{client: client}

	in := dotInput{}
	in.clientKnown = apppkg.IsKnownClient(client)
	done := func() profileStatus {
		st.state = dotState(in)
		if in.installedFolder != "" {
			st.installed = platform.VersionFromFolder(in.installedFolder)
		}
		return st
	}
	if !in.clientKnown {
		return done()
	}

	if client == "custom" {
		in.isCustom = true
		p := strings.TrimSpace(profile.CustomExecutablePath)
		if p == "" {
			in.customPathKnown = true // nothing configured; "not found" is already final
			return done()
		}
		key := "custom|" + p
		if folder, known := um.diskLookups.lookup(key); known {
			in.customPathKnown = true
			st.customExeMissing = folder == p
			st.customExeBlocked = folder == blockedExe
			in.customExeFound = folder != "" && !st.customExeMissing && !st.customExeBlocked
		} else {
			um.startDiskLookup(key, func() string {
				if exe := platform.FindGameExecutable(p); exe != "" {
					if platform.MissingExecutePermission(exe) {
						return blockedExe
					}
					return exe
				}
				if _, err := os.Stat(p); err == nil {
					return p
				}
				return ""
			})
		}
		return done()
	}

	// Snapshot Config on the UI thread for the background computes; settings can
	// write it concurrently, and *domain.Config has no mutex.
	cfg := *um.Config

	in.isLatest = apppkg.IsLatestVersion(profile.Version)

	if in.isLatest {
		track := apppkg.LatestTrack(client, profile.Version)
		key := "track|" + client + "|" + track
		if folder, known := um.diskLookups.lookup(key); known {
			in.installedFolderKnown = true
			in.installedFolder = folder
		} else {
			um.startDiskLookup(key, func() string {
				return apppkg.HighestInstalledFolderInRoot(&cfg, client, track)
			})
		}
	} else {
		version := strings.TrimSpace(profile.Version) // as the launch does
		key := "version|" + client + "|" + version
		if folder, known := um.diskLookups.lookup(key); known {
			in.installedFolderKnown = true
			in.installedFolder = folder
		} else {
			um.startDiskLookup(key, func() string {
				folder, _ := apppkg.ClientFindInstalled(context.Background(), client, version, &cfg)
				return folder
			})
		}
	}

	if !in.isLatest {
		return done()
	}

	// Resolve the cached tag to a folder here, not at fetch time, so a download shows
	// at once. The tag is fetched even with nothing installed, so Run can name it.
	track := apppkg.LatestTrack(client, profile.Version)
	ukey := upstreamKey(client, track)
	if e, fresh := um.upstream.get(ukey); fresh {
		in.cacheState = e.state
		st.checkFailed = e.state == failedUpstream
		if e.state == okUpstream && e.tag != "" {
			st.upstream = e.tag
			tag := e.tag
			dkey := "version|" + client + "|" + tag
			if folder, known := um.diskLookups.lookup(dkey); known {
				in.latestTagFolderKnown = true
				in.latestTagFolder = folder
			} else if in.installedFolder != "" {
				um.startDiskLookup(dkey, func() string {
					folder, _ := apppkg.ClientFindInstalled(context.Background(), client, tag, &cfg)
					return folder
				})
			}
		} else {
			in.latestTagFolderKnown = true // no tag to resolve against; "" is already final
		}
	} else {
		in.cacheState = pendingUpstream
		um.startUpstreamFetch(client, track)
	}
	return done()
}

// upstreamRecheckAge is how old an upstream answer must be before F5 refetches it.
const upstreamRecheckAge = 30 * time.Second

// recheckStatuses drops the cached answers behind the profile statuses and redraws
// the list, which starts fresh checks.
func (um *UIManager) recheckStatuses() {
	um.diskLookups.invalidate()
	um.setupIssues.invalidate()
	um.upstream.expire(upstreamRecheckAge)
	if um.profileListRefresh != nil {
		um.profileListRefresh()
	}
}

// upstreamKey scopes a cache entry to a (client, track) pair so a client's
// latest-stable and latest-testing profiles don't share one stale tag.
func upstreamKey(client, track string) string { return client + "|" + track }

// startUpstreamFetch runs one deduped background lookup per client and track, then
// refreshes the profile list on the UI thread. Errors show only in the verbose log.
func (um *UIManager) startUpstreamFetch(client, track string) {
	key := upstreamKey(client, track)
	gen, start := um.upstream.markPending(key)
	if !start {
		return // already fresh or in flight
	}
	cfg := *um.Config
	um.startAsync(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		tag := apppkg.ClientLatestForTrack(ctx, client, track, &cfg)
		state := okUpstream
		if tag == "" {
			state = failedUpstream
		}
		if !um.upstream.store(key, tag, state, gen) {
			return
		}
		fyne.Do(func() {
			// Settings may have invalidated the result while this callback was queued.
			if !um.upstream.current(gen) {
				return
			}
			if state == failedUpstream && cfg.Verbose {
				um.Logger.Append(messages.Text("logs.upstream_check_failed", messages.Values{"Client": apppkg.LaunchClientName(client), "Track": apppkg.TrackName(track)}))
			}
			if um.profileListRefresh != nil {
				um.profileListRefresh()
			}
		})
	})
}

// startDiskLookup runs one deduped background compute for key, then refreshes the
// profile list so the dot redraws. A stat or folder scan can hang on an unreachable
// network share, so the compute never runs on the UI thread.
func (um *UIManager) startDiskLookup(key string, compute func() string) {
	gen, start := um.diskLookups.markPending(key)
	if !start {
		return // already known or already in flight
	}
	um.startAsync(func() {
		folder := compute()
		um.diskLookups.store(key, folder, gen)
		fyne.Do(func() {
			if um.profileListRefresh != nil {
				um.profileListRefresh()
			}
		})
	})
}
