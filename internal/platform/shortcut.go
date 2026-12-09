package platform

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// ErrShortcutNeedsInstall refuses a shortcut to an app whose path is gone once its
// disk image is ejected or the app quits.
var ErrShortcutNeedsInstall = errors.New("move RunTTD to your Applications folder and open it from there, since it is running from a disk image or a temporary copy")

// ShortcutDir returns the folder profile shortcuts go in: the Desktop for a macOS app
// bundle, which must not be written to, else the executable's folder.
func ShortcutDir(exePath string) (string, error) {
	bundle, ok := AppBundlePath(exePath)
	if !ok {
		return filepath.Dir(exePath), nil
	}
	if IsTranslocated(bundle) || onReadOnlyVolume(bundle) {
		return "", ErrShortcutNeedsInstall
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "", fmt.Errorf("could not find your home folder: %w", err)
	}
	return filepath.Join(home, "Desktop"), nil
}

// ShortcutSpec describes one desktop shortcut, written as a .lnk on Windows, a
// .command script on macOS and a .desktop entry on Linux.
type ShortcutSpec struct {
	Name        string   // display name, and the filename stem after sanitising
	ExePath     string   // absolute path to the launcher executable
	Args        []string // arguments handed to ExePath
	WorkDir     string   // working directory the shortcut launches in
	Description string   // tooltip or comment; may be empty
}

// shortcutNameReplacer maps every character Windows forbids in a filename, plus
// the separators the other two platforms care about, to a space.
var shortcutNameReplacer = strings.NewReplacer(
	`\`, " ", "/", " ", ":", " ", "*", " ", "?", " ", `"`, " ", "<", " ", ">", " ", "|", " ",
)

// reservedDeviceNames are the DOS device names Windows refuses as a filename,
// whatever extension follows them.
var reservedDeviceNames = map[string]bool{
	"CON": true, "PRN": true, "AUX": true, "NUL": true,
	"COM1": true, "COM2": true, "COM3": true, "COM4": true, "COM5": true,
	"COM6": true, "COM7": true, "COM8": true, "COM9": true,
	"LPT1": true, "LPT2": true, "LPT3": true, "LPT4": true, "LPT5": true,
	"LPT6": true, "LPT7": true, "LPT8": true, "LPT9": true,
}

// sanitiseShortcutName turns a profile name into a filename stem legal on all three
// platforms and collapses leftover runs of spaces. A reserved name gets a suffix
// rather than an error, and every platform produces the same stem.
func sanitiseShortcutName(name string) string {
	cleaned := strings.Join(strings.Fields(shortcutNameReplacer.Replace(name)), " ")
	cleaned = strings.Trim(cleaned, " .") // Windows also rejects a trailing dot or space
	if cleaned == "" {
		return "RunTTD"
	}
	if reservedDeviceNames[strings.ToUpper(cleaned)] {
		return cleaned + " shortcut"
	}
	return cleaned
}

// validateShortcutSpec runs the checks every platform shares and returns the
// sanitised filename stem.
func validateShortcutSpec(destDir string, spec ShortcutSpec) (string, error) {
	if strings.TrimSpace(spec.ExePath) == "" {
		return "", fmt.Errorf("no RunTTD executable to point the shortcut at")
	}
	if _, err := os.Stat(spec.ExePath); err != nil {
		return "", fmt.Errorf("RunTTD executable %s is not readable: %w", spec.ExePath, err)
	}
	if strings.TrimSpace(destDir) == "" {
		return "", fmt.Errorf("no folder to write the shortcut into")
	}
	if err := os.MkdirAll(destDir, 0o755); err != nil {
		return "", fmt.Errorf("could not create %s: %w", destDir, err)
	}
	return sanitiseShortcutName(spec.Name), nil
}
