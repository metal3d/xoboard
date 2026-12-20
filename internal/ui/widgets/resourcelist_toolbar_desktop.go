//go:build !android && !ios && !mobile

package widgets

import (
	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/layout"
)

func buildResourceListToolbar(v *ResourceList) fyne.CanvasObject {
	filterWrap := container.New(layout.NewGridWrapLayout(fyne.NewSize(180, 34)), v.filter.Widget())
	titleRow := container.NewBorder(nil, nil, v.title, container.NewHBox(v.action, v.problem, v.refresh))
	filterRow := container.NewBorder(nil, nil, filterWrap, nil, v.count)
	return container.NewVBox(titleRow, filterRow)
}
