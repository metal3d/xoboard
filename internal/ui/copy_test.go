package ui

import (
	"testing"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/test"

	"github.com/metal3d/xoboard/internal/xo"
)

func TestInspectorCopyActions(t *testing.T) {
	app := test.NewApp()
	defer app.Quit()
	app.Settings().SetTheme(NewTheme())

	i := newInspector(nil, nil, nil, nil, func() {}, nil)
	i.row = xo.Row{Name: "web-01"}
	i.jsonText = `{"id":"vm-1"}`

	i.copyName.Tapped(&fyne.PointEvent{})
	if got := app.Clipboard().Content(); got != "web-01" {
		t.Fatalf("clipboard = %q, want web-01", got)
	}
	if !i.copyName.Flashing() {
		t.Fatal("copy name did not show feedback")
	}

	i.copyJSON.Disable()
	app.Clipboard().SetContent("unchanged")
	i.copyJSON.Tapped(&fyne.PointEvent{})
	if got := app.Clipboard().Content(); got != "unchanged" {
		t.Fatalf("disabled copy JSON changed clipboard to %q", got)
	}

	i.copyJSON.Enable()
	i.copyJSON.Tapped(&fyne.PointEvent{})
	if got := app.Clipboard().Content(); got != `{"id":"vm-1"}` {
		t.Fatalf("clipboard = %q, want JSON", got)
	}
	if !i.copyJSON.Flashing() {
		t.Fatal("copy JSON did not show feedback")
	}
}

func TestAssistantReplyCopyAction(t *testing.T) {
	app := test.NewApp()
	defer app.Quit()
	app.Settings().SetTheme(NewTheme())

	page := newAssistantPage(&App{})
	stream := newAssistantStream(page)
	stream.raw = "**archive** is in maintenance mode"
	stream.copyBtn.Tapped(&fyne.PointEvent{})
	if got := app.Clipboard().Content(); got != stream.raw {
		t.Fatalf("clipboard = %q, want assistant reply", got)
	}
	if !stream.copyBtn.Flashing() {
		t.Fatal("assistant copy action did not show feedback")
	}
}
