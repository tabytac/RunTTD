package fyne

import (
	"path/filepath"
	"strings"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/widget"

	"runttd/internal/domain"
	"runttd/internal/messages"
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
	candidate := messages.English("profile.restored_name", messages.Values{"Name": base})
	for n := 2; indexOfProfileByName(profiles, candidate) >= 0; n++ {
		candidate = messages.English("profile.restored_numbered_name", messages.Values{"Name": base, "Number": n})
	}
	return candidate
}

// uniqueProfileName returns "base Copy", or "base Copy (n)" with the lowest free n, compared case-insensitively.
func uniqueProfileName(profiles []domain.Profile, base string) string {
	candidate := messages.English("profile.copy_name", messages.Values{"Name": base})
	for n := 2; indexOfProfileByName(profiles, candidate) >= 0; n++ {
		candidate = messages.English("profile.copy_numbered_name", messages.Values{"Name": base, "Number": n})
	}
	return candidate
}

func profileIntent(p domain.Profile, marker string) (caption, target string) {
	values := messages.Values{"Target": marker}
	mode := p.LaunchMode
	if (mode == "file" || mode == "folder") && strings.TrimSpace(p.SavePath) == "" {
		mode = "" // the launch has nothing to load
	}
	switch mode {
	case "file":
		return messages.Text("intent.file", values), filepath.Base(p.SavePath)
	case "folder":
		key := "intent.folder_both"
		switch p.AutoLatestFilter {
		case "sav":
			key = "intent.folder_save"
		case "scn":
			key = "intent.folder_scenario"
		}
		if p.SaveSearchSubfolders {
			key += "_recursive"
		}
		return messages.Text(key, values), filepath.Base(p.SavePath)
	case "multiplayer":
		return messages.Text("intent.server", values), valueOrDefault(p.ServerIpPort, messages.Text("profile.server"))
	default:
		return messages.Text("intent.main_menu"), ""
	}
}

// filterDisplay maps an auto-latest filter to its label and value; the label is plural only for both types.
func filterDisplay(filter string) (label, value string) {
	switch filter {
	case "sav", "scn":
		return messages.Text("profile.file_type"), fileFilterOptions.label(filter)
	default:
		return messages.Text("profile.file_types"), fileFilterOptions.label("both")
	}
}

func newGRFDesc(mode string) string {
	switch strings.ToUpper(strings.TrimSpace(mode)) {
	case "Q":
		return messages.Text("profile.skip_newgrf_loading_at_startup")
	case "QQ":
		return messages.Text("profile.disable_all_newgrf_scanning_and_loading")
	default:
		return ""
	}
}
