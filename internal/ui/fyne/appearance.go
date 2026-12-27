package fyne

import (
	"context"
	"image/color"
	neturl "net/url"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"

	"runttd/internal/messages"
	"runttd/internal/platform"
)

// startUpdateCheck shows the update pill if a newer RunTTD release exists. The
// GitHub check runs once per app run and later views reuse the cached result, so
// returning to the main view neither calls the API again nor flickers the pill.
func (um *UIManager) startUpdateCheck(headerRight *fyne.Container) {
	um.updateHeader = headerRight
	if um.updateChecked {
		if um.updateTag != "" {
			um.addUpdatePill(headerRight, um.updateTag, um.updateURL)
		}
		return
	}
	if um.updateCheckStarted {
		return
	}
	um.updateCheckStarted = true
	go func() {
		tag, releaseURL, err := platform.LatestRunTTDRelease(context.Background())
		fyne.Do(func() {
			um.updateChecked = true
			if err != nil || !platform.IsNewerVersion(um.Version, tag) {
				return
			}
			um.updateTag = tag
			um.updateURL = releaseURL
			um.addUpdatePill(um.updateHeader, tag, releaseURL)
		})
	}()
}

// addUpdatePill prepends a pill that opens the release page to the header. Call
// it on the UI thread, inside fyne.Do or a UI callback.
func (um *UIManager) addUpdatePill(headerRight *fyne.Container, tag, releaseURL string) {
	pill := um.newViewButton(messages.Text("appearance.update_available", messages.Values{"Version": tag}), func() {
		if u, perr := neturl.Parse(releaseURL); perr == nil {
			if err := fyne.CurrentApp().OpenURL(u); err != nil {
				um.Logger.Append(messages.Text("logs.release_page_failed", messages.Values{"Tag": tag, "Cause": err}))
			}
		}
	})
	pill.Importance = widget.HighImportance
	headerRight.Objects = append([]fyne.CanvasObject{pill}, headerRight.Objects...)
	headerRight.Refresh()
}

// applyAppearance saves and applies the theme variant and accent preset. The
// header palette popover and the settings Appearance tab both call it.
func (um *UIManager) applyAppearance(variant string, presetIdx int) {
	um.Config.ThemeVariant = variant
	um.Config.AccentPreset = presetIdx
	if pt, ok := um.App.Settings().Theme().(*LauncherTheme); ok {
		pt.UpdateAccent(presetIdx, variant)
	}
	um.saveConfigOrWarn()
}

// setAutoLaunchProfile saves the startup profile, empty for off, and refreshes
// the list so the marker moves. A failed save restores the old name and returns
// false. The main-view toggle uses it; the settings dialog saves the field itself.
func (um *UIManager) setAutoLaunchProfile(name string) bool {
	prev := um.Config.AutoLaunchProfile
	um.Config.AutoLaunchProfile = name
	if !um.saveConfigOrWarn() {
		um.Config.AutoLaunchProfile = prev
		return false
	}
	if um.profileListRefresh != nil {
		um.profileListRefresh()
	}
	return true
}

// The option codes are the values persisted in ThemeVariant.
var themeModeOptions = optionTable{
	{"light", messages.Text("appearance.light")},
	{"dark", messages.Text("appearance.dark")},
	{"system", messages.Text("settings.system")},
}

func themeModeLabel(variant string) string {
	if label := themeModeOptions.label(variant); label != "" {
		return label
	}
	return themeModeOptions.label("dark")
}

// showThemeCustomizer opens the header popover for theme mode and accent colour.
func (um *UIManager) showThemeCustomizer(pos fyne.Position) {
	apply := um.applyAppearance

	currentMode := themeModeLabel(um.Config.ThemeVariant)

	var pop *widget.PopUp
	var updateButtons func()
	modeSelect := NewSegmentedRadio(themeModeOptions.labels(), currentMode, func(s string) {
		variant, _ := themeModeOptions.code(s)
		apply(variant, um.Config.AccentPreset)
		updateButtons()
	}, func() { pop.Hide() })

	colorGrid := container.NewGridWithColumns(4)
	colorButtons := make([]*canvas.Rectangle, len(ThemePresets))

	// Fills are re-read on every update, so the swatches follow a Light/Dark switch.
	updateButtons = func() {
		light := isLightTheme()
		for i, rect := range colorButtons {
			hex := ThemePresets[i].DarkHex
			if light {
				hex = ThemePresets[i].LightHex
			}
			rect.FillColor, _ = ParseHexColor(hex)
			if i == um.Config.AccentPreset {
				rect.StrokeColor = theme.Color(theme.ColorNameForeground)
				rect.StrokeWidth = 3
			} else {
				rect.StrokeColor = color.Transparent
				rect.StrokeWidth = 0
			}
			rect.Refresh()
		}
	}

	for i := range ThemePresets {
		idx := i
		rect := canvas.NewRectangle(color.Transparent)
		rect.SetMinSize(fyne.NewSize(36, 36))
		rect.CornerRadius = 4
		colorButtons[idx] = rect

		btn := um.newViewButton("", func() {
			apply(um.Config.ThemeVariant, idx)
			updateButtons()
		})
		btn.Importance = widget.LowImportance

		colorGrid.Add(container.NewStack(rect, btn))
	}

	updateButtons()

	content := container.NewVBox(
		widget.NewLabel(messages.Text("appearance.theme")),
		modeSelect.Container,
		widget.NewLabel(messages.Text("appearance.accent")),
		colorGrid,
	)

	pop = widget.NewPopUp(container.NewPadded(content), um.Window.Canvas())
	// Fyne tells a tap inside from one outside by the size and position given here, not
	// by where it draws the menu to fit the window.
	size := pop.MinSize()
	pos.X = min(pos.X, um.Window.Canvas().Size().Width-size.Width)
	pop.Resize(size)
	pop.ShowAtPosition(pos)
}
