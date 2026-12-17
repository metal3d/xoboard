package widgets

import (
	"image/color"
	"testing"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/test"
)

func TestWheelScrollForwardsWheel(t *testing.T) {
	app := test.NewApp()
	defer app.Quit()

	content := canvas.NewRectangle(color.Transparent)
	content.SetMinSize(fyne.NewSize(200, 1200))
	scroll := container.NewVScroll(content)
	wrapped := NewWheelScroll(scroll)
	window := test.NewWindow(wrapped.Widget())
	defer window.Close()
	window.Resize(fyne.NewSize(300, 300))
	window.Canvas().Content().Refresh()

	wrapped.proxy.Scrolled(&fyne.ScrollEvent{Scrolled: fyne.NewDelta(0, -60)})
	if scroll.Offset.Y <= 0 {
		t.Fatalf("scroll offset = %v, want a positive vertical offset", scroll.Offset.Y)
	}
}
