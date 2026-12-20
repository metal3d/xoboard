//go:build android || ios || mobile

package widgets

import "fyne.io/fyne/v2/widget"

// applyConsolePlatformDefaults hides desktop-only hints on touch devices.
func applyConsolePlatformDefaults(inputHint *widget.Label) {
	if inputHint != nil {
		inputHint.Hide()
	}
}
