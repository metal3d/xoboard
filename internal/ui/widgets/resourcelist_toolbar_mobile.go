//go:build android || ios || mobile

package widgets

import (
	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
)

func buildResourceListToolbar(v *ResourceList) fyne.CanvasObject {
	v.title.Truncation = fyne.TextTruncateEllipsis
	titleRow := container.NewBorder(nil, nil, nil, container.NewHBox(v.action, v.refresh), v.title)
	filterRow := v.filter.Widget()
	countRow := container.NewBorder(nil, nil, nil, v.problem, v.count)
	return container.NewVBox(titleRow, filterRow, countRow)
}
