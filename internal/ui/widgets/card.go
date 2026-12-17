package widgets

import (
	"image/color"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/layout"
	"fyne.io/fyne/v2/theme"
)

// Card wraps content in a rounded surface with a subtle border.
func Card(content fyne.CanvasObject) fyne.CanvasObject {
	bg := canvas.NewRectangle(color.Transparent)
	bg.CornerRadius = 10
	bg.StrokeWidth = 1
	refresh := func() {
		th := fyne.CurrentApp().Settings().Theme()
		variant := fyne.CurrentApp().Settings().ThemeVariant()
		bg.FillColor = th.Color(ColorNameCard, variant)
		bg.StrokeColor = th.Color(theme.ColorNameSeparator, variant)
		bg.Refresh()
	}
	refresh()
	padded := container.New(layout.NewCustomPaddedLayout(12, 12, 14, 14), content)
	return container.NewStack(bg, padded)
}

// SectionTitle is a small uppercase caption used above grouped content.
func SectionTitle(text string) *canvas.Text {
	th := fyne.CurrentApp().Settings().Theme()
	variant := fyne.CurrentApp().Settings().ThemeVariant()
	label := canvas.NewText(text, th.Color(theme.ColorNamePlaceHolder, variant))
	label.TextSize = th.Size(theme.SizeNameCaptionText)
	label.TextStyle = fyne.TextStyle{Bold: true}
	return label
}

// Hairline is a one pixel horizontal separator.
func Hairline() fyne.CanvasObject {
	th := fyne.CurrentApp().Settings().Theme()
	variant := fyne.CurrentApp().Settings().ThemeVariant()
	line := canvas.NewRectangle(th.Color(theme.ColorNameSeparator, variant))
	line.SetMinSize(fyne.NewSize(1, 1))
	return line
}
