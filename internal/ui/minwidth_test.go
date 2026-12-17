package ui

import (
	"testing"

	"fyne.io/fyne/v2"
)

func TestMinimumWidth(t *testing.T) {
	a := newRenderApp(t, sampleInventory())
	defer a.win.Close()
	a.win.Resize(fyne.NewSize(1440, 900))
	t.Logf("main=%v topbar=%v overview=%v list=%v status=%v", a.main.MinSize(), a.topbar.Widget().MinSize(), a.overview.Widget().MinSize(), a.list.Widget().MinSize(), a.status.Widget().MinSize())
	if width := a.main.MinSize().Width; width > 360 {
		t.Fatalf("main minimum width = %.0f, want at most 360", width)
	}
	a.win.Resize(fyne.NewSize(360, 800))
	a.win.Canvas().Content().Refresh()
	if !a.view.Collapsed() {
		t.Fatal("sidebar should collapse below its breakpoint")
	}
	if a.topbar.Mode() != 2 {
		t.Fatalf("top bar mode = %d, want narrow", a.topbar.Mode())
	}
}
