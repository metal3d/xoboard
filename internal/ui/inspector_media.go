package ui

import (
	"context"
	"fmt"
	"maps"
	"slices"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/layout"
	"fyne.io/fyne/v2/widget"
	"github.com/metal3d/xoboard/internal/ui/widgets"
	"github.com/metal3d/xoboard/internal/xo"
)

// This file loads and renders VM disks and network interfaces. Both are lazy:
// the request is only made when their tab is opened.

func (i *inspector) loadDisks() {
	if i.disksTab == nil || i.client == nil || i.vm == nil {
		return
	}
	seq := i.seq
	client := i.client
	vmID := i.vm.ID
	i.disksTab.Content = container.NewCenter(widget.NewLabel(tr("Loading disks…")))
	i.tabs.Refresh()
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		disks, err := client.VMDisks(ctx, vmID)
		fyne.Do(func() {
			if i.seq != seq || i.disksTab == nil {
				return
			}
			if err != nil {
				i.disksTab.Content = container.NewCenter(mutedLabel(trf("Failed to load disks: %s", xo.FriendlyError(err))))
				i.tabs.Refresh()
				return
			}
			i.disksTab.Content = i.disksContent(disks)
			i.tabs.Refresh()
		})
	}()
}

func (i *inspector) disksContent(disks []xo.VDI) fyne.CanvasObject {
	if len(disks) == 0 {
		return container.NewCenter(mutedLabel(tr("No virtual disk attached.")))
	}
	var total float64
	rows := make([]fyne.CanvasObject, 0, len(disks)*2)
	for _, disk := range disks {
		total += disk.VirtualSize
		name := widget.NewLabel(disk.Name)
		name.TextStyle = fyne.TextStyle{Bold: true}
		name.Wrapping = fyne.TextWrapWord
		sr := disk.SR
		if i.inv != nil {
			if srName := i.inv.SRName(disk.SR); srName != "" {
				sr = srName
			}
		}
		meta := fmt.Sprintf("%s · %s · %s", disk.Type, sr, xo.FormatBytes(disk.VirtualSize))
		if disk.ReadOnly {
			meta += " · " + tr("read-only")
		}
		if disk.Missing {
			meta += " · " + tr("missing")
		}
		metaLabel := mutedLabel(meta)
		metaLabel.Wrapping = fyne.TextWrapWord
		rows = append(rows,
			container.NewVBox(name, metaLabel),
			widgets.Hairline(),
		)
	}
	header := trf("%d disks · %s total", len(disks), xo.FormatBytes(total))
	return widgets.NewWheelScroll(container.NewVScroll(container.New(layout.NewCustomPaddedLayout(8, 14, 14, 14),
		container.NewVBox(
			widget.NewLabelWithStyle(header, fyne.TextAlignLeading, fyne.TextStyle{Bold: true}),
			container.New(layout.NewCustomPaddedVBoxLayout(8), rows...),
		)))).Widget()
}

func (i *inspector) loadVIFs() {
	if i.networkTab == nil || i.client == nil || i.vm == nil {
		return
	}
	seq := i.seq
	client := i.client
	ids := slices.Clone(i.vm.VIFs)
	i.networkTab.Content = container.NewCenter(widget.NewLabel(tr("Loading interfaces…")))
	i.tabs.Refresh()
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		vifs := make([]xo.VIF, 0, len(ids))
		var firstErr error
		for _, id := range ids {
			vif, err := client.VIF(ctx, id)
			if err != nil {
				if firstErr == nil {
					firstErr = err
				}
				continue
			}
			vifs = append(vifs, vif)
		}
		fyne.Do(func() {
			if i.seq != seq || i.networkTab == nil {
				return
			}
			if firstErr != nil && len(vifs) == 0 {
				i.networkTab.Content = container.NewCenter(mutedLabel(trf("Failed to load interfaces: %s", xo.FriendlyError(firstErr))))
				i.tabs.Refresh()
				return
			}
			i.networkTab.Content = i.networkContent(vifs)
			i.tabs.Refresh()
		})
	}()
}

func (i *inspector) networkContent(vifs []xo.VIF) fyne.CanvasObject {
	var rows []fyne.CanvasObject
	if i.vm != nil && len(i.vm.Addresses) > 0 {
		keys := slices.Sorted(maps.Keys(i.vm.Addresses))
		addressPairs := make([][2]string, 0, len(keys))
		for _, key := range keys {
			addressPairs = append(addressPairs, [2]string{key, i.vm.Addresses[key]})
		}
		rows = append(rows, sectionBlock(tr("Guest addresses"), detailRows(addressPairs)))
	}
	if len(vifs) == 0 {
		rows = append(rows, mutedLabel(tr("No virtual interface reported.")))
	}
	for _, vif := range vifs {
		network := vif.Network
		if i.inv != nil {
			if name := i.inv.NetworkName(vif.Network); name != "" {
				network = name
			}
		}
		attached := tr("detached")
		if vif.CurrentlyAttached {
			attached = tr("attached")
		}
		rows = append(rows, widgets.Card(container.NewVBox(
			widget.NewLabelWithStyle(trf("Interface %s", vif.Device), fyne.TextAlignLeading, fyne.TextStyle{Bold: true}),
			detailRows(pairs(
				[2]string{"MAC", vif.MAC},
				[2]string{"Network", network},
				[2]string{"MTU", xo.FormatVCPUs(vif.MTU)},
				[2]string{"State", attached},
			)),
		)))
	}
	return widgets.NewWheelScroll(container.NewVScroll(container.New(layout.NewCustomPaddedLayout(8, 14, 14, 14),
		container.New(layout.NewCustomPaddedVBoxLayout(12), rows...)))).Widget()
}
