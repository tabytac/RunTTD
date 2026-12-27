package fyne

import (
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/widget"

	"runttd/internal/domain"
	"runttd/internal/messages"
	"runttd/internal/platform"
)

// folderCheck tells setup and Settings whether the folders in their fields would
// install clients into the documents folder. The answer needs the disk, which can
// hang on an unreachable share, so it arrives later through changed.
type folderCheck struct {
	um      *UIManager
	warning fyne.CanvasObject // goes under the parent folder field
	changed func()
	timer   *time.Timer
	guard   debounceGuard
	pending bool
	same    bool
	retry   func()
}

func (um *UIManager) newFolderCheck(changed func()) *folderCheck {
	f := &folderCheck{um: um, changed: changed, warning: newWarningLine(messages.Text("settings.parent_is_the_documents_folder"))}
	f.warning.Hide()
	return f
}

func (f *folderCheck) start(parent, docs string, perClient bool) {
	f.stop()
	f.setSame(false)
	f.pending = true
	gen := f.guard.next()
	cfg := &domain.Config{ParentDir: typedPath(parent), DocsBasePath: typedPath(docs), SubfolderPerClient: perClient}
	f.timer = f.um.startDebounce(300*time.Millisecond, func() {
		same := platform.DownloadsIntoDocs(cfg)
		fyne.Do(func() {
			if !f.guard.current(gen) {
				return
			}
			f.pending = false
			f.setSame(same)
			retry := f.retry
			f.retry = nil
			f.changed()
			if retry != nil && !same {
				retry()
			}
		})
	})
}

func (f *folderCheck) setSame(same bool) {
	f.same = same
	if same {
		f.warning.Show()
	} else {
		f.warning.Hide()
	}
}

// settled reports whether the answer for the current folders is in. If it is not,
// retry runs once they turn out to be fine.
func (f *folderCheck) settled(retry func()) bool {
	if f.pending {
		f.retry = retry
	}
	return !f.pending
}

// stop drops a running check and a waiting retry.
func (f *folderCheck) stop() {
	if f.timer != nil {
		f.timer.Stop()
	}
	f.guard.next()
	f.pending = false
	f.retry = nil
}

func newWarningLine(text string) fyne.CanvasObject {
	label := widget.NewLabel(text)
	label.Wrapping = fyne.TextWrapWord
	label.Importance = widget.WarningImportance
	return container.NewBorder(nil, nil, newSetupWarning(), nil, label)
}
