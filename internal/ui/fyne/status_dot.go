package fyne

import (
	"context"
	"fmt"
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
	"runttd/internal/platform"
)

// DotState is the resolved status of a profile's installed/upstream state,
// rendered as a status mark on the profile row.
type DotState int

const (
	DotGrey   DotState = iota // checking, fetch failed, or unknown client
	DotGreen                  // installed and current
	DotRed                    // not installed; launch will download
	DotOrange                 // installed but a newer version is available
)

// dotFill is a state's colour per theme. Green and amber wash out on the
// near-white light rows, so light mode darkens them to clear 3:1.
type dotFill struct{ dark, light color.Color }

// dotFills is the source of truth for status colours. Not-installed has no entry:
// it is drawn as a download arrow in the muted text colour, since it is a normal
// state and red read as an error.
var dotFills = map[DotState]dotFill{
	DotGreen:  {dark: libGreen, light: color.NRGBA{R: 47, G: 138, B: 47, A: 255}}, // #2F8A2F
	DotOrange: {dark: libAmber, light: color.NRGBA{R: 179, G: 107, B: 0, A: 255}}, // #B36B00
	DotGrey:   {dark: libGrey, light: libGrey},
}

// dotColor returns a DotState's colour for the active theme.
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

// isLightTheme reports whether the active (override-aware) theme is light, by
// the lightness of its foreground: dark text means a light background.
func isLightTheme() bool {
	fg := theme.Color(theme.ColorNameForeground)
	r, g, b, _ := fg.RGBA()
	return (r>>8)+(g>>8)+(b>>8) < 3*128
}

// upstreamState is the lifecycle of a per-track upstream-latest lookup.
type upstreamState int

const (
	noUpstream      upstreamState = iota // no entry yet / expired; caller should enqueue a fetch
	pendingUpstream                      // a fetch is in flight
	okUpstream                           // fetch succeeded; latestTagFolder is set (possibly "")
	failedUpstream                       // fetch failed (offline/429/timeout)
)

// dotInput holds the pre-computed inputs to dotState. Every disk-derived field has
// a matching *Known bool: false means the async lookup hasn't resolved yet, so
// dotState must show Grey rather than guess Red/Green from a zero value.
type dotInput struct {
	clientKnown bool

	isCustom         bool
	customPathKnown  bool
	customPathExists bool

	isLatest             bool
	installedFolderKnown bool
	installedFolder      string

	cacheState           upstreamState
	latestTagFolderKnown bool
	latestTagFolder      string
}

// dotState resolves the four-state dot from pre-computed inputs. Every branch that
// depends on an async disk lookup checks its *Known flag first, so an unresolved
// lookup reads as "still checking" (Grey), never a guessed Red or Green.
func dotState(in dotInput) DotState {
	if !in.clientKnown {
		return DotGrey
	}
	if in.isCustom {
		if !in.customPathKnown {
			return DotGrey
		}
		if in.customPathExists {
			return DotGreen
		}
		return DotRed
	}
	if !in.installedFolderKnown {
		return DotGrey
	}
	if in.installedFolder == "" {
		return DotRed
	}
	if !in.isLatest {
		return DotGreen // pinned + installed
	}
	switch in.cacheState {
	case okUpstream:
		if !in.latestTagFolderKnown {
			return DotGrey
		}
		// Not installedFolder: that scan is track-blind, so a higher off-track beta would read as an update.
		if in.latestTagFolder != "" {
			return DotGreen
		}
		return DotOrange
	default: // pending, failed, none
		return DotGrey
	}
}

const dotDiameter = 10

// statusDot is the profile status mark. Each state has its own shape as well as
// colour (filled dot, ring, download arrow, small dot), so it reads without colour.
type statusDot struct {
	widget.BaseWidget
	state DotState
}

func newStatusDot() *statusDot {
	d := &statusDot{state: DotGrey}
	d.ExtendBaseWidget(d)
	return d
}

// SetState redraws the mark in place.
func (d *statusDot) SetState(s DotState) {
	if s == d.state {
		return
	}
	d.state = s
	d.Refresh()
}

func (d *statusDot) CreateRenderer() fyne.WidgetRenderer {
	r := &statusDotRenderer{dot: d, circle: canvas.NewCircle(color.Transparent)}
	for i := range r.arrow {
		r.arrow[i] = canvas.NewLine(color.Transparent)
		r.arrow[i].StrokeWidth = 1.5
	}
	r.Refresh()
	return r
}

type statusDotRenderer struct {
	dot    *statusDot
	circle *canvas.Circle
	arrow  [4]*canvas.Line // shaft, two head strokes, base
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
	at(r.arrow[0], 5, 0.5, 5, 7)
	at(r.arrow[1], 2, 4, 5, 7)
	at(r.arrow[2], 8, 4, 5, 7)
	at(r.arrow[3], 1, 9.5, 9, 9.5)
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
	arrow := state == DotRed
	for _, l := range r.arrow {
		l.StrokeColor = c
		l.Hidden = !arrow
	}
	r.circle.Hidden = arrow
	r.Layout(r.size)
	r.circle.Refresh()
	for _, l := range r.arrow {
		l.Refresh()
	}
}

func (r *statusDotRenderer) Objects() []fyne.CanvasObject {
	return []fyne.CanvasObject{r.circle, r.arrow[0], r.arrow[1], r.arrow[2], r.arrow[3]}
}

func (r *statusDotRenderer) Destroy() {}

// profileStatus is what the UI knows about a profile's install: the dot state
// plus the versions behind it, "" wherever a lookup hasn't resolved.
type profileStatus struct {
	state     DotState
	client    string // effective client ID
	installed string // version of the folder a launch would use
	upstream  string // newest upstream tag on a "latest" profile's track
}

// resolveDotState is resolveProfileStatus for callers that only need the dot.
func (um *UIManager) resolveDotState(profile domain.Profile) DotState {
	return um.resolveProfileStatus(profile).state
}

// resolveProfileStatus computes a profile's status reading only caches (the disk
// lookup cache below, and the pre-existing upstream network cache), and enqueues a
// background compute for whichever inputs aren't cached yet. It MUST stay
// I/O-free on this path: every disk read and network call happens in a
// backgrounded goroutine dispatched from here, never inline.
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
			in.customPathExists = folder != ""
		} else {
			um.startDiskLookup(key, func() string {
				if _, err := os.Stat(p); err == nil {
					return p
				}
				return ""
			})
		}
		return done()
	}

	// Snapshot Config now (UI thread) rather than let a background compute read
	// um.Config directly: settings can write ParentDir/SubfolderPerClient/OSType
	// concurrently, and *domain.Config has no mutex of its own.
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
		key := "version|" + client + "|" + profile.Version
		if folder, known := um.diskLookups.lookup(key); known {
			in.installedFolderKnown = true
			in.installedFolder = folder
		} else {
			version := profile.Version
			um.startDiskLookup(key, func() string {
				folder, _ := apppkg.ClientFindInstalled(context.Background(), client, version, &cfg)
				return folder
			})
		}
	}

	if !in.isLatest {
		return done() // Grey while checking, else Green (installed) or Red (not)
	}

	// Check upstream on the profile's track, and re-resolve the cached tag to a
	// folder here (not at fetch time) so a download is reflected at once (the
	// disk cache is invalidated wholesale after a launch or a library delete).
	// The tag is fetched even with nothing installed, so Run can name what it downloads.
	track := apppkg.LatestTrack(client, profile.Version)
	ukey := upstreamKey(client, track)
	if e, fresh := um.upstream.get(ukey); fresh {
		in.cacheState = e.state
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

// upstreamKey scopes a cache entry to a (client, track) pair so a client's
// latest-stable and latest-testing profiles don't share one stale tag.
func upstreamKey(client, track string) string { return client + "|" + track }

// startUpstreamFetch launches one background lookup per (client, track) (deduped).
// On completion it stores the result and refreshes the profile list on the UI
// thread. Errors are silent.
func (um *UIManager) startUpstreamFetch(client, track string) {
	key := upstreamKey(client, track)
	if !um.upstream.markPending(key) {
		return // already fresh or in flight
	}
	cfg := *um.Config
	verbose := cfg.Verbose
	um.startAsync(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		tag := apppkg.ClientLatestForTrack(ctx, client, track, &cfg)
		if tag == "" {
			// Not LogVerbose: it reads um.Config.Verbose, which settings can write while this runs.
			if verbose {
				um.Logger.Append(fmt.Sprintf("Upstream version check failed for %s on the %s track, so its status is unknown. RunTTD may be offline", client, track))
			}
			um.upstream.store(key, "", failedUpstream)
		} else {
			um.upstream.store(key, tag, okUpstream)
		}
		fyne.Do(func() {
			if um.profileListRefresh != nil {
				um.profileListRefresh()
			}
		})
	})
}

// startDiskLookup runs one deduped background compute for key (an os.Stat or an
// installed-folder scan; both can hang on an unreachable network share, so
// neither may run on the UI thread) and, on completion, stores the result and
// refreshes the profile list so the dot re-renders.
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
