//go:build android || ios || mobile

package ui

import (
	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/driver/mobile"
	"fyne.io/fyne/v2/theme"

	"github.com/metal3d/xoboard/internal/ui/widgets"
)

// toggleConsoleFullscreen moves the live console panel into an overlay that
// covers the whole application and unlocks device rotation while it is shown.
func (a *App) toggleConsoleFullscreen(panel *widgets.ConsolePanel) {
	if a == nil || panel == nil || a.win == nil || a.rootStack == nil || a.inspector == nil {
		return
	}
	if a.consoleFullscreen {
		a.exitConsoleFullscreen()
		return
	}
	content := a.inspector.TakeConsoleWidget()
	if content == nil {
		return
	}
	background := canvas.NewRectangle(currentThemeColor(theme.ColorNameBackground))
	a.consoleOverlay = container.NewStack(background, content)
	a.rootStack.Add(a.consoleOverlay)
	a.rootStack.Refresh()
	a.consoleFullscreen = true
	a.consolePanel = panel
	panel.SetFullscreen(true)
	panel.SetOnBack(func() { a.exitConsoleFullscreen() })
	if canvas := a.win.Canvas(); canvas != nil {
		canvas.SetOnTypedKey(func(ev *fyne.KeyEvent) {
			if ev != nil && ev.Name == mobile.KeyBack {
				a.exitConsoleFullscreen()
			}
		})
	}
	requestWindowOrientation(a.win, mobileOrientationFullSensor)
}

// exitConsoleFullscreen restores the console tab and locks the UI back to
// portrait.
func (a *App) exitConsoleFullscreen() {
	if a == nil || !a.consoleFullscreen {
		return
	}
	a.consoleFullscreen = false
	if a.consolePanel != nil {
		a.consolePanel.SetFullscreen(false)
		a.consolePanel.SetOnBack(nil)
		a.consolePanel = nil
	}
	if a.win != nil {
		if canvas := a.win.Canvas(); canvas != nil {
			canvas.SetOnTypedKey(nil)
		}
	}
	if a.consoleOverlay != nil {
		a.consoleOverlay.Objects = nil
		if a.rootStack != nil {
			a.rootStack.Remove(a.consoleOverlay)
			a.rootStack.Refresh()
		}
		a.consoleOverlay = nil
	}
	if a.win != nil {
		requestWindowOrientation(a.win, mobileOrientationPortrait)
	}
	if a.inspector != nil {
		a.inspector.RestoreConsoleWidget()
	}
}
