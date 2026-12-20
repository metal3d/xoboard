//go:build android || ios || mobile

package ui

import (
	"testing"

	"fyne.io/fyne/v2/test"

	"github.com/metal3d/xoboard/internal/xo"
)

func TestMobileConsoleDoesNotCreateWindow(t *testing.T) {
	app := test.NewApp()
	defer app.Quit()
	win := test.NewWindow(nil)
	defer win.Close()

	client, err := xo.NewClient(xo.Config{Server: "http://127.0.0.1:1", Token: "t"})
	if err != nil {
		t.Fatal(err)
	}
	a := &App{fyneApp: app, win: win, server: "http://127.0.0.1:1"}
	a.openConsoleWindow(client, "vm-1", "test")
	if a.hasConsoleWindow("vm-1") || len(a.consoleWindows) != 0 {
		t.Fatal("mobile should not create an external console window")
	}
	a.closeConsoleWindows()
	a.shutdownConsoleWindows()
}
