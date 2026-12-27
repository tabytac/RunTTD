package platform

import (
	"os"
	"path/filepath"

	"golang.org/x/sys/windows"
)

// Delete-on-close releases ownership even when the launcher is killed, though not when
// the PC loses power, which leaves the empty file behind.
func tryDownloadLock(dir string) (*os.File, error) {
	path := filepath.Join(dir, ".runttd-download.lock")
	name, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return nil, err
	}
	h, err := windows.CreateFile(name, windows.GENERIC_WRITE|windows.DELETE, 0, nil, windows.CREATE_NEW, windows.FILE_FLAG_DELETE_ON_CLOSE, 0)
	if err == windows.ERROR_FILE_EXISTS || err == windows.ERROR_SHARING_VIOLATION {
		// An unrelated file with the same name must neither be deleted nor block forever.
		info, statErr := os.Lstat(path)
		if os.IsNotExist(statErr) {
			return nil, nil
		}
		if statErr == nil && info.Mode().IsRegular() && info.Size() == 0 {
			h, err = windows.CreateFile(name, windows.GENERIC_WRITE|windows.DELETE, 0, nil, windows.OPEN_EXISTING, windows.FILE_FLAG_DELETE_ON_CLOSE, 0)
			if err == windows.ERROR_FILE_NOT_FOUND || err == windows.ERROR_SHARING_VIOLATION {
				return nil, nil
			}
		}
	}
	if err != nil {
		return nil, err
	}
	return os.NewFile(uintptr(h), path), nil
}
