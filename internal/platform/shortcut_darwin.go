//go:build darwin

package platform

import (
	"os"
	"path/filepath"
	"strings"

	"runttd/internal/messages"
)

// CreateShortcut writes a double-clickable .command script into destDir and returns
// its path. A .command also opens Terminal, which an .app bundle would not, but a bundle
// needs a plist and a binary stub, more to generate and keep valid than this warrants.
func CreateShortcut(destDir string, spec ShortcutSpec) (string, error) {
	stem, err := validateShortcutSpec(destDir, spec)
	if err != nil {
		return "", err
	}
	path := filepath.Join(destDir, stem+".command")

	var b strings.Builder
	b.WriteString("#!/bin/sh\n")
	if spec.Description != "" {
		b.WriteString("# " + strings.ReplaceAll(spec.Description, "\n", " ") + "\n")
	}
	if spec.WorkDir != "" {
		b.WriteString("cd " + posixQuote(spec.WorkDir) + " || exit 1\n")
	}
	b.WriteString("exec " + posixQuote(spec.ExePath))
	for _, arg := range spec.Args {
		b.WriteString(" " + posixQuote(arg))
	}
	b.WriteString("\n")

	if err := os.WriteFile(path, []byte(b.String()), 0o755); err != nil {
		return "", messages.Wrap("shortcut.write_failed", err, messages.Values{"Path": path})
	}
	return path, nil
}

// posixQuote wraps s in single quotes, which the shell takes literally, closing
// and reopening them around each single quote in s.
func posixQuote(s string) string {
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}
