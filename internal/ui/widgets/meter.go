package widgets

import (
	"image/color"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"
)

// Meter is a small horizontal usage bar.
type Meter struct {
	widget.BaseWidget

	Value float64 // 0..1
	Color color.Color
}

var (
	_ fyne.Widget         = (*Meter)(nil)
	_ fyne.WidgetRenderer = (*meterRenderer)(nil)
)

// NewMeter creates a meter at the given value.
func NewMeter(value float64) *Meter {
	m := &Meter{Value: value}
	m.ExtendBaseWidget(m)
	return m
}

// SetValue updates the meter fill.
func (m *Meter) SetValue(value float64) {
	m.Value = min(max(value, 0), 1)
	m.Refresh()
}

// CreateRenderer implements fyne.Widget.
func (m *Meter) CreateRenderer() fyne.WidgetRenderer {
	m.ExtendBaseWidget(m)
	r := &meterRenderer{meter: m, bg: canvas.NewRectangle(color.Transparent), fill: canvas.NewRectangle(color.Transparent)}
	r.bg.CornerRadius = 3
	r.fill.CornerRadius = 3
	return r
}

type meterRenderer struct {
	meter *Meter
	bg    *canvas.Rectangle
	fill  *canvas.Rectangle
}

func (r *meterRenderer) Layout(size fyne.Size) {
	th := fyne.CurrentApp().Settings().Theme()
	variant := fyne.CurrentApp().Settings().ThemeVariant()

	height := float32(5)
	y := (size.Height - height) / 2
	r.bg.Move(fyne.NewPos(0, y))
	r.bg.Resize(fyne.NewSize(size.Width, height))
	r.bg.FillColor = th.Color(theme.ColorNameSeparator, variant)

	fill := r.meter.Color
	if fill == nil {
		fill = th.Color(theme.ColorNamePrimary, variant)
	}
	r.fill.FillColor = fill
	width := float32(float64(size.Width) * r.meter.Value)
	if r.meter.Value > 0 {
		width = max(width, 3)
	}
	r.fill.Move(fyne.NewPos(0, y))
	r.fill.Resize(fyne.NewSize(width, height))
	r.bg.Refresh()
	r.fill.Refresh()
}

func (r *meterRenderer) MinSize() fyne.Size {
	return fyne.NewSize(60, 8)
}

func (r *meterRenderer) Refresh() {
	r.Layout(r.meter.Size())
}

func (r *meterRenderer) Objects() []fyne.CanvasObject {
	return []fyne.CanvasObject{r.bg, r.fill}
}

func (r *meterRenderer) Destroy() {}
