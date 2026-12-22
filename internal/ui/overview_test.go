package ui

import (
	"testing"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/test"
)

func TestReflowScrollContentMatchesMeasuredSizeAfterResize(t *testing.T) {
	app := test.NewApp()
	defer app.Quit()
	app.Settings().SetTheme(NewTheme())

	o := newOverview(func(string, string) {}, func() {})
	root := o.Widget()
	scroll := root.(*reflowScroll)

	for _, size := range []fyne.Size{
		fyne.NewSize(1200, 800),
		fyne.NewSize(900, 800),
		fyne.NewSize(500, 800),
		fyne.NewSize(1300, 600),
	} {
		root.Resize(size)

		want := scroll.scroll.Content.MinSize()
		want.Width = max(want.Width, scroll.scroll.Size().Width)
		want.Height = max(want.Height, scroll.scroll.Size().Height)
		if got := scroll.scroll.Content.Size(); got != want {
			t.Fatalf("after Resize(%v), content size = %v, want %v", size, got, want)
		}
	}
}
