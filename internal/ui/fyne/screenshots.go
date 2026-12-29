//go:build screenshots

package fyne

import (
	"fmt"
	"image/png"
	"os"
	"path/filepath"

	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/test"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"

	apppkg "runttd/internal/app"
	"runttd/internal/domain"
	"runttd/internal/messages"
	"runttd/internal/platform"
)

// GenerateReadmeScreenshots renders the README screenshots into outDir from fixed
// fixture data, so two runs produce byte-identical PNGs.
func GenerateReadmeScreenshots(outDir string) error {
	out, err := filepath.Abs(outDir)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(out, 0o755); err != nil {
		return err
	}
	// The test driver runs fyne.Do inline only off the main goroutine; on it, the
	// callbacks race the capture.
	errc := make(chan error, 1)
	go func() { errc <- generateScreenshots(out) }()
	return <-errc
}

func generateScreenshots(out string) error {
	apppkg.RegisterBuiltInClients()

	root, err := os.MkdirTemp("", "runttd-screenshots-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(root)

	docs := filepath.Join(root, "docs")
	parent := filepath.Join(root, "clients")
	if err := writeScreenshotFixtures(docs, parent); err != nil {
		return err
	}

	profiles := []domain.Profile{
		{Name: "JGRPP Latest", Client: "jgrpp"},
		{Name: "Cool Japanese Game", Client: "jgrpp", Version: "0.72.2", LaunchMode: "folder", SavePath: "JP+ Showcase", AutoLatestFilter: "sav"},
		{Name: "Public Multiplayer Game", Client: "vanilla", Version: "latest-stable", LaunchMode: "multiplayer", ServerIpPort: "play.example.com:3979", ServerCompanyNumber: "2", ServerPassword: "hunter2"},
		{Name: "Specific Testing Save", Client: "jgrpp", LaunchMode: "file", SavePath: "Testing.sav", NewGRFScanMode: "Q"},
		{Name: "Vanilla Latest", Client: "vanilla", Version: "latest-testing"},
		{Name: "Vanilla Nightlies", Client: "vanilla-nightly"},
		{Name: "Old Pinned Build", Client: "jgrpp", Version: "0.71.0"},
		{Name: "Vanilla Sourcefiles", Client: "custom", CustomExecutablePath: root},
	}

	for _, mode := range []struct {
		name    string
		variant fyne.ThemeVariant
	}{{"dark", theme.VariantDark}, {"light", theme.VariantLight}} {
		if err := renderScreenshotSet(out, mode.name, mode.variant, root, docs, parent, profiles); err != nil {
			return fmt.Errorf("%s: %w", mode.name, err)
		}
	}
	return nil
}

func writeScreenshotFixtures(docs, parent string) error {
	showcase := filepath.Join(docs, "save", "JP+ Showcase")
	if err := os.MkdirAll(showcase, 0o755); err != nil {
		return err
	}
	// Testing.sav is left out, so its profile shows the setup warning.
	if err := os.WriteFile(filepath.Join(showcase, "autosave.sav"), []byte("x"), 0o644); err != nil {
		return err
	}

	day := func(d int) time.Time { return time.Date(2026, 9, d, 12, 0, 0, 0, time.UTC) }
	installs := []struct {
		dir  string
		size int64
		when time.Time
	}{
		{"jgrpp/openttd-jgrpp-0.74.0-windows-win64", 73_400_000, day(24)},
		{"jgrpp/openttd-jgrpp-0.73.0-windows-win64", 72_300_000, day(2)},
		{"jgrpp/openttd-jgrpp-0.72.2-windows-win64", 72_100_000, day(1)},
		{"vanilla/openttd-15.3-windows-win64", 31_500_000, day(20)},
		{"vanilla/openttd-15.2-windows-win64", 31_400_000, day(3)},
		{"vanilla-nightly/openttd-20260926-master-g1a2b3c4d-windows-win64", 30_600_000, day(26)},
	}
	for _, in := range installs {
		dir := filepath.Join(parent, filepath.FromSlash(in.dir))
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return err
		}
		f, err := os.Create(filepath.Join(dir, "openttd.exe"))
		if err != nil {
			return err
		}
		err = f.Truncate(in.size)
		if cerr := f.Close(); err == nil {
			err = cerr
		}
		if err != nil {
			return err
		}
		if err := os.Chtimes(dir, in.when, in.when); err != nil {
			return err
		}
	}
	return nil
}

func renderScreenshotSet(out, mode string, variant fyne.ThemeVariant, root, docs, parent string, profiles []domain.Profile) error {
	app := test.NewApp()
	win := app.NewWindow(messages.Text("product.runttd"))
	defer win.Close()

	cfg := &domain.Config{
		Profiles:           append([]domain.Profile(nil), profiles...),
		DefaultClient:      "jgrpp",
		ParentDir:          parent,
		DocsBasePath:       docs,
		SubfolderPerClient: true,
		OSType:             "windows-win64",
		AutoLaunchProfile:  "Cool Japanese Game",
	}
	um := &UIManager{
		App:              app,
		Window:           win,
		Config:           cfg,
		Defaults:         &domain.Config{},
		Logger:           platform.NewLogger(false, ""),
		ConfigPath:       filepath.Join(root, "runttd-config.json"),
		Version:          "v1.9.0", // the newest released tag; bumped as part of each release
		LastListSelectID: -1,
		pendingLaunchIdx: -1,
		upstream:         newUpstreamCache(),
		setupIssues:      newSetupIssueCache(),
		diskLookups:      newDiskLookupCache(),
		updateChecked:    true,
	}
	// Inline runners resolve every status and the library scan before capture, and
	// keep debounce timers from mutating widgets mid-render.
	um.runAsync = func(fn func()) { fn() }
	um.runAfter = func(_ time.Duration, fn func()) *time.Timer {
		tm := time.AfterFunc(time.Hour, func() {})
		tm.Stop()
		fn()
		return tm
	}
	um.upstream.store("jgrpp|stable", "0.74.0", okUpstream, 0)
	um.upstream.store("vanilla|stable", "15.4", okUpstream, 0)
	um.upstream.store("vanilla-nightly|testing", "20261003-master-g5e6f7a8b", okUpstream, 0)
	um.upstream.markPending("vanilla|testing") // draws the checking mark without a network fetch

	p := ThemePresets[3] // Blue
	light, _ := ParseHexColor(p.LightHex)
	dark, _ := ParseHexColor(p.DarkHex)
	app.Settings().SetTheme(&LauncherTheme{Theme: theme.DefaultTheme(), AccentLight: light, AccentDark: dark, OverrideVariant: &variant})
	win.Resize(fyne.NewSize(940, 760))

	path := func(name string) string { return filepath.Join(out, name+"-"+mode+".png") }

	for _, s := range []struct{ name, selected string }{
		{"main-window", "JGRPP Latest"},
		{"profile-detail", "Cool Japanese Game"},
	} {
		um.SelectedProfileName = s.selected
		win.SetContent(um.makeMainView())
		um.mainView.refreshDetails()
		um.mainView.profileList.Refresh()
		if err := captureScreenshot(win, path(s.name)); err != nil {
			return err
		}
	}

	um.showSettingsView()
	launchTab := messages.Text("launch.title")
	if !tapTab(win.Canvas().Overlays().Top(), launchTab) {
		return fmt.Errorf("settings tab %q not found", launchTab)
	}
	if err := captureScreenshot(win, path("settings-window")); err != nil {
		return err
	}
	um.settingsOnEscape()

	um.showLibraryView()
	win.Content().Refresh() // the real driver re-lays out on the next frame; the test canvas does not
	return captureScreenshot(win, path("manage-installs"))
}

func captureScreenshot(win fyne.Window, path string) error {
	f, err := os.Create(path)
	if err != nil {
		return err
	}
	err = png.Encode(f, win.Canvas().Capture())
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	return err
}

func tapTab(root fyne.CanvasObject, title string) bool {
	switch w := root.(type) {
	case *tabButton:
		if w.Text == title {
			w.Tapped(nil)
			return true
		}
	case *fyne.Container:
		for _, c := range w.Objects {
			if tapTab(c, title) {
				return true
			}
		}
	case *ThemedBox:
		return tapTab(w.Content, title)
	case *widget.PopUp:
		return tapTab(w.Content, title)
	}
	return false
}
