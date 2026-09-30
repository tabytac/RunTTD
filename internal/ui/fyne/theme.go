package fyne

import (
	"fmt"
	"image/color"
	"math"
	"strconv"
	"strings"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"
)

const (
	ColorNameSidebar      fyne.ThemeColorName = "launcherSidebar"
	ColorNameContent      fyne.ThemeColorName = "launcherContent"
	ColorNameHeader       fyne.ThemeColorName = "launcherHeader"
	ColorNameDetailHeader fyne.ThemeColorName = "launcherDetailHeader"
	ColorNameTransparent  fyne.ThemeColorName = "launcherTransparent"
)

// ThemePreset represents a user accent color selection
type ThemePreset struct {
	Name     string
	LightHex string
	DarkHex  string
}

// ThemePresets defines the 8 launcher accent options. Each value is tuned by
// relative luminance so the accent both carries button text at 4.5:1 and reads
// at 3:1 as a colour on the panels; Orange and Gold go bright in dark mode and
// take dark button text. Green and Gold stay clear of the status green and amber.
var ThemePresets = []ThemePreset{
	{"Green", "#037C4D", "#038754"},
	{"Orange", "#AB540A", "#F67C13"},
	{"Red", "#CA312E", "#D63E38"},
	{"Blue", "#206BC7", "#2B75D2"},
	{"Purple", "#964CB5", "#A156C0"},
	{"Teal", "#057974", "#06847F"},
	{"Gold", "#7F6B06", "#D1B324"},
	{"Slate", "#586F7D", "#627987"},
}

var (
	inkOnColour = color.NRGBA{R: 23, G: 23, B: 24, A: 255}   // #171718, dark text for light fills
	errorLight  = color.NRGBA{R: 198, G: 40, B: 40, A: 255}  // #C62828
	errorDark   = color.NRGBA{R: 255, G: 107, B: 99, A: 255} // #FF6B63
	warnLight   = color.NRGBA{R: 143, G: 85, B: 0, A: 255}   // #8F5500, amber dark enough for text on light panels
)

// relativeLuminance is the WCAG luminance of c, for picking text over a fill.
func relativeLuminance(c color.Color) float64 {
	r, g, b, _ := c.RGBA()
	ch := func(v uint32) float64 {
		f := float64(v) / 0xffff
		if f <= 0.04045 {
			return f / 12.92
		}
		return math.Pow((f+0.055)/1.055, 2.4)
	}
	return 0.2126*ch(r) + 0.7152*ch(g) + 0.0722*ch(b)
}

// onColour returns white or near-black, whichever reads better on fill.
func onColour(fill color.Color) color.Color {
	if 1.05/(relativeLuminance(fill)+0.05) >= 4.5 {
		return color.White
	}
	return inkOnColour
}

// LauncherTheme implements Fyne's custom system theming contract
type LauncherTheme struct {
	fyne.Theme
	OverrideVariant *fyne.ThemeVariant
	AccentDark      color.NRGBA
	AccentLight     color.NRGBA
}

// UpdateAccent dynamically changes primary elements colors based on preset selections and light/dark configurations
func (p *LauncherTheme) UpdateAccent(presetIdx int, variant string) {
	preset := ThemePresets[presetIdx]
	light, _ := ParseHexColor(preset.LightHex)
	dark, _ := ParseHexColor(preset.DarkHex)
	p.AccentLight = light
	p.AccentDark = dark

	switch variant {
	case "light":
		v := theme.VariantLight
		p.OverrideVariant = &v
	case "dark":
		v := theme.VariantDark
		p.OverrideVariant = &v
	default:
		p.OverrideVariant = nil
	}
	fyne.CurrentApp().Settings().SetTheme(p)
}

// Color maps customized colors to the application UI widgets
func (p *LauncherTheme) Color(name fyne.ThemeColorName, variant fyne.ThemeVariant) color.Color {
	if p.OverrideVariant != nil {
		variant = *p.OverrideVariant
	}

	accent := p.AccentLight
	if variant == theme.VariantDark {
		accent = p.AccentDark
	}

	switch name {
	case ColorNameTransparent:
		return color.Transparent
	case theme.ColorNameForegroundOnPrimary:
		return onColour(accent)
	case theme.ColorNameHyperlink:
		return accent
	case theme.ColorNameFocus:
		// Fyne marks a focused button only by this tint, so it must be strong
		// enough to find at a glance; its default is a fixed 16% blue.
		return withAlpha(accent, 153)
	case theme.ColorNameForegroundOnError:
		return onColour(p.Color(theme.ColorNameError, variant))
	case theme.ColorNameForegroundOnWarning:
		return onColour(p.Color(theme.ColorNameWarning, variant))
	}

	if variant == theme.VariantDark {
		switch name {
		case theme.ColorNameBackground, theme.ColorNameOverlayBackground:
			return color.NRGBA{R: 38, G: 41, B: 44, A: 255} // Dark BG #26292C
		case theme.ColorNameInputBackground:
			return color.NRGBA{R: 45, G: 49, B: 52, A: 255} // Dark Input #2D3134
		case ColorNameSidebar:
			return color.NRGBA{R: 25, G: 27, B: 29, A: 255} // Dark Sidebar #191B1D
		case ColorNameContent:
			return color.NRGBA{R: 38, G: 41, B: 44, A: 255} // Dark Content #26292C
		case ColorNameHeader:
			return color.NRGBA{R: 43, G: 46, B: 49, A: 255} // Dark Header #2B2E31
		case ColorNameDetailHeader:
			return color.NRGBA{R: 49, G: 53, B: 57, A: 255} // Dark Detail Header #313539 (lighter than content)
		case theme.ColorNameForeground:
			return color.NRGBA{R: 230, G: 232, B: 234, A: 255} // Dark text #E6E8EA
		case theme.ColorNameDisabled, theme.ColorNamePlaceHolder:
			// Low-importance labels (row captions, field names) use Disabled too, so it has to clear 4.5:1.
			return color.NRGBA{R: 160, G: 165, B: 170, A: 255} // Dark muted #A0A5AA
		case theme.ColorNameInputBorder:
			return color.NRGBA{R: 71, G: 75, B: 79, A: 255} // Dark border #474B4F
		case theme.ColorNameSeparator:
			return color.NRGBA{R: 74, G: 78, B: 82, A: 255} // Dark separator #4A4E52
		case theme.ColorNameButton:
			return color.NRGBA{R: 52, G: 56, B: 60, A: 255} // Dark button #34383C
		case theme.ColorNameDisabledButton:
			return color.NRGBA{R: 34, G: 37, B: 40, A: 255} // Dark disabled button #222528
		case theme.ColorNameMenuBackground:
			return color.NRGBA{R: 48, G: 52, B: 55, A: 255} // Dark menu #303437
		case theme.ColorNameScrollBar:
			return color.NRGBA{R: 90, G: 95, B: 100, A: 255} // Dark scrollbar #5A5F64
		case theme.ColorNameSelection:
			return withAlpha(accent, 115) // 45% Opacity
		case theme.ColorNameHover:
			return withAlpha(accent, 51) // 20% Opacity
		case theme.ColorNamePrimary:
			return accent
		case theme.ColorNameWarning:
			return libAmber // match the UNUSED library tag (#E6A700)
		case theme.ColorNameError:
			return errorDark
		}
	} else {
		switch name {
		case theme.ColorNameBackground, theme.ColorNameOverlayBackground:
			return color.NRGBA{R: 244, G: 245, B: 246, A: 255} // Light BG #F4F5F6
		case theme.ColorNameInputBackground:
			return color.NRGBA{R: 255, G: 255, B: 255, A: 255} // Light Input #FFFFFF
		case ColorNameSidebar:
			return color.NRGBA{R: 231, G: 234, B: 236, A: 255} // Light Sidebar #E7EAEC
		case ColorNameContent:
			return color.NRGBA{R: 251, G: 252, B: 252, A: 255} // Light Content #FBFCFC
		case ColorNameHeader:
			return color.NRGBA{R: 221, G: 225, B: 228, A: 255} // Light Header #DDE1E4
		case ColorNameDetailHeader:
			return color.NRGBA{R: 236, G: 238, B: 240, A: 255} // Light Detail Header #ECEEF0 (darker than content)
		case theme.ColorNameForeground:
			return color.NRGBA{R: 36, G: 39, B: 42, A: 255} // Light text #24272A
		case theme.ColorNameDisabled, theme.ColorNamePlaceHolder:
			return color.NRGBA{R: 92, G: 97, B: 102, A: 255} // Light muted #5C6166
		case theme.ColorNameInputBorder:
			return color.NRGBA{R: 182, G: 188, B: 193, A: 255} // Light border #B6BCC1
		case theme.ColorNameSeparator:
			return color.NRGBA{R: 196, G: 201, B: 205, A: 255} // Light separator #C4C9CD
		case theme.ColorNameButton:
			return color.NRGBA{R: 232, G: 235, B: 237, A: 255} // Light button #E8EBED; white vanished against the near-white panels
		case theme.ColorNameDisabledButton:
			return color.NRGBA{R: 243, G: 244, B: 245, A: 255} // Light disabled button #F3F4F5, paler than an enabled one
		case theme.ColorNameMenuBackground:
			return color.NRGBA{R: 255, G: 255, B: 255, A: 255} // Light menu #FFFFFF
		case theme.ColorNameScrollBar:
			return color.NRGBA{R: 176, G: 182, B: 187, A: 255} // Light scrollbar #B0B6BB
		case theme.ColorNameSelection:
			return withAlpha(accent, 115) // 45% Opacity
		case theme.ColorNameHover:
			return withAlpha(accent, 51) // 20% Opacity
		case theme.ColorNamePrimary:
			return accent
		case theme.ColorNameWarning:
			return warnLight
		case theme.ColorNameError:
			return errorLight
		}
	}
	return p.Theme.Color(name, variant)
}

func withAlpha(c color.Color, alpha uint8) color.Color {
	if c == nil {
		return color.Transparent
	}
	r, g, b, _ := c.RGBA()
	return color.NRGBA{R: uint8(r >> 8), G: uint8(g >> 8), B: uint8(b >> 8), A: alpha}
}

// ThemedBox renders custom theme-aware backgrounds behind GUI panels
type ThemedBox struct {
	widget.BaseWidget
	Content   fyne.CanvasObject
	ColorName fyne.ThemeColorName
}

// NewThemedBox creates a container decorated with theme colors
func NewThemedBox(colorName fyne.ThemeColorName, content fyne.CanvasObject) *ThemedBox {
	b := &ThemedBox{Content: content, ColorName: colorName}
	b.ExtendBaseWidget(b)
	return b
}

// CreateRenderer creates the UI render layout for our themed container box
func (b *ThemedBox) CreateRenderer() fyne.WidgetRenderer {
	rect := canvas.NewRectangle(theme.Color(b.ColorName))
	return &themedBoxRenderer{rect: rect, content: b.Content, b: b}
}

type themedBoxRenderer struct {
	rect    *canvas.Rectangle
	content fyne.CanvasObject
	b       *ThemedBox
}

func (r *themedBoxRenderer) Layout(size fyne.Size) {
	r.rect.Resize(size)
	r.content.Resize(size)
}

func (r *themedBoxRenderer) MinSize() fyne.Size {
	return r.content.MinSize()
}

func (r *themedBoxRenderer) Refresh() {
	r.rect.FillColor = theme.Color(r.b.ColorName)
	r.rect.Refresh()
	r.content.Refresh()
}

func (r *themedBoxRenderer) Objects() []fyne.CanvasObject {
	return []fyne.CanvasObject{r.rect, r.content}
}

func (r *themedBoxRenderer) Destroy() {}

// SegmentedRadio renders interactive grouped buttons matching a single radio value state
type SegmentedRadio struct {
	Container *fyne.Container
	Selected  string
	Options   []string
	Buttons   []*dialogButton
	OnChanged func(string)
}

// NewSegmentedRadio renders a row of equal-sized toggle buttons. onEscape is
// forwarded from each button so a segmented option holding focus doesn't
// swallow a modal's Escape (see dialogButton; Enter just activates the
// focused option, matching every other button in the modal).
func NewSegmentedRadio(options []string, initial string, onChanged func(string), onEscape func()) *SegmentedRadio {
	s := &SegmentedRadio{
		Options:   options,
		Selected:  initial,
		OnChanged: onChanged,
		Buttons:   make([]*dialogButton, len(options)),
	}

	for i, opt := range options {
		label := opt
		btn := newDialogButton(label, func() {
			s.SetSelected(label)
			if s.OnChanged != nil {
				s.OnChanged(label)
			}
		}, onEscape)
		if label == initial {
			btn.Importance = widget.HighImportance
		} else {
			btn.Importance = widget.LowImportance
		}
		s.Buttons[i] = btn
	}

	s.Container = container.NewGridWithColumns(len(options))
	for _, b := range s.Buttons {
		s.Container.Add(b)
	}

	return s
}

// SetSelected toggles the highlighted button state to denote active selection
func (s *SegmentedRadio) SetSelected(label string) {
	s.Selected = label
	for _, b := range s.Buttons {
		if b.Text == label {
			b.Importance = widget.HighImportance
		} else {
			b.Importance = widget.LowImportance
		}
		b.Refresh()
	}
}

func (s *SegmentedRadio) Hide() {
	s.Container.Hide()
}

func (s *SegmentedRadio) Show() {
	s.Container.Show()
}

func (s *SegmentedRadio) Refresh() {
	s.Container.Refresh()
}

// ParseHexColor decodes a hexadecimal hex color string (#FFFFFF) to a NRGBA color model
func ParseHexColor(s string) (color.NRGBA, error) {
	s = strings.TrimPrefix(s, "#")
	if len(s) != 6 {
		return color.NRGBA{}, fmt.Errorf("invalid hex length")
	}
	r, err := strconv.ParseUint(s[0:2], 16, 8)
	if err != nil {
		return color.NRGBA{}, err
	}
	g, err := strconv.ParseUint(s[2:4], 16, 8)
	if err != nil {
		return color.NRGBA{}, err
	}
	b, err := strconv.ParseUint(s[4:6], 16, 8)
	if err != nil {
		return color.NRGBA{}, err
	}
	return color.NRGBA{R: uint8(r), G: uint8(g), B: uint8(b), A: 255}, nil
}
