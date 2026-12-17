package ui

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"fyne.io/fyne/v2/test"

	"github.com/metal3d/xoboard/internal/xo"
)

func TestCreateVMFormPreview(t *testing.T) {
	app := test.NewApp()
	defer app.Quit()
	app.Settings().SetTheme(NewTheme())

	a := &App{
		fyneApp: app,
		inv:     sampleInventory(),
		user: xo.User{
			Name: "admin",
			Preferences: xo.UserPreferences{SSHKeys: []xo.SSHKey{{
				Title: "openpgp:0x95F25199",
				Key:   "ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIFTjSDMpZ7XskF2siex1LoL0skbsEkoTDXbk0pVBjVQA",
			}}},
		},
	}
	templates := []xo.VM{{
		ID: "tpl-cloud", Name: "AlmaLinux 9 Cloud-init", Pool: "pool-lab",
		Description: "Add your ssh pub key",
		CPUs:        xo.VMCPUs{Number: 2, Max: 4}, Memory: xo.VMMemory{Size: 4 << 30, Dynamic: []float64{2 << 30, 4 << 30}},
		VBDs: []string{"vbd-1"},
		TemplateInfo: xo.VMTemplateInfo{Disks: []xo.VMTemplateDisk{{
			Bootable: true, Type: "system", Size: 10 << 30,
		}}},
		Boot: xo.VMBoot{Firmware: "bios"},
	}}
	builder := a.newCreateVMBuilder(templates)
	if len(builder.templateByLabel) != 1 {
		t.Fatalf("templates in pool = %d, want 1", len(builder.templateByLabel))
	}
	for label := range builder.templateByLabel {
		builder.templateSelect.SetSelected(label)
	}
	if builder.template == nil || builder.pool == nil {
		t.Fatal("template or pool was not selected")
	}
	if builder.installMode == nil || builder.installMode.Selected != "No config drive" {
		t.Fatalf("install mode = %+v", builder.installMode)
	}
	if len(builder.interfaceRows) != 1 || builder.interfaceRows[0].network != "net-01" {
		t.Fatalf("interfaces = %+v", builder.interfaceRows)
	}
	if len(builder.diskRows) != 1 || builder.diskRows[0].size != "10" {
		t.Fatalf("disks = %+v", builder.diskRows)
	}
	if builder.summary == nil || !strings.Contains(builder.summary.Text, "AlmaLinux 9 Cloud-init") {
		t.Fatalf("summary = %v", builder.summary)
	}

	builder.installMode.SetSelected("SSH key")
	if !builder.installSSHPanel.Visible() {
		t.Fatal("SSH key panel should be visible")
	}
	if builder.installCustomPanel.Visible() {
		t.Fatal("custom config panel should be hidden")
	}
	if len(builder.sshKeyChecks) != 1 || !builder.sshKeyChecks[0].Checked {
		t.Fatalf("SSH key checks = %+v", builder.sshKeyChecks)
	}
}

func TestCreateVMFormDisklessInstallMode(t *testing.T) {
	app := test.NewApp()
	defer app.Quit()
	app.Settings().SetTheme(NewTheme())

	a := &App{fyneApp: app, inv: sampleInventory(), user: xo.User{Name: "admin"}}
	templates := []xo.VM{{
		ID: "tpl-alma", Name: "AlmaLinux 10", Pool: "pool-lab",
		CPUs: xo.VMCPUs{Number: 1, Max: 2}, Memory: xo.VMMemory{Size: 4 << 30},
		TemplateInfo: xo.VMTemplateInfo{Disks: []xo.VMTemplateDisk{{
			Bootable: true, Type: "system", Size: 10 << 30,
		}}},
	}}
	builder := a.newCreateVMBuilder(templates)
	for label := range builder.templateByLabel {
		builder.templateSelect.SetSelected(label)
	}
	if builder.installMode == nil || builder.installMode.Selected != "PXE" {
		t.Fatalf("install mode = %+v", builder.installMode)
	}
	if builder.installMode == nil || strings.Join(builder.installMode.Options, ",") != "PXE,ISO/DVD" {
		t.Fatalf("diskless install options = %+v", builder.installMode)
	}
	if builder.installSSHPanel.Visible() || builder.installCustomPanel.Visible() {
		t.Fatal("cloud-init panels should stay hidden for a diskless template")
	}
	if len(builder.interfaceRows) != 1 || builder.interfaceRows[0].network != "net-01" {
		t.Fatalf("interfaces = %+v", builder.interfaceRows)
	}
}

func TestFetchTemplateDevices(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/rest/v0/vbds/vbd-1":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"id": "vbd-1", "VDI": "vdi-1", "position": "0", "is_cd_drive": false,
			})
		case "/rest/v0/vdis/vdi-1":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"id": "vdi-1", "name_label": "AlmaLinux disk", "name_description": "root",
				"size": 10 << 30, "$SR": "sr-shared",
			})
		case "/rest/v0/vifs/vif-1":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"id": "vif-1", "$network": "net-01", "device": "0",
			})
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()

	client, err := xo.NewClient(xo.Config{Server: server.URL, Token: "t", Timeout: 5 * time.Second})
	if err != nil {
		t.Fatal(err)
	}
	a := &App{inv: sampleInventory()}
	builder := &createVMBuilder{app: a, client: client}
	template := xo.VM{
		ID: "tpl-cloud", Name: "AlmaLinux 9 Cloud-init", Pool: "pool-lab",
		VBDs: []string{"vbd-1"}, VIFs: []string{"vif-1"},
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	interfaces, disks := builder.fetchTemplateDevices(ctx, template, "pool-lab")
	if len(interfaces) != 1 || interfaces[0].network != "net-01" {
		t.Fatalf("interfaces = %+v", interfaces)
	}
	if len(disks) != 1 {
		t.Fatalf("disks = %+v", disks)
	}
	if disks[0].name != "AlmaLinux disk" || disks[0].description != "root" ||
		disks[0].sizeBytes != 10<<30 || disks[0].srID != "sr-shared" || !disks[0].existing {
		t.Fatalf("disk = %+v", disks[0])
	}
}

func TestCreateVMFormLoadsTemplateDevices(t *testing.T) {
	app := test.NewApp()
	defer app.Quit()
	app.Settings().SetTheme(NewTheme())

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/rest/v0/vdis":
			_, _ = w.Write([]byte("[]"))
		case "/rest/v0/vbds/vbd-1":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"id": "vbd-1", "VDI": "vdi-1", "position": "0", "is_cd_drive": false,
			})
		case "/rest/v0/vdis/vdi-1":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"id": "vdi-1", "name_label": "AlmaLinux disk", "name_description": "root",
				"size": 10 << 30, "$SR": "sr-shared",
			})
		case "/rest/v0/vifs/vif-1":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"id": "vif-1", "$network": "net-01", "device": "0",
			})
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()

	client, err := xo.NewClient(xo.Config{Server: server.URL, Token: "t", Timeout: 5 * time.Second})
	if err != nil {
		t.Fatal(err)
	}
	a := &App{fyneApp: app, inv: sampleInventory(), client: client, user: xo.User{Name: "admin"}}
	templates := []xo.VM{{
		ID: "tpl-cloud", Name: "AlmaLinux 9 Cloud-init", Pool: "pool-lab",
		VBDs: []string{"vbd-1"}, VIFs: []string{"vif-1"},
	}}
	builder := a.newCreateVMBuilder(templates)
	for label := range builder.templateByLabel {
		builder.templateSelect.SetSelected(label)
	}
	select {
	case <-builder.devicesLoaded:
	case <-time.After(2 * time.Second):
		t.Fatal("template devices did not load")
	}
	if len(builder.diskRows) != 1 || builder.diskRows[0].name != "AlmaLinux disk" {
		t.Fatalf("disks = %+v", builder.diskRows)
	}
	if len(builder.interfaceRows) != 1 || builder.interfaceRows[0].network != "net-01" {
		t.Fatalf("interfaces = %+v", builder.interfaceRows)
	}
}
