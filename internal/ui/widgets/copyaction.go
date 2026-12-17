package widgets

import (
	"image/color"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/driver/desktop"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"
)

const copyFeedbackDuration = 1400 * time.Millisecond

// CopyAction is a compact icon button that copies content to the clipboard and
// briefly switches to a success state (check mark and tinted surface) so the
// copy is visibly acknowledged.
type CopyAction struct {
	widget.BaseWidget

	content    func() string
	flashing   bool
	flashGen   int
	flashTimer *time.Timer
	hovered    bool
	disabled   bool
}

var (
	_ fyne.Widget         = (*CopyAction)(nil)
	_ fyne.Tappable       = (*CopyAction)(nil)
	_ fyne.Disableable    = (*CopyAction)(nil)
	_ desktop.Hoverable   = (*CopyAction)(nil)
	_ desktop.Cursorable  = (*CopyAction)(nil)
	_ fyne.WidgetRenderer = (*copyActionRenderer)(nil)
)

// NewCopyAction creates a copy button whose content is read when tapped.
func NewCopyAction(content func() string) *CopyAction {
	action := &CopyAction{content: content}
	action.ExtendBaseWidget(action)
	return action
}

// Flashing reports whether the copied confirmation is currently visible.
func (c *CopyAction) Flashing() bool {
	return c.flashing
}

// Disabled reports whether the action ignores taps.
func (c *CopyAction) Disabled() bool {
	return c.disabled
}

// Disable prevents copying until Enable is called.
func (c *CopyAction) Disable() {
	if c.disabled {
		return
	}
	c.disabled = true
	c.hovered = false
	c.Refresh()
}

// Enable allows copying again.
func (c *CopyAction) Enable() {
	if !c.disabled {
		return
	}
	c.disabled = false
	c.Refresh()
}

// Tapped copies the current content, when any, and flashes the success state.
func (c *CopyAction) Tapped(*fyne.PointEvent) {
	if c == nil || c.disabled || c.content == nil {
		return
	}
	text := c.content()
	if text == "" {
		return
	}
	app := fyne.CurrentApp()
	if app == nil || app.Clipboard() == nil {
		return
	}
	app.Clipboard().SetContent(text)
	c.flash()
}

func (c *CopyAction) flash() {
	c.flashGen++
	gen := c.flashGen
	if c.flashTimer != nil {
		c.flashTimer.Stop()
	}
	c.flashing = true
	c.Refresh()
	c.flashTimer = time.AfterFunc(copyFeedbackDuration, func() {
		if fyne.CurrentApp() == nil {
			return
		}
		fyne.Do(func() {
			if gen != c.flashGen {
				return
			}
			c.flashing = false
			c.flashTimer = nil
			c.Refresh()
		})
	})
}

// Cursor implements desktop.Cursorable.
func (c *CopyAction) Cursor() desktop.Cursor {
	if c.disabled {
		return desktop.DefaultCursor
	}
	return desktop.PointerCursor
}

// MouseIn implements desktop.Hoverable.
func (c *CopyAction) MouseIn(*desktop.MouseEvent) {
	if c.disabled {
		return
	}
	c.hovered = true
	c.Refresh()
}

// MouseMoved implements desktop.Hoverable.
func (c *CopyAction) MouseMoved(*desktop.MouseEvent) {}

// MouseOut implements desktop.Hoverable.
func (c *CopyAction) MouseOut() {
	c.hovered = false
	c.Refresh()
}

// CreateRenderer implements fyne.Widget.
func (c *CopyAction) CreateRenderer() fyne.WidgetRenderer {
	c.ExtendBaseWidget(c)
	return &copyActionRenderer{
		action: c,
		bg:     canvas.NewRectangle(color.Transparent),
		icon:   widget.NewIcon(theme.ContentCopyIcon()),
	}
}

type copyActionRenderer struct {
	action *CopyAction
	bg     *canvas.Rectangle
	icon   *widget.Icon
}

func (r *copyActionRenderer) Layout(size fyne.Size) {
	r.bg.Move(fyne.NewPos(0, 0))
	r.bg.Resize(size)
	iconSize := float32(18)
	r.icon.Resize(fyne.NewSize(iconSize, iconSize))
	r.icon.Move(fyne.NewPos((size.Width-iconSize)/2, (size.Height-iconSize)/2))
}

func (r *copyActionRenderer) MinSize() fyne.Size {
	return fyne.NewSize(34, 34)
}

func (r *copyActionRenderer) Refresh() {
	app := fyne.CurrentApp()
	if app == nil {
		return
	}
	settings := app.Settings()
	th := settings.Theme()
	variant := settings.ThemeVariant()

	r.bg.CornerRadius = 6
	r.bg.StrokeWidth = 1
	icon := theme.ContentCopyIcon()
	switch {
	case r.action.disabled:
		r.bg.FillColor = color.Transparent
		r.bg.StrokeColor = color.Transparent
		icon = theme.NewColoredResource(theme.ContentCopyIcon(), theme.ColorNameDisabled)
	case r.action.flashing:
		success := th.Color(theme.ColorNameSuccess, variant)
		r.bg.FillColor = withAlpha(success, 0x38)
		r.bg.StrokeColor = withAlpha(success, 0xAA)
		icon = theme.NewColoredResource(theme.ConfirmIcon(), theme.ColorNameSuccess)
	case r.action.hovered:
		r.bg.FillColor = th.Color(theme.ColorNameHover, variant)
		r.bg.StrokeColor = color.Transparent
	default:
		r.bg.FillColor = color.Transparent
		r.bg.StrokeColor = color.Transparent
	}
	r.icon.Resource = icon
	r.icon.Refresh()
	r.bg.Refresh()
}

func (r *copyActionRenderer) Objects() []fyne.CanvasObject {
	return []fyne.CanvasObject{r.bg, r.icon}
}

func (r *copyActionRenderer) Destroy() {}

func withAlpha(value color.Color, alpha uint8) color.NRGBA {
	c := color.NRGBAModel.Convert(value).(color.NRGBA)
	c.A = alpha
	return c
}
