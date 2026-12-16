//go:build !windows

package platform

import "path/filepath"

// ResolveExistingPath resolves aliases for path comparisons.
func ResolveExistingPath(path string) (string, error) {
	return filepath.EvalSymlinks(path)
}
