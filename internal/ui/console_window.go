//go:build !android && !ios && !mobile

package ui

import (
	"os"
	"strings"

	"fyne.io/fyne/v2"

	"github.com/metal3d/xoboard/internal/ui/widgets"
	"github.com/metal3d/xoboard/internal/xo"
)

// This file owns the external OS windows used to detach a VM console from the
// inspector. The console session itself lives in console.go and xo/console.go.

type consoleWindow struct {
	key    string
	vmID   string
	vmName string
	client *xo.Client
	win    fyne.Window
	panel  *widgets.ConsolePanel
}

func consoleWindowKey(server, vmID string) string {
	return server + "|" + vmID
}

// hasConsoleWindow reports whether a VM console is currently open in its own
// OS window. The Console tab uses it to avoid opening a second session.
func (a *App) hasConsoleWindow(vmID string) bool {
	if a.consoleWindows == nil {
		return false
	}
	_, ok := a.consoleWindows[consoleWindowKey(a.server, vmID)]
	return ok
}

// openConsoleWindow opens a real Fyne window (an OS-level window, not an
// in-app overlay) for a VM console. The tab that requested it is notified so it
// stops its own session and shows a placeholder until the window closes.
func (a *App) openConsoleWindow(client *xo.Client, vmID, vmName string) {
	if a.fyneApp == nil || client == nil || vmID == "" {
		return
	}
	key := consoleWindowKey(a.server, vmID)
	if existing, ok := a.consoleWindows[key]; ok {
		a.focusConsoleWindow(existing)
		if a.inspector != nil {
			a.inspector.SetConsoleExternal(vmID, true)
		}
		return
	}
	a.createConsoleWindow(key, client, vmID, vmName, true)
}

func (a *App) createConsoleWindow(key string, client *xo.Client, vmID, vmName string, notify bool) *consoleWindow {
	win := a.fyneApp.NewWindow(trf("Console — %s", vmName))
	win.SetIcon(xoAppIcon)
	panel := widgets.NewConsolePanel(client, vmID)
	panel.SetOnWindow(nil)
	win.SetContent(panel.Widget())
	win.Resize(fyne.NewSize(1200, 800))
	win.CenterOnScreen()

	entry := &consoleWindow{
		key: key, vmID: vmID, vmName: vmName, client: client,
		win: win, panel: panel,
	}
	if a.consoleWindows == nil {
		a.consoleWindows = map[string]*consoleWindow{}
	}
	a.consoleWindows[key] = entry

	win.SetCloseIntercept(func() {
		panel.Shutdown()
		win.SetCloseIntercept(nil)
		win.Close()
		delete(a.consoleWindows, key)
		if !a.quitting && a.inspector != nil {
			a.inspector.SetConsoleExternal(vmID, false)
		}
	})

	win.Show()
	panel.Start()
	if notify && a.inspector != nil {
		a.inspector.SetConsoleExternal(vmID, true)
	}
	return entry
}

// focusConsoleWindow brings an external console window to the front. Fyne's
// RequestFocus is a no-op on Wayland, so the window is recreated there: the
// compositor maps the new window on top and the console reconnects.
func (a *App) focusConsoleWindow(entry *consoleWindow) {
	entry.win.RequestFocus()
	if !isWayland() {
		return
	}
	entry.panel.Shutdown()
	entry.win.SetCloseIntercept(nil)
	entry.win.Close()
	delete(a.consoleWindows, entry.key)
	a.createConsoleWindow(entry.key, entry.client, entry.vmID, entry.vmName, false)
}

func isWayland() bool {
	return os.Getenv("WAYLAND_DISPLAY") != "" ||
		strings.EqualFold(os.Getenv("XDG_SESSION_TYPE"), "wayland")
}

// closeConsoleWindows closes external console windows. It is called on the
// Fyne thread when the connection changes.
func (a *App) closeConsoleWindows() {
	for key, entry := range a.consoleWindows {
		entry.panel.Shutdown()
		entry.win.SetCloseIntercept(nil)
		entry.win.Close()
		delete(a.consoleWindows, key)
	}
}

// shutdownConsoleWindows stops the console sessions without closing windows;
// the application is already going away.
func (a *App) shutdownConsoleWindows() {
	for _, entry := range a.consoleWindows {
		entry.panel.Shutdown()
	}
}
