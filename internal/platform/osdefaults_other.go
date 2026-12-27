//go:build !windows && !darwin

package platform

// foldsPathCase is whether the usual file systems ignore letter case in a path.
const foldsPathCase = false

const documentsSubdir = ".local/share"

// DefaultOSType returns the release asset OS tag for the running platform.
func DefaultOSType() string {
	return "linux-generic-amd64"
}
