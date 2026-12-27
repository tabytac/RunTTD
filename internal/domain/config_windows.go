//go:build windows

package domain

import (
	"errors"
	"os"
	"time"

	"golang.org/x/sys/windows"
)

// renameRetryDelays spaces out retries of a blocked config rename: eight tries
// over about half a second, enough to outlast a virus scan of the freshly
// written file without stalling a save the user is waiting on.
var renameRetryDelays = []time.Duration{
	20 * time.Millisecond, 40 * time.Millisecond, 60 * time.Millisecond, 80 * time.Millisecond,
	100 * time.Millisecond, 100 * time.Millisecond, 100 * time.Millisecond,
}

func tryConfigLock(path string) (*os.File, error) {
	name, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return nil, err
	}
	h, err := windows.CreateFile(name, windows.GENERIC_WRITE, 0, nil, windows.OPEN_ALWAYS, windows.FILE_ATTRIBUTE_NORMAL, 0)
	if err == windows.ERROR_SHARING_VIOLATION {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return os.NewFile(uintptr(h), path), nil
}

// renameConfig retries a rename that fails because another process, such as a
// second RunTTD, an editor, an antivirus scanner or a sync client, briefly has
// the config open. Windows refuses to replace an open file.
func renameConfig(from, to string) error {
	err := os.Rename(from, to)
	for _, delay := range renameRetryDelays {
		if err == nil || !isSharingError(err) {
			break
		}
		time.Sleep(delay)
		err = os.Rename(from, to)
	}
	return err
}

// readConfig retries for up to a second, since Windows refuses to open the config while
// another RunTTD's save is replacing it.
func readConfig(filename string) ([]byte, error) {
	deadline := time.Now().Add(time.Second)
	data, err := os.ReadFile(filename)
	for isSharingError(err) && time.Now().Before(deadline) {
		time.Sleep(20 * time.Millisecond)
		data, err = os.ReadFile(filename)
	}
	return data, err
}

func isSharingError(err error) bool {
	return errors.Is(err, windows.ERROR_ACCESS_DENIED) ||
		errors.Is(err, windows.ERROR_SHARING_VIOLATION) ||
		errors.Is(err, windows.ERROR_LOCK_VIOLATION)
}
