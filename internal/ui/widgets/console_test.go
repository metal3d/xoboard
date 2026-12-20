package widgets

import (
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/test"

	"github.com/metal3d/xoboard/internal/xo"
)

func capture(t *testing.T, name string, img image.Image) {
	t.Helper()
	if img == nil {
		t.Fatalf("%s: empty capture", name)
	}
	prefix := os.Getenv("XOBOARD_RENDER")
	if prefix == "" {
		return
	}
	path := prefix + "-" + name + ".png"
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	file, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	if err := png.Encode(file, img); err != nil {
		t.Fatal(err)
	}
	t.Logf("rendered %s", path)
}

func TestConsolePanelExternalState(t *testing.T) {
	app := test.NewApp()
	defer app.Quit()

	panel := NewConsolePanel(nil, "vm-1")
	panel.SetExternal(true)
	if !panel.external {
		t.Fatal("panel should be external")
	}
	if !strings.Contains(panel.status.Text, "separate window") {
		t.Fatalf("status = %q", panel.status.Text)
	}
	panel.SetExternal(false)
	if panel.external {
		t.Fatal("panel should not be external")
	}
	if panel.status.Text != "Not connected" {
		t.Fatalf("status = %q", panel.status.Text)
	}
}

func TestConsolePanelFullscreenAction(t *testing.T) {
	app := test.NewApp()
	defer app.Quit()

	panel := NewConsolePanel(nil, "vm-1")
	if panel.fullscreenBtn.Visible() {
		t.Fatal("fullscreen action should start hidden")
	}
	calls := 0
	panel.SetOnFullscreen(func() { calls++ })
	if !panel.fullscreenBtn.Visible() {
		t.Fatal("fullscreen action should be visible with a callback")
	}
	panel.SetFullscreen(true)
	if panel.fullscreenBtn.Icon == nil {
		t.Fatal("fullscreen action should keep an icon")
	}
	panel.fullscreenBtn.OnTapped()
	if calls != 1 {
		t.Fatalf("callback calls = %d, want 1", calls)
	}
	panel.SetOnFullscreen(nil)
	if panel.fullscreenBtn.Visible() {
		t.Fatal("fullscreen action should hide without a callback")
	}
}

func TestConsoleRender(t *testing.T) {
	fyneApp := test.NewApp()
	defer fyneApp.Quit()

	panel := NewConsolePanel(nil, "")
	panel.SetOnWindow(func() {})
	panel.view.Image = consoleFixture()
	panel.view.Refresh()
	panel.setStatus(xo.ToneOK, "1024×768 · connected")

	window := test.NewWindow(panel.Widget())
	defer window.Close()
	window.Resize(fyne.NewSize(760, 520))
	window.Canvas().Content().Refresh()
	capture(t, "console", window.Canvas().Capture())

	panel.SetExternal(true)
	window.Canvas().Content().Refresh()
	capture(t, "console-external", window.Canvas().Capture())
}

func consoleFixture() image.Image {
	img := image.NewRGBA(image.Rect(0, 0, 1024, 768))
	draw.Draw(img, img.Bounds(), &image.Uniform{C: color.RGBA{8, 12, 20, 255}}, image.Point{}, draw.Src)
	draw.Draw(img, image.Rect(0, 0, 1024, 54), &image.Uniform{C: color.RGBA{28, 42, 66, 255}}, image.Point{}, draw.Src)
	for i := range 7 {
		width := 220 + (i%3)*90
		draw.Draw(img, image.Rect(46, 90+i*28, 46+width, 102+i*28),
			&image.Uniform{C: color.RGBA{120, 210, 150, 255}}, image.Point{}, draw.Src)
	}
	draw.Draw(img, image.Rect(230, 300, 794, 560), &image.Uniform{C: color.RGBA{18, 26, 42, 255}}, image.Point{}, draw.Src)
	draw.Draw(img, image.Rect(260, 330, 760, 346), &image.Uniform{C: color.RGBA{143, 132, 255, 255}}, image.Point{}, draw.Src)
	draw.Draw(img, image.Rect(260, 370, 640, 382), &image.Uniform{C: color.RGBA{70, 84, 112, 255}}, image.Point{}, draw.Src)
	draw.Draw(img, image.Rect(260, 396, 700, 408), &image.Uniform{C: color.RGBA{70, 84, 112, 255}}, image.Point{}, draw.Src)
	return img
}
