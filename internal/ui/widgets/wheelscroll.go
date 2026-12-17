package widgets

import (
	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/widget"
)

// WheelScroll wraps a Scroll with a transparent scroll target. The target sits
// above the content in the stack and only implements fyne.Scrollable, so wheel
// events always scroll the outer container instead of being consumed by an
// Entry or a nested scrollable under the pointer. Taps, focus and hover still
// reach the widgets underneath.
type WheelScroll struct {
	proxy *wheelScrollProxy
	root  fyne.CanvasObject
}

var _ Component = (*WheelScroll)(nil)

// NewWheelScroll builds the scrolling wrapper around scroll.
func NewWheelScroll(scroll *container.Scroll) *WheelScroll {
	w := &WheelScroll{}
	w.proxy = &wheelScrollProxy{scroll: scroll}
	w.root = container.NewStack(scroll, w.proxy)
	return w
}

// Widget returns the stacked scroll and its wheel target.
func (w *WheelScroll) Widget() fyne.CanvasObject {
	return w.root
}

type wheelScrollProxy struct {
	widget.BaseWidget
	scroll *container.Scroll
}

var _ fyne.Scrollable = (*wheelScrollProxy)(nil)

func (p *wheelScrollProxy) Scrolled(event *fyne.ScrollEvent) {
	if p.scroll != nil {
		p.scroll.Scrolled(event)
	}
}

func (p *wheelScrollProxy) CreateRenderer() fyne.WidgetRenderer {
	p.ExtendBaseWidget(p)
	return emptyProxyRenderer{}
}

type emptyProxyRenderer struct{}

func (emptyProxyRenderer) Layout(fyne.Size)             {}
func (emptyProxyRenderer) MinSize() fyne.Size           { return fyne.Size{} }
func (emptyProxyRenderer) Refresh()                     {}
func (emptyProxyRenderer) Objects() []fyne.CanvasObject { return nil }
func (emptyProxyRenderer) Destroy()                     {}
