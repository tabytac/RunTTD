package fyne

import (
	"runttd/internal/app"
	"runttd/internal/messages"
)

// option pairs a stored config code with the label the UI shows for it.
type option struct{ code, label string }

// optionTable is one option group in display order and the only place its labels live.
type optionTable []option

func (t optionTable) labels() []string {
	out := make([]string, len(t))
	for i, o := range t {
		out[i] = o.label
	}
	return out
}

// label returns the label for code, or "" for an unknown code.
func (t optionTable) label(code string) string {
	for _, o := range t {
		if o.code == code {
			return o.label
		}
	}
	return ""
}

// code returns the code for label; ok is false, with code "", for an unknown label.
func (t optionTable) code(label string) (code string, ok bool) {
	for _, o := range t {
		if o.label == label {
			return o.code, true
		}
	}
	return "", false
}

var (
	launchModeOptions = optionTable{
		{"", messages.Text("options.main_menu")},
		{"file", messages.Text("options.load_file")},
		{"folder", messages.Text("options.latest_in_folder")},
		{"multiplayer", messages.Text("options.multiplayer")},
	}
	fileFilterOptions = optionTable{
		{"both", messages.Text("options.saves_scenarios")},
		{"sav", messages.Text("options.saves_only")},
		{"scn", messages.Text("options.scenarios_only")},
	}
	newgrfOptions = optionTable{
		{"", messages.Text("options.default")},
		{"Q", messages.Text("options.skip_startup")},
		{"QQ", messages.Text("options.disable_all")},
	}
)

var clientOptionIDs = []string{"vanilla", "vanilla-nightly", "jgrpp", "custom"}

// clientOptions labels clients from the registry, so call it after registration;
// an unregistered client is left out rather than offered with a blank label.
func clientOptions() optionTable {
	t := make(optionTable, 0, len(clientOptionIDs))
	for _, id := range clientOptionIDs {
		if name := app.ClientDisplayName(id); name != "" {
			t = append(t, option{id, name})
		}
	}
	return t
}
