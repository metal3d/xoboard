//go:build !android && !ios && !mobile

package ui

import (
	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/theme"
	fxsidebar "fyne.io/x/fyne/widget/sidebar"

	"github.com/metal3d/xoboard/internal/ui/widgets"
)

const mobileBuild = false

func compactSettingsLayout() bool { return false }

func rememberTokenByDefault() bool { return false }

func resizeDesktopDialog(d interface{ Resize(fyne.Size) }, width, height float32) {
	d.Resize(fyne.NewSize(width, height))
}

func configureInitialWindow(win fyne.Window) {
	if win == nil {
		return
	}
	win.Resize(fyne.NewSize(1440, 900))
	win.CenterOnScreen()
}

func (a *App) createDockLayout() (fyne.CanvasObject, *fyne.Container) {
	dockHandle := newDockResizeHandle(a)
	a.dockBody = container.NewStack(
		canvas.NewRectangle(currentThemeColor(theme.ColorNameBackground)),
		container.NewBorder(nil, nil, dockHandle, nil, a.dockTabs),
	)
	return a.dockBody, container.New(dockOverlayLayout{width: &a.inspectorWidth}, a.dockBody)
}

func (a *App) layoutDockBody() {
	if a.dockLayer == nil || a.dockBody == nil {
		return
	}
	size := a.dockLayer.Size()
	if size.Width <= 0 {
		return
	}
	width := clampDockWidth(size.Width, a.inspectorWidth)
	a.dockBody.Move(fyne.NewPos(size.Width-width, 0))
	a.dockBody.Resize(fyne.NewSize(width, size.Height))
}

func dismissSidebarOnMobile(*fxsidebar.Sidebar) {}

func hideOnMobile(fyne.CanvasObject) {}

func configureConsoleDetach(panel *widgets.ConsolePanel, fn func()) {
	if panel != nil {
		panel.SetOnWindow(fn)
	}
}

func configureConsoleFullscreen(*widgets.ConsolePanel, func()) {}

func enforceMobilePortrait(fyne.Window) {}
