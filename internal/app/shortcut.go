package app

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"runttd/internal/domain"
	"runttd/internal/platform"
)

// ProfileShortcutArgs is the command line a profile shortcut launches with. It
// runs headless so no launcher window opens, and omits --wait since nothing waits
// on a double-clicked shortcut.
func ProfileShortcutArgs(profileName string) []string {
	return []string{"--headless", "--profile", profileName}
}

// GenerateProfileShortcut writes a desktop shortcut for one profile, in the folder
// platform.ShortcutDir picks, and returns the file it wrote. An empty title falls
// back to the profile name.
func GenerateProfileShortcut(profile domain.Profile, title string) (string, error) {
	exePath, err := runningExecutable()
	if err != nil {
		return "", fmt.Errorf("could not locate the RunTTD executable: %w", err)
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
		// The title is free text, so record the profile name here.
		Description: "RunTTD profile: " + profile.Name,
	})
}

// ShortcutLocationPhrase says where GenerateProfileShortcut puts a shortcut, worded
// to follow "Creates a shortcut".
func ShortcutLocationPhrase() string {
	exePath, err := runningExecutable()
	if err != nil {
		return "next to RunTTD"
	}
	return shortcutLocationPhrase(exePath)
}

func shortcutLocationPhrase(exePath string) string {
	if _, ok := platform.AppBundlePath(exePath); ok {
		return "on your Desktop"
	}
	return "next to RunTTD"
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
