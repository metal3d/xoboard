package widgets

import (
	"image/color"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/driver/desktop"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"
)

// NavRow is a sidebar navigation item with an icon, a label and an optional
// badge. It is intentionally flat and quiet until hovered or selected.
type NavRow struct {
	widget.BaseWidget

	Title  string
	Icon   fyne.Resource
	Badge  string
	Active bool
	OnTap  func()

	hovered   bool
	iconColor fyne.ThemeColorName
}

var (
	_ fyne.Widget         = (*NavRow)(nil)
	_ fyne.Tappable       = (*NavRow)(nil)
	_ desktop.Cursorable  = (*NavRow)(nil)
	_ desktop.Hoverable   = (*NavRow)(nil)
	_ fyne.WidgetRenderer = (*navRowRenderer)(nil)
)

// NewNavRow creates a navigation row.
func NewNavRow(title string, icon fyne.Resource, onTap func()) *NavRow {
	row := &NavRow{Title: title, Icon: icon, OnTap: onTap}
	row.ExtendBaseWidget(row)
	return row
}

// SetActive updates the selected state.
func (n *NavRow) SetActive(active bool) {
	if n.Active == active {
		return
	}
	n.Active = active
	n.Refresh()
}

// SetBadge updates the right hand badge.
func (n *NavRow) SetBadge(badge string) {
	n.Badge = badge
	n.Refresh()
}

// SetIconColor recolours the icon with a theme colour, for example
// theme.ColorNameWarning. An empty colour restores the default icon.
func (n *NavRow) SetIconColor(color fyne.ThemeColorName) {
	if n.iconColor == color {
		return
	}
	n.iconColor = color
	n.Refresh()
}

// CreateRenderer implements fyne.Widget.
func (n *NavRow) CreateRenderer() fyne.WidgetRenderer {
	n.ExtendBaseWidget(n)
	r := &navRowRenderer{
		row:    n,
		bg:     canvas.NewRectangle(color.Transparent),
		accent: canvas.NewRectangle(color.Transparent),
		label:  widget.NewLabel(n.Title),
		badge:  widget.NewLabel(n.Badge),
	}
	if n.Icon != nil {
		r.icon = widget.NewIcon(n.Icon)
		r.updateIcon()
	}
	r.bg.CornerRadius = 6
	r.accent.CornerRadius = 1
	r.label.Truncation = fyne.TextTruncateEllipsis
	r.badge.Alignment = fyne.TextAlignTrailing
	r.badge.TextStyle = fyne.TextStyle{Monospace: true}
	r.objects = []fyne.CanvasObject{r.bg, r.accent, r.label}
	if r.icon != nil {
		r.objects = append(r.objects, r.icon)
	}
	r.objects = append(r.objects, r.badge)
	return r
}

// Tapped implements fyne.Tappable.
func (n *NavRow) Tapped(*fyne.PointEvent) {
	if n.OnTap != nil {
		n.OnTap()
	}
}

// Cursor implements desktop.Cursorable.
func (n *NavRow) Cursor() desktop.Cursor {
	return desktop.PointerCursor
}

// MouseIn implements desktop.Hoverable.
func (n *NavRow) MouseIn(*desktop.MouseEvent) {
	n.hovered = true
	n.Refresh()
}

// MouseMoved implements desktop.Hoverable.
func (n *NavRow) MouseMoved(*desktop.MouseEvent) {}

// MouseOut implements desktop.Hoverable.
func (n *NavRow) MouseOut() {
	n.hovered = false
	n.Refresh()
}

type navRowRenderer struct {
	row       *NavRow
	bg        *canvas.Rectangle
	accent    *canvas.Rectangle
	icon      *widget.Icon
	label     *widget.Label
	badge     *widget.Label
	objects   []fyne.CanvasObject
	iconColor fyne.ThemeColorName
}

func (r *navRowRenderer) Layout(size fyne.Size) {
	th := fyne.CurrentApp().Settings().Theme()
	variant := fyne.CurrentApp().Settings().ThemeVariant()
	r.bg.Resize(size)
	r.bg.Move(fyne.NewPos(0, 0))

	height := size.Height
	accentH := float32(16)
	r.accent.Move(fyne.NewPos(0, (height-accentH)/2))
	r.accent.Resize(fyne.NewSize(2, accentH))

	x := float32(10)
	if r.icon != nil {
		iconSize := float32(16)
		r.icon.Resize(fyne.NewSize(iconSize, iconSize))
		r.icon.Move(fyne.NewPos(x, (height-iconSize)/2))
		x += iconSize + 10
	}
	r.label.Resize(fyne.NewSize(size.Width-x-34, r.label.MinSize().Height))
	r.label.Move(fyne.NewPos(x, (height-r.label.MinSize().Height)/2))

	if r.row.Badge != "" {
		r.badge.Show()
		r.badge.Text = r.row.Badge
		w := r.badge.MinSize().Width
		r.badge.Resize(fyne.NewSize(w, r.badge.MinSize().Height))
		r.badge.Move(fyne.NewPos(size.Width-w-10, (height-r.badge.MinSize().Height)/2))
		r.badge.Importance = widget.LowImportance
		r.badge.Refresh()
	} else {
		r.badge.Hide()
	}

	if r.row.Active {
		r.bg.FillColor = th.Color(ColorNameSidebarSelection, variant)
		r.accent.FillColor = th.Color(theme.ColorNamePrimary, variant)
		r.label.TextStyle = fyne.TextStyle{Bold: true}
		r.label.Importance = widget.HighImportance
	} else {
		r.accent.FillColor = color.Transparent
		r.label.TextStyle = fyne.TextStyle{}
		r.label.Importance = widget.MediumImportance
		if r.row.hovered {
			r.bg.FillColor = th.Color(theme.ColorNameHover, variant)
		} else {
			r.bg.FillColor = color.Transparent
		}
	}
	r.label.Refresh()
	r.bg.Refresh()
	r.accent.Refresh()
}

func (r *navRowRenderer) MinSize() fyne.Size {
	return fyne.NewSize(170, 30)
}

func (r *navRowRenderer) Refresh() {
	r.updateIcon()
	r.Layout(r.row.Size())
	r.bg.Refresh()
	r.accent.Refresh()
}

func (r *navRowRenderer) updateIcon() {
	if r.icon == nil || r.row.Icon == nil {
		return
	}
	if r.row.iconColor == r.iconColor {
		return
	}
	r.iconColor = r.row.iconColor
	if r.iconColor == "" {
		r.icon.Resource = r.row.Icon
	} else {
		r.icon.Resource = theme.NewColoredResource(r.row.Icon, r.iconColor)
	}
	r.icon.Refresh()
}

func (r *navRowRenderer) Objects() []fyne.CanvasObject {
	return r.objects
}

func (r *navRowRenderer) Destroy() {}
