package ui

import (
	"fmt"
	"maps"
	"slices"
	"strings"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/layout"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"
	"github.com/metal3d/xoboard/internal/ui/widgets"
	"github.com/metal3d/xoboard/internal/xo"
)

// This file renders the inspector cards: state, resources, placement, addresses,
// resident VMs and the small shared helpers used by configuration views.

func (i *inspector) overviewContent() fyne.CanvasObject {
	sections := make([]fyne.CanvasObject, 0, 5)
	switch i.kind {
	case "vms":
		sections = append(sections, i.stateCard())
		sections = append(sections, i.usageCard())
		sections = append(sections, i.vmResourcesCard())
		sections = append(sections, i.placementCard())
		if i.vm != nil && len(i.vm.Addresses) > 0 {
			sections = append(sections, i.addressesCard())
		}
	case "hosts":
		sections = append(sections, i.hostStateCard())
		sections = append(sections, i.usageCard())
		sections = append(sections, i.hostHardwareCard())
		sections = append(sections, i.hostPlacementCard())
		sections = append(sections, i.hostVMsCard())
	case "pools":
		sections = append(sections, i.poolStateCard())
		sections = append(sections, i.poolResourcesCard())
		sections = append(sections, i.descriptionCard())
	case "srs":
		sections = append(sections, i.srUsageCard())
		sections = append(sections, i.srDetailsCard())
		sections = append(sections, i.descriptionCard())
	case "networks":
		sections = append(sections, i.networkStateCard())
		sections = append(sections, i.networkDetailsCard())
		sections = append(sections, i.descriptionCard())
	case "tasks":
		sections = append(sections, i.taskStateCard())
		sections = append(sections, i.taskDetailsCard())
		sections = append(sections, i.taskMessagesCard())
	default:
		sections = append(sections, widgets.Card(container.NewVBox(
			widget.NewLabel(tr("Overview")),
			mutedLabel(tr("No summary is available for this object.")),
		)))
	}
	return container.New(layout.NewCustomPaddedVBoxLayout(12), sections...)
}

func (i *inspector) stateCard() fyne.CanvasObject {
	state := tr("unknown")
	tone := xo.ToneNeutral
	if i.vm != nil {
		state = trSafe(i.vm.PowerState)
		tone = xo.PowerTone(i.vm.PowerState)
	}
	title := widget.NewLabel(state)
	title.TextStyle = fyne.TextStyle{Bold: true}
	title.SizeName = theme.SizeNameSubHeadingText
	head := container.NewHBox(statusDot(tone), title, layout.NewSpacer())
	body := container.NewVBox(head)
	if i.vm != nil && len(i.vm.Tags) > 0 {
		tags := mutedLabel(xo.CompactList(i.vm.Tags))
		tags.Wrapping = fyne.TextWrapWord
		body.Add(tags)
	}
	if i.vm != nil && i.vm.Description != "" {
		description := widget.NewLabel(i.vm.Description)
		description.Wrapping = fyne.TextWrapWord
		body.Add(description)
	}
	if i.vm != nil && hasOperations(i.vm.CurrentOperations) {
		operation := mutedLabel(trf("operation in progress: %s", mapKeys(i.vm.CurrentOperations)))
		operation.Wrapping = fyne.TextWrapWord
		body.Add(container.NewHBox(statusDot(xo.ToneInfo), operation))
	}
	return widgets.Card(body)
}

func (i *inspector) hostStateCard() fyne.CanvasObject {
	state := tr("unknown")
	if i.host != nil {
		state = trSafe(i.host.PowerState)
	}
	title := widget.NewLabel(state)
	title.TextStyle = fyne.TextStyle{Bold: true}
	title.SizeName = theme.SizeNameSubHeadingText
	head := container.NewHBox(statusDot(xo.HostTone(*i.host)), title, layout.NewSpacer())
	if i.host != nil {
		if i.host.Enabled {
			head.Add(mutedLabel(tr("enabled")))
		} else {
			head.Add(widget.NewLabelWithStyle(tr("disabled"), fyne.TextAlignLeading, fyne.TextStyle{Bold: true}))
		}
	}
	body := container.NewVBox(head)
	if i.host != nil && i.host.Description != "" {
		description := widget.NewLabel(i.host.Description)
		description.Wrapping = fyne.TextWrapWord
		body.Add(description)
	}
	return widgets.Card(body)
}

func (i *inspector) poolStateCard() fyne.CanvasObject {
	name := i.row.Name
	if i.pool != nil {
		name = i.pool.Name
	}
	title := widget.NewLabel(name)
	title.TextStyle = fyne.TextStyle{Bold: true}
	title.SizeName = theme.SizeNameSubHeadingText
	title.Truncation = fyne.TextTruncateEllipsis
	head := container.NewBorder(nil, nil, container.NewCenter(statusDot(xo.ToneOK)), nil, title)
	rows := []fyne.CanvasObject{head}
	if i.pool != nil && i.pool.HAEnabled {
		rows = append(rows, mutedLabel(tr("high availability enabled")))
	}
	rows = append(rows, i.descriptionLabel())
	return widgets.Card(container.NewVBox(rows...))
}

func (i *inspector) srUsageCard() fyne.CanvasObject {
	if i.sr == nil {
		return i.emptyCard()
	}
	used := i.sr.PhysicalUsage
	if used <= 0 {
		used = i.sr.Usage
	}
	pct := xo.UsagePercent(used, i.sr.Size)
	meter := widgets.NewMeter(pct / 100)
	meter.Color = ToneColor(xo.UsageTone(pct))
	value := xo.FormatPercent(pct)
	if i.sr.Size <= 0 {
		value = "—"
	}
	head := container.NewHBox(
		widget.NewLabelWithStyle(tr("Used storage"), fyne.TextAlignLeading, fyne.TextStyle{Bold: true}),
		layout.NewSpacer(),
		widget.NewLabelWithStyle(value, fyne.TextAlignTrailing, fyne.TextStyle{Bold: true}),
	)
	detail := mutedLabel(trf("%s of %s", xo.FormatBytes(used), xo.FormatBytes(i.sr.Size)))
	return widgets.Card(container.NewVBox(head, meter, detail))
}

func (i *inspector) networkStateCard() fyne.CanvasObject {
	name := i.row.Name
	if i.network != nil {
		name = i.network.Name
	}
	title := widget.NewLabel(name)
	title.TextStyle = fyne.TextStyle{Bold: true}
	title.SizeName = theme.SizeNameSubHeadingText
	title.Truncation = fyne.TextTruncateEllipsis
	kind := tr("private network")
	if i.network != nil {
		switch {
		case i.network.IsBonded:
			kind = tr("bonded network")
		case i.network.Automatic:
			kind = tr("automatic network")
		}
	}
	return widgets.Card(container.NewVBox(
		container.NewBorder(nil, nil, container.NewCenter(statusDot(xo.ToneInfo)), nil, title),
		mutedLabel(kind),
		i.descriptionLabel(),
	))
}

func (i *inspector) taskStateCard() fyne.CanvasObject {
	if i.task == nil {
		return i.emptyCard()
	}
	title := widget.NewLabel(xo.TaskTitle(*i.task))
	title.TextStyle = fyne.TextStyle{Bold: true}
	title.SizeName = theme.SizeNameSubHeadingText
	title.Truncation = fyne.TextTruncateEllipsis
	head := container.NewBorder(nil, nil,
		statusDot(xo.TaskTone(i.task.Status)),
		mutedLabel(trSafe(i.task.Status)),
		title,
	)
	body := container.NewVBox(head)
	if strings.EqualFold(i.task.Status, "pending") {
		meter := widgets.NewMeter(i.task.Progress)
		meter.Color = ToneColor(xo.ToneInfo)
		body.Add(meter)
	}
	return widgets.Card(body)
}

func (i *inspector) vmResourcesCard() fyne.CanvasObject {
	if i.vm == nil {
		return i.emptyCard()
	}
	osName := i.vm.OSVersion.Name
	if osName == "" {
		osName = "—"
	}
	return widgets.Card(container.NewVBox(
		widget.NewLabelWithStyle(tr("Resources"), fyne.TextAlignLeading, fyne.TextStyle{Bold: true}),
		detailRows(pairs(
			[2]string{"vCPUs", xo.FormatVCPUs(i.vm.CPUs.Number) + coresHint(i.vm)},
			[2]string{"Memory", xo.FormatBytes(i.vm.Memory.Size)},
			[2]string{"Operating system", osName},
			[2]string{"Virtualization", i.vm.VirtualizationMode},
			[2]string{"Secure boot", boolText(i.vm.SecureBoot)},
			[2]string{"Video", videoText(i.vm)},
		)),
	))
}

func (i *inspector) hostHardwareCard() fyne.CanvasObject {
	if i.host == nil {
		return i.emptyCard()
	}
	return widgets.Card(container.NewVBox(
		widget.NewLabelWithStyle(tr("Hardware"), fyne.TextAlignLeading, fyne.TextStyle{Bold: true}),
		detailRows(pairs(
			[2]string{"CPU", trf("%s cores · %s sockets", xo.FormatVCPUs(i.host.CPUs.Cores), xo.FormatVCPUs(i.host.CPUs.Sockets))},
			[2]string{"Memory", xo.FormatBytes(i.host.Memory.Size)},
			[2]string{"XCP-ng", i.host.Version},
			[2]string{"Build", i.host.Build},
			[2]string{"Product", i.host.ProductBrand},
		)),
	))
}

func (i *inspector) poolResourcesCard() fyne.CanvasObject {
	if i.pool == nil {
		return i.emptyCard()
	}
	master := i.pool.Master
	defaultSR := i.pool.DefaultSR
	if i.inv != nil {
		if name := i.inv.HostName(i.pool.Master); name != "" {
			master = name
		}
		if name := i.inv.SRName(i.pool.DefaultSR); name != "" {
			defaultSR = name
		}
	}
	return widgets.Card(container.NewVBox(
		widget.NewLabelWithStyle(tr("Resources"), fyne.TextAlignLeading, fyne.TextStyle{Bold: true}),
		detailRows(pairs(
			[2]string{"Master host", master},
			[2]string{"CPU", trf("%s cores · %s sockets", xo.FormatVCPUs(i.pool.CPUs.Cores), xo.FormatVCPUs(i.pool.CPUs.Sockets))},
			[2]string{"Default storage", defaultSR},
			[2]string{"High availability", boolText(i.pool.HAEnabled)},
			[2]string{"Platform version", i.pool.PlatformVersion},
			[2]string{"Auto power on", boolText(i.pool.AutoPoweron)},
		)),
	))
}

func (i *inspector) srDetailsCard() fyne.CanvasObject {
	if i.sr == nil {
		return i.emptyCard()
	}
	host := i.sr.Container
	if i.inv != nil {
		if name := i.inv.HostName(i.sr.Container); name != "" {
			host = name
		} else if name := i.inv.PoolName(i.sr.Container); name != "" {
			host = trf("%s (pool)", name)
		}
	}
	return widgets.Card(container.NewVBox(
		widget.NewLabelWithStyle(tr("Storage repository"), fyne.TextAlignLeading, fyne.TextStyle{Bold: true}),
		detailRows(pairs(
			[2]string{"Type", i.sr.SRType},
			[2]string{"Content", i.sr.ContentType},
			[2]string{"Allocation", i.sr.AllocationStrategy},
			[2]string{"Size", xo.FormatBytes(i.sr.Size)},
			[2]string{"Shared", boolText(i.sr.Shared)},
			[2]string{"Maintenance", boolText(i.sr.InMaintenanceMode)},
			[2]string{"Host", host},
		)),
	))
}

func (i *inspector) networkDetailsCard() fyne.CanvasObject {
	if i.network == nil {
		return i.emptyCard()
	}
	return widgets.Card(container.NewVBox(
		widget.NewLabelWithStyle(tr("Network"), fyne.TextAlignLeading, fyne.TextStyle{Bold: true}),
		detailRows(pairs(
			[2]string{"Bridge", i.network.Bridge},
			[2]string{"MTU", xo.FormatVCPUs(i.network.MTU)},
			[2]string{"Automatic", boolText(i.network.Automatic)},
			[2]string{"Bonded", boolText(i.network.IsBonded)},
			[2]string{"Default locked", boolText(i.network.DefaultIsLocked)},
			[2]string{"Virtual interfaces", fmt.Sprintf("%d", len(i.network.VIFs))},
			[2]string{"Physical interfaces", fmt.Sprintf("%d", len(i.network.PIFs))},
		)),
	))
}

func (i *inspector) taskDetailsCard() fyne.CanvasObject {
	if i.task == nil {
		return i.emptyCard()
	}
	return widgets.Card(container.NewVBox(
		widget.NewLabelWithStyle(tr("Task"), fyne.TextAlignLeading, fyne.TextStyle{Bold: true}),
		detailRows(pairs(
			[2]string{"Status", trSafe(i.task.Status)},
			[2]string{"Method", i.task.Method},
			[2]string{"Object", xo.TaskTarget(i.inv, *i.task)},
			[2]string{"Progress", xo.TaskProgress(*i.task)},
			[2]string{"Started", xo.FormatUnixMilli(i.task.Start)},
			[2]string{"Finished", xo.FormatUnixMilli(i.task.End)},
			[2]string{"Duration", xo.TaskDuration(*i.task)},
			[2]string{"ID", i.task.ID},
		)),
	))
}

func (i *inspector) placementCard() fyne.CanvasObject {
	if i.vm == nil {
		return i.emptyCard()
	}
	pool := i.vm.Pool
	host := i.vm.Container
	if i.inv != nil {
		if name := i.inv.PoolName(i.vm.Pool); name != "" {
			pool = name
		}
		if name := i.inv.HostName(i.vm.Container); name != "" {
			host = name
		}
	}
	return widgets.Card(container.NewVBox(
		widget.NewLabelWithStyle(tr("Placement"), fyne.TextAlignLeading, fyne.TextStyle{Bold: true}),
		detailRows(pairs(
			[2]string{"Pool", pool},
			[2]string{"Host", host},
			[2]string{"Main IP", i.vm.MainIP},
			[2]string{"Auto power on", boolText(i.vm.AutoPoweron)},
			[2]string{"High availability", trSafe(i.vm.HighAvailability)},
			[2]string{"Started", xo.FormatUnix(ptrValue(i.vm.StartTime))},
		)),
	))
}

func (i *inspector) hostPlacementCard() fyne.CanvasObject {
	if i.host == nil {
		return i.emptyCard()
	}
	pool := i.host.Pool
	if i.inv != nil {
		if name := i.inv.PoolName(i.host.Pool); name != "" {
			pool = name
		}
	}
	return widgets.Card(container.NewVBox(
		widget.NewLabelWithStyle(tr("Placement"), fyne.TextAlignLeading, fyne.TextStyle{Bold: true}),
		detailRows(pairs(
			[2]string{"Pool", pool},
			[2]string{"Address", i.host.Address},
			[2]string{"Hostname", i.host.Hostname},
			[2]string{"Resident VMs", fmt.Sprintf("%d", len(i.host.ResidentVMs))},
		)),
	))
}

func (i *inspector) addressesCard() fyne.CanvasObject {
	pairsList := make([][2]string, 0, len(i.vm.Addresses))
	keys := slices.Sorted(maps.Keys(i.vm.Addresses))
	for _, key := range keys {
		pairsList = append(pairsList, [2]string{key, i.vm.Addresses[key]})
	}
	return widgets.Card(container.NewVBox(
		widget.NewLabelWithStyle(tr("Guest addresses"), fyne.TextAlignLeading, fyne.TextStyle{Bold: true}),
		detailRows(pairsList),
	))
}

func (i *inspector) hostVMsCard() fyne.CanvasObject {
	if i.host == nil || i.inv == nil {
		return i.emptyCard()
	}
	rows := make([]fyne.CanvasObject, 0, len(i.host.ResidentVMs))
	for _, id := range i.host.ResidentVMs {
		name := i.inv.VMName(id)
		if name == "" {
			name = xo.ShortID(id)
		}
		id := id
		btn := widget.NewButton(name, func() {
			if i.onNavigate != nil {
				i.onNavigate("vms", id)
			}
		})
		btn.Alignment = widget.ButtonAlignLeading
		btn.Importance = widget.LowImportance
		rows = append(rows, btn)
	}
	if len(rows) == 0 {
		rows = append(rows, mutedLabel(tr("No resident VM reported.")))
	}
	return widgets.Card(container.NewVBox(
		container.NewHBox(
			widget.NewLabelWithStyle(tr("Resident VMs"), fyne.TextAlignLeading, fyne.TextStyle{Bold: true}),
			layout.NewSpacer(),
			mutedLabel(fmt.Sprintf("%d", len(i.host.ResidentVMs))),
		),
		container.NewVBox(rows...),
	))
}

func (i *inspector) hostVMsContent() fyne.CanvasObject {
	if i.host == nil || i.inv == nil {
		return container.NewCenter(mutedLabel(tr("No VM information available.")))
	}
	rows := make([]fyne.CanvasObject, 0, len(i.host.ResidentVMs))
	for _, id := range i.host.ResidentVMs {
		id := id
		name := i.inv.VMName(id)
		if name == "" {
			name = xo.ShortID(id)
		}
		pool := ""
		if vm, ok := i.inv.VM(id); ok {
			pool = i.inv.PoolName(vm.Pool)
		}
		btn := widget.NewButton(name, func() {
			if i.onNavigate != nil {
				i.onNavigate("vms", id)
			}
		})
		btn.Alignment = widget.ButtonAlignLeading
		btn.Importance = widget.LowImportance
		rows = append(rows, container.NewHBox(btn, layout.NewSpacer(), mutedLabel(pool)))
	}
	if len(rows) == 0 {
		rows = append(rows, mutedLabel(tr("No resident VM reported.")))
	}
	return widgets.NewWheelScroll(container.NewVScroll(container.New(layout.NewCustomPaddedLayout(8, 14, 14, 14),
		container.New(layout.NewCustomPaddedVBoxLayout(4), rows...)))).Widget()
}

func (i *inspector) taskMessagesCard() fyne.CanvasObject {
	if i.task == nil {
		return i.emptyCard()
	}
	var rows []fyne.CanvasObject
	for _, warning := range i.task.Warnings {
		message := widget.NewLabel(warning.Message)
		message.Wrapping = fyne.TextWrapWord
		rows = append(rows, container.NewBorder(nil, nil, container.NewCenter(statusDot(xo.ToneWarn)), nil, message))
	}
	for _, info := range i.task.Infos {
		message := widget.NewLabel(info.Message)
		message.Wrapping = fyne.TextWrapWord
		rows = append(rows, container.NewBorder(nil, nil, container.NewCenter(statusDot(xo.ToneInfo)), nil, message))
	}
	if len(rows) == 0 {
		rows = append(rows, mutedLabel(tr("No message attached to this task.")))
	}
	return widgets.Card(container.NewVBox(
		widget.NewLabelWithStyle(tr("Messages"), fyne.TextAlignLeading, fyne.TextStyle{Bold: true}),
		container.NewVBox(rows...),
	))
}

func (i *inspector) descriptionCard() fyne.CanvasObject {
	description := i.descriptionLabel()
	return widgets.Card(container.NewVBox(
		widget.NewLabelWithStyle(trSafe("Description"), fyne.TextAlignLeading, fyne.TextStyle{Bold: true}),
		description,
	))
}

func (i *inspector) descriptionLabel() fyne.CanvasObject {
	text := ""
	switch i.kind {
	case "pools":
		if i.pool != nil {
			text = i.pool.Description
		}
	case "srs":
		if i.sr != nil {
			text = i.sr.Description
		}
	case "networks":
		if i.network != nil {
			text = i.network.Description
		}
	}
	if text == "" {
		return mutedLabel(tr("No description."))
	}
	label := widget.NewLabel(text)
	label.Wrapping = fyne.TextWrapWord
	return label
}

func (i *inspector) emptyCard() fyne.CanvasObject {
	return widgets.Card(mutedLabel(tr("No information available.")))
}

func hostName(inv *xo.Inventory, id string) string {
	if inv != nil {
		if name := inv.HostName(id); name != "" {
			return name
		}
	}
	if id == "" {
		return "—"
	}
	return id
}

func srName(inv *xo.Inventory, id string) string {
	if inv != nil {
		if name := inv.SRName(id); name != "" {
			return name
		}
	}
	if id == "" {
		return "—"
	}
	return id
}

func videoText(vm *xo.VM) string {
	parts := make([]string, 0, 2)
	if vm.VGA != "" {
		parts = append(parts, vm.VGA)
	}
	if vm.VideoRAM > 0 {
		parts = append(parts, xo.FormatBytes(vm.VideoRAM*1024*1024))
	}
	if len(parts) == 0 {
		return "—"
	}
	return strings.Join(parts, " · ")
}

func coresHint(vm *xo.VM) string {
	if vm.CoresPerSocket > 1 {
		return trf(" · %s cores/socket", xo.FormatVCPUs(vm.CoresPerSocket))
	}
	return ""
}

func ptrValue(value *float64) float64 {
	if value == nil {
		return 0
	}
	return *value
}

func hasOperations(operations map[string]any) bool {
	return len(operations) > 0
}

func mapKeys(value any) string {
	object, ok := value.(map[string]any)
	if !ok || len(object) == 0 {
		return ""
	}
	return strings.Join(slices.Sorted(maps.Keys(object)), ", ")
}
