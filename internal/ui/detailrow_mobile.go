//go:build android || ios || mobile

package ui

import (
	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
)

func detailRow(key, value fyne.CanvasObject) fyne.CanvasObject {
	return container.NewVBox(key, value)
}
