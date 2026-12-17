//go:build live

package xo

import (
	"context"
	"os"
	"strings"
	"testing"
	"time"

	"metal3d.org/autobus"
)

// TestLiveXO runs against a real Xen Orchestra when XOBOARD_TEST_SERVER and
// XOBOARD_TEST_TOKEN_FILE are set. It is skipped otherwise.
func TestLiveXO(t *testing.T) {
	server := os.Getenv("XOBOARD_TEST_SERVER")
	tokenFile := os.Getenv("XOBOARD_TEST_TOKEN_FILE")
	vmSelector := os.Getenv("XOBOARD_TEST_VM")
	if server == "" || tokenFile == "" || vmSelector == "" {
		t.Skip("set XOBOARD_TEST_SERVER, XOBOARD_TEST_TOKEN_FILE and XOBOARD_TEST_VM")
	}
	data, err := os.ReadFile(tokenFile)
	if err != nil {
		t.Fatal(err)
	}
	client, err := NewClient(Config{Server: server, Token: strings.TrimSpace(string(data)), Timeout: 30 * time.Second})
	if err != nil {
		t.Fatal(err)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	user, err := client.Me(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if user.ID == "" {
		t.Fatal("empty user")
	}
	inv, err := client.Inventory(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(inv.VMs) == 0 || len(inv.Hosts) == 0 || len(inv.Pools) == 0 {
		t.Fatalf("unexpected inventory: %d VMs, %d hosts, %d pools", len(inv.VMs), len(inv.Hosts), len(inv.Pools))
	}
	t.Logf("connected as %s: %d VMs, %d hosts, %d pools, %d SRs, %d networks, %d tasks",
		user.DisplayName(), len(inv.VMs), len(inv.Hosts), len(inv.Pools), len(inv.SRs), len(inv.Networks), len(inv.Tasks))

	// Exercise the endpoints the inspector uses on the VM explicitly named by
	// the operator, never on an arbitrary running VM.
	var vm *VM
	for i := range inv.VMs {
		if inv.VMs[i].ID == vmSelector || inv.VMs[i].Name == vmSelector {
			vm = &inv.VMs[i]
			break
		}
	}
	if vm == nil {
		t.Fatalf("XOBOARD_TEST_VM=%q was not found", vmSelector)
	}
	if vm != nil {
		full, err := client.VM(ctx, vm.ID)
		if err != nil {
			t.Fatalf("load VM %s: %v", vm.Name, err)
		}
		if full.ID != vm.ID {
			t.Fatalf("VM id = %q, want %q", full.ID, vm.ID)
		}
		disks, err := client.VMDisks(ctx, vm.ID)
		if err != nil {
			t.Fatalf("load VM disks: %v", err)
		}
		stats, err := client.VMStats(ctx, vm.ID)
		if err != nil {
			t.Fatalf("load VM stats: %v", err)
		}
		vif, err := client.VIF(ctx, vm.VIFs[0])
		if err != nil {
			t.Fatalf("load VIF: %v", err)
		}
		t.Logf("inspector: VM %s, %d disks, CPU %.1f%%, VIF %s", vm.Name, len(disks), stats.CPUPercent, vif.ID)

		console, err := client.OpenConsole(ctx, vm.ID)
		if err != nil {
			t.Fatalf("open console: %v", err)
		}
		defer console.Close()
		select {
		case <-console.Updates():
			frame := console.Snapshot()
			if frame == nil {
				t.Fatal("console returned an empty frame")
			}
			width, height := console.Size()
			t.Logf("console frame %dx%d", width, height)
		case <-time.After(10 * time.Second):
			t.Fatal("timed out waiting for a console frame")
		}
	}
	if len(inv.Hosts) > 0 {
		host := inv.Hosts[0]
		for _, candidate := range inv.Hosts {
			if candidate.PowerState == "Running" {
				host = candidate
				break
			}
		}
		stats, err := client.HostStats(ctx, host.ID)
		if err != nil {
			t.Fatalf("load host stats: %v", err)
		}
		t.Logf("host stats: CPU %.1f%%, memory %.0f/%.0f", stats.CPUPercent, stats.MemUsed, stats.MemTotal)
	}

	bus, err := autobus.New()
	if err != nil {
		t.Fatal(err)
	}
	defer bus.Close()
	sub, err := bus.Subscribe(Channel("vms"))
	if err != nil {
		t.Fatal(err)
	}
	defer sub.Close()

	watcher := NewWatcher(client, bus, nil)
	watchCtx, watchCancel := context.WithCancel(context.Background())
	watcher.Start(watchCtx)
	defer watcher.Stop()
	defer watchCancel()

	deadline := time.After(10 * time.Second)
	for {
		select {
		case message := <-sub.Messages:
			if change, ok := message.Value.(Change); ok && change.Type == ChangeSync {
				if status := watcher.Status(); status.Mode == "events" && status.Connected {
					return
				}
			}
		case <-deadline:
			t.Fatalf("SSE watcher did not connect: %+v", watcher.Status())
		}
	}
}
