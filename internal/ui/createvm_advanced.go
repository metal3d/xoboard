package ui

import (
	"slices"
	"strconv"
	"strings"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/widget"

	"github.com/metal3d/xoboard/internal/ui/widgets"
	"github.com/metal3d/xoboard/internal/xo"
)

func (b *createVMBuilder) buildAdvancedCard(template xo.VM) fyne.CanvasObject {
	b.bootAfterCreate = widget.NewCheck(tr("Boot VM after creation"), nil)
	b.bootAfterCreate.SetChecked(true)
	b.bootAfterCreate.OnChanged = func(bool) { b.updateDestroyConfigDrive(); b.updateSummary() }
	b.autoPoweron = widget.NewCheck(tr("Auto power on"), nil)
	b.autoPoweron.OnChanged = func(bool) { b.updateSummary() }
	b.destroyConfigDrive = widget.NewCheck(tr("Destroy cloud config drive after first boot"), nil)
	b.destroyConfigDrive.OnChanged = func(bool) { b.updateSummary() }

	b.cpuWeight = entryWithPlaceholder("", tr("Default: 2"))
	b.cpuCap = entryWithPlaceholder("", tr("Default: 0"))
	maxCPUs := max(int(template.CPUs.Max), int(template.CPUs.Number), 1)
	b.maxVCPUs = entryWithPlaceholder(strconv.Itoa(maxCPUs), "")
	b.dynMemMin = entryWithPlaceholder("", tr("Default"))
	b.dynMemMax = entryWithPlaceholder("", tr("Default"))
	b.staticMemMax = entryWithPlaceholder("", tr("Default"))

	b.multipleVMs = widget.NewCheck(tr("Multiple VMs"), nil)
	b.multipleVMs.OnChanged = func(bool) { b.toggleMultipleVMs(); b.updateSummary() }
	b.namePattern = entryWithPlaceholder("{name}%", "{name}%")
	b.firstIndex = entryWithPlaceholder("1", "1")
	b.vmCount = entryWithPlaceholder("1", "1")

	hostLabels, _ := b.hostChoices()
	hostOptions := slices.Concat([]string{tr("None")}, hostLabels)
	b.affinityHost = widgets.NewCompletionSelect(hostOptions, func(string) { b.updateSummary() })
	b.affinityHost.SetPlaceHolder(tr("Search a host…"))
	b.affinityHost.SetSelected(tr("None"))

	b.bootFirmware = widget.NewSelect([]string{"BIOS", "UEFI"}, func(string) { b.updateSummary() })
	if strings.EqualFold(template.Boot.Firmware, "uefi") {
		b.bootFirmware.SetSelected("UEFI")
	} else {
		b.bootFirmware.SetSelected("BIOS")
	}
	b.copyBios = widget.NewCheck(tr("Copy host BIOS strings to VM"), func(bool) { b.updateSummary() })
	b.copyBios.SetChecked(len(template.BiosStrings) > 0)
	b.secureBoot = widget.NewCheck(tr("Secure boot"), func(bool) { b.updateSummary() })
	b.secureBoot.SetChecked(template.SecureBoot)
	b.createVtpm = widget.NewCheck(tr("Create vTPM"), func(bool) { b.updateSummary() })
	b.createVtpm.SetChecked(template.NeedsVtpm)
	b.tagsEntry = widget.NewEntry()
	b.tagsEntry.SetText(strings.Join(template.Tags, ", "))
	b.tagsEntry.SetPlaceHolder(tr("Comma-separated tags"))
	b.tagsEntry.OnChanged = func(string) { b.updateSummary() }
	b.shareVM = widget.NewCheck(tr("Share this VM"), func(bool) { b.updateSummary() })

	for _, entry := range []*widget.Entry{b.cpuWeight, b.cpuCap, b.maxVCPUs, b.dynMemMin, b.dynMemMax, b.staticMemMax} {
		entry.OnChanged = func(string) { b.updateSummary() }
	}

	bootChecks := container.NewVBox(
		b.bootAfterCreate,
		b.autoPoweron,
		b.destroyConfigDrive,
	)
	cpuForm := widget.NewForm(
		widget.NewFormItem(tr("CPU weight"), b.cpuWeight),
		widget.NewFormItem(tr("CPU cap"), b.cpuCap),
		widget.NewFormItem(tr("Max vCPUs"), b.maxVCPUs),
	)
	memoryForm := widget.NewForm(
		widget.NewFormItem(tr("Dynamic memory min"), withUnit(b.dynMemMin, "GiB")),
		widget.NewFormItem(tr("Dynamic memory max"), withUnit(b.dynMemMax, "GiB")),
		widget.NewFormItem(tr("Static memory max"), withUnit(b.staticMemMax, "GiB")),
	)
	multiForm := widget.NewForm(
		widget.NewFormItem(tr("Name pattern"), b.namePattern),
		widget.NewFormItem(tr("First index"), b.firstIndex),
		widget.NewFormItem(tr("Number of VMs"), b.vmCount),
	)
	placementForm := widget.NewForm(
		widget.NewFormItem(tr("Affinity host"), b.affinityHost.Widget()),
		widget.NewFormItem(tr("Boot firmware"), b.bootFirmware),
		widget.NewFormItem(tr("Tags"), b.tagsEntry),
	)
	extraChecks := container.NewVBox(
		b.copyBios,
		b.secureBoot,
		b.createVtpm,
		b.shareVM,
	)

	b.advancedBox = container.NewVBox(
		bootChecks,
		cpuForm,
		memoryForm,
		b.multipleVMs,
		multiForm,
		placementForm,
		extraChecks,
		mutedLabel(tr("vGPU, ACLs and resource sets are not exposed by the REST API yet.")),
	)
	b.advancedBox.Hide()
	b.advancedButton = widget.NewButton(tr("Show advanced settings"), func() {
		if b.advancedBox.Visible() {
			b.advancedBox.Hide()
			b.advancedButton.SetText(tr("Show advanced settings"))
		} else {
			b.advancedBox.Show()
			b.advancedButton.SetText(tr("Hide advanced settings"))
		}
		b.advancedBox.Refresh()
		b.refreshRoot()
	})
	b.toggleMultipleVMs()
	b.updateDestroyConfigDrive()

	return widgets.Card(container.NewVBox(
		widgets.SectionTitle(tr("Advanced")),
		b.advancedButton,
		b.advancedBox,
	))
}

func (b *createVMBuilder) toggleMultipleVMs() {
	if b.multipleVMs == nil {
		return
	}
	for _, entry := range []*widget.Entry{b.namePattern, b.firstIndex, b.vmCount} {
		if entry == nil {
			continue
		}
		if b.multipleVMs.Checked {
			entry.Enable()
		} else {
			entry.Disable()
		}
	}
}

func (b *createVMBuilder) updateDestroyConfigDrive() {
	if b.destroyConfigDrive == nil {
		return
	}
	configDrive := b.installMode != nil && (installModeKey(b.installMode.Selected) == installModeSSHKey || installModeKey(b.installMode.Selected) == installModeCustom)
	enabled := configDrive && b.bootAfterCreate != nil && b.bootAfterCreate.Checked
	if enabled {
		b.destroyConfigDrive.Enable()
	} else {
		b.destroyConfigDrive.Disable()
	}
}
