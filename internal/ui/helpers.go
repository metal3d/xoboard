package ui

import (
	"image/color"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/layout"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"

	"github.com/metal3d/xoboard/internal/ui/widgets"
	"github.com/metal3d/xoboard/internal/xo"
)

func mutedLabel(text string) *widget.Label {
	return widgets.MutedLabel(text)
}

// settingsFormRow aligns a settings label and control horizontally on desktop
// and stacks them on narrow mobile screens.
func settingsFormRow(label string, object fyne.CanvasObject) fyne.CanvasObject {
	if compactSettingsLayout() {
		return container.NewVBox(mutedLabel(label), object)
	}
	return container.NewBorder(nil, nil,
		container.New(layout.NewGridWrapLayout(fyne.NewSize(120, 34)), mutedLabel(label)),
		nil, object)
}

func statusDot(tone xo.Tone) *canvas.Text {
	return widgets.StatusDot(tone)
}

func sectionBlock(title string, body fyne.CanvasObject) fyne.CanvasObject {
	return container.NewVBox(widgets.SectionTitle(title), body)
}

// detailRows renders aligned key/value pairs.
func detailRows(pairs [][2]string) fyne.CanvasObject {
	rows := make([]fyne.CanvasObject, 0, len(pairs))
	for _, pair := range pairs {
		value := pair[1]
		if value == "" {
			value = "—"
		}
		key := widget.NewLabel(trSafe(pair[0]))
		key.SizeName = theme.SizeNameCaptionText
		key.Importance = widget.LowImportance
		val := widget.NewLabel(value)
		val.Wrapping = fyne.TextWrapWord
		rows = append(rows, detailRow(key, val))
	}
	return container.New(layout.NewCustomPaddedVBoxLayout(3), rows...)
}

func pairs(values ...[2]string) [][2]string {
	return values
}

func boolText(value bool) string {
	if value {
		return tr("yes")
	}
	return tr("no")
}

func currentThemeColor(name fyne.ThemeColorName) color.Color {
	settings := fyne.CurrentApp().Settings()
	return settings.Theme().Color(name, settings.ThemeVariant())
}
