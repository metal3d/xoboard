package xo

import (
	"cmp"
	"slices"
	"strings"
	"time"

	"github.com/metal3d/xoboard/internal/i18n"
)

const attentionLimit = 12

// Snapshot aggregates the inventory for the overview page.
func SnapshotFor(inv *Inventory, poolID string) Snapshot {
	snap := Snapshot{
		VMsTone:   ToneOK,
		HostsTone: ToneOK,
		SRTone:    ToneOK,
	}

	for _, vm := range inv.VMs {
		if !matchPool(vm.Pool, poolID) {
			continue
		}
		snap.VMsTotal++
		switch strings.ToLower(vm.PowerState) {
		case "running":
			snap.VMsRunning++
		case "halted":
			snap.VMsHalted++
		case "paused", "suspended":
			snap.VMsPaused++
			snap.VMsTone = Worse(snap.VMsTone, ToneWarn)
		}
		snap.VCPUsAllocated += vm.CPUs.Number
		snap.MemAllocated += vm.Memory.Size
	}

	if snap.VMsHalted > 0 && snap.VMsPaused == 0 {
		snap.VMsTone = ToneMuted
	}

	for _, host := range inv.Hosts {
		if !matchPool(host.Pool, poolID) {
			continue
		}
		snap.HostsTotal++
		if strings.EqualFold(host.PowerState, "Running") && host.Enabled {
			snap.HostsOnline++
		} else {
			snap.HostsTone = Worse(snap.HostsTone, HostTone(host))
		}
		snap.HostCores += host.CPUs.Cores * max(host.CPUs.Sockets, 1)
		snap.MemHostTotal += host.Memory.Size

		stat := HostStat{
			Name:    host.Name,
			Pool:    inv.PoolName(host.Pool),
			Online:  strings.EqualFold(host.PowerState, "Running"),
			Enabled: host.Enabled,
			MemPct:  UsagePercent(host.Memory.Usage, host.Memory.Size),
			VMs:     len(host.ResidentVMs),
		}
		if stats, ok := inv.HostStats[host.ID]; ok && stats.Available {
			stat.CPUPct = stats.CPUPercent
			stat.HasCPU = true
			snap.HasStats = true
		}
		snap.HostRows = append(snap.HostRows, stat)

		if host.Memory.Size > 0 && stat.MemPct >= 90 {
			snap.Attention = append(snap.Attention, Problem{
				Kind: "Host", Name: host.Name, Pool: inv.PoolName(host.Pool),
				Reason: i18n.Tf("memory at %s", FormatPercent(stat.MemPct)),
				Tone:   ToneWarn,
			})
		}
	}

	for _, sr := range inv.SRs {
		if !matchPool(sr.Pool, poolID) {
			continue
		}
		size := sr.Size
		if size > 0 {
			snap.SRTotal += size
			snap.SRUsed += UsedValue(sr)
			pct := UsagePercent(UsedValue(sr), size)
			tone := UsageTone(pct)
			snap.SRTone = Worse(snap.SRTone, tone)
			if pct >= 90 {
				snap.Attention = append(snap.Attention, Problem{
					Kind: "Storage", Name: sr.Name, Pool: inv.PoolName(sr.Pool),
					Reason: i18n.Tf("%s used", FormatPercent(pct)),
					Tone:   tone,
				})
			}
		}
		if sr.InMaintenanceMode {
			snap.SRTone = Worse(snap.SRTone, ToneWarn)
			snap.Attention = append(snap.Attention, Problem{
				Kind: "Storage", Name: sr.Name, Pool: inv.PoolName(sr.Pool),
				Reason: i18n.T("in maintenance mode"),
				Tone:   ToneWarn,
			})
		}
	}

	snap.Pools = len(inv.Pools)
	if poolID != "" {
		snap.Pools = 1
	}

	for _, host := range inv.Hosts {
		if !matchPool(host.Pool, poolID) {
			continue
		}
		switch {
		case !host.Enabled:
			snap.Attention = append(snap.Attention, Problem{
				Kind: "Host", Name: host.Name, Pool: inv.PoolName(host.Pool),
				Reason: i18n.T("disabled"), Tone: ToneWarn,
			})
		case !strings.EqualFold(host.PowerState, "Running"):
			snap.Attention = append(snap.Attention, Problem{
				Kind: "Host", Name: host.Name, Pool: inv.PoolName(host.Pool),
				Reason: i18n.TSafe(host.PowerState), Tone: ToneBad,
			})
		}
	}

	for _, vm := range inv.VMs {
		if !matchPool(vm.Pool, poolID) {
			continue
		}
		switch strings.ToLower(vm.PowerState) {
		case "paused", "suspended":
			snap.Attention = append(snap.Attention, Problem{
				Kind: "VM", Name: vm.Name, Pool: inv.PoolName(vm.Pool),
				Reason: i18n.TSafe(vm.PowerState), Tone: ToneWarn,
			})
		}
	}

	cutoff := time.Now().Add(-24 * time.Hour)
	for _, task := range inv.Tasks {
		if !matchPool(TaskPool(inv, task), poolID) {
			continue
		}
		if task.Start <= 0 || time.UnixMilli(int64(task.Start)).Before(cutoff) {
			continue
		}
		switch strings.ToLower(task.Status) {
		case "failure", "interrupted":
			snap.Attention = append(snap.Attention, Problem{
				Kind: "Task", Name: TaskTitle(task), Pool: inv.PoolName(TaskPool(inv, task)),
				Reason: i18n.Tf("%s · %s", i18n.TSafe(task.Status), FormatSince(time.UnixMilli(int64(task.Start)))),
				Tone:   TaskTone(task.Status),
			})
		}
	}

	slices.SortStableFunc(snap.Attention, func(a, b Problem) int {
		if a.Tone.Severity() != b.Tone.Severity() {
			return cmp.Compare(b.Tone.Severity(), a.Tone.Severity())
		}
		return strings.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name))
	})
	if len(snap.Attention) > attentionLimit {
		snap.Attention = snap.Attention[:attentionLimit]
	}

	slices.SortStableFunc(snap.HostRows, func(a, b HostStat) int {
		return strings.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name))
	})

	if snap.MemHostTotal > 0 {
		snap.MemRatio = snap.MemAllocated / snap.MemHostTotal
	}
	return snap
}
