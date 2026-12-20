package widgets

import (
	"image/color"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"
)

// KPI is the metric tile used by the overview: a large value, a caption and a
// short detail line on a rounded card.
type KPI struct {
	widget.BaseWidget

	valueText   string
	captionText string
	detailText  string
	importance  widget.Importance
}

var (
	_ fyne.Widget         = (*KPI)(nil)
	_ fyne.WidgetRenderer = (*kpiRenderer)(nil)
)

// NewKPI creates a metric tile with the given caption.
func NewKPI(caption string) *KPI {
	k := &KPI{captionText: caption}
	k.ExtendBaseWidget(k)
	return k
}

// Set updates the value, the detail line and the colour of the value.
func (k *KPI) Set(value, detail string, importance widget.Importance) {
	k.valueText = value
	k.detailText = detail
	k.importance = importance
	k.Refresh()
}

// CreateRenderer implements fyne.Widget.
func (k *KPI) CreateRenderer() fyne.WidgetRenderer {
	value := widget.NewLabel("")
	value.SizeName = theme.SizeNameHeadingText
	value.TextStyle = fyne.TextStyle{Bold: true}
	value.Truncation = fyne.TextTruncateEllipsis

	caption := widget.NewLabel(k.captionText)
	caption.SizeName = theme.SizeNameCaptionText
	caption.Importance = widget.LowImportance
	caption.Truncation = fyne.TextTruncateEllipsis

	detail := widget.NewLabel("")
	detail.SizeName = theme.SizeNameCaptionText
	detail.Importance = widget.LowImportance
	detail.Truncation = fyne.TextTruncateEllipsis

	bg := canvas.NewRectangle(color.Transparent)
	bg.CornerRadius = 10
	bg.StrokeWidth = 1

	r := &kpiRenderer{kpi: k, bg: bg, value: value, caption: caption, detail: detail}
	r.Refresh()
	return r
}

type kpiRenderer struct {
	kpi     *KPI
	bg      *canvas.Rectangle
	value   *widget.Label
	caption *widget.Label
	detail  *widget.Label
}

func (r *kpiRenderer) MinSize() fyne.Size {
	labels := []*widget.Label{r.value, r.caption, r.detail}
	content := fyne.NewSize(0, 0)
	for _, label := range labels {
		size := label.MinSize()
		content.Width = max(content.Width, size.Width)
		content.Height += size.Height
	}
	content.Height += theme.Padding() * float32(len(labels)-1)
	return fyne.NewSize(content.Width+28, content.Height+24)
}

func (r *kpiRenderer) Layout(size fyne.Size) {
	r.bg.Move(fyne.NewPos(0, 0))
	r.bg.Resize(size)

	const (
		horizontal = 14
		vertical   = 12
	)
	width := max(size.Width-2*horizontal, 0)
	y := float32(vertical)
	for _, label := range []*widget.Label{r.value, r.caption, r.detail} {
		height := label.MinSize().Height
		label.Move(fyne.NewPos(horizontal, y))
		label.Resize(fyne.NewSize(width, height))
		y += height + theme.Padding()
	}
}

func (r *kpiRenderer) Refresh() {
	th := fyne.CurrentApp().Settings().Theme()
	variant := fyne.CurrentApp().Settings().ThemeVariant()
	r.bg.FillColor = th.Color(ColorNameCard, variant)
	r.bg.StrokeColor = th.Color(theme.ColorNameSeparator, variant)

	r.value.SetText(r.kpi.valueText)
	r.value.Importance = r.kpi.importance
	r.caption.SetText(r.kpi.captionText)
	r.detail.SetText(r.kpi.detailText)

	r.value.Refresh()
	r.caption.Refresh()
	r.detail.Refresh()
	r.bg.Refresh()
	if r.kpi.Size().Width > 0 {
		r.Layout(r.kpi.Size())
	}
}

func (r *kpiRenderer) Objects() []fyne.CanvasObject {
	return []fyne.CanvasObject{r.bg, r.value, r.caption, r.detail}
}

func (r *kpiRenderer) Destroy() {}
