//go:build windows

package platform

import "runtime"

// foldsPathCase is whether the usual file systems ignore letter case in a path.
const foldsPathCase = true

// LegacyGameDir is only looked for on Linux.
func LegacyGameDir() string { return "" }

func separateConfigDir(string) string { return "" }

// DefaultOSType returns the release asset OS tag for the running platform.
func DefaultOSType() string {
	switch runtime.GOARCH {
	case "386":
		return "windows-win32"
	case "arm64":
		return "windows-arm64"
	default:
		return "windows-win64"
	}
}
