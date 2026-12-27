package fyne

import (
	"slices"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/layout"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"
)

// logList shows the session log, one row per line. It is a virtualised List, not
// one wrapped Label; re-wrapping a full 2000-line log in a Label takes seconds, and
// updates arrive twice a second during a download.
type logList struct {
	widget.List
	lines           []string
	overrideHeights map[widget.ListItemID]float32 // Fyne keeps these even when indices disappear
	byText          map[string]float32            // measured wrap heights at the current width; log lines repeat a lot
	width           float32
	onKey           func(*fyne.KeyEvent)
	contentHeight   float32
}

func newLogList(onKey func(*fyne.KeyEvent)) *logList {
	l := &logList{onKey: onKey, overrideHeights: make(map[widget.ListItemID]float32)}
	l.Length = func() int { return len(l.lines) }
	l.CreateItem = func() fyne.CanvasObject { return newLogRow() }
	l.UpdateItem = func(id widget.ListItemID, o fyne.CanvasObject) {
		o.(*fyne.Container).Objects[0].(*widget.Label).SetText(l.lines[id])
	}
	l.OnSelected = func(id widget.ListItemID) { l.Unselect(id) } // rows are read, not picked
	l.HideSeparators = true
	l.ExtendBaseWidget(l)
	return l
}

// newLogRow is one log line: a label with half the usual vertical padding, so
// the log reads as a block of text rather than a list of cards.
func newLogRow() *fyne.Container {
	row := widget.NewLabel("")
	row.Wrapping = fyne.TextWrapBreak // exact to measure, and log lines are often unbroken URLs
	trim := -theme.InnerPadding() / 2
	return container.New(layout.NewCustomPaddedLayout(trim, trim, 0, 0), row)
}

// TypedKey keeps the List's own arrow and Space handling and hands every other key
// to the view, which uses Escape and the paging keys.
func (l *logList) TypedKey(ev *fyne.KeyEvent) {
	switch ev.Name {
	case fyne.KeyUp, fyne.KeyDown, fyne.KeySpace:
		l.List.TypedKey(ev)
	default:
		if l.onKey != nil {
			l.onKey(ev)
		}
	}
}

func (l *logList) Resize(s fyne.Size) {
	follow := l.atBottom()
	if s.Width != l.width {
		l.width = s.Width
		l.byText = nil // every wrapped row's height depends on the width
		l.measure()
	}
	l.List.Resize(s)
	if follow {
		l.ScrollToBottom()
	}
}

// setLines replaces the shown lines, keeping the view pinned to the newest line
// unless the user has scrolled up to read. Clear resumes following.
func (l *logList) setLines(lines []string) {
	follow := l.atBottom() || len(lines) == 0
	offset, dropped := l.GetScrollOffset(), l.droppedHeight(lines)
	l.lines = lines
	l.measure()
	l.Refresh()
	if follow {
		l.ScrollToBottom()
	} else if dropped > 0 {
		l.ScrollToOffset(offset - dropped)
	}
}

// droppedHeight is the space taken by the oldest shown lines that lines no longer
// holds, because the logger drops one for each new line once it is full.
func (l *logList) droppedHeight(lines []string) float32 {
	var height float32
	gap := l.Theme().Size(theme.SizeNamePadding)
	for i, line := range l.lines {
		if kept := l.lines[i:]; len(kept) <= len(lines) && slices.Equal(kept, lines[:len(kept)]) {
			break
		}
		height += l.byText[line] + gap
	}
	return height
}

func (l *logList) atBottom() bool {
	return l.GetScrollOffset() >= l.contentHeight-l.Size().Height-1
}

// measure gives each row its wrapped height. Only rows wider than the list need
// a real measurement; the rest share the single-line height.
func (l *logList) measure() {
	if l.width <= 0 {
		return
	}
	if l.byText == nil {
		l.byText = map[string]float32{}
	}
	scratch := newLogRow()
	label := scratch.Objects[0].(*widget.Label)
	single := scratch.MinSize().Height
	avail := l.width - 2*theme.InnerPadding()
	var contentHeight float32
	for i, line := range l.lines {
		h, ok := l.byText[line]
		if !ok {
			h = single
			if fyne.MeasureText(line, theme.TextSize(), fyne.TextStyle{}).Width > avail {
				label.SetText(line)
				scratch.Resize(fyne.NewSize(l.width, single))
				label.Resize(fyne.NewSize(l.width, single)) // a wrapping label's height follows its own width
				h = scratch.MinSize().Height
			}
			l.byText[line] = h
		}
		contentHeight += h
		previous, overridden := l.overrideHeights[i]
		if !overridden {
			previous = single
		}
		if previous != h {
			l.SetItemHeight(i, h)
			l.overrideHeights[i] = h
		}
	}
	// Fyne hides the dividers' paint but retains the space between rows.
	l.contentHeight = contentHeight + float32(max(0, len(l.lines)-1))*l.Theme().Size(theme.SizeNamePadding)
}

// scrollBy moves the view by delta pixels, for the log view's paging keys.
func (l *logList) scrollBy(delta float32) {
	l.ScrollToOffset(max(0, l.GetScrollOffset()+delta))
}
