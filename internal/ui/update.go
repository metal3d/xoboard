package ui

import (
	"context"
	"fmt"
	"net/url"
	"strings"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/widget"

	"github.com/metal3d/xoboard/internal/update"
)

const prefUpdateDismissedVersion = "update.dismissedVersion"

// updateFeedURL is a variable so tests can point the check at a local feed.
var updateFeedURL = update.FeedURL

// checkForUpdate fetches the public releases feed once at startup. Network
// errors are ignored; the check is best-effort and never blocks the UI.
func (a *App) checkForUpdate() {
	current := appVersion()
	feedURL := updateFeedURL
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		release, err := update.FetchLatest(ctx, nil, feedURL)
		if err != nil {
			return
		}
		if !update.IsNewer(release.Version, current) {
			return
		}
		fyne.Do(func() {
			if a.quitting || a.win == nil || !a.shouldNotifyUpdate(release) {
				return
			}
			a.scheduleUpdateNotice(0, release)
		})
	}()
}

func (a *App) shouldNotifyUpdate(release update.Release) bool {
	if a.fyneApp == nil || a.win == nil {
		return false
	}
	if a.prefString(prefUpdateDismissedVersion) == release.Version {
		return false
	}
	return a.updateOffered != release.Version
}

// scheduleUpdateNotice waits until the window is up and no other modal dialog
// is open before announcing a newer release.
func (a *App) scheduleUpdateNotice(attempt int, release update.Release) {
	if attempt > 120 {
		return
	}
	time.AfterFunc(500*time.Millisecond, func() {
		fyne.Do(func() {
			if a.quitting || a.win == nil || !a.shouldNotifyUpdate(release) {
				return
			}
			if a.win.Canvas().Overlays().Top() != nil {
				a.scheduleUpdateNotice(attempt+1, release)
				return
			}
			a.updateOffered = release.Version
			a.showUpdateNotice(release)
		})
	})
}

func (a *App) showUpdateNotice(release update.Release) {
	current := strings.TrimPrefix(strings.TrimSpace(appVersion()), "v")
	dontAsk := widget.NewCheck(tr("Don't notify me for this version"), nil)
	message := widget.NewLabel(trf("XOboard %s is available (you are using %s).", release.Version, current))
	message.Wrapping = fyne.TextWrapWord
	content := container.NewVBox(message, dontAsk)
	d := dialog.NewCustomConfirm(tr("Update available"), tr("Open release page"), tr("Later"), content, func(open bool) {
		if dontAsk.Checked && a.fyneApp != nil {
			a.fyneApp.Preferences().SetString(prefUpdateDismissedVersion, release.Version)
		}
		if !open {
			return
		}
		if err := openReleaseURL(release.URL); err != nil {
			a.showInstallMessage(tr("Update available"), trf("Could not open the release page: %v", err))
		}
	}, a.win)
	resizeDesktopDialog(d, 500, 240)
	d.Show()
}

func openReleaseURL(raw string) error {
	link, err := url.Parse(raw)
	if err != nil {
		return err
	}
	if link.Scheme != "https" || !strings.EqualFold(link.Hostname(), "github.com") {
		return fmt.Errorf("unsupported release link %q", raw)
	}
	app := fyne.CurrentApp()
	if app == nil {
		return fmt.Errorf("application is not available")
	}
	return app.OpenURL(link)
}
