package widgets

import (
	"image/color"
	"testing"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/test"
)

func TestCopyActionCopiesAndFlashes(t *testing.T) {
	app := test.NewApp()
	defer app.Quit()

	action := NewCopyAction(func() string { return "payload" })
	action.Tapped(&fyne.PointEvent{})
	if got := fyne.CurrentApp().Clipboard().Content(); got != "payload" {
		t.Fatalf("clipboard = %q, want payload", got)
	}
	if !action.Flashing() {
		t.Fatal("copy action did not enter the copied state")
	}
	renderer := test.WidgetRenderer(action).(*copyActionRenderer)
	renderer.Refresh()
	alpha := color.NRGBAModel.Convert(renderer.bg.FillColor).(color.NRGBA).A
	if alpha == 0 {
		t.Fatal("copied state has a transparent background")
	}
	if renderer.bg.StrokeColor == color.Transparent {
		t.Fatal("copied state has no visible border")
	}
}

func TestCopyActionDisabledAndEmptyContent(t *testing.T) {
	tests := []struct {
		name     string
		content  func() string
		disabled bool
	}{
		{name: "disabled ignores tap", content: func() string { return "payload" }, disabled: true},
		{name: "empty content does not flash", content: func() string { return "" }},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			app := test.NewApp()
			defer app.Quit()
			app.Clipboard().SetContent("original")
			action := NewCopyAction(tt.content)
			if tt.disabled {
				action.Disable()
			}
			action.Tapped(&fyne.PointEvent{})
			if got := app.Clipboard().Content(); got != "original" {
				t.Fatalf("clipboard = %q, want original", got)
			}
			if action.Flashing() {
				t.Fatal("copy action should not flash")
			}
		})
	}
}

func TestCopyActionEnableDisable(t *testing.T) {
	app := test.NewApp()
	defer app.Quit()
	action := NewCopyAction(func() string { return "payload" })
	action.Disable()
	if !action.Disabled() {
		t.Fatal("action should be disabled")
	}
	action.Enable()
	if action.Disabled() {
		t.Fatal("action should be enabled")
	}
	action.Tapped(&fyne.PointEvent{})
	if got := app.Clipboard().Content(); got != "payload" {
		t.Fatalf("clipboard = %q, want payload", got)
	}
}
