package ui

import (
	"testing"

	"github.com/metal3d/xoboard/internal/update"
)

func TestUpdateNoticeDialogOpens(t *testing.T) {
	a := newRenderApp(t, sampleInventory())
	defer a.win.Close()

	a.showUpdateNotice(update.Release{
		Version: "0.1.2",
		URL:     "https://github.com/metal3d/xoboard/releases/tag/v0.1.2",
	})
	if a.win.Canvas().Overlays().Top() == nil {
		t.Fatal("update notice dialog did not open")
	}
}

func TestShouldNotifyUpdate(t *testing.T) {
	a := newRenderApp(t, sampleInventory())
	defer a.win.Close()

	release := update.Release{Version: "0.1.2", URL: "https://github.com/metal3d/xoboard/releases/tag/v0.1.2"}
	if !a.shouldNotifyUpdate(release) {
		t.Fatal("shouldNotifyUpdate() = false for a newer release")
	}
	a.fyneApp.Preferences().SetString(prefUpdateDismissedVersion, release.Version)
	if a.shouldNotifyUpdate(release) {
		t.Fatal("shouldNotifyUpdate() = true after dismissing this version")
	}
	a.fyneApp.Preferences().SetString(prefUpdateDismissedVersion, "")
	if !a.shouldNotifyUpdate(release) {
		t.Fatal("shouldNotifyUpdate() = false after clearing the dismissed version")
	}
	a.updateOffered = release.Version
	if a.shouldNotifyUpdate(release) {
		t.Fatal("shouldNotifyUpdate() = true after already offering this version")
	}
}
