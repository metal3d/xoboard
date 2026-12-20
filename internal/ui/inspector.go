package ui

import (
	"context"
	"fmt"
	"strings"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/layout"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"
	"fyne.io/x/fyne/widget/charts"

	"github.com/metal3d/xoboard/internal/ui/widgets"
	"github.com/metal3d/xoboard/internal/xo"
)

var _ widgets.Component = (*inspector)(nil)

type inspector struct {
	root       *fyne.Container
	client     *xo.Client
	inv        *xo.Inventory
	onClose    func()
	onNavigate func(kind, id string)

	name     *widget.Label
	meta     *widget.Label
	dot      *canvas.Text
	tabs     *container.AppTabs
	copyJSON *widgets.CopyAction
	copyName *widgets.CopyAction
	widenBtn *widget.Button

	kind string
	row  xo.Row

	raw      map[string]any
	jsonText string
	vm       *xo.VM
	host     *xo.Host
	pool     *xo.Pool
	sr       *xo.SR
	network  *xo.Network
	task     *xo.Task

	statsSlot    *fyne.Container
	statsMeters  *fyne.Container
	statsCharts  *fyne.Container
	cpuChart     *charts.Chart
	memChart     *charts.Chart
	memChartNote *widget.Label
	statsTimer   *time.Timer
	startTab     string
	seq          int

	disksTab   *container.TabItem
	networkTab *container.TabItem
	consoleTab *container.TabItem
	console    *widgets.ConsolePanel
	disksDone  bool
	vifsDone   bool

	openConsoleWindow   func(client *xo.Client, vmID, vmName string)
	consoleExternal     func(vmID string) bool
	onConsoleFullscreen func(*widgets.ConsolePanel)
}

func newInspector(onClose func(), onNavigate func(kind, id string), openConsoleWindow func(*xo.Client, string, string), consoleExternal func(string) bool, toggleWide func(), onConsoleFullscreen func(*widgets.ConsolePanel)) *inspector {
	i := &inspector{
		onClose:             onClose,
		onNavigate:          onNavigate,
		openConsoleWindow:   openConsoleWindow,
		consoleExternal:     consoleExternal,
		onConsoleFullscreen: onConsoleFullscreen,
	}

	i.name = widget.NewLabel("")
	i.name.TextStyle = fyne.TextStyle{Bold: true}
	i.name.SizeName = theme.SizeNameSubHeadingText
	i.name.Truncation = fyne.TextTruncateEllipsis
	i.meta = widget.NewLabel("")
	i.meta.SizeName = theme.SizeNameCaptionText
	i.meta.Importance = widget.LowImportance
	i.meta.Truncation = fyne.TextTruncateEllipsis
	i.dot = canvas.NewText("●", ToneColor(xo.ToneNeutral))
	i.dot.TextSize = 12

	i.copyName = widgets.NewCopyAction(func() string { return i.row.Name })
	i.copyJSON = widgets.NewCopyAction(func() string { return i.jsonText })
	i.copyJSON.Disable()

	refreshBtn := widget.NewButtonWithIcon("", theme.ViewRefreshIcon(), func() {
		i.refresh()
	})
	refreshBtn.Importance = widget.LowImportance

	wideBtn := widget.NewButtonWithIcon("", theme.ViewFullScreenIcon(), toggleWide)
	wideBtn.Importance = widget.LowImportance
	hideOnMobile(wideBtn)
	i.widenBtn = wideBtn

	closeBtn := widget.NewButtonWithIcon("", theme.CancelIcon(), func() {
		if i.onClose != nil {
			i.onClose()
		}
	})
	closeBtn.Importance = widget.LowImportance

	nameRow := container.New(inlineActionLayout{actionSize: fyne.NewSize(26, 26), gap: 4}, i.name, i.copyName)
	titleBlock := container.NewVBox(nameRow, i.meta)
	actions := container.NewHBox(refreshBtn, i.copyJSON, wideBtn, closeBtn)
	headline := container.NewBorder(nil, nil,
		container.NewCenter(container.NewHBox(i.dot)),
		container.NewCenter(actions),
		titleBlock,
	)
	header := container.New(layout.NewCustomPaddedLayout(10, 10, 12, 8), headline)

	i.tabs = container.NewAppTabs()
	sep := canvas.NewRectangle(currentThemeColor(theme.ColorNameSeparator))
	sep.SetMinSize(fyne.NewSize(1, 1))
	body := container.NewBorder(header, nil, nil, nil, i.tabs)
	panel := container.NewBorder(nil, nil, sep, nil, body)
	bg := canvas.NewRectangle(currentThemeColor(theme.ColorNameBackground))
	i.root = container.NewStack(bg, panel)
	i.root.Hide()
	return i
}

func (i *inspector) Widget() fyne.CanvasObject {
	return i.root
}

func (i *inspector) SetStartTab(name string) {
	i.startTab = name
}

// UpdateWidenAction reflects whether the right dock is currently in wide mode.
func (i *inspector) UpdateWidenAction(wide bool) {
	updateWidenButton(i.widenBtn, wide)
}

// Show opens the inspector on one object and loads its full record.
func (i *inspector) Show(client *xo.Client, inv *xo.Inventory, kind string, row xo.Row) {
	i.seq++
	seq := i.seq
	i.client = client
	i.inv = inv
	i.kind = kind
	i.row = row

	if i.statsTimer != nil {
		i.statsTimer.Stop()
		i.statsTimer = nil
	}
	i.raw = nil
	i.jsonText = ""
	i.vm = nil
	i.host = nil
	i.pool = nil
	i.sr = nil
	i.network = nil
	i.task = nil
	i.statsSlot = nil
	if i.console != nil {
		i.console.Stop()
	}
	i.console = nil
	i.consoleTab = nil
	i.disksTab = nil
	i.networkTab = nil
	i.disksDone = false
	i.vifsDone = false

	i.name.SetText(row.Name)
	label := trSafe(kind)
	if def, ok := viewByKey(kind); ok {
		label = def.displayLabel()
	}
	pool := ""
	if inv != nil {
		pool = inv.PoolName(row.PoolID)
	}
	meta := label
	if pool != "" {
		meta += " · " + pool
	}
	if row.ID != "" {
		meta += " · " + xo.ShortID(row.ID)
	}
	i.meta.SetText(meta)
	i.dot.Text = "●"
	i.dot.Color = ToneColor(row.Tone)
	i.dot.Refresh()
	i.copyJSON.Disable()

	loading := container.NewCenter(widget.NewLabel(tr("Loading…")))
	i.tabs.SetItems([]*container.TabItem{container.NewTabItem(tr("Overview"), loading)})
	i.root.Show()

	if client == nil || row.ID == "" {
		return
	}
	def, ok := viewByKey(kind)
	if !ok || def.Collection == "" {
		return
	}

	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		raw, rawJSON, err := client.ObjectRaw(ctx, def.Collection, row.ID)
		jsonText := string(rawJSON)
		fyne.Do(func() {
			if i.seq != seq {
				return
			}
			if err != nil {
				i.tabs.SetItems([]*container.TabItem{
					container.NewTabItem(tr("Overview"), container.NewCenter(
						widget.NewLabel(trf("Failed to load object: %s", xo.FriendlyError(err))))),
				})
				return
			}
			i.raw = raw
			i.jsonText = jsonText
			i.copyJSON.Enable()
			i.decode()
			i.buildTabs()
		})
	}()
}

func (i *inspector) decode() {
	if i.raw == nil {
		return
	}
	switch i.kind {
	case "vms":
		if value, err := xo.Decode[xo.VM](i.raw); err == nil {
			i.vm = &value
		}
	case "hosts":
		if value, err := xo.Decode[xo.Host](i.raw); err == nil {
			i.host = &value
		}
	case "pools":
		if value, err := xo.Decode[xo.Pool](i.raw); err == nil {
			i.pool = &value
		}
	case "srs":
		if value, err := xo.Decode[xo.SR](i.raw); err == nil {
			i.sr = &value
		}
	case "networks":
		if value, err := xo.Decode[xo.Network](i.raw); err == nil {
			i.network = &value
		}
	case "tasks":
		if value, err := xo.Decode[xo.Task](i.raw); err == nil {
			i.task = &value
		}
	}
}

func (i *inspector) Hide() {
	i.seq++
	if i.statsTimer != nil {
		i.statsTimer.Stop()
		i.statsTimer = nil
	}
	if i.console != nil {
		i.console.Stop()
	}
	i.root.Hide()
}

// Shutdown closes the console session without touching the widget tree. It is
// safe to call after Fyne has stopped the event loop (Ctrl+C, last window).
func (i *inspector) Shutdown() {
	i.seq++
	if i.statsTimer != nil {
		i.statsTimer.Stop()
		i.statsTimer = nil
	}
	if i.console != nil {
		i.console.Shutdown()
	}
}

// TakeConsoleWidget detaches the live console widget from the Console tab so
// it can be shown in the mobile fullscreen overlay.
func (i *inspector) TakeConsoleWidget() fyne.CanvasObject {
	if i.console == nil || i.consoleTab == nil {
		return nil
	}
	content := i.console.Widget()
	i.consoleTab.Content = container.NewStack()
	if i.tabs != nil {
		i.tabs.Refresh()
	}
	return content
}

// RestoreConsoleWidget reattaches the console widget to its tab after leaving
// fullscreen.
func (i *inspector) RestoreConsoleWidget() {
	if i.console == nil || i.consoleTab == nil {
		return
	}
	i.consoleTab.Content = i.console.Widget()
	if i.tabs != nil {
		i.tabs.Refresh()
	}
	i.console.Widget().Refresh()
}

// SetConsoleExternal reflects the state of the VM's external console window in
// the open Console tab. When the window closes and the tab is still selected,
// the tab reconnects on its own.
func (i *inspector) SetConsoleExternal(vmID string, external bool) {
	if i.vm == nil || i.vm.ID != vmID || i.console == nil {
		return
	}
	i.console.SetExternal(external)
}

func (i *inspector) refresh() {
	if i.client != nil && i.row.ID != "" {
		i.Show(i.client, i.inv, i.kind, i.row)
	}
}

func (i *inspector) buildTabs() {
	overview := widgets.NewWheelScroll(container.NewVScroll(
		container.New(layout.NewCustomPaddedLayout(4, 14, 14, 14), i.overviewContent()))).Widget()
	config := widgets.NewWheelScroll(container.NewVScroll(
		container.New(layout.NewCustomPaddedLayout(4, 14, 14, 14), i.configContent()))).Widget()
	items := []*container.TabItem{
		container.NewTabItem(tr("Overview"), overview),
		container.NewTabItem(tr("Configuration"), config),
	}

	switch i.kind {
	case "vms":
		i.disksTab = container.NewTabItem(tr("Disks"), container.NewCenter(widget.NewLabel(tr("Open this tab to load the disks."))))
		i.networkTab = container.NewTabItem(tr("Network"), container.NewCenter(widget.NewLabel(tr("Open this tab to load the interfaces."))))
		items = append(items, i.disksTab, i.networkTab)
		if i.vm != nil {
			i.console = widgets.NewConsolePanel(i.client, i.vm.ID)
			if i.openConsoleWindow != nil {
				vm := *i.vm
				client := i.client
				configureConsoleDetach(i.console, func() {
					i.openConsoleWindow(client, vm.ID, vm.Name)
				})
			}
			if i.consoleExternal != nil && i.consoleExternal(i.vm.ID) {
				i.console.SetExternal(true)
			}
			if i.onConsoleFullscreen != nil {
				configureConsoleFullscreen(i.console, func() {
					i.onConsoleFullscreen(i.console)
				})
			}
			i.consoleTab = container.NewTabItem(tr("Console"), i.console.Widget())
			items = append(items, i.consoleTab)
		}
	case "hosts":
		items = append(items, container.NewTabItem(tr("VMs"), i.hostVMsContent()))
	}

	if i.jsonText != "" {
		items = append(items, container.NewTabItem(tr("Raw JSON"), widgets.NewJSONTextView(i.jsonText)))
	}

	i.tabs.SetItems(items)
	i.tabs.OnSelected = func(item *container.TabItem) {
		if i.console != nil {
			if item == i.consoleTab {
				i.console.Start()
			} else {
				i.console.Stop()
			}
		}
		switch item {
		case i.disksTab:
			if !i.disksDone {
				i.disksDone = true
				i.loadDisks()
			}
		case i.networkTab:
			if !i.vifsDone {
				i.vifsDone = true
				i.loadVIFs()
			}
		}
	}
	i.tabs.SelectIndex(0)
	if i.startTab != "" {
		for index, item := range items {
			if matchStartTab(item.Text, i.startTab) {
				i.tabs.SelectIndex(index)
				break
			}
		}
		i.startTab = ""
	}
	if i.statsSlot != nil {
		i.loadStats()
	}
}

func vmCreatedByText(inv *xo.Inventory, vm *xo.VM) string {
	if vm == nil {
		return ""
	}
	if vm.Creation.User == "" {
		return tr("not recorded (imported or legacy VM)")
	}
	if inv != nil {
		if user, ok := inv.User(vm.Creation.User); ok {
			return user.DisplayName()
		}
	}
	return vm.Creation.User
}

func (i *inspector) configContent() fyne.CanvasObject {
	pairsList := i.configPairs()
	body := container.NewVBox(
		widget.NewLabelWithStyle(tr("Configuration"), fyne.TextAlignLeading, fyne.TextStyle{Bold: true}),
		detailRows(pairsList),
	)
	if i.raw != nil {
		if operations := mapKeys(i.raw["current_operations"]); operations != "" {
			operation := widget.NewLabel(operations)
			operation.Wrapping = fyne.TextWrapWord
			body.Add(sectionBlock(tr("Current operations"), operation))
		}
		if operations := mapKeys(i.raw["blockedOperations"]); operations != "" {
			operation := widget.NewLabel(operations)
			operation.Wrapping = fyne.TextWrapWord
			body.Add(sectionBlock(tr("Blocked operations"), operation))
		}
	}
	return widgets.Card(body)
}

func (i *inspector) configPairs() [][2]string {
	pool := i.row.PoolID
	if i.inv != nil {
		if name := i.inv.PoolName(pool); name != "" {
			pool = name
		}
	}
	switch i.kind {
	case "vms":
		if i.vm == nil {
			return nil
		}
		return [][2]string{
			{"Name", i.vm.Name},
			{"Description", i.vm.Description},
			{"UUID", i.vm.ID},
			{"Pool", pool},
			{"Host", hostName(i.inv, i.vm.Container)},
			{"Created by", vmCreatedByText(i.inv, i.vm)},
			{"Power state", trSafe(i.vm.PowerState)},
			{"vCPUs", xo.FormatVCPUs(i.vm.CPUs.Number)},
			{"Max vCPUs", xo.FormatVCPUs(i.vm.CPUs.Max)},
			{"Cores per socket", xo.FormatVCPUs(i.vm.CoresPerSocket)},
			{"Memory", xo.FormatBytes(i.vm.Memory.Size)},
			{"Memory usage", xo.FormatBytes(i.vm.Memory.Usage)},
			{"Operating system", i.vm.OSVersion.Name},
			{"Virtualization mode", i.vm.VirtualizationMode},
			{"Secure boot", boolText(i.vm.SecureBoot)},
			{"VGA", i.vm.VGA},
			{"Video RAM", fmt.Sprintf("%s MiB", xo.FormatVCPUs(i.vm.VideoRAM))},
			{"Auto power on", boolText(i.vm.AutoPoweron)},
			{"High availability", trSafe(i.vm.HighAvailability)},
			{"Main IP", i.vm.MainIP},
			{"VIFs", fmt.Sprintf("%d", len(i.vm.VIFs))},
			{"Disks", fmt.Sprintf("%d", len(i.vm.VBDs))},
			{"Snapshots", fmt.Sprintf("%d", len(i.vm.Snapshots))},
			{"Started", xo.FormatUnix(ptrValue(i.vm.StartTime))},
			{"Installed", xo.FormatUnix(ptrValue(i.vm.InstallTime))},
			{"Tags", xo.CompactList(i.vm.Tags)},
		}
	case "hosts":
		if i.host == nil {
			return nil
		}
		return [][2]string{
			{"Name", i.host.Name},
			{"Description", i.host.Description},
			{"UUID", i.host.ID},
			{"Pool", pool},
			{"Address", i.host.Address},
			{"Hostname", i.host.Hostname},
			{"Product", i.host.ProductBrand},
			{"XCP-ng version", i.host.Version},
			{"Build", i.host.Build},
			{"Power state", trSafe(i.host.PowerState)},
			{"Enabled", boolText(i.host.Enabled)},
			{"Cores", xo.FormatVCPUs(i.host.CPUs.Cores)},
			{"Sockets", xo.FormatVCPUs(i.host.CPUs.Sockets)},
			{"Memory", xo.FormatBytes(i.host.Memory.Size)},
			{"Memory usage", xo.FormatBytes(i.host.Memory.Usage)},
			{"Resident VMs", fmt.Sprintf("%d", len(i.host.ResidentVMs))},
			{"Tags", xo.CompactList(i.host.Tags)},
		}
	case "pools":
		if i.pool == nil {
			return nil
		}
		return [][2]string{
			{"Name", i.pool.Name},
			{"Description", i.pool.Description},
			{"UUID", i.pool.ID},
			{"Master", hostName(i.inv, i.pool.Master)},
			{"Default storage", srName(i.inv, i.pool.DefaultSR)},
			{"CPU cores", xo.FormatVCPUs(i.pool.CPUs.Cores)},
			{"CPU sockets", xo.FormatVCPUs(i.pool.CPUs.Sockets)},
			{"Platform version", i.pool.PlatformVersion},
			{"High availability", boolText(i.pool.HAEnabled)},
			{"Auto power on", boolText(i.pool.AutoPoweron)},
			{"Tags", xo.CompactList(i.pool.Tags)},
		}
	case "srs":
		if i.sr == nil {
			return nil
		}
		return [][2]string{
			{"Name", i.sr.Name},
			{"Description", i.sr.Description},
			{"UUID", i.sr.ID},
			{"Pool", pool},
			{"Type", i.sr.SRType},
			{"Content", i.sr.ContentType},
			{"Allocation", i.sr.AllocationStrategy},
			{"Size", xo.FormatBytes(i.sr.Size)},
			{"Physical usage", xo.FormatBytes(i.sr.PhysicalUsage)},
			{"Usage", xo.FormatBytes(i.sr.Usage)},
			{"Shared", boolText(i.sr.Shared)},
			{"Maintenance", boolText(i.sr.InMaintenanceMode)},
			{"Container", i.sr.Container},
			{"Tags", xo.CompactList(i.sr.Tags)},
		}
	case "networks":
		if i.network == nil {
			return nil
		}
		return [][2]string{
			{"Name", i.network.Name},
			{"Description", i.network.Description},
			{"UUID", i.network.ID},
			{"Pool", pool},
			{"Bridge", i.network.Bridge},
			{"MTU", xo.FormatVCPUs(i.network.MTU)},
			{"Automatic", boolText(i.network.Automatic)},
			{"Bonded", boolText(i.network.IsBonded)},
			{"Default locked", boolText(i.network.DefaultIsLocked)},
			{"VIFs", fmt.Sprintf("%d", len(i.network.VIFs))},
			{"PIFs", fmt.Sprintf("%d", len(i.network.PIFs))},
			{"Tags", xo.CompactList(i.network.Tags)},
		}
	case "tasks":
		if i.task == nil {
			return nil
		}
		return [][2]string{
			{"Name", xo.TaskTitle(*i.task)},
			{"ID", i.task.ID},
			{"Status", trSafe(i.task.Status)},
			{"Method", i.task.Method},
			{"Object type", trSafe(i.task.Properties.ObjectType)},
			{"Object ID", i.task.Properties.ObjectID},
			{"Progress", xo.TaskProgress(*i.task)},
			{"Started", xo.FormatUnixMilli(i.task.Start)},
			{"Finished", xo.FormatUnixMilli(i.task.End)},
			{"Duration", xo.TaskDuration(*i.task)},
		}
	default:
		return nil
	}
}

// inlineActionLayout places a compact action immediately after a label while
// allowing the label to truncate when space is tight.
type inlineActionLayout struct {
	actionSize fyne.Size
	gap        float32
}

func (l inlineActionLayout) Layout(objects []fyne.CanvasObject, size fyne.Size) {
	if len(objects) != 2 {
		return
	}
	label, action := objects[0], objects[1]
	actionSize := l.actionSize
	if actionSize.Width == 0 || actionSize.Height == 0 {
		actionSize = action.MinSize()
	}
	labelMin := label.MinSize()
	available := max(size.Width-actionSize.Width-l.gap, 0)
	textWidth := labelMin.Width
	if textLabel, ok := label.(*widget.Label); ok && textLabel.Text != "" && fyne.CurrentApp() != nil {
		fontSize := theme.TextSize()
		if textLabel.SizeName != "" {
			fontSize = textLabel.Theme().Size(textLabel.SizeName)
		}
		if measured, _ := fyne.CurrentApp().Driver().RenderedTextSize(
			textLabel.Text, fontSize, textLabel.TextStyle, nil); measured.Width > 0 {
			textWidth = measured.Width + theme.InnerPadding()*2 + theme.Padding()
		}
	}
	labelWidth := min(max(textWidth, labelMin.Width), available)
	label.Resize(fyne.NewSize(labelWidth, labelMin.Height))
	label.Move(fyne.NewPos(0, (size.Height-labelMin.Height)/2))
	action.Resize(actionSize)
	action.Move(fyne.NewPos(labelWidth+l.gap, (size.Height-actionSize.Height)/2))
}

func (l inlineActionLayout) MinSize(objects []fyne.CanvasObject) fyne.Size {
	if len(objects) != 2 {
		return fyne.Size{}
	}
	labelMin := objects[0].MinSize()
	actionSize := l.actionSize
	if actionSize.Width == 0 || actionSize.Height == 0 {
		actionSize = objects[1].MinSize()
	}
	return fyne.NewSize(labelMin.Width+l.gap+actionSize.Width, max(labelMin.Height, actionSize.Height))
}

// matchStartTab resolves the CLI -tab value against a localised tab label.
func matchStartTab(label, wanted string) bool {
	wanted = strings.ToLower(strings.TrimSpace(wanted))
	if wanted == "" {
		return false
	}
	if strings.ToLower(strings.TrimSpace(label)) == wanted {
		return true
	}
	for _, key := range []string{"Overview", "Configuration", "Disks", "Network", "Console", "VMs", "Raw JSON"} {
		if strings.ToLower(key) == wanted && strings.TrimSpace(label) == tr(key) {
			return true
		}
	}
	return false
}
