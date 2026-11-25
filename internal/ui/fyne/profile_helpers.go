package fyne

import (
	"fmt"
	"path/filepath"
	"strings"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/widget"

	"runttd/internal/domain"
)

func centeredLabel(text string) *widget.Label {
	l := widget.NewLabel(text)
	l.Alignment = fyne.TextAlignCenter
	l.Wrapping = fyne.TextWrapWord
	return l
}

func mutedCenteredLabel(text string) *widget.Label {
	l := centeredLabel(text)
	l.Importance = widget.LowImportance
	return l
}

func mutedLabel(text string) *widget.Label {
	l := widget.NewLabel(text)
	l.Importance = widget.LowImportance
	return l
}

// versionCaption formats the app version for display; a blank version reads "dev".
func versionCaption(version string) string {
	if v := strings.TrimSpace(version); v != "" {
		return v
	}
	return "dev"
}

func indexOfProfileByName(profiles []domain.Profile, name string) int {
	needle := strings.TrimSpace(name)
	if needle == "" {
		return -1
	}
	for i, p := range profiles {
		if strings.EqualFold(strings.TrimSpace(p.Name), needle) {
			return i
		}
	}
	return -1
}

// reorderProfiles returns a new slice with the profile at from inserted before
// Fyne's drag destination to, leaving profiles unchanged. The move can shift other
// indices, so callers re-resolve any selection by name.
func reorderProfiles(profiles []domain.Profile, from, to int) []domain.Profile {
	if to > from {
		to--
	}
	profile := profiles[from]
	rest := make([]domain.Profile, 0, len(profiles)-1)
	rest = append(rest, profiles[:from]...)
	rest = append(rest, profiles[from+1:]...)

	out := make([]domain.Profile, 0, len(profiles))
	out = append(out, rest[:to]...)
	out = append(out, profile)
	out = append(out, rest[to:]...)
	return out
}

// restoredProfileName keeps a restored profile's name unique, which selection,
// auto-launch and the startup marker all resolve by. A new profile can have taken
// the name while the undo offer was up, and the editor forbids duplicates.
func restoredProfileName(profiles []domain.Profile, base string) string {
	if indexOfProfileByName(profiles, base) < 0 {
		return base
	}
	candidate := base + " (restored)"
	for n := 2; indexOfProfileByName(profiles, candidate) >= 0; n++ {
		candidate = fmt.Sprintf("%s (restored %d)", base, n)
	}
	return candidate
}

// uniqueProfileName returns "base Copy", or "base Copy (n)" with the lowest free n, compared case-insensitively.
func uniqueProfileName(profiles []domain.Profile, base string) string {
	candidate := base + " Copy"
	for n := 2; indexOfProfileByName(profiles, candidate) >= 0; n++ {
		candidate = fmt.Sprintf("%s Copy (%d)", base, n)
	}
	return candidate
}

func intentParts(p domain.Profile) (verb, target string) {
	switch p.LaunchMode {
	case "file":
		return "Load the selected file", filepath.Base(p.SavePath)
	case "folder":
		verb := "Load the most recent " + folderItemNoun(p.AutoLatestFilter)
		if p.SaveSearchSubfolders {
			verb += " anywhere in"
		} else {
			verb += " in"
		}
		return verb, filepath.Base(p.SavePath)
	case "multiplayer":
		return "Launch and join the server at", valueOrDefault(p.ServerIpPort, "Server")
	default:
		return "Launch straight into the main menu", ""
	}
}

func folderItemNoun(filter string) string {
	switch filter {
	case "sav":
		return "save"
	case "scn":
		return "scenario"
	default:
		return "save or scenario"
	}
}

// filterDisplay maps an auto-latest filter to its label and value; the label is plural only for both types.
func filterDisplay(filter string) (label, value string) {
	switch filter {
	case "sav":
		return "File type", "Saves only"
	case "scn":
		return "File type", "Scenarios only"
	default:
		return "File types", "Saves & Scenarios"
	}
}

func newGRFDesc(mode string) string {
	switch strings.ToUpper(strings.TrimSpace(mode)) {
	case "Q":
		return "Skip NewGRF loading at startup"
	case "QQ":
		return "Disable all NewGRF scanning and loading for the session"
	default:
		return ""
	}
}
