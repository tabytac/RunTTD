package fyne

import (
	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/layout"
	"fyne.io/fyne/v2/theme"
)

// wrapRow is an HBox that continues on the next line when it runs out of width.
// Fyne's RowWrapLayout gives its current width as its minimum, so a window could
// never get narrower again.
type wrapRow struct{ width float32 }

func (r *wrapRow) MinSize(objects []fyne.CanvasObject) fyne.Size {
	size := fyne.NewSize(0, r.arrange(objects, func(fyne.CanvasObject, fyne.Position, fyne.Size) {}))
	for _, o := range objects {
		size.Width = max(size.Width, o.MinSize().Width)
	}
	return size
}

func (r *wrapRow) Layout(objects []fyne.CanvasObject, size fyne.Size) {
	r.width = size.Width
	r.arrange(objects, func(o fyne.CanvasObject, pos fyne.Position, size fyne.Size) {
		o.Move(pos)
		o.Resize(size)
	})
}

// arrange returns the height of the lines that fit the last known width.
func (r *wrapRow) arrange(objects []fyne.CanvasObject, place func(fyne.CanvasObject, fyne.Position, fyne.Size)) float32 {
	var lineHeight float32
	for _, o := range objects {
		lineHeight = max(lineHeight, o.MinSize().Height)
	}
	var x, y float32
	for _, o := range objects {
		w := o.MinSize().Width
		if x > 0 && r.width > 0 && x+w > r.width {
			x, y = 0, y+lineHeight+theme.Padding()
		}
		place(o, fyne.NewPos(x, y), fyne.NewSize(w, lineHeight))
		x += w + theme.Padding()
	}
	return y + lineHeight
}

// evenRow is one row of equal columns while they fit, and otherwise gives each object
// its own width plus an equal share of the rest. equalUpTo is the widest minimum it
// asks for to keep the columns equal.
type evenRow struct{ equalUpTo float32 }

func (r evenRow) grid(objects []fyne.CanvasObject) fyne.Layout {
	return layout.NewGridLayoutWithColumns(len(objects))
}

func (r evenRow) needed(objects []fyne.CanvasObject) float32 {
	width := theme.Padding() * float32(len(objects)-1)
	for _, o := range objects {
		width += o.MinSize().Width
	}
	return width
}

func (r evenRow) MinSize(objects []fyne.CanvasObject) fyne.Size {
	size := r.grid(objects).MinSize(objects)
	size.Width = max(r.needed(objects), min(size.Width, r.equalUpTo))
	return size
}

func (r evenRow) Layout(objects []fyne.CanvasObject, size fyne.Size) {
	grid := r.grid(objects)
	if size.Width >= grid.MinSize(objects).Width {
		grid.Layout(objects, size)
		return
	}
	share := (size.Width - r.needed(objects)) / float32(len(objects))
	var x float32
	for _, o := range objects {
		w := o.MinSize().Width + share
		o.Move(fyne.NewPos(x, 0))
		o.Resize(fyne.NewSize(w, size.Height))
		x += w + theme.Padding()
	}
}

// fieldValueWidth holds a masked password and its two buttons.
const fieldValueWidth = 150

// fieldForm is a FormLayout that puts each label above its value once the labels
// leave the values too little room.
type fieldForm struct{ width float32 }

func (f *fieldForm) current(objects []fyne.CanvasObject) fyne.Layout {
	var labels float32
	for i := 0; i < len(objects); i += 2 {
		labels = max(labels, objects[i].MinSize().Width)
	}
	if f.width > 0 && f.width-labels-theme.Padding() < fieldValueWidth {
		return layout.NewVBoxLayout()
	}
	return layout.NewFormLayout()
}

func (f *fieldForm) MinSize(objects []fyne.CanvasObject) fyne.Size {
	return fyne.NewSize(layout.NewVBoxLayout().MinSize(objects).Width, f.current(objects).MinSize(objects).Height)
}

func (f *fieldForm) Layout(objects []fyne.CanvasObject, size fyne.Size) {
	f.width = size.Width
	f.current(objects).Layout(objects, size)
}
