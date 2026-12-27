package platform

import (
	"os"
	"path/filepath"
	"strings"

	"runttd/internal/domain"
)

// DownloadsIntoDocs reports whether the download folder, or the subfolder of one
// client, is the documents folder itself, so installs would land among the user's
// saves. It reads the disk, which can block for long on an unreachable network drive.
func DownloadsIntoDocs(cfg *domain.Config) bool {
	docs := strings.TrimSpace(cfg.DocsBasePath)
	parent := strings.TrimSpace(cfg.ParentDir)
	if docs == "" || parent == "" {
		return false
	}
	trimmed := *cfg
	trimmed.ParentDir = parent
	for _, dir := range append([]string{parent}, managedRoots(&trimmed)...) {
		if sameFolder(dir, docs) {
			return true
		}
	}
	return false
}

func sameFolder(a, b string) bool {
	a, errA := filepath.Abs(a)
	b, errB := filepath.Abs(b)
	if errA != nil || errB != nil {
		return false
	}
	if a == b {
		return true
	}
	infoA, errA := os.Stat(a)
	infoB, errB := os.Stat(b)
	if errA == nil && errB == nil {
		return os.SameFile(infoA, infoB)
	}
	a, b = resolveFolder(a), resolveFolder(b)
	return a == b || foldsPathCase && strings.EqualFold(a, b)
}

// resolveFolder resolves the part of path that exists, so a folder still to be
// created compares equal through a link or a short name above it.
func resolveFolder(path string) string {
	rest := ""
	for dir := path; ; dir = filepath.Dir(dir) {
		if resolved, err := ResolveExistingPath(dir); err == nil {
			return filepath.Join(resolved, rest)
		}
		if dir == filepath.Dir(dir) {
			return path
		}
		rest = filepath.Join(filepath.Base(dir), rest)
	}
}
