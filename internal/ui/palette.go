package ui

import (
	"slices"
	"strings"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/layout"
	"fyne.io/fyne/v2/widget"

	"github.com/metal3d/xoboard/internal/ui/widgets"
	"github.com/metal3d/xoboard/internal/xo"
)

type paletteItem struct {
	kind  string
	label string
	name  string
	pool  string
	id    string
}

// showPalette opens the quick jump dialog (Ctrl K).
func (a *App) showPalette() {
	if a.win == nil {
		return
	}
	if a.inv == nil {
		a.status.SetMessage(tr("Connect to Xen Orchestra to search objects."), xo.ToneWarn)
		return
	}

	items := a.paletteItems()
	visible := items

	search := widget.NewEntry()
	search.SetPlaceHolder(tr("Jump to a VM, host, pool, storage repository or network…"))

	var d *dialog.CustomDialog
	list := widget.NewList(
		func() int { return len(visible) },
		func() fyne.CanvasObject {
			kind := mutedLabel("")
			kind.Alignment = fyne.TextAlignLeading
			name := widget.NewLabel("")
			name.TextStyle = fyne.TextStyle{Bold: true}
			name.Truncation = fyne.TextTruncateEllipsis
			pool := mutedLabel("")
			pool.Alignment = fyne.TextAlignTrailing
			return container.NewHBox(
				container.New(layout.NewGridWrapLayout(fyne.NewSize(80, 24)), kind),
				container.New(layout.NewGridWrapLayout(fyne.NewSize(340, 24)), name),
				layout.NewSpacer(),
				container.New(layout.NewGridWrapLayout(fyne.NewSize(160, 24)), pool),
			)
		},
		func(id widget.ListItemID, object fyne.CanvasObject) {
			if id < 0 || id >= len(visible) {
				return
			}
			item := visible[id]
			row := object.(*fyne.Container)
			kind := row.Objects[0].(*fyne.Container).Objects[0].(*widget.Label)
			name := row.Objects[1].(*fyne.Container).Objects[0].(*widget.Label)
			pool := row.Objects[3].(*fyne.Container).Objects[0].(*widget.Label)
			kind.SetText(tr(item.label))
			name.SetText(item.name)
			pool.SetText(item.pool)
			kind.Refresh()
			name.Refresh()
			pool.Refresh()
		},
	)
	list.HideSeparators = true
	list.OnSelected = func(id widget.ListItemID) {
		if id < 0 || id >= len(visible) {
			return
		}
		item := visible[id]
		if d != nil {
			d.Hide()
		}
		a.openObjectByID(item.kind, item.id)
	}

	search.OnChanged = func(text string) {
		if strings.TrimSpace(text) == "" {
			visible = items
		} else {
			visible = make([]paletteItem, 0, len(items))
			for _, item := range items {
				haystack := item.name + " " + item.pool + " " + tr(item.label)
				if widgets.MatchesSearch(haystack, text) {
					visible = append(visible, item)
				}
			}
		}
		list.Refresh()
	}

	listWrap := container.New(layout.NewCustomPaddedLayout(0, 0, 0, 18), list)
	content := container.NewBorder(
		container.New(layout.NewCustomPaddedLayout(0, 8, 0, 0), search),
		nil, nil, nil,
		listWrap,
	)
	d = dialog.NewCustom(tr("Quick jump"), tr("Close"), content, a.win)
	resizeDesktopDialog(d, 720, 520)
	d.Show()
	a.win.Canvas().Focus(search)
}

func (a *App) paletteItems() []paletteItem {
	items := make([]paletteItem, 0, len(a.inv.VMs)+len(a.inv.Hosts)+len(a.inv.Pools)+len(a.inv.SRs)+len(a.inv.Networks))
	for _, vm := range a.inv.VMs {
		items = append(items, paletteItem{
			kind: "vms", label: "VM", name: vm.Name, pool: a.inv.PoolName(vm.Pool), id: vm.ID,
		})
	}
	for _, host := range a.inv.Hosts {
		items = append(items, paletteItem{
			kind: "hosts", label: "Host", name: host.Name, pool: a.inv.PoolName(host.Pool), id: host.ID,
		})
	}
	for _, pool := range a.inv.Pools {
		items = append(items, paletteItem{
			kind: "pools", label: "Pool", name: pool.Name, id: pool.ID,
		})
	}
	for _, sr := range a.inv.SRs {
		items = append(items, paletteItem{
			kind: "srs", label: "Storage", name: sr.Name, pool: a.inv.PoolName(sr.Pool), id: sr.ID,
		})
	}
	for _, network := range a.inv.Networks {
		items = append(items, paletteItem{
			kind: "networks", label: "Network", name: network.Name, pool: a.inv.PoolName(network.Pool), id: network.ID,
		})
	}
	slices.SortStableFunc(items, func(a, b paletteItem) int {
		return strings.Compare(strings.ToLower(a.name), strings.ToLower(b.name))
	})
	return items
}
