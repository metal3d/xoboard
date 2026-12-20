//go:build !android && !ios && !mobile

package widgets

import (
	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"

	"github.com/metal3d/xoboard/internal/xo"
)

func (v *ResourceList) platformContent() fyne.CanvasObject {
	return container.NewStack(v.table, v.emptyBox)
}

func (v *ResourceList) platformSetVisible([]xo.Row) {}

func (v *ResourceList) platformSetSelected(string) {}

func (v *ResourceList) platformClearSelection() {}

func (v *ResourceList) platformSelectByName(name string) bool {
	return v.table.SelectByName(name)
}

func (v *ResourceList) platformSelectByID(id string) bool {
	return v.table.SelectByID(id)
}

func (v *ResourceList) platformScrollToTop() {
	v.table.ScrollToTop()
}
