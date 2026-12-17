package xo

import (
	"strings"
	"testing"
	"time"
)

func testInventory() *Inventory {
	inv := &Inventory{
		Pools: []Pool{
			{ID: "pool-1", Name: "lab", Master: "host-1", DefaultSR: "sr-1", CPUs: PoolCPUs{Cores: 32}},
			{ID: "pool-2", Name: "prod", Master: "host-2", DefaultSR: "sr-2"},
		},
		Hosts: []Host{
			{ID: "host-1", Name: "node-01", PowerState: "Running", Enabled: true, Pool: "pool-1",
				Memory: HostMemory{Size: 64 << 30, Usage: 40 << 30}, CPUs: HostCPUs{Cores: 16, Sockets: 1}, ResidentVMs: []string{"vm-1", "vm-2"}},
			{ID: "host-2", Name: "node-02", PowerState: "Running", Enabled: false, Pool: "pool-2",
				Memory: HostMemory{Size: 32 << 30, Usage: 8 << 30}, CPUs: HostCPUs{Cores: 8, Sockets: 1}},
		},
		VMs: []VM{
			{ID: "vm-1", Name: "web", PowerState: "Running", Pool: "pool-1", Container: "host-1",
				CPUs: VMCPUs{Number: 2}, Memory: VMMemory{Size: 4 << 30, Usage: 3 << 30}, MainIP: "10.0.0.1", Tags: []string{"prod"}},
			{ID: "vm-2", Name: "db", PowerState: "Paused", Pool: "pool-1", Container: "host-1",
				CPUs: VMCPUs{Number: 4}, Memory: VMMemory{Size: 8 << 30, Usage: 1 << 30}},
			{ID: "vm-3", Name: "test", PowerState: "Halted", Pool: "pool-2", Container: "host-2",
				CPUs: VMCPUs{Number: 1}, Memory: VMMemory{Size: 2 << 30}},
		},
		SRs: []SR{
			{ID: "sr-1", Name: "shared", Size: 1 << 40, PhysicalUsage: 500 << 30, SRType: "nfs", ContentType: "user", Shared: true, Pool: "pool-1", Container: "pool-1"},
			{ID: "sr-2", Name: "local", Size: 500 << 30, PhysicalUsage: 100 << 30, SRType: "ext", ContentType: "user", Pool: "pool-1", Container: "host-1"},
			{ID: "sr-3", Name: "archive", Size: 1 << 40, PhysicalUsage: 10 << 30, SRType: "nfs", ContentType: "user", InMaintenanceMode: true, Pool: "pool-2"},
		},
		Networks: []Network{
			{ID: "net-1", Name: "public", Bridge: "xenbr0", MTU: 1500, Automatic: true, Pool: "pool-1", PIFs: []string{"p1"}, VIFs: []string{"v1", "v2"}},
			{ID: "net-2", Name: "private", Bridge: "xenbr1", MTU: 9000, IsBonded: true, Pool: "pool-2"},
		},
		Tasks: []Task{
			{ID: "task-1", Status: "success", Start: float64(time.Now().Add(-time.Hour).UnixMilli()), End: float64(time.Now().Add(-59 * time.Minute).UnixMilli()),
				Properties: TaskProps{ObjectType: "VM", ObjectID: "vm-1", Name: "REST API: start VM"}},
			{ID: "task-2", Status: "failure", Start: float64(time.Now().Add(-30 * time.Minute).UnixMilli()), End: float64(time.Now().Add(-29 * time.Minute).UnixMilli()),
				Properties: TaskProps{ObjectType: "SR", ObjectID: "sr-1", Name: "REST API: scan SR"}},
			{ID: "task-3", Status: "pending", Start: float64(time.Now().Add(-time.Minute).UnixMilli()), Progress: 0.5,
				Properties: TaskProps{ObjectType: "host", ObjectID: "host-1", Name: "REST API: restart toolstack"}},
		},
		HostStats: map[string]Stats{
			"host-1": {CPUPercent: 25, MemUsed: 40 << 30, MemTotal: 64 << 30, Available: true},
		},
		Fetched: time.Now(),
	}
	inv.Index()
	return inv
}

func TestVMsTable(t *testing.T) {
	inv := testInventory()
	table := VMsTable(inv, TableFilter{})
	if len(table.Rows) != 3 {
		t.Fatalf("rows = %d, want 3", len(table.Rows))
	}
	if table.Rows[0].Name != "db" {
		t.Fatalf("first row = %q, want db (sorted)", table.Rows[0].Name)
	}
	if !strings.Contains(table.Summary, "1 running") || !strings.Contains(table.Summary, "7 vCPUs") {
		t.Fatalf("summary = %q", table.Summary)
	}
	row := rowByName(table.Rows, "db")
	if row == nil {
		t.Fatal("missing db row")
	}
	if row.Cells[1].Text != "Paused" || row.Cells[1].Tone != ToneWarn || !row.Cells[1].Dot {
		t.Fatalf("state cell = %+v", row.Cells[1])
	}
	if row.Cells[2].Text != "4" {
		t.Fatalf("vCPU cell = %q", row.Cells[2].Text)
	}
	if row.Cells[5].Text != "node-01" {
		t.Fatalf("host cell = %q", row.Cells[5].Text)
	}
	filtered := VMsTable(inv, TableFilter{PoolID: "pool-2"})
	if len(filtered.Rows) != 1 || filtered.Rows[0].Name != "test" {
		t.Fatalf("pool filter = %+v", filtered.Rows)
	}
}

func TestHostsTable(t *testing.T) {
	table := HostsTable(testInventory(), TableFilter{})
	if len(table.Rows) != 2 {
		t.Fatalf("rows = %d", len(table.Rows))
	}
	row := rowByName(table.Rows, "node-02")
	if row == nil {
		t.Fatal("missing node-02")
	}
	if row.Cells[1].Tone != ToneWarn || !strings.Contains(row.Cells[1].Text, "disabled") {
		t.Fatalf("state cell = %+v", row.Cells[1])
	}
	if !strings.Contains(table.Summary, "24 cores") {
		t.Fatalf("summary = %q", table.Summary)
	}
}

func TestStorageAndTasksTables(t *testing.T) {
	inv := testInventory()
	srs := SRsTable(inv, TableFilter{})
	if len(srs.Rows) != 3 {
		t.Fatalf("storage rows = %d", len(srs.Rows))
	}
	archive := rowByName(srs.Rows, "archive")
	if archive == nil || archive.Cells[1].Text != "maintenance" {
		t.Fatalf("archive row = %+v", archive)
	}
	tasks := TasksTable(inv, TableFilter{})
	if len(tasks.Rows) != 3 {
		t.Fatalf("task rows = %d", len(tasks.Rows))
	}
	failed := rowByName(tasks.Rows, "REST API: scan SR")
	if failed == nil {
		t.Fatal("missing failed task")
	}
	if failed.Cells[1].Tone != ToneBad || failed.Cells[2].Text == "" {
		t.Fatalf("failed task cells = %+v", failed.Cells)
	}
	if tasks.Rows[0].Name != "REST API: scan SR" && tasks.Rows[0].Name != "REST API: restart toolstack" {
		t.Fatalf("tasks not sorted newest first: %+v", tasks.Rows)
	}
}

func TestTaskHelpers(t *testing.T) {
	inv := testInventory()
	var task Task
	for _, candidate := range inv.Tasks {
		if candidate.ID == "task-1" {
			task = candidate
			break
		}
	}
	if TaskTitle(task) != "REST API: start VM" {
		t.Fatalf("title = %q", TaskTitle(task))
	}
	if target := TaskTarget(inv, task); !strings.Contains(target, "web") {
		t.Fatalf("target = %q", target)
	}
	if pool := TaskPool(inv, task); pool != "pool-1" {
		t.Fatalf("pool = %q", pool)
	}
}

func rowByName(rows []Row, name string) *Row {
	for i := range rows {
		if rows[i].Name == name {
			return &rows[i]
		}
	}
	return nil
}
