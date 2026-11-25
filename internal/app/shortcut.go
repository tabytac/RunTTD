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

// GenerateProfileShortcut writes a desktop shortcut for one profile beside the
// running executable and returns the file it wrote. An empty title falls back to
// the profile name.
func GenerateProfileShortcut(profile domain.Profile, title string) (string, error) {
	exePath, err := os.Executable()
	if err != nil {
		return "", fmt.Errorf("could not locate the RunTTD executable: %w", err)
	}
	// Point at the real target so the shortcut survives the symlink's removal.
	if resolved, err := filepath.EvalSymlinks(exePath); err == nil {
		exePath = resolved
	}
	exeDir := filepath.Dir(exePath)

	name := strings.TrimSpace(title)
	if name == "" {
		name = profile.Name
	}
	return platform.CreateShortcut(exeDir, platform.ShortcutSpec{
		Name:    name,
		ExePath: exePath,
		Args:    ProfileShortcutArgs(profile.Name),
		WorkDir: exeDir,
		// The title is free text, so record the profile name here.
		Description: "RunTTD profile: " + profile.Name,
	})
}
