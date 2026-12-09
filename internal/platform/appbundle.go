package platform

import (
	"path"
	"strings"
)

// AppBundlePath returns the .app folder when exePath is <name>.app/Contents/MacOS/<exe>.
// It takes macOS slash paths on any OS, and ignores case, as a path typed in
// Terminal on a case-insensitive volume keeps whatever case was typed.
func AppBundlePath(exePath string) (bundle string, ok bool) {
	macOS := path.Dir(exePath)
	contents := path.Dir(macOS)
	bundle = path.Dir(contents)
	if !strings.EqualFold(path.Base(macOS), "MacOS") ||
		!strings.EqualFold(path.Base(contents), "Contents") ||
		!strings.HasSuffix(strings.ToLower(bundle), ".app") {
		return "", false
	}
	return bundle, true
}

// IsTranslocated reports whether Gatekeeper is running the bundle from a temporary copy.
func IsTranslocated(bundle string) bool {
	return strings.Contains(bundle, "/AppTranslocation/")
}
