package fyne

import (
	"strings"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/theme"

	apppkg "runttd/internal/app"
	"runttd/internal/domain"
)

// buildLabel names a client the way a player would say it next to a version.
func buildLabel(client string) string {
	switch client {
	case "jgrpp":
		return "JGRPP"
	case "vanilla":
		return "OpenTTD"
	case "vanilla-nightly":
		return "Nightly"
	default:
		return "custom build"
	}
}

// displayTag shows a nightly's build tag (20260926-master-g1a2b3c4d) as its date,
// the form the library and the installed version already use.
func displayTag(client, tag string) string {
	if client != "vanilla-nightly" || len(tag) < 8 {
		return tag
	}
	for _, r := range tag[:8] {
		if r < '0' || r > '9' {
			return tag
		}
	}
	return tag[:4] + "-" + tag[4:6] + "-" + tag[6:8]
}

// targetVersion is the version a launch of this profile would run, or "" while
// the lookups behind it are still resolving.
func targetVersion(p domain.Profile, st profileStatus) string {
	if !apppkg.IsLatestVersion(p.Version) {
		return displayTag(st.client, strings.TrimSpace(p.Version))
	}
	switch st.state {
	case DotOrange, DotRed:
		return displayTag(st.client, st.upstream)
	default:
		return st.installed
	}
}

// runLabel says what pressing Run will do, so the one control that matters most
// names its outcome instead of reading "Run selected".
func runLabel(p domain.Profile, st profileStatus) string {
	if st.client == "custom" {
		return "Run · custom build"
	}
	build := buildLabel(st.client)
	version := targetVersion(p, st)
	if version == "" {
		version = displayVersion(st.client, p.Version)
	}
	switch st.state {
	case DotOrange:
		return "Update & run · " + build + " " + version
	case DotRed:
		return "Download & run · " + build + " " + version
	default:
		return "Run · " + build + " " + version
	}
}

// rowCaption is the profile row's second line: client, version, and the state in
// words, so a row reads correctly without its colour.
func rowCaption(p domain.Profile, st profileStatus, defaultClient string) string {
	if st.client == "custom" {
		if st.state == DotRed {
			return "Custom client · folder not found"
		}
		return "Custom client"
	}
	parts := []string{shortClientLabel(p.Client, defaultClient), displayVersion(st.client, p.Version)}
	latest := apppkg.IsLatestVersion(p.Version)
	switch st.state {
	case DotGreen:
		if latest && st.installed != "" {
			parts = append(parts, st.installed)
		}
	case DotOrange:
		parts = append(parts, st.installed, "update available")
	case DotRed:
		parts = append(parts, "not installed")
	}
	return strings.Join(parts, " · ")
}

// statusSentence is the detail pane's plain-language status line.
func statusSentence(p domain.Profile, st profileStatus) string {
	if !apppkg.IsKnownClient(st.client) {
		return "Unknown client: pick one in Edit"
	}
	build := buildLabel(st.client)
	switch st.state {
	case DotGreen:
		if st.client == "custom" {
			return "Ready: the custom executable folder exists"
		}
		return "Ready: " + build + " " + st.installed + " is installed"
	case DotOrange:
		return "Update available: " + build + " " + displayTag(st.client, st.upstream) + " is out, " + st.installed + " is installed"
	case DotRed:
		if st.client == "custom" {
			return "The custom executable folder was not found"
		}
		if v := targetVersion(p, st); v != "" {
			return "Not installed: Run will download " + build + " " + v
		}
		return "Not installed: Run will download the newest " + build
	default:
		return "Checking what is installed…"
	}
}

var starOnSVG = fyne.NewStaticResource("star-on.svg", []byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24"><path d="M12.00 1.60 L14.70 8.88 L22.46 9.20 L16.37 14.02 L18.47 21.50 L12.00 17.20 L5.53 21.50 L7.63 14.02 L1.54 9.20 L9.30 8.88 Z"/></svg>`))

// The inner star winds the other way: Fyne's recolouring drops fill-rule, so the
// hole has to come from the nonzero winding rule.
var starOffSVG = fyne.NewStaticResource("star-off.svg", []byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24"><path d="M12.00 1.60 L14.70 8.88 L22.46 9.20 L16.37 14.02 L18.47 21.50 L12.00 17.20 L5.53 21.50 L7.63 14.02 L1.54 9.20 L9.30 8.88 Z M10.24 10.17 L4.77 10.25 L9.15 13.53 L7.53 18.75 L12.00 15.60 L16.47 18.75 L14.85 13.53 L19.23 10.25 L13.76 10.17 L12.00 5.00 Z"/></svg>`))

// startupIcon is the accent-filled star when the profile launches on startup,
// else a hollow one in the foreground colour.
func startupIcon(on bool) fyne.Resource {
	if on {
		return theme.NewPrimaryThemedResource(starOnSVG)
	}
	return theme.NewThemedResource(starOffSVG)
}
