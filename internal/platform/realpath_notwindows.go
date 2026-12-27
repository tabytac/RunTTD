//go:build !windows

package platform

import (
	"path/filepath"
	"runtime"
)

// foldsPathCase is whether the usual file systems ignore letter case in a path.
const foldsPathCase = runtime.GOOS == "darwin"

// ResolveExistingPath resolves aliases for path comparisons.
func ResolveExistingPath(path string) (string, error) {
	return filepath.EvalSymlinks(path)
}
