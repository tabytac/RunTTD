package platform

import (
	"path/filepath"
	"strings"
)

// isPlainFileName reports whether name is a single path element. Mirror-supplied
// names are joined into local paths, so one with a separator or ".." could overwrite
// and then delete a file outside the download folder.
func isPlainFileName(name string) bool {
	return name != "" && name != "." && name != ".." &&
		!strings.ContainsAny(name, `/\:`) && filepath.Base(name) == name
}
