//go:build android || ios || mobile

package widgets

import (
	"strings"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/widget"

	"github.com/metal3d/xoboard/internal/xo"
)

func (v *ResourceList) platformContent() fyne.CanvasObject {
	v.mobileList = widget.NewList(
		func() int { return len(v.mobileRows) },
		func() fyne.CanvasObject { return newMobileResourceRow() },
		func(id widget.ListItemID, obj fyne.CanvasObject) {
			row, ok := obj.(*mobileResourceRow)
			if !ok {
				return
			}
			if id < 0 || id >= len(v.mobileRows) {
				row.SetData("", "", "", xo.ToneNeutral, false, nil)
				return
			}
			item := v.mobileRows[id]
			title, state, detail := v.mobileRowParts(item)
			selected := v.mobileSelected != "" && item.ID == v.mobileSelected
			row.SetData(title, state, detail, item.Tone, selected, func() {
				v.mobileSelected = item.ID
				if v.onOpen != nil {
					v.onOpen(item)
				}
				v.mobileList.Refresh()
			})
		},
	)
	return container.NewStack(v.mobileList, v.emptyBox)
}

func (v *ResourceList) platformSetVisible(rows []xo.Row) {
	v.mobileRows = rows
	if v.mobileList != nil {
		v.mobileList.Refresh()
	}
}

func (v *ResourceList) platformSetSelected(id string) {
	v.mobileSelected = id
	if v.mobileList != nil {
		v.mobileList.Refresh()
	}
}

func (v *ResourceList) platformClearSelection() {
	v.platformSetSelected("")
}

func (v *ResourceList) platformSelectByName(name string) bool {
	for _, row := range v.mobileRows {
		if row.Name == name {
			v.mobileSelected = row.ID
			if v.onOpen != nil {
				v.onOpen(row)
			}
			v.mobileList.Refresh()
			return true
		}
	}
	return false
}

func (v *ResourceList) platformSelectByID(id string) bool {
	for _, row := range v.mobileRows {
		if row.ID == id {
			v.mobileSelected = id
			if v.onOpen != nil {
				v.onOpen(row)
			}
			v.mobileList.Refresh()
			return true
		}
	}
	return false
}

func (v *ResourceList) platformScrollToTop() {
	if v.mobileList != nil {
		v.mobileList.ScrollToTop()
	}
}

func (v *ResourceList) mobileRowParts(row xo.Row) (title, state, detail string) {
	title = row.Name
	var fields []string
	for i, cell := range row.Cells {
		text := strings.TrimSpace(cell.Text)
		if text == "" {
			continue
		}
		if i == 0 {
			if title == "" {
				title = text
			}
			continue
		}
		if state == "" && cell.Dot {
			state = text
			continue
		}
		column := ""
		if i < len(v.columns) {
			column = v.columns[i].Title
		}
		if column != "" {
			fields = append(fields, column+" "+text)
		} else {
			fields = append(fields, text)
		}
	}
	return title, state, strings.Join(fields, " · ")
}
