package fyne

import (
	"errors"
	"path/filepath"
	"runtime"
	"strings"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/widget"
	"github.com/ncruces/zenity"

	"runttd/internal/messages"
)

// browseSavePath runs off the UI thread. The caller reads docsBase on the UI
// thread, since a settings save can write um.Config mid-pick.
func (um *UIManager) browseSavePath(docsBase, startPath, title string, directory bool) (string, error) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()

	var (
		selected string
		err      error
	)

	if directory {
		selected, err = zenity.SelectFile(
			zenity.Directory(),
			zenity.Title(title),
			zenity.Filename(startPath),
		)
	} else {
		selected, err = zenity.SelectFile(
			zenity.Title(title),
			zenity.FileFilters{
				{Name: messages.Text("pickers.openttd_saves_and_scenarios"), Patterns: []string{"*.sav", "*.scn"}},
			},
			zenity.Filename(startPath),
		)
	}
	if errors.Is(err, zenity.ErrCanceled) {
		return "", nil // a cancel is not an error; callers show a dialog on non-nil
	}
	if err != nil || selected == "" {
		return "", err
	}
	return pickedSavePath(docsBase, selected), nil
}

func pickedSavePath(docsBase, selected string) string {
	if docsBase == "" {
		return selected
	}

	rel, err := filepath.Rel(filepath.Join(docsBase, "save"), selected)
	// The editor strips leading save/ segments, even for a real nested save folder.
	if err != nil || !filepath.IsLocal(rel) || trimSavePrefix(strings.TrimSpace(rel)) != rel {
		return selected
	}
	return rel
}

// browseConfigPath runs off the UI thread. The caller reads docsBase on the UI
// thread, as for browseSavePath.
func (um *UIManager) browseConfigPath(docsBase, startPath string) (string, error) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()

	selected, err := zenity.SelectFile(
		zenity.Title(messages.Text("pickers.select_an_openttd_config_file")),
		zenity.FileFilters{
			{Name: messages.Text("pickers.openttd_config"), Patterns: []string{"*.cfg"}},
		},
		zenity.Filename(startPath),
	)
	if errors.Is(err, zenity.ErrCanceled) {
		return "", nil
	}
	if err != nil || selected == "" {
		return "", err
	}

	if docsBase != "" {
		if rel, relErr := filepath.Rel(docsBase, selected); relErr == nil && !strings.HasPrefix(rel, "..") {
			return rel, nil
		}
	}

	return selected, nil
}

// browseDirectory opens a Zenity directory picker and writes the chosen path
// into entry; onDone, which may be nil, runs on the UI thread once it closes.
func (um *UIManager) browseDirectory(entry *widget.Entry, title, logLabel string, onDone func()) {
	startText := typedPath(entry.Text) // read on the UI thread; the user can type while the picker is open
	go func() {
		runtime.LockOSThread()
		defer runtime.UnlockOSThread()
		if onDone != nil {
			defer fyne.Do(onDone) // deferred so it also runs on cancel, error and panic
		}
		defer func() {
			if r := recover(); r != nil {
				um.Logger.Append(messages.Text("logs.zenity_panic", messages.Values{"Cause": r}))
				fyne.Do(func() {
					um.showError(messages.Text("pickers.folder_panic", messages.Values{"Cause": r}))
				})
			}
		}()
		um.Logger.Append(messages.Text("logs.picker_open", messages.Values{"Picker": logLabel}))
		directory, err := zenity.SelectFile(
			zenity.Directory(),
			zenity.Title(title),
			zenity.Filename(startText),
		)
		um.Logger.Append(messages.Text("logs.picker_close", messages.Values{"Picker": logLabel, "Cause": err}))
		if errors.Is(err, zenity.ErrCanceled) {
			return // a cancel is not an error; stay silent
		}
		if err != nil {
			fyne.Do(func() {
				um.showErrorDialog(messages.Wrap("pickers.folder_failed", err, nil))
			})
			return
		}
		if directory != "" {
			fyne.Do(func() {
				entry.SetText(directory)
			})
		}
	}()
}
