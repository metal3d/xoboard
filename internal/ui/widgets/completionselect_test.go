package widgets

import (
	"fmt"
	"testing"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/test"
)

func TestCompletionSelectFilters(t *testing.T) {
	app := test.NewApp()
	defer app.Quit()

	options := []string{
		"AlmaLinux 10 — 1 vCPU · 4 GiB",
		"AlmaLinux 9 — 2 vCPU · 8 GiB",
		"Debian 12 — 1 vCPU · 2 GiB",
	}
	var selected string
	entry := NewCompletionSelect(options, func(option string) { selected = option })
	window := test.NewWindow(entry.Widget())
	defer window.Close()
	window.Resize(fyne.NewSize(600, 300))

	entry.SetSelected(options[2])
	if entry.Selected() != options[2] || entry.Text() != options[2] {
		t.Fatalf("selected = %q, text = %q", entry.Selected(), entry.Text())
	}

	entry.SetText("alma")
	if got := len(entry.entry.Options); got != 2 {
		t.Fatalf("filtered options = %d, want 2", got)
	}
	if entry.Selected() != "" || selected != "" {
		t.Fatalf("partial query selected %q", entry.Selected())
	}

	entry.SetText(options[0])
	if entry.Selected() != options[0] || selected != options[0] {
		t.Fatalf("selected = %q, callback = %q", entry.Selected(), selected)
	}

	entry.SetText("")
	if entry.Selected() != "" || selected != "" {
		t.Fatalf("empty query selected %q", entry.Selected())
	}
}

func TestFilterStrings(t *testing.T) {
	options := []string{
		"AlmaLinux 10 — 1 vCPU · 4 GiB · cogent1-pool1",
		"AlmaLinux 9 — 2 vCPU · 4 GiB · cogent1-pool1",
		"AlmaLinux 9 Cloud-init — 2 vCPU · 4 GiB · cogent1-pool1",
		"Debian 12",
	}
	tests := []struct {
		query string
		want  int
	}{
		{"  ", len(options)},
		{"alma", 3},
		{"alma 9 cloud", 1},
		{"cloud 9 alma", 1},
		{"cloudinit", 1},
		{"cloud init", 1},
		{"alma9", 2},
		{"pool1 alma 9", 2},
		{"no-match", 0},
	}
	for _, test := range tests {
		if got := filterStrings(options, test.query); len(got) != test.want {
			t.Errorf("filterStrings(%q) returned %d options, want %d", test.query, len(got), test.want)
		}
	}
}

func TestCompletionSelectRender(t *testing.T) {
	app := test.NewApp()
	defer app.Quit()

	entry := NewCompletionSelect([]string{"AlmaLinux 10", "Debian 12"}, nil)
	entry.SetSelected("AlmaLinux 10")
	window := test.NewWindow(entry.Widget())
	defer window.Close()
	window.Resize(fyne.NewSize(600, 120))
	window.Canvas().Content().Refresh()
	capture(t, "completion", window.Canvas().Capture())
}

func TestCompletionSelectPopupRender(t *testing.T) {
	app := test.NewApp()
	defer app.Quit()

	options := make([]string, 0, 12)
	for i := 1; i <= 12; i++ {
		options = append(options, fmt.Sprintf("AlmaLinux %02d — 1 vCPU · 4 GiB", i))
	}
	entry := NewCompletionSelect(options, nil)
	window := test.NewWindow(entry.Widget())
	defer window.Close()
	window.Resize(fyne.NewSize(600, 700))
	entry.SetText("alma")
	window.Canvas().Content().Refresh()
	if window.Canvas().Overlays().Top() == nil {
		t.Fatal("completion popup was not shown")
	}
	capture(t, "completion-popup", window.Canvas().Capture())
}

func TestCompletionSelectTyping(t *testing.T) {
	app := test.NewApp()
	defer app.Quit()

	entry := NewCompletionSelect([]string{
		"AlmaLinux 10 — 1 vCPU · 4 GiB",
		"AlmaLinux 9 — 2 vCPU · 8 GiB",
		"Debian 12 — 1 vCPU · 2 GiB",
	}, nil)
	window := test.NewWindow(entry.Widget())
	defer window.Close()
	window.Resize(fyne.NewSize(600, 300))
	window.Canvas().Focus(entry.entry)

	for _, r := range "alma" {
		window.Canvas().Focused().TypedRune(r)
	}
	if got := entry.Text(); got != "alma" {
		t.Fatalf("typed text = %q", got)
	}
	if got := len(entry.entry.Options); got != 2 {
		t.Fatalf("completion options = %d, want 2", got)
	}
}

func TestCompletionSelectKeepsAllOptions(t *testing.T) {
	app := test.NewApp()
	defer app.Quit()

	options := make([]string, 0, 12)
	for i := 1; i <= 12; i++ {
		options = append(options, fmt.Sprintf("AlmaLinux %02d", i))
	}
	entry := NewCompletionSelect(options, nil)
	window := test.NewWindow(entry.Widget())
	defer window.Close()
	window.Resize(fyne.NewSize(600, 400))

	var matches int
	entry.SetOnFiltered(func(m int) {
		matches = m
	})
	entry.SetText("alma")

	if matches != 12 {
		t.Fatalf("matches = %d, want 12", matches)
	}
	if got := len(entry.entry.Options); got != 12 {
		t.Fatalf("completion options = %d, want 12", got)
	}
	if top := window.Canvas().Overlays().Top(); top == nil {
		t.Fatal("completion popup was not shown with all options")
	}
}
