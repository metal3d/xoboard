package ui

import (
	"image/color"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/driver/desktop"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"
)

const (
	minDockWidth    = 340
	maxDockFraction = 0.92
)

func clampDockWidth(available, width float32) float32 {
	if available <= 0 {
		if width <= 0 {
			return defaultInspectorWidth
		}
		return width
	}
	if width <= 0 {
		width = defaultInspectorWidth
	}
	if width > available {
		width = available
	}
	if max := available * maxDockFraction; width > max {
		width = max
	}
	if width < minDockWidth && available >= minDockWidth {
		width = minDockWidth
	}
	if width > available {
		width = available
	}
	return width
}

// dockOverlayLayout pins the unified right dock to the right edge of the
// content area. It is an overlay rather than a split pane so changing the
// width never resizes the main content (which breaks Wayland CSD).
type dockOverlayLayout struct {
	width *float32
}

func (l dockOverlayLayout) MinSize([]fyne.CanvasObject) fyne.Size {
	return fyne.Size{}
}

func (l dockOverlayLayout) Layout(objects []fyne.CanvasObject, size fyne.Size) {
	if len(objects) == 0 {
		return
	}
	width := float32(defaultInspectorWidth)
	if l.width != nil && *l.width > 0 {
		width = *l.width
	}
	width = clampDockWidth(size.Width, width)
	objects[0].Move(fyne.NewPos(size.Width-width, 0))
	objects[0].Resize(fyne.NewSize(width, size.Height))
}

// dockResizeHandle is the thin left edge of the right dock. Drag it to resize
// the dock; double-click it to toggle between normal and wide.
type dockResizeHandle struct {
	widget.BaseWidget
	app     *App
	lastTap time.Time
	hovered bool
}

var (
	_ fyne.Widget        = (*dockResizeHandle)(nil)
	_ fyne.Draggable     = (*dockResizeHandle)(nil)
	_ fyne.Tappable      = (*dockResizeHandle)(nil)
	_ desktop.Hoverable  = (*dockResizeHandle)(nil)
	_ desktop.Cursorable = (*dockResizeHandle)(nil)
)

func newDockResizeHandle(app *App) *dockResizeHandle {
	h := &dockResizeHandle{app: app}
	h.ExtendBaseWidget(h)
	return h
}

func (h *dockResizeHandle) CreateRenderer() fyne.WidgetRenderer {
	h.ExtendBaseWidget(h)
	r := &dockResizeHandleRenderer{
		handle: h,
		hit:    canvas.NewRectangle(color.Transparent),
		line:   canvas.NewRectangle(currentThemeColor(theme.ColorNameSeparator)),
	}
	return r
}

func (h *dockResizeHandle) Tapped(*fyne.PointEvent) {
	now := time.Now()
	if !h.lastTap.IsZero() && now.Sub(h.lastTap) < 400*time.Millisecond {
		h.lastTap = time.Time{}
		if h.app != nil {
			h.app.toggleDockWide()
		}
		return
	}
	h.lastTap = now
}

func (h *dockResizeHandle) Dragged(event *fyne.DragEvent) {
	if h.app == nil {
		return
	}
	// Dragging left (negative DX) widens the dock.
	h.app.resizeDockBy(event.Dragged.DX)
}

func (h *dockResizeHandle) DragEnd() {}

func (h *dockResizeHandle) Cursor() desktop.Cursor {
	return desktop.HResizeCursor
}

func (h *dockResizeHandle) MouseIn(*desktop.MouseEvent) {
	h.hovered = true
	h.Refresh()
}

func (h *dockResizeHandle) MouseMoved(*desktop.MouseEvent) {}

func (h *dockResizeHandle) MouseOut() {
	h.hovered = false
	h.Refresh()
}

type dockResizeHandleRenderer struct {
	handle *dockResizeHandle
	hit    *canvas.Rectangle
	line   *canvas.Rectangle
}

func (r *dockResizeHandleRenderer) Layout(size fyne.Size) {
	r.hit.Move(fyne.NewPos(0, 0))
	r.hit.Resize(size)
	lineWidth := float32(1)
	r.line.Move(fyne.NewPos((size.Width-lineWidth)/2, 0))
	r.line.Resize(fyne.NewSize(lineWidth, size.Height))
}

func (r *dockResizeHandleRenderer) MinSize() fyne.Size {
	return fyne.NewSize(6, 1)
}

func (r *dockResizeHandleRenderer) Refresh() {
	colorName := theme.ColorNameSeparator
	if r.handle.hovered {
		colorName = theme.ColorNamePrimary
	}
	r.line.FillColor = currentThemeColor(colorName)
	r.line.Refresh()
	r.hit.Refresh()
}

func (r *dockResizeHandleRenderer) Objects() []fyne.CanvasObject {
	return []fyne.CanvasObject{r.hit, r.line}
}

func (r *dockResizeHandleRenderer) Destroy() {}

func newDockPlaceholder() fyne.CanvasObject {
	label := widget.NewLabel(tr("Select a resource to see its details."))
	label.Alignment = fyne.TextAlignCenter
	label.Importance = widget.LowImportance
	label.Wrapping = fyne.TextWrapWord
	return container.NewCenter(label)
}

func updateWidenButton(button *widget.Button, wide bool) {
	if button == nil {
		return
	}
	if wide {
		button.SetIcon(theme.ViewRestoreIcon())
	} else {
		button.SetIcon(theme.ViewFullScreenIcon())
	}
	button.Refresh()
}
