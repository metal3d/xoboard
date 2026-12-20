//go:build (linux || freebsd || openbsd || netbsd) && !android

package ui

import (
	"log"
	"time"

	portalSettings "github.com/rymdport/portal/settings"
)

const desktopScaleSupported = true

const desktopScaleNamespace = "org.gnome.desktop.interface"
const desktopScaleKey = "text-scaling-factor"

// readDesktopScale reads the desktop text scaling factor through the XDG
// settings portal, the same interface Fyne uses for the color scheme.
func readDesktopScale() (float64, bool) {
	type result struct {
		factor float64
		ok     bool
	}
	done := make(chan result, 1)
	go func() {
		value, err := portalSettings.ReadOne(desktopScaleNamespace, desktopScaleKey)
		if err != nil {
			done <- result{}
			return
		}
		factor, ok := scaleFromValue(value)
		done <- result{factor: factor, ok: ok}
	}()
	select {
	case got := <-done:
		return got.factor, got.ok
	case <-time.After(300 * time.Millisecond):
		// The portal can hang on some desktops; startup must not wait for it.
		return 0, false
	}
}

// watchDesktopScale reports live text-scaling-factor changes from the portal.
func watchDesktopScale(onChange func(float64)) {
	go func() {
		err := portalSettings.OnSignalSettingChanged(func(changed portalSettings.Changed) {
			if changed.Namespace != desktopScaleNamespace || changed.Key != desktopScaleKey {
				return
			}
			if factor, ok := scaleFromValue(changed.Value); ok {
				onChange(factor)
			}
		})
		if err != nil {
			log.Printf("cannot watch the desktop scale: %v", err)
		}
	}()
}
