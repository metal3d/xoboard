//go:build !race && !android && !ios && !mobile

// The window lifecycle test starts a panel whose OpenConsole goroutine
// updates the test driver concurrently with the test goroutine. The real app
// serialises both on the Fyne thread; the race detector cannot see that.

package ui

import (
	"testing"

	"fyne.io/fyne/v2/test"

	"github.com/metal3d/xoboard/internal/xo"
)

func TestConsoleWindowLifecycle(t *testing.T) {
	app := test.NewApp()
	defer app.Quit()
	mainWindow := test.NewWindow(nil)
	defer mainWindow.Close()

	client, err := xo.NewClient(xo.Config{Server: "http://127.0.0.1:1", Token: "t"})
	if err != nil {
		t.Fatal(err)
	}
	a := &App{
		fyneApp: app,
		win:     mainWindow,
		server:  "http://127.0.0.1:1",
	}
	a.openConsoleWindow(client, "vm-1", "test")
	if !a.hasConsoleWindow("vm-1") {
		t.Fatal("window was not registered")
	}
	if len(a.consoleWindows) != 1 {
		t.Fatalf("windows = %d", len(a.consoleWindows))
	}
	key := consoleWindowKey(a.server, "vm-1")
	old := a.consoleWindows[key]
	if isWayland() {
		a.focusConsoleWindow(old)
		recreated := a.consoleWindows[key]
		if recreated == nil {
			t.Fatal("focus did not recreate the window")
		}
		if recreated.win == old.win {
			t.Fatal("focus did not replace the Wayland window")
		}
	}
	a.closeConsoleWindows()
	if a.hasConsoleWindow("vm-1") {
		t.Fatal("window was not unregistered")
	}
}
