//go:build (!linux && !freebsd && !openbsd && !netbsd) || android

package ui

const desktopScaleSupported = false

func readDesktopScale() (float64, bool) {
	return 0, false
}

func watchDesktopScale(func(float64)) {}
