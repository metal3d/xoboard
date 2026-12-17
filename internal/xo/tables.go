package xo

import (
	"cmp"
	"fmt"
	"maps"
	"slices"
	"strings"
	"time"

	"github.com/metal3d/xoboard/internal/i18n"
)

// Table options are applied by the list views. Text filtering happens in the
// UI so the raw table stays cheap to rebuild.
type TableFilter struct {
	PoolID string
}

// VMsTable renders the VM list.
func VMsTable(inv *Inventory, filter TableFilter) Table {
	rows := make([]Row, 0, len(inv.VMs))
	var running int
	var vcpus, memory float64
	for _, vm := range inv.VMs {
		if !matchPool(vm.Pool, filter.PoolID) {
			continue
		}
		if strings.EqualFold(vm.PowerState, "Running") {
			running++
		}
		vcpus += vm.CPUs.Number
		memory += vm.Memory.Size
		creator := vm.Creation.User
		if user, ok := inv.User(vm.Creation.User); ok {
			creator = strings.TrimSpace(strings.Join([]string{
				user.DisplayName(), user.Username, user.Email,
			}, " "))
		}
		rows = append(rows, Row{
			ID:         vm.ID,
			Name:       vm.Name,
			PoolID:     vm.Pool,
			SearchText: creator,
			Tone:       PowerTone(vm.PowerState),
			Cells: []Cell{
				{Text: vm.Name, Bold: true},
				{Text: i18n.TSafe(vm.PowerState), Tone: PowerTone(vm.PowerState), Dot: true},
				{Text: FormatVCPUs(vm.CPUs.Number)},
				{Text: memoryCell(vm.Memory.Usage, vm.Memory.Size), Tone: UsageTone(UsagePercent(vm.Memory.Usage, vm.Memory.Size))},
				{Text: mainAddress(vm)},
				{Text: hostCell(inv, vm)},
				{Text: inv.PoolName(vm.Pool)},
				{Text: CompactList(vm.Tags)},
			},
		})
	}
	sortRows(rows)

	return Table{
		Columns: []Column{
			{Title: i18n.T("Name"), Width: 190},
			{Title: i18n.T("State"), Width: 125},
			{Title: i18n.T("vCPUs"), Width: 75},
			{Title: i18n.T("Memory (used / size)"), Width: 215},
			{Title: i18n.T("IP address"), Width: 130},
			{Title: i18n.T("Host"), Width: 140},
			{Title: i18n.T("Pool"), Width: 140},
			{Title: i18n.T("Tags"), Width: 140},
		},
		Rows: rows,
		Summary: i18n.Tf("%d running · %s vCPUs · %s allocated",
			running, FormatVCPUs(vcpus), FormatBytes(memory)),
	}
}

// HostsTable renders the host list.
func HostsTable(inv *Inventory, filter TableFilter) Table {
	rows := make([]Row, 0, len(inv.Hosts))
	var cores, memory float64
	for _, host := range inv.Hosts {
		if !matchPool(host.Pool, filter.PoolID) {
			continue
		}
		cores += host.CPUs.Cores * max(host.CPUs.Sockets, 1)
		memory += host.Memory.Size
		memPct := UsagePercent(host.Memory.Usage, host.Memory.Size)
		state := i18n.TSafe(host.PowerState)
		if !host.Enabled {
			state += " · " + i18n.T("disabled")
		}
		rows = append(rows, Row{
			ID:     host.ID,
			Name:   host.Name,
			PoolID: host.Pool,
			Tone:   HostTone(host),
			Cells: []Cell{
				{Text: host.Name, Bold: true},
				{Text: state, Tone: HostTone(host), Dot: true},
				{Text: FormatVCPUs(host.CPUs.Cores * max(host.CPUs.Sockets, 1))},
				{Text: memoryCell(host.Memory.Usage, host.Memory.Size), Tone: UsageTone(memPct)},
				{Text: fmt.Sprintf("%d", len(host.ResidentVMs))},
				{Text: host.Address},
				{Text: host.Version},
				{Text: inv.PoolName(host.Pool)},
			},
		})
	}
	sortRows(rows)

	return Table{
		Columns: []Column{
			{Title: i18n.T("Name"), Width: 200},
			{Title: i18n.T("State"), Width: 190},
			{Title: i18n.T("Cores"), Width: 75},
			{Title: i18n.T("Memory (used / size)"), Width: 210},
			{Title: i18n.T("VMs"), Width: 65},
			{Title: i18n.T("Address"), Width: 140},
			{Title: i18n.T("XCP-ng"), Width: 90},
			{Title: i18n.T("Pool"), Width: 170},
		},
		Rows:    rows,
		Summary: i18n.Tf("%s cores · %s RAM", FormatVCPUs(cores), FormatBytes(memory)),
	}
}

// PoolsTable renders the pool list.
func PoolsTable(inv *Inventory, filter TableFilter) Table {
	rows := make([]Row, 0, len(inv.Pools))
	for _, pool := range inv.Pools {
		if filter.PoolID != "" && pool.ID != filter.PoolID {
			continue
		}
		ha := i18n.T("no")
		if pool.HAEnabled {
			ha = i18n.T("yes")
		}
		rows = append(rows, Row{
			ID:     pool.ID,
			Name:   pool.Name,
			PoolID: pool.ID,
			Cells: []Cell{
				{Text: pool.Name, Bold: true},
				{Text: inv.HostName(pool.Master)},
				{Text: i18n.Tf("%s cores", FormatVCPUs(pool.CPUs.Cores))},
				{Text: inv.SRName(pool.DefaultSR)},
				{Text: ha},
				{Text: pool.PlatformVersion},
				{Text: pool.Description},
			},
		})
	}
	sortRows(rows)

	return Table{
		Columns: []Column{
			{Title: i18n.T("Name"), Width: 220},
			{Title: i18n.T("Master"), Width: 170},
			{Title: i18n.T("CPU"), Width: 90},
			{Title: i18n.T("Default storage"), Width: 190},
			{Title: i18n.T("HA"), Width: 60},
			{Title: i18n.T("Platform"), Width: 90},
			{Title: i18n.TSafe("Description"), Width: 220},
		},
		Rows:    rows,
		Summary: i18n.Tf("%d pool(s)", len(rows)),
	}
}

// SRsTable renders the storage repository list.
func SRsTable(inv *Inventory, filter TableFilter) Table {
	rows := make([]Row, 0, len(inv.SRs))
	var used, total float64
	for _, sr := range inv.SRs {
		if !matchPool(sr.Pool, filter.PoolID) {
			continue
		}
		size := sr.Size
		if size > 0 {
			total += size
			if sr.PhysicalUsage > 0 {
				used += sr.PhysicalUsage
			} else {
				used += sr.Usage
			}
		}
		pct := UsagePercent(UsedValue(sr), size)
		state := i18n.T("ready")
		tone := ToneOK
		switch {
		case sr.InMaintenanceMode:
			state = i18n.T("maintenance")
			tone = ToneWarn
		case size <= 0:
			state = i18n.T("unknown")
			tone = ToneMuted
		}
		rows = append(rows, Row{
			ID:     sr.ID,
			Name:   sr.Name,
			PoolID: sr.Pool,
			Tone:   tone,
			Cells: []Cell{
				{Text: sr.Name, Bold: true},
				{Text: state, Tone: tone, Dot: true},
				{Text: sr.SRType},
				{Text: sr.ContentType},
				{Text: sizeCell(sr)},
				{Text: usageCell(UsedValue(sr), size), Tone: UsageTone(pct)},
				{Text: containerCell(inv, sr)},
				{Text: inv.PoolName(sr.Pool)},
			},
		})
	}
	sortRows(rows)

	return Table{
		Columns: []Column{
			{Title: i18n.T("Name"), Width: 220},
			{Title: i18n.T("State"), Width: 145},
			{Title: i18n.T("Type"), Width: 90},
			{Title: i18n.T("Content"), Width: 80},
			{Title: i18n.T("Size"), Width: 100},
			{Title: i18n.T("Used"), Width: 170},
			{Title: i18n.T("Host"), Width: 155},
			{Title: i18n.T("Pool"), Width: 170},
		},
		Rows:    rows,
		Summary: i18n.Tf("%s used of %s", FormatBytes(used), FormatBytes(total)),
	}
}

// NetworksTable renders the network list.
func NetworksTable(inv *Inventory, filter TableFilter) Table {
	rows := make([]Row, 0, len(inv.Networks))
	for _, network := range inv.Networks {
		if !matchPool(network.Pool, filter.PoolID) {
			continue
		}
		state := i18n.T("private")
		tone := ToneNeutral
		switch {
		case network.IsBonded:
			state = i18n.T("bonded")
			tone = ToneInfo
		case network.Automatic:
			state = i18n.T("automatic")
			tone = ToneOK
		}
		rows = append(rows, Row{
			ID:     network.ID,
			Name:   network.Name,
			PoolID: network.Pool,
			Tone:   tone,
			Cells: []Cell{
				{Text: network.Name, Bold: true},
				{Text: state, Tone: tone, Dot: true},
				{Text: network.Bridge},
				{Text: FormatVCPUs(network.MTU)},
				{Text: fmt.Sprintf("%d", len(network.VIFs))},
				{Text: fmt.Sprintf("%d", len(network.PIFs))},
				{Text: boolCell(network.DefaultIsLocked)},
				{Text: inv.PoolName(network.Pool)},
			},
		})
	}
	sortRows(rows)

	return Table{
		Columns: []Column{
			{Title: i18n.T("Name"), Width: 250},
			{Title: i18n.T("Kind"), Width: 135},
			{Title: i18n.T("Bridge"), Width: 120},
			{Title: i18n.T("MTU"), Width: 70},
			{Title: i18n.T("VIFs"), Width: 60},
			{Title: i18n.T("PIFs"), Width: 60},
			{Title: i18n.T("Locked"), Width: 95},
			{Title: i18n.T("Pool"), Width: 170},
		},
		Rows:    rows,
		Summary: i18n.Tf("%d network(s)", len(rows)),
	}
}

// TasksTable renders the recent task list.
func TasksTable(inv *Inventory, filter TableFilter) Table {
	rows := make([]Row, 0, len(inv.Tasks))
	for _, task := range inv.Tasks {
		if !matchPool(TaskPool(inv, task), filter.PoolID) {
			continue
		}
		name := TaskTitle(task)
		rows = append(rows, Row{
			ID:   task.ID,
			Name: name,
			Tone: TaskTone(task.Status),
			Cells: []Cell{
				{Text: name, Bold: true},
				{Text: i18n.TSafe(task.Status), Tone: TaskTone(task.Status), Dot: true},
				{Text: TaskTarget(inv, task)},
				{Text: FormatUnixMilli(task.Start)},
				{Text: TaskDuration(task)},
				{Text: TaskProgress(task)},
			},
		})
	}

	return Table{
		Columns: []Column{
			{Title: i18n.T("Task"), Width: 285},
			{Title: i18n.T("State"), Width: 125},
			{Title: i18n.T("Object"), Width: 220},
			{Title: i18n.T("Started"), Width: 180},
			{Title: i18n.T("Duration"), Width: 90},
			{Title: i18n.T("Progress"), Width: 110},
		},
		Rows:    rows,
		Summary: i18n.Tf("%d task(s)", len(rows)),
	}
}

// TopStorage returns the most utilised storage repositories, largest first.
func TopStorage(inv *Inventory, poolID string, limit int) []SR {
	srs := make([]SR, 0, len(inv.SRs))
	for _, sr := range inv.SRs {
		if !matchPool(sr.Pool, poolID) || sr.Size <= 0 {
			continue
		}
		srs = append(srs, sr)
	}
	slices.SortStableFunc(srs, func(a, b SR) int {
		return cmp.Compare(UsagePercent(UsedValue(b), b.Size), UsagePercent(UsedValue(a), a.Size))
	})
	if limit > 0 && len(srs) > limit {
		srs = srs[:limit]
	}
	return srs
}

// RecentTasks returns the most recent tasks, newest first.
func RecentTasks(inv *Inventory, poolID string, limit int) []Task {
	tasks := make([]Task, 0, len(inv.Tasks))
	for _, task := range inv.Tasks {
		if !matchPool(TaskPool(inv, task), poolID) {
			continue
		}
		tasks = append(tasks, task)
	}
	slices.SortStableFunc(tasks, func(a, b Task) int {
		return cmp.Compare(b.Start, a.Start)
	})
	if limit > 0 && len(tasks) > limit {
		tasks = tasks[:limit]
	}
	return tasks
}

func matchPool(poolID, filter string) bool {
	return filter == "" || poolID == "" || poolID == filter
}

func sortRows(rows []Row) {
	slices.SortStableFunc(rows, func(a, b Row) int {
		return strings.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name))
	})
}

func memoryCell(usage, size float64) string {
	if size <= 0 {
		return "—"
	}
	if usage <= 0 {
		return FormatBytes(size)
	}
	return fmt.Sprintf("%s / %s", FormatBytes(usage), FormatBytes(size))
}

func mainAddress(vm VM) string {
	if vm.MainIP != "" {
		return vm.MainIP
	}
	keys := slices.Sorted(maps.Keys(vm.Addresses))
	for _, key := range keys {
		if strings.Contains(key, "ipv4") || strings.HasSuffix(key, "/ip") {
			return vm.Addresses[key]
		}
	}
	return "—"
}

func hostCell(inv *Inventory, vm VM) string {
	if name := inv.HostName(vm.Container); name != "" {
		return name
	}
	if vm.Container != "" {
		return ShortID(vm.Container)
	}
	return "—"
}

func containerCell(inv *Inventory, sr SR) string {
	if name := inv.HostName(sr.Container); name != "" {
		return name
	}
	if name := inv.PoolName(sr.Container); name != "" {
		return i18n.Tf("%s (pool)", name)
	}
	if sr.Container != "" {
		return ShortID(sr.Container)
	}
	return "—"
}

// UsedValue returns the space used in an SR, preferring the physical usage
// when the storage backend reports it.
func UsedValue(sr SR) float64 {
	if sr.PhysicalUsage > 0 {
		return sr.PhysicalUsage
	}
	return sr.Usage
}

func sizeCell(sr SR) string {
	if sr.Size <= 0 {
		return "—"
	}
	return FormatBytes(sr.Size)
}

func usageCell(used, total float64) string {
	if total <= 0 {
		return "—"
	}
	return fmt.Sprintf("%s (%s)", FormatBytes(used), FormatPercent(UsagePercent(used, total)))
}

func boolCell(value bool) string {
	if value {
		return i18n.T("yes")
	}
	return i18n.T("no")
}

func TaskTitle(task Task) string {
	if task.Properties.Name != "" {
		return task.Properties.Name
	}
	if task.Name != "" {
		return task.Name
	}
	if task.Method != "" {
		return task.Method
	}
	return i18n.Tf("Task %s", ShortID(task.ID))
}

func TaskTarget(inv *Inventory, task Task) string {
	kind := task.Properties.ObjectType
	if kind == "" {
		return "—"
	}
	label := taskObjectLabel(kind)
	name := ""
	switch strings.ToLower(kind) {
	case "vm":
		name = inv.VMName(task.Properties.ObjectID)
	case "host":
		name = inv.HostName(task.Properties.ObjectID)
	case "sr":
		name = inv.SRName(task.Properties.ObjectID)
	case "network":
		name = inv.NetworkName(task.Properties.ObjectID)
	}
	if name == "" {
		name = ShortID(task.Properties.ObjectID)
	}
	if name == "" {
		return label
	}
	return label + " · " + name
}

func taskObjectLabel(kind string) string {
	switch strings.ToLower(kind) {
	case "vm":
		return i18n.T("VM")
	case "host":
		return i18n.T("Host")
	case "sr":
		return i18n.T("SR")
	case "network":
		return i18n.T("Network")
	default:
		return kind
	}
}

func TaskDuration(task Task) string {
	if task.Start <= 0 {
		return "—"
	}
	start := time.UnixMilli(int64(task.Start))
	end := time.Now()
	if task.End > 0 {
		end = time.UnixMilli(int64(task.End))
	}
	return HumanDuration(end.Sub(start))
}

func TaskProgress(task Task) string {
	if strings.EqualFold(task.Status, "success") {
		return "100%"
	}
	if task.Progress <= 0 {
		return "—"
	}
	return FormatPercent(task.Progress * 100)
}

func TaskPool(inv *Inventory, task Task) string {
	switch strings.ToLower(task.Properties.ObjectType) {
	case "vm":
		if vm, ok := inv.VM(task.Properties.ObjectID); ok {
			return vm.Pool
		}
	case "host":
		if host, ok := inv.Host(task.Properties.ObjectID); ok {
			return host.Pool
		}
	case "sr":
		if sr, ok := inv.SR(task.Properties.ObjectID); ok {
			return sr.Pool
		}
	}
	return ""
}
