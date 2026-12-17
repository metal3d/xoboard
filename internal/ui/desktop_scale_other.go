//go:build !linux && !freebsd && !openbsd && !netbsd

package ui

const desktopScaleSupported = false

func readDesktopScale() (float64, bool) {
	return 0, false
}

func watchDesktopScale(func(float64)) {}
