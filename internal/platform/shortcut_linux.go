//go:build linux

package platform

import (
	"path/filepath"
	"strings"
)

// CreateShortcut writes an XDG .desktop entry into destDir and returns its path.
// It sets the executable bit because several desktops refuse to launch an entry without it.
func CreateShortcut(destDir string, spec ShortcutSpec) (string, error) {
	stem, err := validateShortcutSpec(destDir, spec)
	if err != nil {
		return "", err
	}
	path := filepath.Join(destDir, stem+".desktop")

	exec := desktopExecValue(spec.ExePath, spec.Args)
	var b strings.Builder
	b.WriteString("[Desktop Entry]\n")
	b.WriteString("Type=Application\n")
	b.WriteString("Version=1.0\n")
	b.WriteString("Name=" + desktopValue(spec.Name) + "\n")
	if spec.Description != "" {
		b.WriteString("Comment=" + desktopValue(spec.Description) + "\n")
	}
	b.WriteString("Exec=" + exec + "\n")
	if spec.WorkDir != "" {
		b.WriteString("Path=" + desktopValue(spec.WorkDir) + "\n")
	}
	b.WriteString("Icon=" + desktopValue(spec.ExePath) + "\n")
	b.WriteString("Terminal=false\n")
	b.WriteString("Categories=Game;\n")

	return writeShortcutFile(path, b.String(), spec.Replace)
}

// desktopValue escapes the characters the desktop-entry spec reserves inside a
// plain string value, and flattens newlines so one value cannot become two keys.
func desktopValue(s string) string {
	r := strings.NewReplacer(`\`, `\\`, "\n", " ", "\r", " ", "\t", `\t`)
	return r.Replace(s)
}

// desktopExecValue builds the Exec line. The spec double-quotes arguments,
// backslash-escapes some characters inside them, and writes a literal percent as
// "%%" because %f, %U and the like are field codes.
func desktopExecValue(exe string, args []string) string {
	parts := append([]string{exe}, args...)
	if strings.Contains(exe, "%") {
		// GLib looks for the first word on disk before it turns %% back into %.
		parts = append([]string{"/bin/sh", "-c", `exec "$0" "$@"`}, parts...)
	}
	quoted := make([]string, 0, len(parts))
	for _, part := range parts {
		inner := strings.NewReplacer(`\`, `\\\\`, `"`, `\\"`, "`", "\\\\`", `$`, `\\$`).Replace(part)
		quoted = append(quoted, `"`+inner+`"`)
	}
	return strings.ReplaceAll(strings.Join(quoted, " "), "%", "%%")
}
