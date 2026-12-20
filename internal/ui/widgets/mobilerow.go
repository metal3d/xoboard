//go:build android || ios || mobile

package widgets

import (
	"image/color"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"

	"github.com/metal3d/xoboard/internal/xo"
)

// mobileResourceRow is a two-line touch row used instead of the wide desktop
// table when the application runs on a mobile device.
type mobileResourceRow struct {
	widget.BaseWidget

	title, state, detail string
	tone                 xo.Tone
	selected             bool
	onTap                func()

	titleLabel  *widget.Label
	stateLabel  *widget.Label
	detailLabel *widget.Label
	dot         *canvas.Text
	bg          *canvas.Rectangle
}

var (
	_ fyne.Widget   = (*mobileResourceRow)(nil)
	_ fyne.Tappable = (*mobileResourceRow)(nil)
)

func newMobileResourceRow() *mobileResourceRow {
	row := &mobileResourceRow{}
	row.ExtendBaseWidget(row)
	return row
}

func (r *mobileResourceRow) SetData(title, state, detail string, tone xo.Tone, selected bool, onTap func()) {
	r.title = title
	r.state = state
	r.detail = detail
	r.tone = tone
	r.selected = selected
	r.onTap = onTap
	r.Refresh()
}

func (r *mobileResourceRow) Tapped(*fyne.PointEvent) {
	if r.onTap != nil {
		r.onTap()
	}
}

func (r *mobileResourceRow) CreateRenderer() fyne.WidgetRenderer {
	r.ExtendBaseWidget(r)
	r.titleLabel = widget.NewLabel(r.title)
	r.titleLabel.TextStyle = fyne.TextStyle{Bold: true}
	r.titleLabel.Truncation = fyne.TextTruncateEllipsis
	r.stateLabel = widget.NewLabel(r.state)
	r.stateLabel.SizeName = theme.SizeNameCaptionText
	r.detailLabel = MutedLabel(r.detail)
	r.detailLabel.Truncation = fyne.TextTruncateEllipsis
	r.dot = StatusDot(r.tone)
	r.bg = canvas.NewRectangle(color.Transparent)
	r.bg.CornerRadius = 8
	r.apply()
	return &mobileResourceRowRenderer{row: r}
}

func (r *mobileResourceRow) apply() {
	if r.bg == nil {
		return
	}
	th := fyne.CurrentApp().Settings().Theme()
	variant := fyne.CurrentApp().Settings().ThemeVariant()
	r.titleLabel.SetText(r.title)
	r.stateLabel.SetText(r.state)
	r.detailLabel.SetText(r.detail)
	r.stateLabel.Importance = ImportanceForTone(r.tone)
	r.dot.Color = ToneColor(r.tone)
	if r.state == "" {
		r.dot.Hide()
		r.stateLabel.Hide()
		r.detailLabel.Hide()
	} else {
		r.dot.Show()
		r.stateLabel.Show()
		if r.detail == "" {
			r.detailLabel.Hide()
		} else {
			r.detailLabel.Show()
		}
	}
	if r.selected {
		r.bg.FillColor = th.Color(theme.ColorNameSelection, variant)
	} else {
		r.bg.FillColor = th.Color(ColorNameCard, variant)
	}
	r.bg.Refresh()
	r.dot.Refresh()
	r.titleLabel.Refresh()
	r.stateLabel.Refresh()
	r.detailLabel.Refresh()
}

func (r *mobileResourceRow) Refresh() {
	r.apply()
	r.BaseWidget.Refresh()
}

type mobileResourceRowRenderer struct {
	row *mobileResourceRow
}

func (r *mobileResourceRowRenderer) Layout(size fyne.Size) {
	row := r.row
	if row.bg == nil {
		return
	}
	row.bg.Move(fyne.NewPos(0, 3))
	row.bg.Resize(fyne.NewSize(size.Width, max(size.Height-6, 1)))
	x := float32(12)
	if row.state != "" {
		row.dot.TextSize = 10
		row.dot.Move(fyne.NewPos(x, 12))
		row.dot.Resize(row.dot.MinSize())
		x += 18
	}
	row.titleLabel.Move(fyne.NewPos(x, 8))
	row.titleLabel.Resize(fyne.NewSize(max(size.Width-x-12, 1), row.titleLabel.MinSize().Height))
	if row.stateLabel.Visible() {
		available := max(size.Width-x-12, 1)
		stateWidth := min(row.stateLabel.MinSize().Width, max(size.Width*0.4, 1), available)
		row.stateLabel.Move(fyne.NewPos(x, 34))
		row.stateLabel.Resize(fyne.NewSize(stateWidth, row.stateLabel.MinSize().Height))
		detailX := x + stateWidth + 8
		row.detailLabel.Move(fyne.NewPos(detailX, 34))
		row.detailLabel.Resize(fyne.NewSize(max(available-stateWidth-8, 1), row.detailLabel.MinSize().Height))
	}
}

func (r *mobileResourceRowRenderer) MinSize() fyne.Size {
	return fyne.NewSize(1, 64)
}

func (r *mobileResourceRowRenderer) Refresh() {
	r.row.apply()
	r.Layout(r.row.Size())
}

func (r *mobileResourceRowRenderer) Objects() []fyne.CanvasObject {
	row := r.row
	if row.bg == nil {
		return nil
	}
	return []fyne.CanvasObject{row.bg, row.dot, row.titleLabel, row.stateLabel, row.detailLabel}
}

func (r *mobileResourceRowRenderer) Destroy() {}
