package widgets

import (
	"image/color"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/driver/desktop"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"
)

// Chip is a compact, clickable information pill used in the top bar.
type Chip struct {
	widget.BaseWidget

	Title string
	OnTap func()
	Dot   color.Color

	hovered bool
}

var (
	_ fyne.Widget         = (*Chip)(nil)
	_ fyne.Tappable       = (*Chip)(nil)
	_ desktop.Cursorable  = (*Chip)(nil)
	_ desktop.Hoverable   = (*Chip)(nil)
	_ fyne.WidgetRenderer = (*chipRenderer)(nil)
)

// NewChip creates an empty chip.
func NewChip(onTap func()) *Chip {
	chip := &Chip{OnTap: onTap}
	chip.ExtendBaseWidget(chip)
	return chip
}

// SetText updates the chip content.
func (c *Chip) SetText(title string) {
	c.Title = title
	c.Refresh()
}

// SetDot sets the status dot color (nil hides it).
func (c *Chip) SetDot(dot color.Color) {
	c.Dot = dot
	c.Refresh()
}

// CreateRenderer implements fyne.Widget.
func (c *Chip) CreateRenderer() fyne.WidgetRenderer {
	c.ExtendBaseWidget(c)
	r := &chipRenderer{
		chip:    c,
		bg:      canvas.NewRectangle(color.Transparent),
		dot:     canvas.NewCircle(color.Transparent),
		title:   widget.NewLabel(c.Title),
		chevron: widget.NewIcon(theme.MenuDropDownIcon()),
	}
	r.bg.CornerRadius = 8
	r.bg.StrokeWidth = 1
	r.title.TextStyle = fyne.TextStyle{Bold: true}
	r.title.Truncation = fyne.TextTruncateEllipsis
	return r
}

// Tapped implements fyne.Tappable.
func (c *Chip) Tapped(*fyne.PointEvent) {
	if c.OnTap != nil {
		c.OnTap()
	}
}

// Cursor implements desktop.Cursorable.
func (c *Chip) Cursor() desktop.Cursor {
	return desktop.PointerCursor
}

// MouseIn implements desktop.Hoverable.
func (c *Chip) MouseIn(*desktop.MouseEvent) {
	c.hovered = true
	c.Refresh()
}

// MouseMoved implements desktop.Hoverable.
func (c *Chip) MouseMoved(*desktop.MouseEvent) {}

// MouseOut implements desktop.Hoverable.
func (c *Chip) MouseOut() {
	c.hovered = false
	c.Refresh()
}

type chipRenderer struct {
	chip    *Chip
	bg      *canvas.Rectangle
	dot     *canvas.Circle
	title   *widget.Label
	chevron *widget.Icon
}

func (r *chipRenderer) Layout(size fyne.Size) {
	th := fyne.CurrentApp().Settings().Theme()
	variant := fyne.CurrentApp().Settings().ThemeVariant()

	r.bg.Resize(size)
	r.bg.Move(fyne.NewPos(0, 0))
	r.bg.FillColor = th.Color(theme.ColorNameButton, variant)
	if r.chip.hovered {
		r.bg.FillColor = th.Color(theme.ColorNameHover, variant)
	}
	r.bg.StrokeColor = th.Color(theme.ColorNameSeparator, variant)

	x := float32(12)
	if r.chip.Dot != nil {
		r.dot.FillColor = r.chip.Dot
		r.dot.Move(fyne.NewPos(x, size.Height/2-3))
		r.dot.Resize(fyne.NewSize(6, 6))
		r.dot.Show()
		x += 12
	} else {
		r.dot.Hide()
	}

	chevronSize := float32(14)
	r.chevron.Resize(fyne.NewSize(chevronSize, chevronSize))
	r.chevron.Move(fyne.NewPos(size.Width-chevronSize-9, (size.Height-chevronSize)/2))

	textWidth := size.Width - x - chevronSize - 22
	r.title.Text = r.chip.Title
	r.title.Refresh()
	titleHeight := r.title.MinSize().Height
	r.title.Resize(fyne.NewSize(textWidth, titleHeight))
	r.title.Move(fyne.NewPos(x, (size.Height-titleHeight)/2))
	r.bg.Refresh()
}

func (r *chipRenderer) MinSize() fyne.Size {
	return fyne.NewSize(210, 36)
}

func (r *chipRenderer) Refresh() {
	r.Layout(r.chip.Size())
	r.bg.Refresh()
	r.dot.Refresh()
}

func (r *chipRenderer) Objects() []fyne.CanvasObject {
	return []fyne.CanvasObject{r.bg, r.dot, r.title, r.chevron}
}

func (r *chipRenderer) Destroy() {}
