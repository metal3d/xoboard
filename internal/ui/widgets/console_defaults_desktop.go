//go:build !android && !ios && !mobile

package widgets

import "fyne.io/fyne/v2/widget"

func applyConsolePlatformDefaults(*widget.Label) {}
