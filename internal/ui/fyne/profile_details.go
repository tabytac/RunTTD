package fyne

import (
	"strings"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/layout"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"

	"runttd/internal/messages"
	"runttd/internal/platform"
)

// section is a profile-detail group. Short pairs align in form; long values go full
// width in extra, since FormLayout sizes from the unwrapped value. Values are plain
// labels with a Copy button, because a selectable label is a Tab stop that takes every key.
type section struct {
	um    *UIManager
	form  *fyne.Container
	extra []fyne.CanvasObject
	count int
}

func (um *UIManager) newSection() *section {
	return &section{um: um, form: container.New(layout.NewFormLayout())}
}

func (s *section) addField(label, value string, mono bool) {
	if value == "" {
		return
	}
	s.form.Add(mutedLabel(label))
	s.form.Add(s.value(value, mono))
	s.count++
}

// addCopyField is addField with a Copy button, for values a player pastes elsewhere.
func (s *section) addCopyField(label, value string) {
	if value == "" {
		return
	}
	s.form.Add(mutedLabel(label))
	s.form.Add(container.NewBorder(nil, nil, nil, s.copyButton(value), s.value(value, false)))
	s.count++
}

func (s *section) value(text string, mono bool) *widget.Label {
	val := widget.NewLabel(text)
	val.Truncation = fyne.TextTruncateEllipsis
	if mono {
		val.TextStyle = fyne.TextStyle{Monospace: true}
	}
	return val
}

func (s *section) copyButton(value string) *viewButton {
	var btn *viewButton
	btn = s.um.newViewIconButton("", theme.ContentCopyIcon(), func() {
		s.um.App.Clipboard().SetContent(value)
		s.um.showCopied(&btn.Button)
	})
	btn.Importance = widget.LowImportance
	return btn
}

func (s *section) addLongField(label, value string, mono bool) {
	s.longField(label, value, mono, widget.MediumImportance)
}

// addMutedLongField renders a long field at low importance, for a value that is
// configured but not applied.
func (s *section) addMutedLongField(label, value string, mono bool) {
	s.longField(label, value, mono, widget.LowImportance)
}

func (s *section) longField(label, value string, mono bool, importance widget.Importance) {
	if strings.TrimSpace(value) == "" {
		return
	}
	val := widget.NewLabel(value)
	val.Wrapping = fyne.TextWrapWord
	val.Importance = importance
	if mono {
		val.TextStyle = fyne.TextStyle{Monospace: true}
	}
	s.extra = append(s.extra, mutedLabel(label), container.NewBorder(nil, nil, nil, s.copyButton(value), val))
	s.count++
}

// addReveal adds a masked value with an eye button that toggles plaintext, and Copy.
func (s *section) addReveal(label, value string) {
	if value == "" {
		return
	}
	val := widget.NewLabel("••••••••")
	shown := false
	var btn *viewButton
	btn = s.um.newViewIconButton("", theme.VisibilityIcon(), func() {
		shown = !shown
		if shown {
			val.SetText(value)
			btn.SetIcon(theme.VisibilityOffIcon())
		} else {
			val.SetText("••••••••")
			btn.SetIcon(theme.VisibilityIcon())
		}
	})
	btn.Importance = widget.LowImportance
	s.form.Add(mutedLabel(label))
	s.form.Add(container.NewBorder(nil, nil, nil, container.NewHBox(s.copyButton(value), btn), val))
	s.count++
}

// Tests replace the platform calls to avoid launching the file manager.
var (
	revealFolder = platform.RevealInFileManager
	revealFile   = platform.RevealFileInFileManager
)

func (um *UIManager) revealPath(btn fyne.Disableable, target string, reveal func(string) error) {
	btn.Disable()
	um.startAsync(func() {
		err := reveal(target)
		fyne.Do(func() {
			btn.Enable()
			if err != nil {
				um.Logger.Append(messages.Text("logs.reveal_failed", messages.Values{"Path": target, "Cause": err}))
				um.showErrorDialog(messages.Wrap("library.open_folder_failed", err, nil))
			}
		})
	})
}

// addPathField adds a full-width path with a reveal button and skips an empty value.
// It shows and copies value but reveals target, which launch's resolvers make
// absolute. With isFile the button selects the file; otherwise it opens the folder.
func (um *UIManager) addPathField(s *section, label, value, target string, isFile bool) {
	if strings.TrimSpace(value) == "" {
		return
	}
	val := widget.NewLabel(value)
	val.Wrapping = fyne.TextWrapWord
	val.TextStyle = fyne.TextStyle{Monospace: true}
	btn := um.newViewIconButton("", theme.FolderOpenIcon(), nil)
	btn.OnTapped = func() {
		reveal := revealFolder
		if isFile {
			reveal = revealFile
		}
		um.revealPath(btn, target, reveal)
	}
	btn.Importance = widget.LowImportance
	row := container.NewBorder(nil, nil, nil, container.NewHBox(s.copyButton(value), btn), val)
	s.extra = append(s.extra, mutedLabel(label), row)
	s.count++
}

// emit appends the section to dst as a themed box, or nothing if it gathered no fields.
func (s *section) emit(title string, dst *fyne.Container) {
	if s.count == 0 {
		return
	}
	body := container.NewVBox(NewSectionHeader(title), s.form)
	for _, o := range s.extra {
		body.Add(o)
	}
	dst.Add(NewThemedBox(ColorNameContent, container.NewPadded(body)))
}
