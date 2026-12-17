package ui

import (
	"os"
	"testing"

	"fyne.io/fyne/v2/test"
)

func TestScaleFromValue(t *testing.T) {
	tests := []struct {
		value any
		want  float64
		ok    bool
	}{
		{0.82, 0.82, true},
		{float32(1.25), 1.25, true},
		{1, 1, true},
		{int32(2), 2, true},
		{uint32(3), 3, true},
		{"0.9", 0.9, true},
		{0.4, 0, false},
		{5.0, 0, false},
		{nil, 0, false},
	}
	for _, test := range tests {
		got, ok := scaleFromValue(test.value)
		if ok != test.ok || (ok && got != test.want) {
			t.Errorf("scaleFromValue(%#v) = %v, %v; want %v, %v", test.value, got, ok, test.want, test.ok)
		}
	}
}

func TestSetDesktopScaleEnv(t *testing.T) {
	t.Setenv("FYNE_SCALE", "")
	app := &App{}

	if !app.setDesktopScaleEnv(0.82) {
		t.Fatal("setting a new scale should report a change")
	}
	if got := os.Getenv("FYNE_SCALE"); got != "0.82" {
		t.Fatalf("FYNE_SCALE = %q", got)
	}
	if app.setDesktopScaleEnv(0.82) {
		t.Fatal("an unchanged scale should not report a change")
	}

	if !app.setDesktopScaleEnv(1) {
		t.Fatal("returning to 1 should report a change")
	}
	if got := os.Getenv("FYNE_SCALE"); got != "" {
		t.Fatalf("FYNE_SCALE after reset = %q", got)
	}
	if app.scaleEnvSet {
		t.Fatal("scaleEnvSet should be false after reset")
	}
}

func TestDisableDesktopScalePreference(t *testing.T) {
	app := test.NewApp()
	defer app.Quit()

	a := &App{fyneApp: app}
	if a.prefBool(prefDisableDesktopScale) {
		t.Fatal("desktop scaling should be enabled by default")
	}
	app.Preferences().SetBool(prefDisableDesktopScale, true)
	if !a.prefBool(prefDisableDesktopScale) {
		t.Fatal("disableDesktopScale was not read from Fyne preferences")
	}
}

func TestPrepareDesktopScaleDisabled(t *testing.T) {
	t.Setenv("FYNE_SCALE", "")
	a := &App{scaleDisabled: true}
	a.prepareDesktopScale()
	if got := os.Getenv("FYNE_SCALE"); got != "" {
		t.Fatalf("FYNE_SCALE set while disabled: %q", got)
	}
}
