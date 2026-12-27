//go:build darwin

package platform

// foldsPathCase is whether the usual file systems ignore letter case in a path.
const foldsPathCase = true

const documentsSubdir = "Documents"

// DefaultOSType returns the release asset OS tag for the running platform.
func DefaultOSType() string {
	return "macos-universal"
}
