package app

import (
	"os"
	"path/filepath"
	"strings"

	"runttd/internal/domain"
	"runttd/internal/messages"
	"runttd/internal/platform"
)

// ProfileShortcutArgs is the command line a profile shortcut launches with. It
// runs headlessly and reports failures when there is no console.
func ProfileShortcutArgs(profileName string) []string {
	return []string{"--headless", "--notify", "--profile", profileName}
}

// GenerateProfileShortcut writes a desktop shortcut for one profile, in the folder
// platform.ShortcutDir picks, and returns the file it wrote. An empty title falls
// back to the profile name. Without replace, a taken file name returns that file's path
// and platform.ErrShortcutExists.
func GenerateProfileShortcut(profile domain.Profile, title string, replace bool) (string, error) {
	exePath, err := runningExecutable()
	if err != nil {
		return "", messages.Wrap("shortcut.exe_lookup_failed", err, nil)
	}
	destDir, err := platform.ShortcutDir(exePath)
	if err != nil {
		return "", err
	}
	exeDir := filepath.Dir(exePath)

	name := strings.TrimSpace(title)
	if name == "" {
		name = profile.Name
	}
	return platform.CreateShortcut(destDir, platform.ShortcutSpec{
		Name:    name,
		ExePath: exePath,
		Args:    ProfileShortcutArgs(profile.Name),
		WorkDir: exeDir,
		Replace: replace,
		// The title is free text, so record the profile name here.
		Description: messages.Text("shortcut.description", messages.Values{"Profile": profile.Name}),
	})
}

// ShortcutOnDesktop reports where a new shortcut will be written.
func ShortcutOnDesktop() bool {
	exePath, err := runningExecutable()
	if err != nil {
		return false
	}
	return shortcutOnDesktop(exePath)
}

func shortcutOnDesktop(exePath string) bool {
	_, bundled := platform.AppBundlePath(exePath)
	return bundled
}

// runningExecutable resolves symlinks so a shortcut points at the real target and
// survives the removal of a link RunTTD was started through.
func runningExecutable() (string, error) {
	exePath, err := os.Executable()
	if err != nil {
		return "", err
	}
	if resolved, err := filepath.EvalSymlinks(exePath); err == nil {
		exePath = resolved
	}
	return exePath, nil
}
