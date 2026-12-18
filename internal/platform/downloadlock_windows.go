package platform

import (
	"errors"
	"os"
	"path/filepath"

	"golang.org/x/sys/windows"
)

// Delete-on-close releases ownership even when the launcher is killed.
func tryDownloadLock(dir string) (*os.File, error) {
	path := filepath.Join(dir, ".runttd-download.lock")
	name, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return nil, err
	}
	h, err := windows.CreateFile(name, windows.GENERIC_WRITE|windows.DELETE, 0, nil, windows.CREATE_NEW, windows.FILE_FLAG_DELETE_ON_CLOSE, 0)
	if err == windows.ERROR_FILE_EXISTS || err == windows.ERROR_SHARING_VIOLATION {
		// An unrelated file with the same name must neither be deleted nor block forever.
		f, openErr := os.Open(path)
		if openErr == nil {
			f.Close()
		} else if os.IsNotExist(openErr) || errors.Is(openErr, windows.ERROR_SHARING_VIOLATION) {
			return nil, nil
		}
	}
	if err != nil {
		return nil, err
	}
	return os.NewFile(uintptr(h), path), nil
}
