package fyne

import (
	"strings"

	"runttd/internal/app"
	"runttd/internal/messages"
)

var (
	latestLabel               = versionPresetLabel("version.latest", messages.Text("version.latest"))
	stableLabel, testingLabel = vanillaPresetLabels(messages.Text("version.stable"), messages.Text("version.testing"))
)

func versionPresetLabel(id, label string) string {
	label = strings.TrimSpace(label)
	fallback := messages.English(id)
	if app.IsLatestVersion(label) && !strings.EqualFold(label, fallback) {
		return fallback
	}
	return label
}

func vanillaPresetLabels(stable, testing string) (string, string) {
	stable = versionPresetLabel("version.stable", stable)
	testing = versionPresetLabel("version.testing", testing)
	if strings.EqualFold(stable, testing) {
		return messages.English("version.stable"), messages.English("version.testing")
	}
	return stable, testing
}

// versionTrackHintText returns the per-client note about what "latest" resolves
// to, or "" for nightly and custom. JGRPP "latest" is stable-only by design.
func versionTrackHintText(clientID string) string {
	switch clientID {
	case "vanilla":
		return messages.Text("version.vanilla_hint", messages.Values{"Stable": stableLabel, "Testing": testingLabel})
	case "jgrpp":
		return messages.Text("version.jgrpp_hint", messages.Values{"Latest": latestLabel})
	default:
		return ""
	}
}

// defaultVersionOptions returns the version dropdown presets for a client track.
func defaultVersionOptions(clientID string) []string {
	switch clientID {
	case "vanilla":
		return []string{stableLabel, testingLabel}
	default:
		return []string{latestLabel}
	}
}

// versionOptionsFor lists the per-track "latest" presets first, then the fetched versions.
func versionOptionsFor(clientID string, fetched []string) []string {
	return append(defaultVersionOptions(clientID), fetched...)
}

func isLatestPreset(clientID, version string) bool {
	switch clientID {
	case "vanilla", "vanilla-nightly":
		return app.IsLatestVersion(version)
	default:
		// Keep track-specific aliases visible on clients without a track selector.
		return version == "" || strings.EqualFold(version, "latest")
	}
}

func displayVersion(clientID, stored string) string {
	s := strings.TrimSpace(stored)
	if !isLatestPreset(clientID, s) {
		return s
	}
	if clientID != "vanilla" {
		return latestLabel
	}
	if app.LatestTrack(clientID, s) == "testing" {
		return testingLabel
	}
	return stableLabel
}

// storedVersion is the inverse of displayVersion; it maps field text to the canonical value saved on the profile.
func storedVersion(clientID, entered string) string {
	s := strings.TrimSpace(entered)
	if clientID == "vanilla" {
		switch {
		case strings.EqualFold(s, stableLabel):
			return "latest-stable"
		case strings.EqualFold(s, testingLabel):
			return "latest-testing"
		}
	} else if strings.EqualFold(s, latestLabel) {
		return ""
	}
	if !isLatestPreset(clientID, s) {
		return s
	}
	if clientID == "vanilla" {
		return "latest-" + app.LatestTrack(clientID, s)
	}
	return ""
}

// companyPasswordClientID treats an empty selection as jgrpp, the save handler's default,
// not Config.DefaultClient, so don't route it through EffectiveClient.
func companyPasswordClientID(cli string) string {
	if cli == "" {
		return "jgrpp"
	}
	return cli
}
