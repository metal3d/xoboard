//go:build android || ios || mobile

package ui

import (
	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/theme"
	fxsidebar "fyne.io/x/fyne/widget/sidebar"

	"github.com/metal3d/xoboard/internal/ui/widgets"
)

const mobileBuild = true

func compactSettingsLayout() bool { return true }

func rememberTokenByDefault() bool { return true }

func resizeDesktopDialog(interface{ Resize(fyne.Size) }, float32, float32) {}

func configureInitialWindow(fyne.Window) {}

func (a *App) createDockLayout() (fyne.CanvasObject, *fyne.Container) {
	a.dockBody = container.NewStack(
		canvas.NewRectangle(currentThemeColor(theme.ColorNameBackground)),
		a.dockTabs,
	)
	return a.dockBody, container.NewStack(a.dockBody)
}

func (a *App) layoutDockBody() {}

func dismissSidebarOnMobile(view *fxsidebar.Sidebar) {
	if view != nil {
		view.SetCollapsed(true)
	}
}

func hideOnMobile(object fyne.CanvasObject) {
	if object != nil {
		object.Hide()
	}
}

func configureConsoleDetach(panel *widgets.ConsolePanel, _ func()) {
	if panel != nil {
		panel.SetOnWindow(nil)
	}
}

func configureConsoleFullscreen(panel *widgets.ConsolePanel, fn func()) {
	if panel != nil {
		panel.SetOnFullscreen(fn)
	}
}

func enforceMobilePortrait(win fyne.Window) {
	requestWindowOrientation(win, mobileOrientationPortrait)
}
