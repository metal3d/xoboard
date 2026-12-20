package ui

import (
	"os"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/widget"

	"github.com/metal3d/xoboard/internal/install"
)

const prefInstallPromptDismissed = "install.promptDismissed"

// pendingInstallOffer reports whether the startup install prompt should be
// shown: the application is not installed for the user yet and the operator
// did not ask to stop seeing the prompt.
func (a *App) pendingInstallOffer() (install.Layout, bool) {
	if a.fyneApp == nil || a.win == nil || a.prefBool(prefInstallPromptDismissed) {
		return install.Layout{}, false
	}
	layout, err := install.DefaultLayout()
	if err != nil || install.Installed(layout) {
		return layout, false
	}
	return layout, true
}

// scheduleInstallOffer waits until the window is up and no other modal dialog
// (such as the initial connection dialog) is open before proposing the
// per-user installation.
func (a *App) scheduleInstallOffer(attempt int) {
	if attempt > 120 {
		return
	}
	time.AfterFunc(700*time.Millisecond, func() {
		fyne.Do(func() {
			if a.quitting || a.win == nil || a.installOffered {
				return
			}
			if a.win.Canvas().Overlays().Top() != nil {
				a.scheduleInstallOffer(attempt + 1)
				return
			}
			layout, ok := a.pendingInstallOffer()
			if !ok {
				return
			}
			a.installOffered = true
			a.showInstallOffer(layout)
		})
	})
}

func (a *App) showInstallOffer(layout install.Layout) {
	dontAsk := widget.NewCheck(tr("Don't ask again"), nil)
	message := widget.NewLabel(trf("Install XOboard for the current user?\nThe executable will be copied to %s, with an application menu entry and icon.", layout.BinaryPath))
	message.Wrapping = fyne.TextWrapWord
	content := container.NewVBox(message, dontAsk)
	d := dialog.NewCustomConfirm(tr("Install XOboard"), tr("Install"), tr("Later"), content, func(installNow bool) {
		if !installNow {
			if dontAsk.Checked && a.fyneApp != nil {
				a.fyneApp.Preferences().SetBool(prefInstallPromptDismissed, true)
			}
			return
		}
		a.installCurrentUser(layout)
	}, a.win)
	resizeDesktopDialog(d, 500, 240)
	d.Show()
}

func (a *App) showInstallationDialog() {
	if a.win == nil {
		return
	}
	layout, err := install.DefaultLayout()
	if err != nil {
		a.showInstallMessage(tr("Installation"), tr("XOboard self-installation is not supported on this platform."))
		return
	}
	if install.Installed(layout) {
		message := widget.NewLabel(trf("XOboard is installed for the current user in %s.", layout.BinaryPath))
		message.Wrapping = fyne.TextWrapWord
		d := dialog.NewCustomConfirm(tr("Installation"), tr("Uninstall…"), tr("Close"), message, func(uninstall bool) {
			if uninstall {
				a.confirmUninstall(layout)
			}
		}, a.win)
		resizeDesktopDialog(d, 480, 220)
		d.Show()
		return
	}
	message := widget.NewLabel(trf("Install XOboard for the current user?\nThe executable will be copied to %s, with an application menu entry and icon.", layout.BinaryPath))
	message.Wrapping = fyne.TextWrapWord
	d := dialog.NewCustomConfirm(tr("Installation"), tr("Install"), tr("Close"), message, func(installNow bool) {
		if installNow {
			a.installCurrentUser(layout)
		}
	}, a.win)
	resizeDesktopDialog(d, 500, 240)
	d.Show()
}

func (a *App) confirmUninstall(layout install.Layout) {
	d := dialog.NewConfirm(tr("Uninstall XOboard?"), trf("Remove %s, its application menu entry and icon?", layout.BinaryPath), func(ok bool) {
		if !ok {
			return
		}
		go func() {
			err := install.Uninstall(layout)
			fyne.Do(func() {
				if a.quitting || a.win == nil {
					return
				}
				if err != nil {
					a.showInstallMessage(tr("Installation"), trf("Could not uninstall XOboard: %v", err))
					return
				}
				a.showInstallMessage(tr("XOboard uninstalled"), trf("XOboard was removed from %s.", layout.BinaryPath))
			})
		}()
	}, a.win)
	resizeDesktopDialog(d, 480, 210)
	d.Show()
}

func (a *App) installCurrentUser(layout install.Layout) {
	executable, err := os.Executable()
	if err != nil {
		a.showInstallMessage(tr("Installation"), trf("Could not install XOboard: %v", err))
		return
	}
	icon := xoAppIconData
	go func() {
		err := install.Install(layout, executable, icon)
		fyne.Do(func() {
			if a.quitting || a.win == nil {
				return
			}
			if err != nil {
				a.showInstallMessage(tr("Installation"), trf("Could not install XOboard: %v", err))
				return
			}
			a.showInstallMessage(tr("XOboard installed"), trf("XOboard is installed at %s. Launch it from the application menu or run %s.", layout.BinaryPath, layout.BinaryPath))
		})
	}()
}

func (a *App) showInstallMessage(title, message string) {
	if a.win == nil {
		return
	}
	label := widget.NewLabel(message)
	label.Wrapping = fyne.TextWrapWord
	d := dialog.NewCustom(title, tr("Close"), container.NewVBox(label), a.win)
	resizeDesktopDialog(d, 480, 220)
	d.Show()
}
