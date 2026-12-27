package fyne

import (
	"image/color"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/driver/desktop"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"
	fyneadvancedlist "github.com/dweymouth/fyne-advanced-list"
)

// rightClickButton is a profile row. It handles right-clicks and hands the view
// every key it does not use.
type rightClickButton struct {
	widget.Button
	onSecondaryTapped func()
	onLaunch          func()
	onSelect          func()
	onKey             func(*fyne.KeyEvent)
}

func newRightClickButton(tapped func(), secondaryTapped func()) *rightClickButton {
	b := &rightClickButton{onSecondaryTapped: secondaryTapped}
	b.OnTapped = tapped
	b.Importance = widget.LowImportance
	b.ExtendBaseWidget(b)
	return b
}

func (b *rightClickButton) TappedSecondary(_ *fyne.PointEvent) {
	if b.onSecondaryTapped != nil {
		b.onSecondaryTapped()
	}
}

// TypedKey makes Enter launch and Space select. Space skips OnTapped, whose
// 450ms double-tap detection is for the mouse, so two quick Spaces can't launch.
// The arrows and Delete select this row first, so they act on the focused row.
func (b *rightClickButton) TypedKey(ev *fyne.KeyEvent) {
	switch ev.Name {
	case fyne.KeyReturn, fyne.KeyEnter:
		if b.onLaunch != nil {
			b.onLaunch()
		}
	case fyne.KeySpace:
		if b.onSelect != nil {
			b.onSelect()
		}
	case fyne.KeyUp, fyne.KeyDown, fyne.KeyDelete:
		if b.onSelect != nil {
			b.onSelect()
		}
		fallthrough
	default:
		if b.onKey != nil {
			b.onKey(ev)
		}
	}
}

// profileList is the profile view's list. The stock list uses Space and the
// arrows and drops every other key, so it would block the view's accelerators.
// Its arrows move a focus row apart from the selection, so here they step the
// selection instead, and focusRow keeps the stock highlight on the selected row.
type profileList struct {
	fyneadvancedlist.List
	onKey      func(*fyne.KeyEvent)
	onStep     func(delta int)
	onActivate func()

	// focusRow mirrors the stock list's private focus index. Only its own arrow
	// keys move that index here, since the row buttons take every tap.
	focusRow widget.ListItemID
}

func (l *profileList) TypedKey(ev *fyne.KeyEvent) {
	switch ev.Name {
	case fyne.KeyUp, fyne.KeyDown:
		if altHeld() {
			l.onKey(ev) // Alt+arrow reorders, which the view owns
			return
		}
		if ev.Name == fyne.KeyUp {
			l.onStep(-1)
		} else {
			l.onStep(1)
		}
	case fyne.KeySpace:
		l.List.TypedKey(ev) // selects the focus row, which is the selection whenever there is one
	case fyne.KeyReturn, fyne.KeyEnter:
		l.onActivate()
	default:
		l.onKey(ev)
	}
}

// moveFocusRow walks the stock focus index to row with the stock arrow keys,
// which stop at the same ends this loop does. Each step also scrolls to its row,
// so the offset the selection already settled is put back afterwards.
func (l *profileList) moveFocusRow(row widget.ListItemID) {
	if l.focusRow == row {
		return
	}
	offset := l.GetScrollOffset()
	for l.focusRow < row && l.focusRow < l.Length()-1 {
		l.List.TypedKey(&fyne.KeyEvent{Name: fyne.KeyDown})
		l.focusRow++
	}
	for l.focusRow > row && l.focusRow > 0 {
		l.List.TypedKey(&fyne.KeyEvent{Name: fyne.KeyUp})
		l.focusRow--
	}
	l.ScrollToOffset(offset)
}

// viewButton is a profile view Button that hands back the keys it does not use.
// Fyne delivers a key to the focused widget or the canvas, never both, so a
// focused stock button would block the view's accelerators.
type viewButton struct {
	accentButton
	onKey func(*fyne.KeyEvent)
}

func (um *UIManager) newViewButton(label string, tapped func()) *viewButton {
	return um.newViewIconButton(label, nil, tapped)
}

func (um *UIManager) newViewIconButton(label string, icon fyne.Resource, tapped func()) *viewButton {
	b := &viewButton{onKey: um.routeViewKey}
	b.Text = label
	b.Icon = icon
	b.OnTapped = tapped
	b.ExtendBaseWidget(b)
	return b
}

func (b *viewButton) TypedKey(key *fyne.KeyEvent) {
	switch key.Name {
	case fyne.KeyReturn, fyne.KeyEnter:
		b.Tapped(nil) // the focused button wins over the view's Enter to launch
		return
	case fyne.KeySpace:
		b.Button.TypedKey(key)
		return
	}
	if b.onKey != nil {
		b.onKey(key)
	}
}

// searchEntry is an Entry that runs onEscape on Escape and onEnter on Enter;
// the on-screen hint says Enter launches the selection. Up and Down step the
// selection, since a one-line field has no lines to move between.
type searchEntry struct {
	widget.Entry
	onEscape, onEnter func()
	onStep            func(delta int)
}

func newSearchEntry() *searchEntry {
	e := &searchEntry{}
	e.ExtendBaseWidget(e)
	return e
}

func (e *searchEntry) TypedKey(key *fyne.KeyEvent) {
	switch key.Name {
	case fyne.KeyEscape:
		if e.onEscape != nil {
			e.onEscape()
			return
		}
	case fyne.KeyReturn, fyne.KeyEnter:
		if e.onEnter != nil {
			e.onEnter()
			return
		}
	case fyne.KeyUp, fyne.KeyDown:
		if e.onStep != nil {
			if key.Name == fyne.KeyUp {
				e.onStep(-1)
			} else {
				e.onStep(1)
			}
			return
		}
	}
	e.Entry.TypedKey(key)
}

// dialogEntry is a single-line or password Entry that routes Escape and Enter
// to a modal's cancel and save actions, whichever field has focus.
type dialogEntry struct {
	widget.Entry
	onEscape, onEnter func()
}

func newDialogEntry(onEscape, onEnter func()) *dialogEntry {
	e := &dialogEntry{onEscape: onEscape, onEnter: onEnter}
	e.ExtendBaseWidget(e)
	return e
}

func (e *dialogEntry) TypedKey(key *fyne.KeyEvent) {
	if handleDialogKey(key, e.onEscape, e.onEnter) {
		return
	}
	e.Entry.TypedKey(key)
}

// dialogSelectEntry is a SelectEntry that routes Escape and Enter as
// dialogEntry does. SelectEntry inherits Entry's TypedKey, so it needs the
// same wrapper.
type dialogSelectEntry struct {
	widget.SelectEntry
	onEscape, onEnter func()
}

func newDialogSelectEntry(options []string, onEscape, onEnter func()) *dialogSelectEntry {
	e := &dialogSelectEntry{onEscape: onEscape, onEnter: onEnter}
	e.ExtendBaseWidget(e)
	e.SetOptions(options)
	return e
}

func (e *dialogSelectEntry) TypedKey(key *fyne.KeyEvent) {
	if handleDialogKey(key, e.onEscape, e.onEnter) {
		return
	}
	e.SelectEntry.TypedKey(key)
}

// dialogMultiLineEntry is a multiline Entry for modal forms. It never forwards
// Enter, which inserts a newline, and Tab moves focus instead of typing a tab.
type dialogMultiLineEntry struct {
	widget.Entry
	onEscape func()
}

func newDialogMultiLineEntry(onEscape func()) *dialogMultiLineEntry {
	e := &dialogMultiLineEntry{onEscape: onEscape}
	e.MultiLine = true
	e.ExtendBaseWidget(e)
	return e
}

func (e *dialogMultiLineEntry) TypedKey(key *fyne.KeyEvent) {
	if key.Name == fyne.KeyTab {
		// fyne.KeyEvent carries no modifiers, so ask the driver for Shift, as
		// Entry's own Tab handling does; this wrapper runs before that.
		shift := false
		if dd, ok := fyne.CurrentApp().Driver().(desktop.Driver); ok {
			shift = dd.CurrentKeyModifiers()&fyne.KeyModifierShift != 0
		}
		if c := fyne.CurrentApp().Driver().CanvasForObject(e); c != nil {
			if shift {
				c.FocusPrevious()
			} else {
				c.FocusNext()
			}
		}
		return
	}
	if handleDialogKey(key, e.onEscape, nil) {
		return
	}
	e.Entry.TypedKey(key)
}

// dialogSelect is a Select that routes Escape and Enter as dialogEntry does.
type dialogSelect struct {
	widget.Select
	onEscape, onEnter func()
}

func newDialogSelect(options []string, changed func(string), onEscape, onEnter func()) *dialogSelect {
	s := &dialogSelect{onEscape: onEscape, onEnter: onEnter}
	s.Options = options
	s.OnChanged = changed
	s.ExtendBaseWidget(s)
	return s
}

func (s *dialogSelect) TypedKey(key *fyne.KeyEvent) {
	if handleDialogKey(key, s.onEscape, s.onEnter) {
		return
	}
	s.Select.TypedKey(key)
}

// dialogCheck is a Check that routes Escape and Enter as dialogEntry does.
type dialogCheck struct {
	widget.Check
	onEscape, onEnter func()
}

func newDialogCheck(label string, changed func(bool), onEscape, onEnter func()) *dialogCheck {
	c := &dialogCheck{onEscape: onEscape, onEnter: onEnter}
	c.Text = label
	c.OnChanged = changed
	c.ExtendBaseWidget(c)
	return c
}

// TypedKey ignores Space, since Check already toggles on TypedRune(' ').
// Handling it here would toggle twice.
func (c *dialogCheck) TypedKey(key *fyne.KeyEvent) {
	if handleDialogKey(key, c.onEscape, c.onEnter) {
		return
	}
	c.Check.TypedKey(key)
}

// accentButton is a Button that outlines itself while focused if it has the accent
// fill, which hides Fyne's own mark: a tint in the same accent colour.
type accentButton struct {
	widget.Button
	focused bool
}

func (b *accentButton) FocusGained() {
	b.focused = true
	b.Button.FocusGained()
}

func (b *accentButton) FocusLost() {
	b.focused = false
	b.Button.FocusLost()
}

func (b *accentButton) CreateRenderer() fyne.WidgetRenderer {
	ring := canvas.NewRectangle(color.Transparent)
	ring.StrokeWidth = 2
	ring.Hide()
	return &accentButtonRenderer{WidgetRenderer: b.Button.CreateRenderer(), b: b, ring: ring}
}

type accentButtonRenderer struct {
	fyne.WidgetRenderer
	b    *accentButton
	ring *canvas.Rectangle
}

func (r *accentButtonRenderer) Layout(size fyne.Size) {
	r.WidgetRenderer.Layout(size)
	r.ring.Move(fyne.NewSquareOffsetPos(2))
	r.ring.Resize(size.Subtract(fyne.NewSquareSize(4)))
}

func (r *accentButtonRenderer) Refresh() {
	r.ring.StrokeColor = theme.Color(theme.ColorNameForegroundOnPrimary)
	r.ring.CornerRadius = theme.InputRadiusSize()
	r.ring.Hidden = !r.b.focused || r.b.Importance != widget.HighImportance
	r.WidgetRenderer.Refresh()
}

func (r *accentButtonRenderer) Objects() []fyne.CanvasObject {
	return append(r.WidgetRenderer.Objects(), r.ring)
}

// dialogButton is a Button that routes Escape to a modal's cancel action, so a
// focused button doesn't swallow it. Enter activates this button, like Space,
// instead of the modal's default action.
type dialogButton struct {
	accentButton
	onEscape  func()
	onRefresh func() // F5; set only by the library view's buttons
}

func newDialogButton(label string, tapped func(), onEscape func()) *dialogButton {
	b := &dialogButton{onEscape: onEscape}
	b.Text = label
	b.OnTapped = tapped
	b.ExtendBaseWidget(b)
	return b
}

func (b *dialogButton) TypedKey(key *fyne.KeyEvent) {
	switch key.Name {
	case fyne.KeyEscape:
		if b.onEscape != nil {
			b.onEscape()
			return
		}
	case fyne.KeyF5:
		if b.onRefresh != nil {
			b.onRefresh()
			return
		}
	case fyne.KeyReturn, fyne.KeyEnter:
		b.Tapped(nil)
		return
	}
	b.Button.TypedKey(key)
}
