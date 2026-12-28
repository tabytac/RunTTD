package fyne

import (
	"strings"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/theme"

	apppkg "runttd/internal/app"
	"runttd/internal/domain"
	"runttd/internal/messages"
)

// buildLabel names a client the way a player would say it next to a version.
func buildLabel(client string) string {
	switch client {
	case "jgrpp":
		return messages.Text("client.jgrpp_short")
	case "vanilla":
		return messages.Text("client.openttd_short")
	case "vanilla-nightly":
		return messages.Text("client.nightly_short")
	default:
		return messages.Text("status.custom_build")
	}
}

// displayTag shows a nightly build tag, such as 20260926-master-g1a2b3c4d, as its
// date, the form the library and the installed version use.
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

// runLabel is Run's button text; it names the action and the build and version it will run.
func runLabel(p domain.Profile, st profileStatus) string {
	if st.client == "custom" {
		return messages.Text("status.run_custom_build")
	}
	if !apppkg.IsKnownClient(st.client) {
		return messages.Text("action.run")
	}
	build := buildLabel(st.client)
	version := targetVersion(p, st)
	if version == "" {
		version = displayVersion(st.client, p.Version)
	}
	switch st.state {
	case DotOrange:
		return messages.Text("status.run_update", messages.Values{"Build": build, "Version": version})
	case DotRed:
		return messages.Text("status.run_download", messages.Values{"Build": build, "Version": version})
	default:
		return messages.Text("status.run_installed", messages.Values{"Build": build, "Version": version})
	}
}

// rowCaption is the profile row's second line: client, version, and the state in
// words, so a row reads correctly without its colour.
func rowCaption(p domain.Profile, st profileStatus, defaultClient string) string {
	if st.client == "custom" {
		if st.customExeMissing {
			return messages.Text("status.custom_client_executable_not_found")
		}
		if st.customExeBlocked {
			return messages.Text("status.custom_client_execute_permission")
		}
		if strings.TrimSpace(p.CustomExecutablePath) == "" {
			return messages.Text("status.custom_client_folder_not_set")
		}
		if st.state == DotRed {
			return messages.Text("status.custom_client_folder_not_found")
		}
		return messages.Text("status.custom_client")
	}
	values := messages.Values{
		"Client":    shortClientLabel(p.Client, defaultClient),
		"Version":   displayVersion(st.client, p.Version),
		"Installed": st.installed,
	}
	switch st.state {
	case DotGreen:
		if apppkg.IsLatestVersion(p.Version) && st.installed != "" {
			return messages.Text("status.row_latest", values)
		}
	case DotOrange:
		return messages.Text("status.row_update", values)
	case DotRed:
		return messages.Text("status.row_missing", values)
	}
	return messages.Text("status.row", values)
}

// statusSentence is the detail pane's plain-language status line.
func statusSentence(p domain.Profile, st profileStatus) string {
	if !apppkg.IsKnownClient(st.client) {
		return messages.Text("status.unknown_client_pick_one_in_edit")
	}
	build := buildLabel(st.client)
	switch st.state {
	case DotGreen:
		if st.client == "custom" {
			return messages.Text("status.ready_custom")
		}
		return messages.Text("status.ready", messages.Values{"Build": build, "Installed": st.installed})
	case DotOrange:
		return messages.Text("status.update", messages.Values{"Build": build, "Available": displayTag(st.client, st.upstream), "Installed": st.installed})
	case DotRed:
		if st.customExeMissing {
			return messages.Text("status.custom_executable_missing")
		}
		if st.customExeBlocked {
			return messages.Text("status.custom_execute_permission")
		}
		if st.client == "custom" && strings.TrimSpace(p.CustomExecutablePath) == "" {
			return messages.Text("status.custom_folder_not_set")
		}
		if st.client == "custom" {
			return messages.Text("status.the_custom_executable_folder_was_not")
		}
		if st.checkFailed {
			return messages.Text("status.check_failed_not_installed", messages.Values{"Build": build})
		}
		if v := targetVersion(p, st); v != "" {
			return messages.Text("status.download_version", messages.Values{"Build": build, "Version": v})
		}
		return messages.Text("status.download_latest", messages.Values{"Build": build})
	default:
		if st.checkFailed && st.installed != "" {
			return messages.Text("status.check_failed_using_installed", messages.Values{"Build": build, "Installed": st.installed})
		}
		return messages.Text("status.checking_what_is_installed")
	}
}

var starOnSVG = fyne.NewStaticResource("star-on.svg", []byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24"><path d="M12.00 1.60 L14.70 8.88 L22.46 9.20 L16.37 14.02 L18.47 21.50 L12.00 17.20 L5.53 21.50 L7.63 14.02 L1.54 9.20 L9.30 8.88 Z"/></svg>`))

// starOffSVG's inner star winds the other way. Fyne's recolouring drops fill-rule,
// so the hole has to come from the nonzero winding rule.
var starOffSVG = fyne.NewStaticResource("star-off.svg", []byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24"><path d="M12.00 1.60 L14.70 8.88 L22.46 9.20 L16.37 14.02 L18.47 21.50 L12.00 17.20 L5.53 21.50 L7.63 14.02 L1.54 9.20 L9.30 8.88 Z M10.24 10.17 L4.77 10.25 L9.15 13.53 L7.53 18.75 L12.00 15.60 L16.47 18.75 L14.85 13.53 L19.23 10.25 L13.76 10.17 L12.00 5.00 Z"/></svg>`))

// startupIcon is the accent-filled star when the profile launches on startup,
// else a hollow one in the foreground colour.
func startupIcon(on bool) fyne.Resource {
	if on {
		return theme.NewPrimaryThemedResource(starOnSVG)
	}
	return theme.NewThemedResource(starOffSVG)
}
