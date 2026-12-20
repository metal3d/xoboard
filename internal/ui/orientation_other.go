//go:build !android

package ui

import "fyne.io/fyne/v2"

func requestWindowOrientation(fyne.Window, int) {}
