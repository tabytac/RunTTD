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

func isSharingError(err error) bool {
	return errors.Is(err, windows.ERROR_ACCESS_DENIED) ||
		errors.Is(err, windows.ERROR_SHARING_VIOLATION) ||
		errors.Is(err, windows.ERROR_LOCK_VIOLATION)
}
