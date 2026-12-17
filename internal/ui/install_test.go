package ui

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/metal3d/xoboard/internal/install"
)

func tempUserHome(t *testing.T) {
	t.Helper()
	t.Setenv("HOME", t.TempDir())
	t.Setenv("XDG_DATA_HOME", t.TempDir())
}

func TestPendingInstallOfferForLocalBuild(t *testing.T) {
	tempUserHome(t)
	a := newRenderApp(t, sampleInventory())
	defer a.win.Close()

	layout, ok := a.pendingInstallOffer()
	if !ok {
		t.Fatal("pendingInstallOffer() = false for a local build")
	}
	if install.Installed(layout) {
		t.Fatal("fresh profile should not be reported as installed")
	}
}

func TestPendingInstallOfferSkippedWhenInstalledOrDismissed(t *testing.T) {
	t.Run("installed", func(t *testing.T) {
		tempUserHome(t)
		a := newRenderApp(t, sampleInventory())
		defer a.win.Close()

		layout, err := install.DefaultLayout()
		if err != nil {
			t.Fatal(err)
		}
		src := filepath.Join(t.TempDir(), "xoboard")
		if err := os.WriteFile(src, []byte("binary"), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := install.Install(layout, src, []byte("icon")); err != nil {
			t.Fatal(err)
		}
		if _, ok := a.pendingInstallOffer(); ok {
			t.Fatal("pendingInstallOffer() = true when installed")
		}
	})

	t.Run("dismissed", func(t *testing.T) {
		tempUserHome(t)
		a := newRenderApp(t, sampleInventory())
		defer a.win.Close()

		a.fyneApp.Preferences().SetBool(prefInstallPromptDismissed, true)
		if _, ok := a.pendingInstallOffer(); ok {
			t.Fatal("pendingInstallOffer() = true after dismissal")
		}
	})
}

func TestInstallOfferDialogOpens(t *testing.T) {
	tempUserHome(t)
	a := newRenderApp(t, sampleInventory())
	defer a.win.Close()

	layout, ok := a.pendingInstallOffer()
	if !ok {
		t.Fatal("pendingInstallOffer() = false")
	}
	a.showInstallOffer(layout)
	if a.win.Canvas().Overlays().Top() == nil {
		t.Fatal("install offer dialog did not open")
	}
}

func TestInstallationSidebarRowOpensDialog(t *testing.T) {
	tempUserHome(t)
	a := newRenderApp(t, sampleInventory())
	defer a.win.Close()

	row := a.sidebar.rows["install"]
	if row == nil {
		t.Fatal("installation row missing from sidebar footer")
	}
	row.Tapped(nil)
	if a.win.Canvas().Overlays().Top() == nil {
		t.Fatal("installation dialog did not open from sidebar")
	}
}
