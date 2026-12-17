package ui

import (
	"fmt"
	"slices"
	"strings"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/widget"

	"github.com/metal3d/xoboard/internal/ui/widgets"
	"github.com/metal3d/xoboard/internal/xo"
)

func (b *createVMBuilder) buildInstallCard(template xo.VM) fyne.CanvasObject {
	diskTemplate := isDiskTemplate(template)
	options := []string{
		installModeLabel(installModeNoConfig),
		installModeLabel(installModeSSHKey),
		installModeLabel(installModeCustom),
		installModeLabel(installModeISO),
	}
	defaultMode := installModeNoConfig
	if !diskTemplate {
		options = []string{installModeLabel(installModePXE), installModeLabel(installModeISO)}
		defaultMode = installModePXE
	}

	// SSH key panel.
	b.sshKeyChecks = nil
	sshItems := make([]fyne.CanvasObject, 0, len(b.app.user.Preferences.SSHKeys)+2)
	keys := b.app.user.Preferences.SSHKeys
	if len(keys) == 0 {
		sshItems = append(sshItems, mutedLabel(tr("No SSH key is saved in your Xen Orchestra profile.")))
	} else {
		for index, key := range keys {
			label := strings.TrimSpace(key.Title)
			if label == "" {
				label = trf("SSH key %d", index+1)
			}
			check := widget.NewCheck(label, func(bool) { b.updateSummary() })
			if index == 0 {
				check.SetChecked(true)
			}
			b.sshKeyChecks = append(b.sshKeyChecks, check)
			sshItems = append(sshItems, check)
		}
	}
	b.newSSHKey = widget.NewEntry()
	b.newSSHKey.SetPlaceHolder(tr("Optional additional public key"))
	b.newSSHKey.OnChanged = func(string) { b.updateSummary() }
	sshItems = append(sshItems, labeledRow(tr("Additional key"), b.newSSHKey))
	b.installSSHPanel = container.NewVBox(sshItems...)

	// Custom cloud-config panel.
	b.cloudConfigEntry = widget.NewMultiLineEntry()
	b.cloudConfigEntry.SetPlaceHolder(defaultCloudConfig)
	b.cloudConfigEntry.SetMinRowsVisible(6)
	b.networkConfigEntry = widget.NewMultiLineEntry()
	b.networkConfigEntry.SetPlaceHolder(defaultNetworkConfig)
	b.networkConfigEntry.SetMinRowsVisible(6)
	b.installCustomPanel = container.NewVBox(
		mutedLabel(tr("User config")),
		b.cloudConfigEntry,
		mutedLabel(tr("Network config")),
		b.networkConfigEntry,
	)

	// ISO/DVD panel.
	isoLabels, _ := b.isoChoices()
	b.isoSelect = widgets.NewCompletionSelect(isoLabels, func(string) { b.updateSummary() })
	b.isoSelect.SetPlaceHolder(tr("Search an ISO image…"))
	b.isoStatus = mutedLabel("")
	b.isoStatus.Wrapping = fyne.TextWrapWord
	b.installISOPanel = container.NewVBox(
		labeledRow(tr("ISO/DVD"), b.isoSelect.Widget()),
		b.isoStatus,
	)
	b.updateISOStatus()

	b.installPXEPanel = container.NewVBox(mutedLabel(tr("Boot from the network (PXE).")))

	b.installMode = widget.NewRadioGroup(options, nil)
	b.installMode.SetSelected(installModeLabel(defaultMode))
	b.installMode.OnChanged = func(string) { b.updateInstallState() }
	b.installDetails = container.NewVBox(
		b.installSSHPanel,
		b.installCustomPanel,
		b.installISOPanel,
		b.installPXEPanel,
	)
	b.updateInstallState()

	return widgets.Card(container.NewVBox(
		widgets.SectionTitle(tr("Install settings")),
		b.installMode,
		b.installDetails,
	))
}

func (b *createVMBuilder) updateInstallState() {
	if b.installMode == nil || b.installDetails == nil {
		return
	}
	mode := installModeKey(b.installMode.Selected)
	setVisible := func(panel *fyne.Container, visible bool) {
		if panel == nil {
			return
		}
		if visible {
			panel.Show()
		} else {
			panel.Hide()
		}
	}
	setVisible(b.installSSHPanel, mode == installModeSSHKey)
	setVisible(b.installCustomPanel, mode == installModeCustom)
	setVisible(b.installISOPanel, mode == installModeISO)
	setVisible(b.installPXEPanel, mode == installModePXE)
	b.installDetails.Refresh()
	b.refreshRoot()
	b.updateDestroyConfigDrive()
	b.updateSummary()
}

func (b *createVMBuilder) isoChoices() ([]string, map[string]string) {
	if b.pool == nil {
		return nil, map[string]string{}
	}
	labels := make([]string, 0)
	byLabel := make(map[string]string)
	used := make(map[string]bool)
	for _, vdi := range b.isoVDIs {
		sr, ok := b.isoSRs[vdi.SR]
		if !ok || sr.Pool != b.pool.ID {
			continue
		}
		base := fmt.Sprintf("[%s] %s", sr.Name, vdi.Name)
		label := uniqueChoiceLabel(base, vdi.ID, used)
		labels = append(labels, label)
		byLabel[label] = vdi.ID
	}
	slices.Sort(labels)
	return labels, byLabel
}

func (b *createVMBuilder) updateISOStatus() {
	if b.isoStatus == nil {
		return
	}
	labels, _ := b.isoChoices()
	switch {
	case b.isoErr != nil:
		b.isoStatus.SetText(trf("Cannot load ISO images: %s", xo.FriendlyError(b.isoErr)))
		b.isoStatus.Show()
	case len(labels) == 0:
		b.isoStatus.SetText(tr("No ISO image is available for this pool."))
		b.isoStatus.Show()
	default:
		b.isoStatus.Hide()
	}
	b.isoStatus.Refresh()
	if b.isoSelect != nil {
		if len(labels) == 0 {
			b.isoSelect.Disable()
		} else {
			b.isoSelect.Enable()
		}
	}
}
