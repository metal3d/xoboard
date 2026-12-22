package ui

import (
	"fmt"
	"image/color"
	"strings"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/layout"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"
	xcontainer "fyne.io/x/fyne/container"

	"github.com/metal3d/xoboard/internal/ui/widgets"
	"github.com/metal3d/xoboard/internal/xo"
)

var _ widgets.Component = (*overview)(nil)

type overview struct {
	root fyne.CanvasObject

	title    *widget.Label
	subtitle *widget.Label
	status   *widget.Label

	kpis map[string]*widgets.KPI

	attention *fyne.Container
	hosts     *fyne.Container
	storage   *fyne.Container
	tasks     *fyne.Container

	onNavigate func(kind, name string)
	onRefresh  func()
}

func newOverview(onNavigate func(kind, name string), onRefresh func()) *overview {
	o := &overview{
		kpis:       map[string]*widgets.KPI{},
		onNavigate: onNavigate,
		onRefresh:  onRefresh,
	}

	o.title = widget.NewLabel(tr("Infrastructure overview"))
	o.title.SizeName = theme.SizeNameHeadingText
	o.title.TextStyle = fyne.TextStyle{Bold: true}
	o.title.Wrapping = fyne.TextWrapWord
	o.subtitle = widget.NewLabel("")
	o.subtitle.SizeName = theme.SizeNameCaptionText
	o.subtitle.Importance = widget.LowImportance
	o.subtitle.Wrapping = fyne.TextWrapWord
	o.status = widget.NewLabel("")
	o.status.SizeName = theme.SizeNameCaptionText
	o.status.Importance = widget.LowImportance

	refreshBtn := widget.NewButtonWithIcon("", theme.ViewRefreshIcon(), func() {
		if o.onRefresh != nil {
			o.onRefresh()
		}
	})
	refreshBtn.Importance = widget.LowImportance

	header := container.NewBorder(nil, nil, nil, container.NewCenter(container.NewHBox(o.status, refreshBtn)),
		container.NewVBox(o.title, o.subtitle))

	kpiDefs := []struct{ id, caption string }{
		{"vms", "virtual machines"},
		{"hosts", "hosts online"},
		{"vcpus", "vCPUs allocated"},
		{"memory", "memory allocated"},
		{"storage", "storage used"},
		{"pools", "pools"},
	}
	kpiCards := make([]fyne.CanvasObject, 0, len(kpiDefs))
	for _, def := range kpiDefs {
		card := widgets.NewKPI(tr(def.caption))
		card.Set("—", "", widget.MediumImportance)
		kpiCards = append(kpiCards, responsiveCard(card))
		o.kpis[def.id] = card
	}
	kpiConfig := new(xcontainer.ResponsiveConfig)
	for _, card := range kpiCards {
		kpiConfig.SetRatios(card,
			xcontainer.RatioHalf,
			xcontainer.RatioHalf,
			xcontainer.RatioOneThird,
			xcontainer.RatioOneThird,
			xcontainer.RatioOneThird,
			xcontainer.RatioOneThird,
		)
	}
	kpiGrid := xcontainer.NewResponsive(kpiConfig, kpiCards...)

	o.attention = container.NewVBox()
	o.hosts = container.NewVBox()
	o.storage = container.NewVBox()
	o.tasks = container.NewVBox()

	attentionCard := responsiveFullWidth(widgets.Card(container.NewVBox(
		widget.NewLabelWithStyle(tr("Needs attention"), fyne.TextAlignLeading, fyne.TextStyle{Bold: true}),
		o.attention,
	)))
	hostsCard := widgets.Card(container.NewVBox(
		widget.NewLabelWithStyle(tr("Hosts"), fyne.TextAlignLeading, fyne.TextStyle{Bold: true}),
		o.hosts,
	))
	storageCard := widgets.Card(container.NewVBox(
		widget.NewLabelWithStyle(tr("Storage"), fyne.TextAlignLeading, fyne.TextStyle{Bold: true}),
		o.storage,
	))
	tasksCard := responsiveFullWidth(widgets.Card(container.NewVBox(
		widget.NewLabelWithStyle(tr("Recent tasks"), fyne.TextAlignLeading, fyne.TextStyle{Bold: true}),
		o.tasks,
	)))
	hostsCell := responsiveCard(hostsCard)
	storageCell := responsiveCard(storageCard)
	pairConfig := new(xcontainer.ResponsiveConfig)
	pairConfig.SetRatios(hostsCell,
		xcontainer.RatioFull, xcontainer.RatioFull,
		xcontainer.RatioHalf, xcontainer.RatioHalf,
		xcontainer.RatioHalf, xcontainer.RatioHalf,
	)
	pairConfig.SetRatios(storageCell,
		xcontainer.RatioFull, xcontainer.RatioFull,
		xcontainer.RatioHalf, xcontainer.RatioHalf,
		xcontainer.RatioHalf, xcontainer.RatioHalf,
	)
	hostsGrid := xcontainer.NewResponsive(pairConfig, hostsCell, storageCell)

	body := container.New(layout.NewCustomPaddedVBoxLayout(14),
		header,
		kpiGrid,
		attentionCard,
		hostsGrid,
		tasksCard,
	)
	o.root = newReflowScroll(container.New(layout.NewCustomPaddedLayout(18, 24, 9, 9), body))
	return o
}

var _ fyne.Widget = (*reflowScroll)(nil)

// responsiveCard wraps a card in a small inset. The fyne-x responsive layout
// spaces objects with theme.Padding (4 px); adding 5 px on each side gives the
// 14 px visual gap used by the rest of the overview.
func responsiveCard(card fyne.CanvasObject) fyne.CanvasObject {
	const inset = float32(5)
	return container.New(layout.NewCustomPaddedLayout(inset, inset, inset, inset), card)
}

// responsiveFullWidth applies the same horizontal inset as a responsive cell
// without adding vertical space, so a full-width card lines up with the grid.
func responsiveFullWidth(card fyne.CanvasObject) fyne.CanvasObject {
	const inset = float32(5)
	return container.New(layout.NewCustomPaddedLayout(0, 0, inset, inset), card)
}

// reflowScroll is a vertical scroll that measures its content again after a
// resize. Fyne sizes a scroll content from its MinSize before laying out the
// children; a responsive container changes its row count during that layout, so the
// content height is stale until the scroll measures it a second time.
type reflowScroll struct {
	widget.BaseWidget
	scroll *container.Scroll
	root   fyne.CanvasObject
}

func newReflowScroll(content fyne.CanvasObject) *reflowScroll {
	scroll := container.NewVScroll(content)
	s := &reflowScroll{
		scroll: scroll,
		root:   widgets.NewWheelScroll(scroll).Widget(),
	}
	s.ExtendBaseWidget(s)
	return s
}

func (s *reflowScroll) CreateRenderer() fyne.WidgetRenderer {
	return widget.NewSimpleRenderer(s.root)
}

func (s *reflowScroll) Resize(size fyne.Size) {
	s.BaseWidget.Resize(size)
	s.root.Resize(size)
	if s.scroll.Content == nil {
		return
	}

	// The first pass laid the responsive children out at the new width. Only
	// reflow when their measured size no longer matches the content size: the
	// second pass used to run on every frame of an interactive resize and
	// refreshed the whole overview tree through Scroll.Refresh.
	want := s.scroll.Content.MinSize()
	scrollSize := s.scroll.Size()
	want = fyne.NewSize(max(want.Width, scrollSize.Width), max(want.Height, scrollSize.Height))
	if s.scroll.Content.Size() != want {
		s.scroll.Refresh()
	}
}

func (o *overview) Widget() fyne.CanvasObject {
	return o.root
}

func (o *overview) SetContext(server, user, pool string) {
	parts := make([]string, 0, 3)
	for _, part := range []string{server, user, pool} {
		if part != "" {
			parts = append(parts, part)
		}
	}
	o.subtitle.SetText(strings.Join(parts, "  ·  "))
}

func (o *overview) Reset() {
	for _, kpi := range o.kpis {
		kpi.Set("—", "", widget.MediumImportance)
	}
	o.attention.Objects = nil
	o.attention.Refresh()
	o.hosts.Objects = nil
	o.hosts.Refresh()
	o.storage.Objects = nil
	o.storage.Refresh()
	o.tasks.Objects = nil
	o.tasks.Refresh()
	o.status.SetText("")
}

func (o *overview) SetLoading(loading bool) {
	if loading {
		o.status.SetText(tr("Refreshing…"))
	} else {
		o.status.SetText("")
	}
}

func (o *overview) SetError(err error) {
	o.attention.Objects = []fyne.CanvasObject{
		container.NewHBox(statusDot(xo.ToneBad), widget.NewLabel(xo.FriendlyError(err))),
	}
	o.attention.Refresh()
}

func (o *overview) SetMessage(text string) {
	o.attention.Objects = []fyne.CanvasObject{mutedLabel(text)}
	o.attention.Refresh()
}

func (o *overview) SetInventory(inv *xo.Inventory, poolID string) {
	if inv == nil {
		return
	}
	snap := xo.SnapshotFor(inv, poolID)

	value, detail, importance := vmKPI(snap)
	o.setKPI("vms", value, detail, importance)
	value, detail, importance = hostKPI(snap)
	o.setKPI("hosts", value, detail, importance)
	value, detail, importance = vcpuKPI(snap)
	o.setKPI("vcpus", value, detail, importance)
	value, detail, importance = memoryKPI(snap)
	o.setKPI("memory", value, detail, importance)
	value, detail, importance = storageKPI(snap)
	o.setKPI("storage", value, detail, importance)
	o.kpis["pools"].Set(fmt.Sprintf("%d", snap.Pools), tr("visible pools"), widget.MediumImportance)

	o.renderAttention(snap)
	o.renderHosts(snap)
	o.renderStorage(inv, poolID)
	o.renderTasks(inv, poolID)
}

func (o *overview) setKPI(id string, value, detail string, importance widget.Importance) {
	if kpi := o.kpis[id]; kpi != nil {
		kpi.Set(value, detail, importance)
	}
}

func vmKPI(snap xo.Snapshot) (string, string, widget.Importance) {
	detail := tr("all running")
	switch {
	case snap.VMsPaused > 0 && snap.VMsHalted > 0:
		detail = trf("%d paused · %d halted", snap.VMsPaused, snap.VMsHalted)
	case snap.VMsPaused > 0:
		detail = trf("%d paused or suspended", snap.VMsPaused)
	case snap.VMsHalted > 0:
		detail = trf("%d halted", snap.VMsHalted)
	case snap.VMsTotal == 0:
		detail = tr("no VM visible")
	}
	return fmt.Sprintf("%d/%d", snap.VMsRunning, snap.VMsTotal), detail, kpiImportance(snap.VMsTone)
}

func hostKPI(snap xo.Snapshot) (string, string, widget.Importance) {
	detail := tr("all online and enabled")
	if notReady := snap.HostsTotal - snap.HostsOnline; notReady > 0 {
		detail = trf("%d offline or disabled", notReady)
	}
	return fmt.Sprintf("%d/%d", snap.HostsOnline, snap.HostsTotal), detail, kpiImportance(snap.HostsTone)
}

func vcpuKPI(snap xo.Snapshot) (string, string, widget.Importance) {
	value := xo.FormatVCPUs(snap.VCPUsAllocated)
	detail := tr("no physical core reported")
	importance := widget.MediumImportance
	if snap.HostCores > 0 {
		ratio := snap.VCPUsAllocated / snap.HostCores
		detail = trf("%s physical cores · %s×", xo.FormatVCPUs(snap.HostCores), trimRatio(ratio))
		if ratio > 2 {
			importance = widget.WarningImportance
		}
	}
	return value, detail, importance
}

func memoryKPI(snap xo.Snapshot) (string, string, widget.Importance) {
	value := xo.FormatBytes(snap.MemAllocated)
	detail := tr("host memory unknown")
	importance := widget.MediumImportance
	if snap.MemHostTotal > 0 {
		detail = trf("of %s host RAM · %s", xo.FormatBytes(snap.MemHostTotal), xo.FormatPercent(snap.MemRatio*100))
		if snap.MemRatio > 1 {
			importance = widget.WarningImportance
		}
	}
	return value, detail, importance
}

func storageKPI(snap xo.Snapshot) (string, string, widget.Importance) {
	if snap.SRTotal <= 0 {
		return "—", tr("no sized storage repository"), widget.MediumImportance
	}
	pct := xo.UsagePercent(snap.SRUsed, snap.SRTotal)
	return xo.FormatPercent(pct), trf("%s of %s", xo.FormatBytes(snap.SRUsed), xo.FormatBytes(snap.SRTotal)), kpiImportance(xo.UsageTone(pct))
}

func kpiImportance(tone xo.Tone) widget.Importance {
	switch tone {
	case xo.ToneBad:
		return widget.DangerImportance
	case xo.ToneWarn:
		return widget.WarningImportance
	case xo.ToneOK, xo.ToneInfo:
		return widget.SuccessImportance
	default:
		return widget.MediumImportance
	}
}

func (o *overview) renderAttention(snap xo.Snapshot) {
	rows := make([]fyne.CanvasObject, 0, len(snap.Attention)+1)
	for _, problem := range snap.Attention {
		problem := problem
		btn := widget.NewButton(trSafe(problem.Kind)+" · "+problem.Name, func() {
			if o.onNavigate != nil {
				o.onNavigate(problem.Kind, problem.Name)
			}
		})
		btn.Alignment = widget.ButtonAlignLeading
		btn.Importance = widget.LowImportance
		reason := problem.Reason
		if problem.Pool != "" {
			reason += " · " + problem.Pool
		}
		reasonLabel := widget.NewLabel(reason)
		reasonLabel.Wrapping = fyne.TextWrapWord
		reasonLabel.SizeName = theme.SizeNameCaptionText
		reasonLabel.Importance = widget.LowImportance
		rows = append(rows, container.NewBorder(nil, nil,
			container.NewHBox(statusDot(problem.Tone), btn), nil, reasonLabel))
	}
	if len(rows) == 0 {
		rows = append(rows, container.NewHBox(
			statusDot(xo.ToneOK),
			widget.NewLabel(tr("All resources look healthy.")),
		))
	}
	o.attention.Objects = rows
	o.attention.Refresh()
}

func (o *overview) renderHosts(snap xo.Snapshot) {
	rows := make([]fyne.CanvasObject, 0, len(snap.HostRows))
	for _, host := range snap.HostRows {
		tone := xo.ToneOK
		if !host.Online {
			tone = xo.ToneBad
		} else if !host.Enabled {
			tone = xo.ToneWarn
		}
		name := widget.NewLabel(host.Name)
		name.TextStyle = fyne.TextStyle{Bold: true}
		name.Truncation = fyne.TextTruncateEllipsis
		pool := mutedLabel(host.Pool)
		pool.Truncation = fyne.TextTruncateEllipsis
		head := container.NewBorder(nil, nil,
			statusDot(tone),
			mutedLabel(trf("%d VMs", host.VMs)),
			name,
		)

		cpuValue := "—"
		if host.HasCPU {
			cpuValue = xo.FormatPercent(host.CPUPct)
		}
		usage := container.NewGridWithColumns(2,
			hostUsageBlock(tr("CPU"), cpuValue, host.CPUPct, host.HasCPU),
			hostUsageBlock(tr("MEM"), xo.FormatPercent(host.MemPct), host.MemPct, true),
		)
		rows = append(rows, container.NewVBox(head, pool, usage))
	}
	if len(rows) == 0 {
		rows = append(rows, mutedLabel(tr("No host reported by this pool.")))
	}
	o.hosts.Objects = rows
	o.hosts.Refresh()
}

func (o *overview) renderStorage(inv *xo.Inventory, poolID string) {
	srs := xo.TopStorage(inv, poolID, 5)
	rows := make([]fyne.CanvasObject, 0, len(srs))
	for _, sr := range srs {
		pct := xo.UsagePercent(xo.UsedValue(sr), sr.Size)
		name := widget.NewLabel(sr.Name)
		name.TextStyle = fyne.TextStyle{Bold: true}
		name.Truncation = fyne.TextTruncateEllipsis
		meter := widgets.NewMeter(pct / 100)
		meter.Color = meterColor(pct)
		head := container.NewBorder(nil, nil, nil,
			widget.NewLabelWithStyle(xo.FormatPercent(pct), fyne.TextAlignTrailing, fyne.TextStyle{Bold: true}),
			name,
		)
		detail := fmt.Sprintf("%s / %s", xo.FormatBytes(xo.UsedValue(sr)), xo.FormatBytes(sr.Size))
		rows = append(rows, container.NewVBox(head, meter, mutedLabel(detail)))
	}
	if len(rows) == 0 {
		rows = append(rows, mutedLabel(tr("No sized storage repository.")))
	}
	o.storage.Objects = rows
	o.storage.Refresh()
}

func (o *overview) renderTasks(inv *xo.Inventory, poolID string) {
	tasks := xo.RecentTasks(inv, poolID, 6)
	rows := make([]fyne.CanvasObject, 0, len(tasks))
	for _, task := range tasks {
		title := widget.NewLabel(xo.TaskTitle(task))
		title.TextStyle = fyne.TextStyle{Bold: true}
		title.Truncation = fyne.TextTruncateEllipsis
		head := container.NewBorder(nil, nil,
			statusDot(xo.TaskTone(task.Status)),
			mutedLabel(trSafe(task.Status)),
			title,
		)
		target := mutedLabel(xo.TaskTarget(inv, task))
		target.Truncation = fyne.TextTruncateEllipsis
		sub := container.NewBorder(nil, nil, nil,
			mutedLabel(xo.FormatSince(time.UnixMilli(int64(task.Start)))),
			target,
		)
		rows = append(rows, container.NewVBox(head, sub))
	}
	if len(rows) == 0 {
		rows = append(rows, mutedLabel(tr("No task recorded.")))
	}
	o.tasks.Objects = rows
	o.tasks.Refresh()
}

// hostUsageBlock fills one half of the host row: a small label, a meter that
// expands to the available width, and the value on the right.
func hostUsageBlock(label, value string, percent float64, available bool) fyne.CanvasObject {
	meter := widgets.NewMeter(0)
	if available {
		meter.SetValue(percent / 100)
		meter.Color = meterColor(percent)
	}
	labelBox := container.New(layout.NewGridWrapLayout(fyne.NewSize(34, 20)), mutedLabel(label))
	valueBox := container.New(layout.NewGridWrapLayout(fyne.NewSize(38, 20)), mutedLabel(value))
	return container.NewBorder(nil, nil, labelBox, valueBox, meter)
}

func meterColor(pct float64) color.Color {
	return ToneColor(xo.UsageTone(pct))
}

func trimRatio(value float64) string {
	if value >= 10 {
		return fmt.Sprintf("%.0f", value)
	}
	return strings.TrimSuffix(fmt.Sprintf("%.1f", value), ".0")
}
