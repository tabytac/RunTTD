package fyne

import "strings"

// versionTrackHintText returns the per-client note about what "latest" resolves
// to, or "" for nightly and custom. JGRPP "latest" is stable-only by design.
func versionTrackHintText(clientID string) string {
	switch clientID {
	case "vanilla":
		return "\"latest (Stable)\" tracks final releases only.\n" +
			"\"latest (Testing)\" also includes betas and release candidates."
	case "jgrpp":
		return "\"latest\" installs the newest stable release.\n" +
			"To play a pre-release, pick its version yourself."
	default:
		return ""
	}
}

// defaultVersionOptions returns the version dropdown presets for a client track.
func defaultVersionOptions(clientID string) []string {
	switch clientID {
	case "vanilla":
		return []string{"latest (Stable)", "latest (Testing)"}
	case "vanilla-nightly":
		return []string{"latest"}
	default:
		return []string{"latest"}
	}
}

// versionOptionsFor lists the per-track "latest" presets first, then the fetched versions.
func versionOptionsFor(clientID string, fetched []string) []string {
	return append(defaultVersionOptions(clientID), fetched...)
}

// displayVersion turns a stored version into the field's display string, normalising the "latest" aliases per track.
func displayVersion(clientID, stored string) string {
	s := strings.TrimSpace(stored)
	lower := strings.ToLower(s)
	switch clientID {
	case "vanilla", "vanilla-nightly":
		if clientID == "vanilla-nightly" {
			switch lower {
			case "", "latest", "latest-stable", "latest-testing", "latest (stable)", "latest (testing)":
				return "latest"
			default:
				return s
			}
		}
		switch lower {
		case "", "latest", "latest-stable", "latest (stable)":
			return "latest (Stable)"
		case "latest-testing", "latest (testing)":
			return "latest (Testing)"
		default:
			return s
		}
	default:
		if s == "" {
			return "latest"
		}
		return s
	}
}

// storedVersion is the inverse of displayVersion; it maps field text to the canonical value saved on the profile.
func storedVersion(clientID, entered string) string {
	s := strings.TrimSpace(entered)
	lower := strings.ToLower(s)
	switch clientID {
	case "vanilla", "vanilla-nightly":
		if clientID == "vanilla-nightly" {
			if lower == "" || lower == "latest" || lower == "latest-stable" || lower == "latest-testing" || lower == "latest (stable)" || lower == "latest (testing)" {
				return ""
			}
			return s
		}
		switch lower {
		case "", "latest", "latest-stable", "latest (stable)":
			return "latest-stable"
		case "latest-testing", "latest (testing)":
			return "latest-testing"
		default:
			return s
		}
	default:
		if lower == "" || lower == "latest" {
			return ""
		}
		return s
	}
}

// companyPasswordClientID treats an empty selection as jgrpp, the save handler's default,
// not Config.DefaultClient, so don't route it through EffectiveClient.
func companyPasswordClientID(cli string) string {
	if cli == "" {
		return "jgrpp"
	}
	return cli
}
