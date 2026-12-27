package platform

import (
	"os"

	"golang.org/x/sys/windows"
)

// foldsPathCase is whether the usual file systems ignore letter case in a path.
const foldsPathCase = true

// ResolveExistingPath resolves aliases and junctions for path comparisons.
func ResolveExistingPath(path string) (string, error) {
	file, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer file.Close()

	handle := windows.Handle(file.Fd())
	buffer := make([]uint16, windows.MAX_PATH)
	for {
		// Zero requests the normalized DOS path.
		size, err := windows.GetFinalPathNameByHandle(handle, &buffer[0], uint32(len(buffer)), 0)
		if err != nil {
			return "", err
		}
		if size < uint32(len(buffer)) {
			return windows.UTF16ToString(buffer[:size]), nil
		}
		buffer = make([]uint16, size)
	}
}
