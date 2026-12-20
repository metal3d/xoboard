//go:build !android && !ios && !mobile

package ui

import (
	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/layout"
)

func detailRow(key, value fyne.CanvasObject) fyne.CanvasObject {
	left := container.New(layout.NewGridWrapLayout(fyne.NewSize(150, key.MinSize().Height)), key)
	return container.NewBorder(nil, nil, left, nil, value)
}
