package ui

import (
	"strconv"
	"strings"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/layout"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"

	"github.com/metal3d/xoboard/internal/ui/widgets"
	"github.com/metal3d/xoboard/internal/xo"
)

const (
	installModeNoConfig = "No config drive"
	installModeSSHKey   = "SSH key"
	installModeCustom   = "Custom config"
	installModeISO      = "ISO/DVD"
	installModePXE      = "PXE"
)

var installModeKeys = []string{
	installModeNoConfig, installModeSSHKey, installModeCustom, installModeISO, installModePXE,
}

func installModeLabel(key string) string { return tr(key) }

func installModeKey(label string) string {
	for _, key := range installModeKeys {
		if label == tr(key) {
			return key
		}
	}
	return label
}

const (
	defaultCloudConfig = `#cloud-config
#hostname: {name}
#ssh_authorized_keys:
#  - ssh-rsa <myKey>
#packages:
#  - htop
`
	defaultNetworkConfig = `#network:
#  version: 1
#  config:
#  - type: physical
#    name: eth0
#    subnets:
#      - type: dhcp
`
)

type vmInterfaceDefault struct {
	network string
	mac     string
	device  string
}

type vmDiskDefault struct {
	existing    bool
	vdiID       string
	position    string
	srID        string
	name        string
	description string
	sizeBytes   float64
}

type vmInterfaceRow struct {
	mac           string
	network       string
	macEntry      *widget.Entry
	networkSelect *widgets.CompletionSelect
	object        fyne.CanvasObject
}

type vmDiskRow struct {
	existing         bool
	vdiID            string
	position         string
	srID             string
	name             string
	description      string
	size             string
	srSelect         *widgets.CompletionSelect
	nameEntry        *widget.Entry
	descriptionEntry *widget.Entry
	sizeEntry        *widget.Entry
	object           fyne.CanvasObject
}

type createVMBuilder struct {
	app       *App
	client    *xo.Client
	templates []xo.VM

	root            fyne.CanvasObject
	poolSelect      *widgets.CompletionSelect
	templateSelect  *widgets.CompletionSelect
	templateHint    *widget.Label
	templateMatches *widget.Label
	body            *fyne.Container

	poolLabels        []string
	poolByLabel       map[string]xo.Pool
	templateByLabel   map[string]xo.VM
	poolTemplateCount int

	pool        *xo.Pool
	template    *xo.VM
	templateSeq int

	isoVDIs   []xo.VDI
	isoSRs    map[string]xo.SR
	isoErr    error
	isoSelect *widgets.CompletionSelect
	isoStatus *widget.Label

	devicesLoaded chan struct{}

	nameEntry      *widget.Entry
	descEntry      *widget.Entry
	vcpuEntry      *widget.Entry
	ramEntry       *widget.Entry
	topologySelect *widget.Select

	installMode        *widget.RadioGroup
	installDetails     *fyne.Container
	installSSHPanel    *fyne.Container
	installCustomPanel *fyne.Container
	installISOPanel    *fyne.Container
	installPXEPanel    *fyne.Container
	sshKeyChecks       []*widget.Check
	newSSHKey          *widget.Entry
	cloudConfigEntry   *widget.Entry
	networkConfigEntry *widget.Entry

	networkLabels    []string
	networkByLabel   map[string]xo.Network
	networkLabelByID map[string]string
	defaultNetworkID string

	srLabels    []string
	srByLabel   map[string]xo.SR
	srLabelByID map[string]string
	defaultSRID string
	isoByLabel  map[string]string

	interfaceRows []*vmInterfaceRow
	interfaceBox  *fyne.Container

	diskRows     []*vmDiskRow
	diskBox      *fyne.Container
	fastClone    *widget.Check
	diskTemplate bool

	advancedButton     *widget.Button
	advancedBox        *fyne.Container
	bootAfterCreate    *widget.Check
	autoPoweron        *widget.Check
	destroyConfigDrive *widget.Check
	cpuWeight          *widget.Entry
	cpuCap             *widget.Entry
	maxVCPUs           *widget.Entry
	dynMemMin          *widget.Entry
	dynMemMax          *widget.Entry
	staticMemMax       *widget.Entry
	multipleVMs        *widget.Check
	namePattern        *widget.Entry
	firstIndex         *widget.Entry
	vmCount            *widget.Entry
	affinityHost       *widgets.CompletionSelect
	bootFirmware       *widget.Select
	copyBios           *widget.Check
	secureBoot         *widget.Check
	createVtpm         *widget.Check
	tagsEntry          *widget.Entry
	shareVM            *widget.Check

	summary       *widget.Label
	summaryCounts *widget.Label
}

// createVMForm builds the read-only creation preview.

func (a *App) newCreateVMBuilder(templates []xo.VM) *createVMBuilder {
	return a.newCreateVMBuilderWithISOs(templates, nil, nil)
}

func (a *App) newCreateVMBuilderWithISOs(templates []xo.VM, isoVDIs []xo.VDI, isoErr error) *createVMBuilder {
	b := &createVMBuilder{
		app:           a,
		client:        a.client,
		templates:     templates,
		isoVDIs:       isoVDIs,
		isoErr:        isoErr,
		isoSRs:        make(map[string]xo.SR),
		devicesLoaded: make(chan struct{}, 1),
	}
	for _, sr := range a.inv.SRs {
		if isISOSR(sr) {
			b.isoSRs[sr.ID] = sr
		}
	}
	b.poolLabels, b.poolByLabel = a.poolChoices()
	b.poolSelect = widgets.NewCompletionSelect(b.poolLabels, b.onPoolSelected)
	b.poolSelect.SetPlaceHolder(tr("Search a pool…"))
	b.templateSelect = widgets.NewCompletionSelect(nil, b.onTemplateSelected)
	b.templateSelect.SetPlaceHolder(tr("Search a template…"))
	b.templateSelect.Disable()
	b.templateSelect.SetOnFiltered(b.updateTemplateMatches)
	b.templateHint = mutedLabel(tr("Choose a pool, then a template."))
	b.templateHint.Wrapping = fyne.TextWrapWord
	b.templateMatches = mutedLabel("")
	b.templateMatches.Hide()
	b.body = container.NewVBox(mutedLabel(tr("Choose a template to configure the VM.")))

	placement := widgets.Card(container.NewVBox(
		widgets.SectionTitle(tr("Placement")),
		labeledRow(tr("Pool"), b.poolSelect.Widget()),
		labeledRow(tr("Template"), b.templateSelect.Widget()),
		b.templateMatches,
		b.templateHint,
	))
	b.root = container.NewVBox(placement, b.body)

	if len(b.poolLabels) == 0 {
		b.poolSelect.Disable()
		b.templateHint.SetText(tr("No pool is available."))
		return b
	}
	selected := b.poolLabels[0]
	if a.poolID != "" {
		if pool, ok := a.inv.Pool(a.poolID); ok {
			for label, candidate := range b.poolByLabel {
				if candidate.ID == pool.ID {
					selected = label
					break
				}
			}
		}
	}
	b.poolSelect.SetSelected(selected)
	return b
}

func (b *createVMBuilder) onPoolSelected(label string) {
	pool, ok := b.poolByLabel[label]
	if !ok {
		b.pool = nil
		return
	}
	if b.pool != nil && b.pool.ID == pool.ID {
		return
	}
	b.pool = &pool
	b.templateSeq++
	b.template = nil
	b.templateMatches.Hide()

	poolTemplates := b.templatesForPool(pool.ID)
	b.poolTemplateCount = len(poolTemplates)
	labels, byLabel := templateOptions(poolTemplates, b.app.inv.PoolName)
	b.templateByLabel = byLabel
	b.templateSelect.SetSelected("")
	b.templateSelect.SetOptions(labels)
	if len(labels) == 0 {
		b.templateSelect.Disable()
		b.templateHint.SetText(trf("No template is available in %s.", pool.Name))
	} else {
		b.templateSelect.Enable()
		b.templateHint.SetText(trf("Choose a template in %s.", pool.Name))
	}
	b.body.Objects = []fyne.CanvasObject{mutedLabel(tr("Choose a template to configure the VM."))}
	b.body.Refresh()
}

func (b *createVMBuilder) templatesForPool(poolID string) []xo.VM {
	out := make([]xo.VM, 0, len(b.templates))
	for _, template := range b.templates {
		if template.Pool == poolID {
			out = append(out, template)
		}
	}
	return out
}

func (b *createVMBuilder) updateTemplateMatches(matches int) {
	if b.templateMatches == nil {
		return
	}
	switch {
	case b.poolTemplateCount == 0 || matches == b.poolTemplateCount:
		b.templateMatches.Hide()
	case matches == 0:
		b.templateMatches.SetText(tr("No template matches."))
		b.templateMatches.Show()
	default:
		b.templateMatches.SetText(trf("%d of %d templates match", matches, b.poolTemplateCount))
		b.templateMatches.Show()
	}
}

func (b *createVMBuilder) onTemplateSelected(label string) {
	b.templateSeq++
	seq := b.templateSeq
	template, ok := b.templateByLabel[label]
	if !ok || b.pool == nil {
		b.template = nil
		b.templateMatches.Hide()
		if b.pool != nil {
			b.templateHint.SetText(trf("Choose a template in %s.", b.pool.Name))
		}
		b.body.Objects = []fyne.CanvasObject{mutedLabel(tr("Choose a template to configure the VM."))}
		b.body.Refresh()
		return
	}
	b.template = &template
	b.templateMatches.Hide()
	b.templateHint.SetText(templateDescription(template))
	b.preparePoolChoices()

	if isDiskTemplate(template) && b.client != nil {
		b.body.Objects = []fyne.CanvasObject{mutedLabel(tr("Loading template devices…"))}
		b.body.Refresh()
		poolID := b.pool.ID
		go b.loadTemplateDevices(seq, template, poolID)
		return
	}
	interfaces := b.defaultInterfaces()
	disks := b.templateInfoDisks(template)
	b.buildBody(template, interfaces, disks)
}

func (b *createVMBuilder) buildBody(template xo.VM, interfaces []vmInterfaceDefault, disks []vmDiskDefault) {
	if b.pool == nil {
		return
	}
	b.template = &template
	b.diskTemplate = isDiskTemplate(template)
	b.preparePoolChoices()

	b.interfaceRows = make([]*vmInterfaceRow, 0, len(interfaces))
	for _, item := range interfaces {
		b.interfaceRows = append(b.interfaceRows, &vmInterfaceRow{network: item.network, mac: item.mac})
	}
	b.diskRows = make([]*vmDiskRow, 0, len(disks))
	for _, item := range disks {
		srID := item.srID
		if _, ok := b.srLabelByID[srID]; !ok {
			srID = b.defaultSRID
		}
		b.diskRows = append(b.diskRows, &vmDiskRow{
			existing:    item.existing,
			vdiID:       item.vdiID,
			position:    item.position,
			srID:        srID,
			name:        item.name,
			description: item.description,
			size:        formatGiB(item.sizeBytes),
		})
	}

	cards := []fyne.CanvasObject{
		b.buildInfoCard(template),
		b.buildPerformanceCard(template),
		b.buildInstallCard(template),
		b.buildInterfacesCard(),
		b.buildDisksCard(),
		b.buildAdvancedCard(template),
		b.buildSummaryCard(),
	}
	b.body.Objects = cards
	b.body.Refresh()
	b.refreshRoot()
	b.updateInstallState()
	b.updateSummary()
}

func (b *createVMBuilder) buildInfoCard(template xo.VM) fyne.CanvasObject {
	b.nameEntry = widget.NewEntry()
	name := strings.TrimSpace(template.Name)
	if name == "" {
		name = "new-vm"
	}
	b.nameEntry.SetText(name)
	b.nameEntry.OnChanged = func(string) { b.updateSummary() }
	b.descEntry = widget.NewEntry()
	if !template.IsDefaultTemplate {
		b.descEntry.SetText(template.Description)
	}
	b.descEntry.SetPlaceHolder(tr("Optional description"))
	b.descEntry.OnChanged = func(string) { b.updateSummary() }
	return widgets.Card(container.NewVBox(
		widgets.SectionTitle(tr("Info")),
		widget.NewForm(
			widget.NewFormItem(tr("Name"), b.nameEntry),
			widget.NewFormItem(trSafe("Description"), b.descEntry),
		),
	))
}

func (b *createVMBuilder) buildPerformanceCard(template xo.VM) fyne.CanvasObject {
	vcpus := max(int(template.CPUs.Number), 1)
	maxVCPUs := max(int(template.CPUs.Max), vcpus)
	b.vcpuEntry = widget.NewEntry()
	b.vcpuEntry.SetText(strconv.Itoa(vcpus))
	b.vcpuEntry.OnChanged = func(string) { b.updateSummary() }

	memory := template.Memory.Size
	if len(template.Memory.Dynamic) > 1 && template.Memory.Dynamic[1] > 0 {
		memory = template.Memory.Dynamic[1]
	}
	b.ramEntry = widget.NewEntry()
	b.ramEntry.SetText(formatGiB(memory))
	b.ramEntry.SetPlaceHolder(tr("Memory in GiB"))
	b.ramEntry.OnChanged = func(string) { b.updateSummary() }

	topologies := []string{tr("Default behavior")}
	for count := 1; count <= maxVCPUs; count++ {
		topologies = append(topologies, strconv.Itoa(count))
	}
	b.topologySelect = widget.NewSelect(topologies, func(string) { b.updateSummary() })
	b.topologySelect.SetSelected(tr("Default behavior"))

	return widgets.Card(container.NewVBox(
		widgets.SectionTitle(tr("Performance")),
		widget.NewForm(
			widget.NewFormItem(tr("vCPUs"), b.vcpuEntry),
			widget.NewFormItem(tr("RAM"), withUnit(b.ramEntry, "GiB")),
			widget.NewFormItem(tr("Topology"), b.topologySelect),
		),
	))
}

func (b *createVMBuilder) buildSummaryCard() fyne.CanvasObject {
	b.summary = widget.NewLabel("")
	b.summary.Wrapping = fyne.TextWrapWord
	b.summaryCounts = mutedLabel("")
	notice := widget.NewLabel(tr("Create is disabled for now. This preview is read-only and does not send a create request yet."))
	notice.Wrapping = fyne.TextWrapWord
	notice.Importance = widget.WarningImportance
	create := widget.NewButtonWithIcon(tr("Create VM"), theme.ContentAddIcon(), nil)
	create.Importance = widget.HighImportance
	create.Disable()
	return widgets.Card(container.NewVBox(
		widgets.SectionTitle(tr("Summary")),
		b.summary,
		b.summaryCounts,
		notice,
		container.NewHBox(layout.NewSpacer(), create),
	))
}

func (b *createVMBuilder) updateSummary() {
	if b.summary == nil || b.summaryCounts == nil || b.template == nil || b.pool == nil {
		return
	}
	name := strings.TrimSpace(b.nameEntry.Text)
	if name == "" {
		name = "—"
	}
	vcpus := strings.TrimSpace(b.vcpuEntry.Text)
	if vcpus == "" {
		vcpus = "—"
	}
	ram := strings.TrimSpace(b.ramEntry.Text)
	if ram == "" {
		ram = "—"
	}
	topology := ""
	if b.topologySelect != nil {
		topology = b.topologySelect.Selected
	}
	if topology == "" || topology == tr("Default behavior") {
		topology = tr("default")
	}

	install := "—"
	if b.installMode != nil {
		mode := installModeKey(b.installMode.Selected)
		install = tr(mode)
		switch mode {
		case installModeSSHKey:
			count := 0
			for _, check := range b.sshKeyChecks {
				if check.Checked {
					count++
				}
			}
			if b.newSSHKey != nil && strings.TrimSpace(b.newSSHKey.Text) != "" {
				install = trf("SSH key (%d selected) + additional key", count)
			} else {
				install = trf("SSH key (%d selected)", count)
			}
		case installModeISO:
			if b.isoSelect != nil && b.isoSelect.Selected() != "" {
				install = trf("ISO/DVD: %s", b.isoSelect.Selected())
			}
		}
	}

	fastClone := b.diskTemplate && b.fastClone != nil && b.fastClone.Checked
	counts := trf("%s vCPU · %s GiB RAM · %d disk(s) · %d interface(s)",
		vcpus, ram, len(b.diskRows), len(b.interfaceRows))
	if fastClone {
		counts += " · " + tr("fast clone")
	}

	lines := []string{
		trf("Would create %q from template %q in pool %q.", name, b.template.Name, b.pool.Name),
		trf("Resources: %s vCPU, %s GiB RAM, topology %s.", vcpus, ram, topology),
		trf("Install: %s. Devices: %d disk(s), %d interface(s).", install, len(b.diskRows), len(b.interfaceRows)),
	}
	if b.multipleVMs != nil && b.multipleVMs.Checked {
		pattern := ""
		if b.namePattern != nil {
			pattern = strings.TrimSpace(b.namePattern.Text)
		}
		first := ""
		if b.firstIndex != nil {
			first = strings.TrimSpace(b.firstIndex.Text)
		}
		count := ""
		if b.vmCount != nil {
			count = strings.TrimSpace(b.vmCount.Text)
		}
		lines = append(lines, trf("Multiple VMs: %s, pattern %q, first index %s.", count, pattern, first))
	}
	lines = append(lines, "", tr("No request is sent yet: this is a read-only preview."))
	b.summary.SetText(strings.Join(lines, "\n"))
	b.summaryCounts.SetText(counts)
	b.summary.Refresh()
	b.summaryCounts.Refresh()
	b.updateDestroyConfigDrive()
}

func (b *createVMBuilder) refreshRoot() {
	if b.root != nil {
		b.root.Refresh()
	}
}

func labeledRow(label string, object fyne.CanvasObject) fyne.CanvasObject {
	return container.NewBorder(nil, nil,
		container.New(layout.NewGridWrapLayout(fyne.NewSize(130, 34)), mutedLabel(label)),
		nil, object)
}

func withUnit(object fyne.CanvasObject, unit string) fyne.CanvasObject {
	return container.NewBorder(nil, nil, nil,
		container.New(layout.NewGridWrapLayout(fyne.NewSize(44, 34)), mutedLabel(unit)),
		object,
	)
}

func entryWithPlaceholder(value, placeholder string) *widget.Entry {
	entry := widget.NewEntry()
	entry.SetText(value)
	entry.SetPlaceHolder(placeholder)
	return entry
}
