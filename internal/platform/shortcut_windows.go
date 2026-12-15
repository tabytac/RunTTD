//go:build windows

package platform

import (
	"errors"
	"path/filepath"
	"runtime"
	"strings"

	ole "github.com/go-ole/go-ole"
	"github.com/go-ole/go-ole/oleutil"

	"runttd/internal/messages"
)

// CreateShortcut writes a .lnk into destDir and returns its path. It drives
// WScript.Shell through COM, the interface Explorer's own "Create shortcut" uses,
// so the result is an ordinary shell link.
func CreateShortcut(destDir string, spec ShortcutSpec) (path string, err error) {
	stem, err := validateShortcutSpec(destDir, spec)
	if err != nil {
		return "", err
	}
	lnkPath := filepath.Join(destDir, stem+".lnk")

	// COM apartments are per-thread, and a goroutine can change threads between calls.
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()

	// A panic crossing the COM boundary kills the process, silently on the windowsgui build.
	defer func() {
		if r := recover(); r != nil {
			err = errors.New(messages.Text("shortcut.panic", messages.Values{"Cause": r}))
		}
	}()

	if err := ole.CoInitializeEx(0, ole.COINIT_APARTMENTTHREADED); err != nil {
		// S_FALSE means this thread was already initialised, which is harmless.
		if oleErr, ok := err.(*ole.OleError); !ok || oleErr.Code() != 1 {
			return "", messages.Wrap("shortcut.com_failed", err, nil)
		}
	}
	defer ole.CoUninitialize()

	shellObj, err := oleutil.CreateObject("WScript.Shell")
	if err != nil {
		return "", messages.Wrap("shortcut.wsh_unavailable", err, nil)
	}
	defer shellObj.Release()

	shell, err := shellObj.QueryInterface(ole.IID_IDispatch)
	if err != nil {
		return "", messages.Wrap("shortcut.wsh_failed", err, nil)
	}
	defer shell.Release()

	created, err := oleutil.CallMethod(shell, "CreateShortcut", lnkPath)
	if err != nil {
		return "", messages.Wrap("shortcut.create_path_failed", err, messages.Values{"Path": lnkPath})
	}
	// ToIDispatch borrows the variant's pointer without a reference, so Release is the
	// whole cleanup; clearing the variant too frees it twice and crashes the process.
	link := created.ToIDispatch()
	defer link.Release()

	for _, prop := range []struct{ name, value string }{
		{"TargetPath", spec.ExePath},
		{"Arguments", windowsArgString(spec.Args)},
		{"WorkingDirectory", spec.WorkDir},
		{"Description", spec.Description},
		{"IconLocation", spec.ExePath + ",0"},
	} {
		if _, err := oleutil.PutProperty(link, prop.name, prop.value); err != nil {
			return "", messages.Wrap("shortcut.property_failed", err, messages.Values{"Property": prop.name})
		}
	}
	if _, err := oleutil.CallMethod(link, "Save"); err != nil {
		return "", messages.Wrap("shortcut.save_failed", err, messages.Values{"Path": lnkPath})
	}
	return lnkPath, nil
}

// windowsArgString joins args so CommandLineToArgvW splits them back into the same
// strings. An argument needing no quotes passes through; otherwise a backslash run is
// doubled only where it precedes a quote, the closing one included, as that parser does.
func windowsArgString(args []string) string {
	quoted := make([]string, 0, len(args))
	for _, arg := range args {
		if arg != "" && !strings.ContainsAny(arg, " \t\"") {
			quoted = append(quoted, arg)
			continue
		}
		var b strings.Builder
		b.WriteByte('"')
		for i := 0; i < len(arg); i++ {
			slashes := 0
			for i < len(arg) && arg[i] == '\\' {
				slashes++
				i++
			}
			switch {
			case i == len(arg):
				b.WriteString(strings.Repeat(`\`, slashes*2))
			case arg[i] == '"':
				b.WriteString(strings.Repeat(`\`, slashes*2+1))
				b.WriteByte('"')
			default:
				b.WriteString(strings.Repeat(`\`, slashes))
				b.WriteByte(arg[i])
			}
		}
		b.WriteByte('"')
		quoted = append(quoted, b.String())
	}
	return strings.Join(quoted, " ")
}
