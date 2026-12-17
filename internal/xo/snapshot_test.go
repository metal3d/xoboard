package xo

import (
	"strings"
	"testing"
)

func TestSnapshotFor(t *testing.T) {
	inv := testInventory()
	snap := SnapshotFor(inv, "")

	if snap.VMsTotal != 3 || snap.VMsRunning != 1 || snap.VMsHalted != 1 || snap.VMsPaused != 1 {
		t.Fatalf("VM counts = %+v", snap)
	}
	if snap.VMsTone != ToneWarn {
		t.Fatalf("VM tone = %v, want warn", snap.VMsTone)
	}
	if snap.HostsTotal != 2 || snap.HostsOnline != 1 {
		t.Fatalf("host counts = %d/%d", snap.HostsOnline, snap.HostsTotal)
	}
	if snap.HostsTone != ToneWarn {
		t.Fatalf("host tone = %v, want warn (disabled host)", snap.HostsTone)
	}
	if snap.VCPUsAllocated != 7 {
		t.Fatalf("vCPUs = %v, want 7", snap.VCPUsAllocated)
	}
	if snap.HostCores != 24 {
		t.Fatalf("host cores = %v, want 24", snap.HostCores)
	}
	if snap.MemHostTotal != 96<<30 || snap.MemAllocated != 14<<30 {
		t.Fatalf("memory = %v/%v", snap.MemAllocated, snap.MemHostTotal)
	}
	if snap.MemRatio <= 0 || snap.MemRatio >= 1 {
		t.Fatalf("memory ratio = %v", snap.MemRatio)
	}
	if snap.SRUsed <= 0 || snap.SRTotal <= 0 {
		t.Fatalf("storage = %v/%v", snap.SRUsed, snap.SRTotal)
	}
	if snap.Pools != 2 {
		t.Fatalf("pools = %d", snap.Pools)
	}
	if !snap.HasStats {
		t.Fatal("host stats should be available")
	}
	if len(snap.HostRows) != 2 || !snap.HostRows[0].HasCPU {
		t.Fatalf("host rows = %+v", snap.HostRows)
	}

	// A failed task, a disabled host, a paused VM and maintenance storage are
	// surfaced as attention items.
	reasons := make([]string, 0, len(snap.Attention))
	for _, problem := range snap.Attention {
		reasons = append(reasons, problem.Kind+": "+problem.Reason)
	}
	joined := strings.Join(reasons, " | ")
	for _, want := range []string{"Task", "VM", "Host", "Storage"} {
		if !strings.Contains(joined, want) {
			t.Errorf("attention lacks %s: %s", want, joined)
		}
	}
	if len(snap.Attention) > 12 {
		t.Fatalf("attention not capped: %d", len(snap.Attention))
	}
}

func TestSnapshotPoolFilter(t *testing.T) {
	snap := SnapshotFor(testInventory(), "pool-1")
	if snap.VMsTotal != 2 {
		t.Fatalf("pool VM count = %d", snap.VMsTotal)
	}
	if snap.HostsTotal != 1 {
		t.Fatalf("pool host count = %d", snap.HostsTotal)
	}
	if snap.Pools != 1 {
		t.Fatalf("pool count = %d", snap.Pools)
	}
}

func TestTopStorageAndRecentTasks(t *testing.T) {
	inv := testInventory()
	srs := TopStorage(inv, "", 2)
	if len(srs) != 2 {
		t.Fatalf("top storage = %d", len(srs))
	}
	if UsedValue(srs[0]) < UsedValue(srs[1]) {
		t.Fatalf("storage not sorted: %+v", srs)
	}
	tasks := RecentTasks(inv, "", 2)
	if len(tasks) != 2 {
		t.Fatalf("recent tasks = %d", len(tasks))
	}
	if tasks[0].Start < tasks[1].Start {
		t.Fatalf("tasks not sorted newest first")
	}
}
