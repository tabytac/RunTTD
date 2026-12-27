//go:build !windows && !darwin

package platform

import (
	"errors"
	"os/exec"
	"path/filepath"
	"strings"

	"runttd/internal/messages"
)

// linuxFileManagers are tried in order when xdg-open has no directory handler, as
// under WSLg, which ships no desktop session or file manager.
var linuxFileManagers = []string{"nautilus", "dolphin", "thunar", "nemo", "pcmanfm", "caja"}

// RevealInFileManager opens path in the OS file manager.
func RevealInFileManager(path string) error {
	return revealLinux(path)
}

// RevealFileInFileManager only opens the folder containing path, since Linux file
// managers lack a portable select flag.
func RevealFileInFileManager(path string) error {
	return revealLinux(filepath.Dir(path))
}

// revealLinux tries xdg-open, then each of linuxFileManagers. It waits on xdg-open
// so a non-zero "no handler" exit counts as failure.
func revealLinux(path string) error {
	if _, err := exec.LookPath("xdg-open"); err == nil {
		if err := exec.Command("xdg-open", path).Run(); err == nil {
			return nil
		}
	}
	for _, fm := range linuxFileManagers {
		if _, err := exec.LookPath(fm); err != nil {
			continue
		}
		if err := exec.Command(fm, path).Start(); err == nil {
			return nil
		}
	}
	return errors.New(messages.Text("library.no_file_manager", messages.Values{"Path": path, "Managers": strings.Join(linuxFileManagers, ", ")}))
}
