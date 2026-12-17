package ui

import (
	"image"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"testing"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/layout"
	"fyne.io/fyne/v2/test"

	"github.com/metal3d/xoboard/internal/ai"
	"github.com/metal3d/xoboard/internal/ui/widgets"
	"github.com/metal3d/xoboard/internal/xo"
)

// TestShellRender builds the whole shell from a synthetic inventory and
// captures every main view. Set XOBOARD_RENDER to a file prefix to keep the
// PNGs (for example XOBOARD_RENDER=/tmp/xoboard).
func TestShellRender(t *testing.T) {
	a := newRenderApp(t, sampleInventory())
	defer a.win.Close()

	a.win.Resize(fyne.NewSize(1440, 900))
	a.win.Canvas().Content().Refresh()
	capture(t, "overview", a.win.Canvas().Capture())

	a.selectView("vms")
	a.win.Canvas().Content().Refresh()
	capture(t, "vms", a.win.Canvas().Capture())

	showSampleInspector(t, a)
	a.win.Canvas().Content().Refresh()
	capture(t, "inspector", a.win.Canvas().Capture())

	a.showSettingsDialog("")
	a.win.Canvas().Content().Refresh()
	capture(t, "settings", a.win.Canvas().Capture())
}

func TestInspectorMemoryUnavailableRender(t *testing.T) {
	a := newRenderApp(t, sampleInventory())
	defer a.win.Close()
	a.win.Resize(fyne.NewSize(1440, 900))
	a.selectView("vms")
	a.win.Canvas().Content().Refresh()
	showSampleInspector(t, a)

	a.inspector.setStatsMeters([]fyne.CanvasObject{
		usageRow("CPU", 8, true),
		usageRow("Memory", 0, false, "12 GiB allocated · guest memory usage is not reported"),
	})
	a.inspector.setStatsCharts(xo.Stats{CPU: sampleStats().CPU})
	a.win.Canvas().Content().Refresh()

	if a.inspector.memChart.Visible() {
		t.Fatal("memory chart should be hidden without memoryFree")
	}
	if !a.inspector.memChartNote.Visible() {
		t.Fatal("memory note should explain the missing data")
	}
	capture(t, "memory-unavailable", a.win.Canvas().Capture())
}

func TestNarrowRender(t *testing.T) {
	a := newRenderApp(t, sampleInventory())
	defer a.win.Close()
	a.win.Resize(fyne.NewSize(390, 840))
	a.win.Canvas().Content().Refresh()
	capture(t, "narrow", a.win.Canvas().Capture())
	a.toggleSidebar()
	a.win.Canvas().Content().Refresh()
	capture(t, "narrow-sidebar", a.win.Canvas().Capture())
}

func TestPaletteRender(t *testing.T) {
	a := newRenderApp(t, sampleInventory())
	defer a.win.Close()
	a.win.Resize(fyne.NewSize(1440, 900))
	a.showPalette()
	a.win.Canvas().Content().Refresh()
	capture(t, "palette", a.win.Canvas().Capture())
}

func TestAssistantRender(t *testing.T) {
	a := newRenderApp(t, sampleInventory())
	defer a.win.Close()
	a.win.Resize(fyne.NewSize(1440, 900))
	a.saveAssistantConfig(ai.Config{
		Enabled:  true,
		Provider: ai.ProviderOllama,
		Model:    "qwen3:14b",
	})
	a.assistant.RefreshConfig()
	a.selectAssistant()
	a.assistant.addUserItem("Which storage repositories need attention?")
	stream := a.assistant.ensureStream()
	stream.setAnswer("**archive** is in maintenance mode, so it is excluded from new disk placement.\n\n- Review whether the maintenance is still needed.\n- The shared NFS repository is at 50% usage.\n")
	stream.finalize()
	a.assistant.stream = nil
	a.assistant.refreshChat(true)
	a.win.Canvas().Content().Refresh()
	capture(t, "assistant", a.win.Canvas().Capture())
}

func newRenderApp(t *testing.T, inv *xo.Inventory) *App {
	t.Helper()
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	fyneApp := test.NewApp()
	t.Cleanup(fyneApp.Quit)
	fyneApp.Settings().SetTheme(NewTheme())
	win := test.NewWindow(nil)
	a := &App{
		fyneApp:        fyneApp,
		win:            win,
		inv:            inv,
		onOverview:     true,
		server:         "http://xo.lab.local",
		user:           xo.User{Name: "admin", Permission: "admin"},
		sidebarWidth:   defaultSidebarWidth,
		inspectorWidth: defaultInspectorWidth,
	}
	a.clusters.put(clusterProfile{
		Name: "Lab", Server: "http://xo.lab.local", Username: "admin",
		Insecure: true, Token: "sample-token", Remember: true,
	})
	a.clusters.put(clusterProfile{
		Name: "Production", Server: "https://xo.example.org", Username: "admin",
		Token: "sample-token", Remember: true,
	})
	a.clusters.Active = a.clusters.Clusters[0].Server
	a.buildUI()
	a.topbar.SetServer("xo.lab.local", true)
	a.topbar.SetPool("All pools")
	a.status.SetConnection(true, "xo.lab.local")
	a.status.SetWatch(xo.WatchStatus{Mode: "events", Connected: true})
	a.status.SetUpdated(time.Now())
	return a
}

func showSampleInspector(t *testing.T, a *App) {
	t.Helper()
	if a.inv == nil || len(a.inv.VMs) == 0 {
		t.Fatal("sample inventory has no VM")
	}
	vm := a.inv.VMs[0]
	row := xo.Row{ID: vm.ID, Name: vm.Name, PoolID: vm.Pool, Tone: xo.PowerTone(vm.PowerState)}
	raw := map[string]any{
		"id": vm.ID, "name_label": vm.Name, "power_state": vm.PowerState,
		"name_description": vm.Description, "CPUs": map[string]any{"number": vm.CPUs.Number, "max": vm.CPUs.Max},
		"memory": map[string]any{"size": vm.Memory.Size, "usage": vm.Memory.Usage},
	}
	a.inspector.inv = a.inv
	a.inspector.kind = "vms"
	a.inspector.row = row
	a.inspector.raw = raw
	a.inspector.vm = &vm
	a.inspector.jsonText = "{\n  \"id\": \"" + vm.ID + "\"\n}"
	a.inspector.name.SetText(vm.Name)
	a.inspector.meta.SetText("Virtual machines · lab · " + xo.ShortID(vm.ID))
	a.inspector.dot.Color = ToneColor(row.Tone)
	a.inspector.dot.Refresh()
	a.inspector.copyJSON.Enable()
	a.inspector.buildTabs()
	if a.inspector.statsMeters != nil {
		a.inspector.setStatsMeters([]fyne.CanvasObject{
			usageRow("CPU", 27, true),
			usageRow("Memory", 63, true, "2.5 GiB of 4 GiB"),
		})
	}
	a.inspector.setStatsCharts(sampleStats())
	a.inspector.root.Show()
	a.dockDetailsActive = true
	if a.dockDetails != nil {
		a.dockDetails.Content = a.inspector.Widget()
	}
	a.openDock()
	if a.dockTabs != nil {
		a.dockTabs.Select(a.dockDetails)
		a.dockTabs.Refresh()
	}
	a.inspector.UpdateWidenAction(a.dockWide)
	a.updateTitle()
}

func capture(t *testing.T, name string, img image.Image) {
	t.Helper()
	if img == nil {
		t.Fatalf("%s: empty capture", name)
	}
	prefix := os.Getenv("XOBOARD_RENDER")
	if prefix == "" {
		return
	}
	path := prefix + "-" + name + ".png"
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	file, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	if err := png.Encode(file, img); err != nil {
		t.Fatal(err)
	}
	t.Logf("rendered %s", path)
}

func sampleInventory() *xo.Inventory {
	poolID := "pool-lab"
	host1 := "host-01"
	host2 := "host-02"
	inv := &xo.Inventory{
		Users: []xo.User{
			{ID: "user-patrice", Name: "Patrice", Username: "patrice", Email: "patrice@example.org", Permission: "admin"},
			{ID: "user-alice", Name: "Alice", Username: "alice", Email: "alice@example.org"},
			{ID: "user-bob", Name: "Bob", Username: "bob", Email: "bob@example.org"},
		},
		Pools: []xo.Pool{{
			ID: poolID, Name: "lab", Master: host1, DefaultSR: "sr-shared",
			CPUs: xo.PoolCPUs{Cores: 48, Sockets: 2}, PlatformVersion: "3.4.0", HAEnabled: true,
		}},
		Hosts: []xo.Host{
			{
				ID: host1, Name: "node-01", PowerState: "Running", Enabled: true,
				Memory: xo.HostMemory{Size: 64 << 30, Usage: 34 << 30},
				CPUs:   xo.HostCPUs{Cores: 16, Sockets: 2}, Version: "8.3.0", Address: "10.0.0.11",
				Hostname: "node-01.lab", ProductBrand: "XCP-ng", Pool: poolID,
				ResidentVMs: []string{"vm-web-01", "vm-db-01", "vm-build-01"},
			},
			{
				ID: host2, Name: "node-02", PowerState: "Running", Enabled: true,
				Memory: xo.HostMemory{Size: 64 << 30, Usage: 52 << 30},
				CPUs:   xo.HostCPUs{Cores: 16, Sockets: 2}, Version: "8.3.0", Address: "10.0.0.12",
				Hostname: "node-02.lab", ProductBrand: "XCP-ng", Pool: poolID,
				ResidentVMs: []string{"vm-api-01", "vm-api-02", "vm-ci-01", "vm-test-01"},
			},
		},
		VMs: []xo.VM{
			{ID: "vm-web-01", Name: "web-01", PowerState: "Running", Pool: poolID, Container: host1,
				CPUs: xo.VMCPUs{Number: 4}, Memory: xo.VMMemory{Size: 4 << 30, Usage: 3 << 30},
				MainIP: "10.0.0.101", Tags: []string{"prod", "web"}, OSVersion: xo.OSVersion{Name: "Debian 12"},
				Creation: xo.VMCreation{User: "user-patrice", Date: "2025-01-31T14:52:39.486Z", Template: "tpl-1"}},
			{ID: "vm-web-02", Name: "web-02", PowerState: "Running", Pool: poolID, Container: host1,
				CPUs: xo.VMCPUs{Number: 4}, Memory: xo.VMMemory{Size: 4 << 30, Usage: 2 << 30},
				MainIP: "10.0.0.102", Tags: []string{"prod", "web"}, OSVersion: xo.OSVersion{Name: "Debian 12"},
				Creation: xo.VMCreation{User: "user-patrice"}},
			{ID: "vm-db-01", Name: "db-01", PowerState: "Running", Pool: poolID, Container: host1,
				CPUs: xo.VMCPUs{Number: 8}, Memory: xo.VMMemory{Size: 16 << 30, Usage: 12 << 30},
				MainIP: "10.0.0.110", Tags: []string{"prod", "db"}, OSVersion: xo.OSVersion{Name: "Rocky Linux 9"},
				Creation: xo.VMCreation{User: "user-alice"}},
			{ID: "vm-api-01", Name: "api-01", PowerState: "Running", Pool: poolID, Container: host2,
				CPUs: xo.VMCPUs{Number: 4}, Memory: xo.VMMemory{Size: 8 << 30, Usage: 5 << 30},
				MainIP: "10.0.0.121", Tags: []string{"prod", "api"},
				Creation: xo.VMCreation{User: "user-alice"}},
			{ID: "vm-api-02", Name: "api-02", PowerState: "Running", Pool: poolID, Container: host2,
				CPUs: xo.VMCPUs{Number: 4}, Memory: xo.VMMemory{Size: 8 << 30, Usage: 6 << 30},
				MainIP: "10.0.0.122", Tags: []string{"prod", "api"},
				Creation: xo.VMCreation{User: "user-bob"}},
			{ID: "vm-build-01", Name: "build-01", PowerState: "Running", Pool: poolID, Container: host1,
				CPUs: xo.VMCPUs{Number: 8}, Memory: xo.VMMemory{Size: 16 << 30, Usage: 9 << 30},
				MainIP: "10.0.0.131", Tags: []string{"ci"},
				Creation: xo.VMCreation{User: "user-bob"}},
			{ID: "vm-test-01", Name: "test-01", PowerState: "Halted", Pool: poolID, Container: host2,
				CPUs: xo.VMCPUs{Number: 2}, Memory: xo.VMMemory{Size: 4 << 30}, Tags: []string{"test"}},
			{ID: "vm-ci-01", Name: "ci-01", PowerState: "Paused", Pool: poolID, Container: host2,
				CPUs: xo.VMCPUs{Number: 2}, Memory: xo.VMMemory{Size: 6 << 30, Usage: 1 << 30}, Tags: []string{"ci"},
				Creation: xo.VMCreation{User: "user-patrice"}},
		},
		SRs: []xo.SR{
			{ID: "sr-shared", Name: "shared-nfs", Size: 2 << 40, PhysicalUsage: 1 << 40, SRType: "nfs", ContentType: "user", Shared: true, Pool: poolID, Container: poolID},
			{ID: "sr-local-01", Name: "local-node-01", Size: 460 << 30, PhysicalUsage: 390 << 30, SRType: "ext", ContentType: "user", Pool: poolID, Container: host1},
			{ID: "sr-local-02", Name: "local-node-02", Size: 460 << 30, PhysicalUsage: 220 << 30, SRType: "ext", ContentType: "user", Pool: poolID, Container: host2},
			{ID: "sr-iso", Name: "iso-library", Size: 40 << 30, PhysicalUsage: 6 << 30, SRType: "nfs", ContentType: "iso", Shared: true, Pool: poolID, Container: poolID},
			{ID: "sr-maint", Name: "archive", Size: 1 << 40, PhysicalUsage: 320 << 30, SRType: "nfs", ContentType: "user", Shared: true, InMaintenanceMode: true, Pool: poolID, Container: poolID},
		},
		Networks: []xo.Network{
			{ID: "net-01", Name: "Pool-wide network associated with eth0", Bridge: "xenbr0", MTU: 1500, Automatic: true, Pool: poolID, VIFs: []string{"vif-1", "vif-2", "vif-3"}, PIFs: []string{"pif-1", "pif-2"}},
			{ID: "net-02", Name: "Storage network", Bridge: "xenbr1", MTU: 9000, IsBonded: true, Pool: poolID, PIFs: []string{"pif-3", "pif-4"}},
			{ID: "net-03", Name: "Lab internal", Bridge: "xenbr2", MTU: 1500, DefaultIsLocked: true, Pool: poolID},
		},
		Tasks: []xo.Task{
			{ID: "task-1", Status: "success", Start: float64(time.Now().Add(-12 * time.Minute).UnixMilli()), End: float64(time.Now().Add(-11 * time.Minute).UnixMilli()), Properties: xo.TaskProps{ObjectType: "VM", ObjectID: "vm-web-01", Name: "REST API: start VM"}},
			{ID: "task-2", Status: "pending", Start: float64(time.Now().Add(-2 * time.Minute).UnixMilli()), Progress: 0.42, Properties: xo.TaskProps{ObjectType: "VM", ObjectID: "vm-api-01", Name: "REST API: migrate VM"}},
			{ID: "task-3", Status: "failure", Start: float64(time.Now().Add(-35 * time.Minute).UnixMilli()), End: float64(time.Now().Add(-34 * time.Minute).UnixMilli()), Properties: xo.TaskProps{ObjectType: "SR", ObjectID: "sr-maint", Name: "REST API: scan SR"}},
			{ID: "task-4", Status: "success", Start: float64(time.Now().Add(-3 * time.Hour).UnixMilli()), End: float64(time.Now().Add(-3*time.Hour + 2*time.Minute).UnixMilli()), Properties: xo.TaskProps{ObjectType: "host", ObjectID: "node-02", Name: "REST API: restart toolstack"}},
		},
		HostStats: map[string]xo.Stats{
			host1: {CPUPercent: 18, Available: true},
			host2: {CPUPercent: 64, Available: true},
		},
		Fetched: time.Now(),
	}
	inv.Index()
	return inv
}

func sampleStats() xo.Stats {
	start := time.Now().Add(-2 * time.Hour)
	cpu := make([]xo.Sample, 0, 120)
	memory := make([]xo.Sample, 0, 120)
	for i := range 120 {
		t := start.Add(time.Duration(i) * time.Minute)
		cpu = append(cpu, xo.Sample{T: t, V: 24 + 12*math.Sin(float64(i)/9) + 4*math.Sin(float64(i)/3)})
		memory = append(memory, xo.Sample{T: t, V: float64(2.2+0.6*math.Sin(float64(i)/14)) * (1 << 30)})
	}
	return xo.Stats{CPU: cpu, Memory: memory, Interval: time.Minute, Available: true}
}

func TestAboutRender(t *testing.T) {
	a := newRenderApp(t, sampleInventory())
	defer a.win.Close()
	a.win.Resize(fyne.NewSize(1440, 900))
	a.showAbout()
	a.win.Canvas().Content().Refresh()
	capture(t, "about", a.win.Canvas().Capture())
}

func TestJSONViewRender(t *testing.T) {
	fyneApp := test.NewApp()
	defer fyneApp.Quit()
	fyneApp.Settings().SetTheme(NewTheme())
	text := `{
  "type": "VM",
  "id": "770aa52a-fd42-8faf-f167-8c5c4a237cac",
  "name_label": "web-prod-01",
  "name_description": "Production web frontend",
  "power_state": "Running",
  "addresses": {
    "0/ipv4/0": "192.168.1.55"
  },
  "CPUs": {
    "max": 4,
    "number": 2
  },
  "memory": {
    "dynamic": [2147483648, 2147483648],
    "static": [1073741824, 4294967296],
    "size": 2147483648
  },
  "tags": ["prod", "web"],
  "auto_poweron": true,
  "high_availability": "",
  "startTime": 1753500000,
  "virtualizationMode": "hvm",
  "secureBoot": false,
  "coresPerSocket": 1,
  "vga": "std",
  "videoram": 8
}`
	window := test.NewWindow(widgets.NewJSONTextView(text))
	defer window.Close()
	window.Resize(fyne.NewSize(760, 520))
	window.Canvas().Content().Refresh()
	capture(t, "json", window.Canvas().Capture())
}

func TestCreateVMRender(t *testing.T) {
	a := newRenderApp(t, sampleInventory())
	defer a.win.Close()
	a.user.Preferences.SSHKeys = []xo.SSHKey{{
		Title: "openpgp:0x95F25199",
		Key:   "ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIFTjSDMpZ7XskF2siex1LoL0skbsEkoTDXbk0pVBjVQA openpgp:0x95F25199",
	}}
	templates := []xo.VM{
		{
			ID: "tpl-cloud", Name: "AlmaLinux 9 Cloud-init", Pool: "pool-lab",
			Description: "Add your ssh pub key, and login via SSH using the alma user",
			CPUs:        xo.VMCPUs{Number: 2, Max: 4}, Memory: xo.VMMemory{Size: 4 << 30, Dynamic: []float64{2 << 30, 4 << 30}},
			OSVersion: xo.OSVersion{Name: "Red Hat Enterprise Linux 9.5.0"},
			VBDs:      []string{"vbd-1"},
			TemplateInfo: xo.VMTemplateInfo{Disks: []xo.VMTemplateDisk{{
				Bootable: true, Type: "system", Size: 10 << 30,
			}}},
			Boot:        xo.VMBoot{Firmware: "bios"},
			BiosStrings: map[string]string{"bios-vendor": "Xen"},
		},
		{
			ID: "tpl-alma", Name: "AlmaLinux 10", Pool: "pool-lab",
			CPUs: xo.VMCPUs{Number: 1, Max: 2}, Memory: xo.VMMemory{Size: 4 << 30, Dynamic: []float64{2 << 30, 4 << 30}},
			TemplateInfo: xo.VMTemplateInfo{Disks: []xo.VMTemplateDisk{{
				Bootable: true, Type: "system", Size: 10 << 30,
			}}},
			IsDefaultTemplate: true,
		},
	}
	builder := a.newCreateVMBuilder(templates)
	for label, template := range builder.templateByLabel {
		if template.ID == "tpl-cloud" {
			builder.templateSelect.SetSelected(label)
			break
		}
	}
	if builder.installMode != nil {
		builder.installMode.SetSelected("SSH key")
	}
	builder.root.Refresh()
	window := test.NewWindow(container.NewVScroll(container.New(layout.NewCustomPaddedLayout(12, 14, 14, 14), builder.root)))
	defer window.Close()
	window.Resize(fyne.NewSize(860, 900))
	window.Canvas().Content().Refresh()
	capture(t, "createvm", window.Canvas().Capture())
}
