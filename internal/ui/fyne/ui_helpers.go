package fyne

import (
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"

	"runttd/internal/domain"
)

// copiedTickTime is how long a Copy button shows a tick. A toast would be an overlay,
// and Fyne hands an overlay the next click anywhere in the window, to dismiss it.
const copiedTickTime = 1500 * time.Millisecond

func (um *UIManager) showCopied(b *widget.Button) {
	b.SetIcon(theme.ConfirmIcon())
	um.startDebounce(copiedTickTime, func() {
		fyne.Do(func() { b.SetIcon(theme.ContentCopyIcon()) })
	})
}

func (um *UIManager) showError(msg string) { um.showErrorDialog(errors.New(msg)) }

// showErrorf shows an error dialog from a format string; %w keeps a wrapped cause.
func (um *UIManager) showErrorf(format string, a ...any) {
	um.showErrorDialog(fmt.Errorf(format, a...))
}

// showErrorDialog shows err with its first letter capitalised, as Fyne's error
// dialog does.
func (um *UIManager) showErrorDialog(err error) {
	text := err.Error()
	if r, size := utf8.DecodeRuneInString(text); r != utf8.RuneError {
		text = string(unicode.ToUpper(r)) + text[size:]
	}
	um.showMessage("Error", theme.ErrorIcon(), text)
}

func (um *UIManager) showInfo(title, text string) {
	um.showMessage(title, theme.InfoIcon(), text)
}

// showMessage is the one-button dialog behind showErrorDialog and showInfo. Enter
// dismisses it through the canvas while nothing has focus, and its dialogButton
// can't swallow Escape when focused.
func (um *UIManager) showMessage(title string, icon fyne.Resource, text string) {
	label := widget.NewLabel(text)
	label.Wrapping = fyne.TextWrapWord
	var d *dialog.CustomDialog
	var overlay fyne.CanvasObject
	dismiss := func() { d.Hide() }
	okBtn := newDialogButton("OK", dismiss, dismiss)
	content := container.NewBorder(nil, nil, container.NewVBox(widget.NewIcon(icon)), nil, label)
	d = dialog.NewCustomWithoutButtons(title, content, um.Window)
	d.SetButtons([]fyne.CanvasObject{okBtn})
	d.SetOnClosed(func() { delete(um.enterActions, overlay) })
	d.Resize(fyne.NewSize(confirmWidthFor(text), 0))
	d.Show()
	overlay = um.armEnter(dismiss)
}

const (
	// A wrapping label's MinSize width is only its padding, so without a floor
	// Fyne sizes a confirm from its buttons and breaks long paths mid-word.
	confirmDialogWidth    = 560
	confirmDialogMaxWidth = 900
	// Popup, dialog and label padding around a confirm's text.
	confirmDialogChrome = 56
)

// confirmWidthFor widens a confirm until its longest unbreakable token, usually a
// file path, fits on one line, so text wraps at spaces instead of mid-word.
func confirmWidthFor(msg string) float32 {
	var widest float32
	for _, token := range strings.Fields(msg) {
		if w := fyne.MeasureText(token, theme.TextSize(), fyne.TextStyle{}).Width; w > widest {
			widest = w
		}
	}
	switch need := widest + confirmDialogChrome; {
	case need < confirmDialogWidth:
		return confirmDialogWidth
	case need > confirmDialogMaxWidth:
		return confirmDialogMaxWidth
	default:
		return need
	}
}

// confirmDialog is a two-button confirm built on dialogButtons, since Fyne's
// confirm buttons swallow Escape when focused and ignore Enter.
type confirmDialog struct {
	*dialog.CustomDialog
	confirmBtn *dialogButton
	armEnter   func()
}

// Show shows the confirm and arms Enter to confirm it, which needs its overlay.
func (d *confirmDialog) Show() {
	d.CustomDialog.Show()
	d.armEnter()
}

// SetConfirmImportance restyles the affirmative button, such as for a danger action.
func (d *confirmDialog) SetConfirmImportance(i widget.Importance) {
	d.confirmBtn.Importance = i
	d.confirmBtn.Refresh()
}

// newConfirmDialog returns an unshown confirm. Hiding it without an answer answers
// false. The modal popup clamps it to the canvas, so it can't overflow.
func (um *UIManager) newConfirmDialog(title, confirm, dismiss, msg string, callback func(bool)) *confirmDialog {
	msgLabel := widget.NewLabel(msg)
	msgLabel.Alignment = fyne.TextAlignCenter
	msgLabel.Wrapping = fyne.TextWrapWord

	var d *dialog.CustomDialog
	var overlay fyne.CanvasObject
	answered := false
	respond := func(ok bool) {
		if answered {
			return
		}
		answered = true
		delete(um.enterActions, overlay)
		d.Hide()
		callback(ok)
	}
	no := func() { respond(false) }
	dismissBtn := newDialogButton(dismiss, no, no)
	confirmBtn := newDialogButton(confirm, func() { respond(true) }, no)
	confirmBtn.Importance = widget.HighImportance

	d = dialog.NewCustomWithoutButtons(title, msgLabel, um.Window)
	d.SetButtons([]fyne.CanvasObject{dismissBtn, confirmBtn})
	d.SetOnClosed(no)
	d.Resize(fyne.NewSize(confirmWidthFor(msg), 0))
	arm := func() { overlay = um.armEnter(func() { respond(true) }) }
	return &confirmDialog{CustomDialog: d, confirmBtn: confirmBtn, armEnter: arm}
}

// containsObject reports whether target sits anywhere inside root, looking
// through containers and ThemedBox content.
func containsObject(root, target fyne.CanvasObject) bool {
	if root == nil || target == nil {
		return false
	}
	if root == target {
		return true
	}
	switch o := root.(type) {
	case *fyne.Container:
		for _, child := range o.Objects {
			if containsObject(child, target) {
				return true
			}
		}
	case *ThemedBox:
		return containsObject(o.Content, target)
	}
	return false
}

// saveConfigOrWarn writes the config and shows a dialog on failure. It reports
// success, so a modal Save can revert its in-memory change and stay open; a
// caller with nothing to revert may ignore it, as the dialog told the user.
func (um *UIManager) saveConfigOrWarn() bool {
	if err := domain.SaveConfig(um.ConfigPath, um.Config); err != nil {
		um.showErrorf("could not save your changes to %s: %w", um.ConfigPath, err)
		return false
	}
	return true
}

func NewSectionTitle(title string) *widget.Label {
	label := widget.NewLabel(title)
	label.TextStyle = fyne.TextStyle{Bold: true}
	return label
}

// NewSectionHeader stacks a bold section title above a separator.
func NewSectionHeader(title string) fyne.CanvasObject {
	return container.NewVBox(
		NewSectionTitle(title),
		widget.NewSeparator(),
	)
}

// NewSectionDescription returns a wrapped italic label for text under a control.
func NewSectionDescription(text string) *widget.Label {
	label := widget.NewLabel(text)
	label.Wrapping = fyne.TextWrapWord
	label.TextStyle = fyne.TextStyle{Italic: true}
	return label
}

// NewLabeledCheckWithDescription returns a checkbox above an indented italic
// description. onEscape and onEnter route through dialogCheck in a modal; pass
// nil for both in a non-modal view such as onboarding.
func NewLabeledCheckWithDescription(label, description string, checked bool, onEscape, onEnter func()) (*dialogCheck, fyne.CanvasObject) {
	check := newDialogCheck(label, nil, onEscape, onEnter)
	check.SetChecked(checked)
	desc := NewSectionDescription(description)
	group := container.NewVBox(
		check,
		container.NewBorder(nil, nil, widget.NewLabel("    "), nil, desc),
	)
	return check, group
}

// NewLabeledField stacks a field label, an indented italic description and a
// control. The label is not bold, so section headers stand out above it.
func NewLabeledField(label, description string, control fyne.CanvasObject) fyne.CanvasObject {
	return container.NewVBox(
		widget.NewLabel(label),
		container.NewBorder(nil, nil, widget.NewLabel("    "), nil, NewSectionDescription(description)),
		control,
	)
}

// NewModalDialog returns a modal popup with a bold title, the content and a
// centred button row. buttons takes fyne.CanvasObject so dialogButton and other
// button wrappers can sit beside a plain widget.Button.
func NewModalDialog(canvas fyne.Canvas, title string, content fyne.CanvasObject, buttons ...fyne.CanvasObject) *widget.PopUp {
	paddedButtons := make([]fyne.CanvasObject, len(buttons))
	for i, btn := range buttons {
		paddedButtons[i] = container.NewPadded(btn)
	}
	toolbar := container.NewCenter(container.NewHBox(paddedButtons...))

	frame := container.NewBorder(
		container.NewPadded(NewSectionTitle(title)),
		container.NewPadded(toolbar),
		nil,
		nil,
		container.NewPadded(content),
	)
	return widget.NewModalPopUp(frame, canvas)
}
