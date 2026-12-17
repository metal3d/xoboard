package ui

import (
	"context"
	"fmt"
	"slices"
	"sort"
	"strings"
	"sync"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/layout"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"

	"github.com/metal3d/xoboard/internal/ui/widgets"
	"github.com/metal3d/xoboard/internal/xo"
)

func (b *createVMBuilder) loadTemplateDevices(seq int, template xo.VM, poolID string) {
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	interfaces, disks := b.fetchTemplateDevices(ctx, template, poolID)
	fyne.Do(func() {
		if b.app.quitting || seq != b.templateSeq || b.template == nil || b.template.ID != template.ID {
			return
		}
		b.buildBody(template, interfaces, disks)
		select {
		case b.devicesLoaded <- struct{}{}:
		default:
		}
	})
}

func (b *createVMBuilder) fetchTemplateDevices(ctx context.Context, template xo.VM, poolID string) ([]vmInterfaceDefault, []vmDiskDefault) {
	poolNets := b.app.poolNetworks(poolID)
	netByID := make(map[string]bool, len(poolNets))
	for _, network := range poolNets {
		netByID[network.ID] = true
	}
	defaultNets := b.app.defaultPoolNetworks(poolID)
	defaultNetID := ""
	if len(defaultNets) > 0 {
		defaultNetID = defaultNets[0].ID
	} else if len(poolNets) > 0 {
		defaultNetID = poolNets[0].ID
	}

	srs := b.app.poolSRs(poolID)
	srByID := make(map[string]bool, len(srs))
	for _, sr := range srs {
		srByID[sr.ID] = true
	}
	defaultSR := ""
	if pool, ok := b.app.inv.Pool(poolID); ok {
		defaultSR = pool.DefaultSR
	}
	if !srByID[defaultSR] && len(srs) > 0 {
		defaultSR = srs[0].ID
	}

	var interfaces []vmInterfaceDefault
	if len(template.VIFs) > 0 {
		vifs := make([]xo.VIF, len(template.VIFs))
		errs := make([]error, len(template.VIFs))
		var wg sync.WaitGroup
		for index, id := range template.VIFs {
			index, id := index, id
			wg.Add(1)
			go func() {
				defer wg.Done()
				vifs[index], errs[index] = b.client.VIF(ctx, id)
			}()
		}
		wg.Wait()
		loaded := make([]xo.VIF, 0, len(vifs))
		for index, vif := range vifs {
			if errs[index] == nil {
				loaded = append(loaded, vif)
			}
		}
		sort.SliceStable(loaded, func(i, j int) bool { return loaded[i].Device < loaded[j].Device })
		for _, vif := range loaded {
			networkID := vif.Network
			if !netByID[networkID] {
				networkID = defaultNetID
			}
			if networkID != "" {
				interfaces = append(interfaces, vmInterfaceDefault{network: networkID})
			}
		}
	}
	if len(interfaces) == 0 {
		for _, network := range defaultNets {
			interfaces = append(interfaces, vmInterfaceDefault{network: network.ID})
		}
		if len(interfaces) == 0 && defaultNetID != "" {
			interfaces = append(interfaces, vmInterfaceDefault{network: defaultNetID})
		}
	}

	var disks []vmDiskDefault
	if len(template.VBDs) > 0 {
		vbds := make([]xo.VBD, len(template.VBDs))
		errs := make([]error, len(template.VBDs))
		var wg sync.WaitGroup
		for index, id := range template.VBDs {
			index, id := index, id
			wg.Add(1)
			go func() {
				defer wg.Done()
				vbds[index], errs[index] = b.client.VBD(ctx, id)
			}()
		}
		wg.Wait()
		for index, vbd := range vbds {
			if errs[index] != nil || vbd.IsCDDrive || vbd.VDI == "" {
				continue
			}
			vdi, err := b.client.VDI(ctx, vbd.VDI)
			if err != nil {
				continue
			}
			srID := vdi.SR
			if !srByID[srID] {
				srID = defaultSR
			}
			size := vdi.Size
			if size <= 0 {
				size = vdi.VirtualSize
			}
			disks = append(disks, vmDiskDefault{
				existing:    true,
				vdiID:       vdi.ID,
				position:    vbd.Position,
				srID:        srID,
				name:        vdi.Name,
				description: vdi.Description,
				sizeBytes:   size,
			})
		}
		sort.SliceStable(disks, func(i, j int) bool { return disks[i].position < disks[j].position })
	}
	if len(disks) == 0 && len(template.TemplateInfo.Disks) > 0 {
		for index, disk := range template.TemplateInfo.Disks {
			nameBase := strings.TrimSpace(template.Name)
			if nameBase == "" {
				nameBase = "disk"
			}
			disks = append(disks, vmDiskDefault{
				srID:        defaultSR,
				name:        fmt.Sprintf("%s_disk%d", nameBase, index+1),
				description: tr("Created by XO"),
				sizeBytes:   disk.Size,
			})
		}
	}
	return interfaces, disks
}

func (b *createVMBuilder) preparePoolChoices() {
	if b.pool == nil {
		return
	}
	srs := b.app.poolSRs(b.pool.ID)
	b.srLabels, b.srByLabel = srChoices(srs)
	b.srLabelByID = make(map[string]string, len(b.srByLabel))
	for label, sr := range b.srByLabel {
		b.srLabelByID[sr.ID] = label
	}
	b.defaultSRID = b.pool.DefaultSR
	if _, ok := b.srLabelByID[b.defaultSRID]; !ok {
		if len(b.srLabels) > 0 {
			b.defaultSRID = b.srByLabel[b.srLabels[0]].ID
		} else {
			b.defaultSRID = ""
		}
	}

	networks := b.app.poolNetworks(b.pool.ID)
	b.networkLabels, b.networkByLabel = networkChoices(networks)
	b.networkLabelByID = make(map[string]string, len(b.networkByLabel))
	for label, network := range b.networkByLabel {
		b.networkLabelByID[network.ID] = label
	}
	b.defaultNetworkID = ""
	for _, network := range b.app.defaultPoolNetworks(b.pool.ID) {
		if _, ok := b.networkLabelByID[network.ID]; ok {
			b.defaultNetworkID = network.ID
			break
		}
	}
	if b.defaultNetworkID == "" && len(b.networkLabels) > 0 {
		b.defaultNetworkID = b.networkByLabel[b.networkLabels[0]].ID
	}
}

func (b *createVMBuilder) defaultInterfaces() []vmInterfaceDefault {
	if b.pool == nil {
		return nil
	}
	defaults := b.app.defaultPoolNetworks(b.pool.ID)
	out := make([]vmInterfaceDefault, 0, len(defaults))
	for _, network := range defaults {
		out = append(out, vmInterfaceDefault{network: network.ID})
	}
	if len(out) == 0 && b.defaultNetworkID != "" {
		out = append(out, vmInterfaceDefault{network: b.defaultNetworkID})
	}
	return out
}

func (b *createVMBuilder) templateInfoDisks(template xo.VM) []vmDiskDefault {
	if len(template.TemplateInfo.Disks) == 0 {
		return nil
	}
	nameBase := strings.TrimSpace(template.Name)
	if nameBase == "" {
		nameBase = "disk"
	}
	out := make([]vmDiskDefault, 0, len(template.TemplateInfo.Disks))
	for index, disk := range template.TemplateInfo.Disks {
		out = append(out, vmDiskDefault{
			srID:        b.defaultSRID,
			name:        fmt.Sprintf("%s_disk%d", nameBase, index+1),
			description: tr("Created by XO"),
			sizeBytes:   disk.Size,
		})
	}
	return out
}

func (b *createVMBuilder) buildInterfacesCard() fyne.CanvasObject {
	b.interfaceBox = container.NewVBox()
	add := widget.NewButtonWithIcon(tr("Add interface"), theme.ContentAddIcon(), func() {
		b.interfaceRows = append(b.interfaceRows, &vmInterfaceRow{network: b.defaultNetworkID})
		b.rebuildInterfaceRows()
		b.updateSummary()
	})
	b.rebuildInterfaceRows()
	return widgets.Card(container.NewVBox(
		widgets.SectionTitle(tr("Interfaces")),
		b.interfaceBox,
		add,
	))
}

func (b *createVMBuilder) rebuildInterfaceRows() {
	if b.interfaceBox == nil {
		return
	}
	objects := make([]fyne.CanvasObject, 0, len(b.interfaceRows)*2)
	for index, row := range b.interfaceRows {
		row := row
		macEntry := widget.NewEntry()
		macEntry.SetPlaceHolder(tr("Auto-generated if empty"))
		macEntry.SetText(row.mac)
		macEntry.OnChanged = func(text string) { row.mac = text; b.updateSummary() }
		row.macEntry = macEntry

		networkSelect := widgets.NewCompletionSelect(b.networkLabels, func(label string) {
			row.network = b.networkByLabel[label].ID
			b.updateSummary()
		})
		networkSelect.SetPlaceHolder(tr("Search a network…"))
		if label := b.networkLabelByID[row.network]; label != "" {
			networkSelect.SetSelected(label)
		}
		row.networkSelect = networkSelect

		remove := widget.NewButtonWithIcon("", theme.DeleteIcon(), func() {
			b.removeInterfaceRow(row)
		})
		remove.Importance = widget.LowImportance
		header := container.NewHBox(
			widget.NewLabelWithStyle(trf("Interface %d", index+1), fyne.TextAlignLeading, fyne.TextStyle{Bold: true}),
			layout.NewSpacer(),
			remove,
		)
		form := widget.NewForm(
			widget.NewFormItem(tr("MAC"), row.macEntry),
			widget.NewFormItem(tr("Network"), row.networkSelect.Widget()),
		)
		row.object = container.NewVBox(header, form)
		if index > 0 {
			objects = append(objects, widgets.Hairline())
		}
		objects = append(objects, row.object)
	}
	if len(objects) == 0 {
		objects = append(objects, mutedLabel(tr("No network interface.")))
	}
	b.interfaceBox.Objects = objects
	b.interfaceBox.Refresh()
	b.refreshRoot()
}

func (b *createVMBuilder) removeInterfaceRow(target *vmInterfaceRow) {
	for index, row := range b.interfaceRows {
		if row == target {
			b.interfaceRows = append(b.interfaceRows[:index], b.interfaceRows[index+1:]...)
			break
		}
	}
	b.rebuildInterfaceRows()
	b.updateSummary()
}

func (b *createVMBuilder) buildDisksCard() fyne.CanvasObject {
	b.diskBox = container.NewVBox()
	add := widget.NewButtonWithIcon(tr("Add disk"), theme.ContentAddIcon(), func() {
		nameBase := strings.TrimSpace(b.nameEntry.Text)
		if nameBase == "" {
			nameBase = "disk"
		}
		b.diskRows = append(b.diskRows, &vmDiskRow{
			srID:        b.defaultSRID,
			name:        fmt.Sprintf("%s_disk%d", nameBase, len(b.diskRows)+1),
			description: tr("Created by XO"),
			size:        "10",
		})
		b.rebuildDiskRows()
		b.updateSummary()
	})
	b.fastClone = widget.NewCheck(tr("Fast clone"), func(bool) { b.updateSummary() })
	b.fastClone.SetChecked(b.diskTemplate)
	if !b.diskTemplate {
		b.fastClone.Disable()
	}
	b.rebuildDiskRows()
	return widgets.Card(container.NewVBox(
		widgets.SectionTitle(tr("Disks")),
		b.diskBox,
		add,
		b.fastClone,
	))
}

func (b *createVMBuilder) rebuildDiskRows() {
	if b.diskBox == nil {
		return
	}
	objects := make([]fyne.CanvasObject, 0, len(b.diskRows)*2)
	for index, row := range b.diskRows {
		row := row
		srSelect := widgets.NewCompletionSelect(b.srLabels, func(label string) {
			row.srID = b.srByLabel[label].ID
			b.updateSummary()
		})
		srSelect.SetPlaceHolder(tr("Search a storage repository…"))
		if label := b.srLabelByID[row.srID]; label != "" {
			srSelect.SetSelected(label)
		}
		row.srSelect = srSelect

		nameEntry := widget.NewEntry()
		nameEntry.SetText(row.name)
		nameEntry.OnChanged = func(text string) { row.name = text; b.updateSummary() }
		row.nameEntry = nameEntry

		descriptionEntry := widget.NewEntry()
		descriptionEntry.SetText(row.description)
		descriptionEntry.OnChanged = func(text string) { row.description = text; b.updateSummary() }
		row.descriptionEntry = descriptionEntry

		sizeEntry := widget.NewEntry()
		sizeEntry.SetText(row.size)
		sizeEntry.OnChanged = func(text string) { row.size = text; b.updateSummary() }
		row.sizeEntry = sizeEntry

		remove := widget.NewButtonWithIcon("", theme.DeleteIcon(), func() {
			b.removeDiskRow(row)
		})
		remove.Importance = widget.LowImportance
		header := container.NewHBox(
			widget.NewLabelWithStyle(trf("Disk %d", index+1), fyne.TextAlignLeading, fyne.TextStyle{Bold: true}),
			layout.NewSpacer(),
			remove,
		)
		form := widget.NewForm(
			widget.NewFormItem(tr("SR"), row.srSelect.Widget()),
			widget.NewFormItem(tr("Name"), row.nameEntry),
			widget.NewFormItem(trSafe("Description"), row.descriptionEntry),
			widget.NewFormItem(tr("Size"), withUnit(row.sizeEntry, "GiB")),
		)
		row.object = container.NewVBox(header, form)
		if index > 0 {
			objects = append(objects, widgets.Hairline())
		}
		objects = append(objects, row.object)
	}
	if len(objects) == 0 {
		objects = append(objects, mutedLabel(tr("No disk.")))
	}
	b.diskBox.Objects = objects
	b.diskBox.Refresh()
	b.refreshRoot()
}

func (b *createVMBuilder) removeDiskRow(target *vmDiskRow) {
	for index, row := range b.diskRows {
		if row == target {
			b.diskRows = append(b.diskRows[:index], b.diskRows[index+1:]...)
			break
		}
	}
	b.rebuildDiskRows()
	b.updateSummary()
}

func (a *App) poolChoices() ([]string, map[string]xo.Pool) {
	pools := slices.Clone(a.inv.Pools)
	slices.SortStableFunc(pools, func(a, b xo.Pool) int {
		return strings.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name))
	})
	labels := make([]string, 0, len(pools))
	byLabel := make(map[string]xo.Pool, len(pools))
	used := make(map[string]bool, len(pools))
	for _, pool := range pools {
		label := uniqueChoiceLabel(pool.Name, pool.ID, used)
		labels = append(labels, label)
		byLabel[label] = pool
	}
	return labels, byLabel
}

func (a *App) poolNetworks(poolID string) []xo.Network {
	out := make([]xo.Network, 0)
	for _, network := range a.inv.Networks {
		if network.Pool == poolID {
			out = append(out, network)
		}
	}
	slices.SortStableFunc(out, func(a, b xo.Network) int {
		return strings.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name))
	})
	return out
}

func (a *App) defaultPoolNetworks(poolID string) []xo.Network {
	networks := a.poolNetworks(poolID)
	automatic := make([]xo.Network, 0, len(networks))
	for _, network := range networks {
		if network.Automatic {
			automatic = append(automatic, network)
		}
	}
	if len(automatic) > 0 {
		return automatic
	}
	if len(networks) > 0 {
		return networks[:1]
	}
	return nil
}

func (a *App) poolSRs(poolID string) []xo.SR {
	out := make([]xo.SR, 0)
	for _, sr := range a.inv.SRs {
		if sr.Pool != poolID || sr.Size <= 0 || sr.InMaintenanceMode || isISOSR(sr) {
			continue
		}
		out = append(out, sr)
	}
	slices.SortStableFunc(out, func(a, b xo.SR) int {
		return strings.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name))
	})
	return out
}

func (a *App) poolHosts(poolID string) []xo.Host {
	out := make([]xo.Host, 0)
	for _, host := range a.inv.Hosts {
		if host.Pool == poolID {
			out = append(out, host)
		}
	}
	slices.SortStableFunc(out, func(a, b xo.Host) int {
		return strings.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name))
	})
	return out
}

func isISOSR(sr xo.SR) bool {
	return strings.EqualFold(sr.ContentType, "iso") || strings.EqualFold(sr.SRType, "iso")
}

func srChoices(srs []xo.SR) ([]string, map[string]xo.SR) {
	labels := make([]string, 0, len(srs))
	byLabel := make(map[string]xo.SR, len(srs))
	used := make(map[string]bool, len(srs))
	for _, sr := range srs {
		base := sr.Name
		if sr.Size > 0 {
			free := max(sr.Size-sr.PhysicalUsage, 0)
			base += " · " + trf("%s free", xo.FormatBytes(free))
		}
		label := uniqueChoiceLabel(base, sr.ID, used)
		labels = append(labels, label)
		byLabel[label] = sr
	}
	slices.Sort(labels)
	return labels, byLabel
}

func networkChoices(networks []xo.Network) ([]string, map[string]xo.Network) {
	labels := make([]string, 0, len(networks))
	byLabel := make(map[string]xo.Network, len(networks))
	used := make(map[string]bool, len(networks))
	for _, network := range networks {
		label := uniqueChoiceLabel(network.Name, network.ID, used)
		labels = append(labels, label)
		byLabel[label] = network
	}
	return labels, byLabel
}

func (b *createVMBuilder) hostChoices() ([]string, map[string]xo.Host) {
	if b.pool == nil {
		return nil, map[string]xo.Host{}
	}
	hosts := b.app.poolHosts(b.pool.ID)
	labels := make([]string, 0, len(hosts))
	byLabel := make(map[string]xo.Host, len(hosts))
	used := make(map[string]bool, len(hosts))
	for _, host := range hosts {
		label := uniqueChoiceLabel(host.Name, host.ID, used)
		labels = append(labels, label)
		byLabel[label] = host
	}
	slices.Sort(labels)
	return labels, byLabel
}
