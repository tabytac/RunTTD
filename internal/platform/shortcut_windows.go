//go:build windows

package platform

import (
	"errors"
	"fmt"
	"hash/crc32"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
	"unicode/utf16"
	"unsafe"

	ole "github.com/go-ole/go-ole"
	"golang.org/x/sys/windows"

	"runttd/internal/messages"
)

var (
	clsidShellLink = ole.NewGUID("{00021401-0000-0000-C000-000000000046}")
	iidShellLinkW  = ole.NewGUID("{000214F9-0000-0000-C000-000000000046}")
	iidPersistFile = ole.NewGUID("{0000010B-0000-0000-C000-000000000046}")
)

// Vtable indexes from shobjidl_core.h, and for persistFileSave from objidl.h.
const (
	linkSetDescription      = 7
	linkSetWorkingDirectory = 9
	linkSetArguments        = 11
	linkSetIconLocation     = 17
	linkSetPath             = 20
	persistFileSave         = 6
)

// CreateShortcut writes a .lnk into destDir and returns its path. It uses IShellLinkW
// because WScript.Shell converts text to the ANSI code page, which turns a profile name
// in another script into question marks.
func CreateShortcut(destDir string, spec ShortcutSpec) (path string, err error) {
	stem, err := validateShortcutSpec(destDir, spec)
	if err != nil {
		return "", err
	}
	lnkPath := filepath.Join(destDir, fitShortcutStem(destDir, stem)+".lnk")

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

	link, err := ole.CreateInstance(clsidShellLink, iidShellLinkW)
	if err != nil {
		return "", messages.Wrap("shortcut.link_failed", err, nil)
	}
	defer link.Release()

	for _, prop := range []struct {
		name, value string
		method      int
	}{
		{"TargetPath", spec.ExePath, linkSetPath},
		{"Arguments", windowsArgString(spec.Args), linkSetArguments},
		{"WorkingDirectory", spec.WorkDir, linkSetWorkingDirectory},
		{"Description", cutUTF16(spec.Description, maxLinkText), linkSetDescription},
		{"IconLocation", spec.ExePath, linkSetIconLocation},
	} {
		if err := callWithText(link, prop.method, prop.value); err != nil {
			return "", messages.Wrap("shortcut.property_failed", err, messages.Values{"Property": prop.name})
		}
	}

	file, err := link.QueryInterface(iidPersistFile)
	if err != nil {
		return "", messages.Wrap("shortcut.link_failed", err, nil)
	}
	defer file.Release()
	save := func(path string) error { return callWithText(&file.IUnknown, persistFileSave, path) }
	if spec.Replace {
		err = save(lnkPath)
	} else {
		err = saveUnlessExists(lnkPath, save)
	}
	if errors.Is(err, fs.ErrExist) {
		return lnkPath, ErrShortcutExists
	}
	if err != nil {
		return "", messages.Wrap("shortcut.save_failed", err, messages.Values{"Path": lnkPath})
	}
	return lnkPath, nil
}

// maxLinkText limits a shortcut's path and description. Windows writes longer ones, but
// can't open the path, and misreads the arguments that follow the description.
const maxLinkText = windows.MAX_PATH - 1

// fitShortcutStem cuts a stem that is too long for destDir and tags it with its checksum,
// so two names that differ only past the cut get different files.
func fitShortcutStem(destDir, stem string) string {
	room := maxLinkText - len(utf16.Encode([]rune(destDir))) - len(`\.lnk`)
	if cutUTF16(stem, room) == stem {
		return stem
	}
	tag := fmt.Sprintf("~%08x", crc32.ChecksumIEEE([]byte(stem)))
	return cutUTF16(strings.TrimRight(cutUTF16(stem, room-len(tag)), " .")+tag, room)
}

// cutUTF16 cuts s to at most units UTF-16 units, without splitting a character.
func cutUTF16(s string, units int) string {
	for i, r := range s {
		if units -= utf16.RuneLen(r); units < 0 {
			return s[:i]
		}
	}
	return s
}

// saveUnlessExists saves under a spare name and moves the result into place, since
// IPersistFile always overwrites. The move fails with fs.ErrExist when path is taken.
func saveUnlessExists(path string, save func(string) error) error {
	spare, err := os.CreateTemp(filepath.Dir(path), "*.lnk")
	if err != nil {
		return err
	}
	spare.Close()
	defer os.Remove(spare.Name())
	if err := save(spare.Name()); err != nil {
		return err
	}
	from, err := windows.UTF16PtrFromString(spare.Name())
	if err != nil {
		return err
	}
	to, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return err
	}
	return windows.MoveFileEx(from, to, 0)
}

// callWithText calls the COM method at a vtable index that takes a string, passing 0
// for the icon index or flag that some of them take after it.
func callWithText(obj *ole.IUnknown, method int, text string) error {
	value, err := windows.UTF16PtrFromString(text)
	if err != nil {
		return err
	}
	vtable := (*[linkSetPath + 1]uintptr)(unsafe.Pointer(obj.RawVTable))
	hr, _, _ := syscall.SyscallN(vtable[method], uintptr(unsafe.Pointer(obj)), uintptr(unsafe.Pointer(value)), 0)
	if int32(hr) < 0 {
		return ole.NewError(hr)
	}
	return nil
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
