package xo

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/gorilla/websocket"
	"github.com/vatesfr/xenorchestra-go-sdk/pkg/apierror"
)

func TestNewClientValidation(t *testing.T) {
	tests := []struct {
		name    string
		cfg     Config
		wantErr string
	}{
		{name: "no server", cfg: Config{Token: "t"}, wantErr: "server URL is required"},
		{name: "no auth", cfg: Config{Server: "http://xo"}, wantErr: "provide either a token"},
		{name: "both auth", cfg: Config{Server: "http://xo", Token: "t", Username: "u", Password: "p"}, wantErr: "not both"},
		{name: "bad scheme", cfg: Config{Server: "ftp://xo", Token: "t"}, wantErr: "unsupported scheme"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			_, err := NewClient(test.cfg)
			if err == nil || !strings.Contains(err.Error(), test.wantErr) {
				t.Fatalf("error = %v, want %q", err, test.wantErr)
			}
		})
	}
}

func TestClientSendsTokenCookie(t *testing.T) {
	var gotCookie string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		cookie, err := r.Cookie("authenticationToken")
		if err == nil {
			gotCookie = cookie.Value
		}
		_ = json.NewEncoder(w).Encode(User{ID: "u1", Name: "admin"})
	}))
	defer server.Close()

	client, err := NewClient(Config{Server: server.URL, Token: "secret"})
	if err != nil {
		t.Fatal(err)
	}
	user, err := client.Me(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if gotCookie != "secret" {
		t.Fatalf("cookie = %q, want secret", gotCookie)
	}
	if user.Name != "admin" {
		t.Fatalf("user = %+v", user)
	}
}

func TestClientPasswordLogin(t *testing.T) {
	var (
		mu            sync.Mutex
		loginEmail    string
		loginPassword string
		tokenCalls    int
		restCookie    string
	)
	upgrader := websocket.Upgrader{CheckOrigin: func(*http.Request) bool { return true }}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/":
			conn, err := upgrader.Upgrade(w, r, nil)
			if err != nil {
				return
			}
			defer conn.Close()
			for {
				_, data, err := conn.ReadMessage()
				if err != nil {
					return
				}
				var req struct {
					ID     json.RawMessage `json:"id"`
					Method string          `json:"method"`
					Params map[string]any  `json:"params"`
				}
				if err := json.Unmarshal(data, &req); err != nil {
					return
				}
				var result any
				switch req.Method {
				case "session.signIn":
					mu.Lock()
					loginEmail, _ = req.Params["email"].(string)
					loginPassword, _ = req.Params["password"].(string)
					mu.Unlock()
					result = map[string]any{"id": "user-1"}
				case "token.create":
					mu.Lock()
					tokenCalls++
					call := tokenCalls
					mu.Unlock()
					if call == 1 {
						result = "sdk-internal-token"
					} else {
						result = "rest-token"
					}
				case "token.delete":
					result = nil
				default:
					result = nil
				}
				response, err := json.Marshal(map[string]any{"jsonrpc": "2.0", "id": req.ID, "result": result})
				if err != nil {
					return
				}
				if err := conn.WriteMessage(websocket.TextMessage, response); err != nil {
					return
				}
			}
		case "/rest/v0/users/me":
			cookie, err := r.Cookie("authenticationToken")
			if err != nil || cookie.Value != "rest-token" {
				w.WriteHeader(http.StatusUnauthorized)
				return
			}
			mu.Lock()
			restCookie = cookie.Value
			mu.Unlock()
			writeJSON(t, w, map[string]any{"id": "u1", "name": "admin"})
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()

	client, err := NewClient(Config{Server: server.URL, Username: "me@example.org", Password: "pw"})
	if err != nil {
		t.Fatal(err)
	}
	user, err := client.Me(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	mu.Lock()
	gotEmail, gotPassword, calls, gotCookie := loginEmail, loginPassword, tokenCalls, restCookie
	mu.Unlock()
	if gotEmail != "me@example.org" || gotPassword != "pw" {
		t.Fatalf("SDK login credentials = %q/%q", gotEmail, gotPassword)
	}
	if calls != 2 {
		t.Fatalf("token.create calls = %d, want 2 (SDK session + REST token)", calls)
	}
	if gotCookie != "rest-token" {
		t.Fatalf("REST cookie = %q, want rest-token", gotCookie)
	}
	if user.Name != "admin" {
		t.Fatalf("user = %+v", user)
	}
	if cfg := client.Config(); cfg.Token != "" || cfg.Username != "me@example.org" {
		t.Fatalf("Config() = %+v, want password mode without derived token", cfg)
	}
}

func TestWebsocketURL(t *testing.T) {
	tests := []struct {
		name    string
		server  string
		want    string
		wantErr bool
	}{
		{name: "https", server: "https://xo.example.org/", want: "wss://xo.example.org"},
		{name: "http with path", server: "http://10.0.0.1:8080/xo/", want: "ws://10.0.0.1:8080/xo"},
		{name: "bad scheme", server: "ftp://xo.example.org", wantErr: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := websocketURL(tt.server)
			if tt.wantErr {
				if err == nil {
					t.Fatal("websocketURL() error = nil, want an error")
				}
				return
			}
			if err != nil {
				t.Fatalf("websocketURL() error = %v", err)
			}
			if got != tt.want {
				t.Fatalf("websocketURL() = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestInventoryLoadsCollections(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Cookie") == "" {
			t.Errorf("missing auth cookie for %s", r.URL.Path)
		}
		switch r.URL.Path {
		case "/rest/v0/vms":
			requireFields(t, r)
			writeJSON(t, w, []map[string]any{{
				"id": "vm-1", "name_label": "web", "power_state": "Running",
				"CPUs": map[string]any{"number": 2}, "memory": map[string]any{"size": 4 << 30},
				"$pool": "pool-1", "$container": "host-1", "mainIpAddress": "10.0.0.10",
			}})
		case "/rest/v0/hosts":
			requireFields(t, r)
			writeJSON(t, w, []map[string]any{{
				"id": "host-1", "name_label": "node-01", "power_state": "Running", "enabled": true,
				"memory": map[string]any{"size": 64 << 30, "usage": 20 << 30},
				"cpus":   map[string]any{"cores": 16, "sockets": 2},
				"$pool":  "pool-1",
			}})
		case "/rest/v0/pools":
			requireFields(t, r)
			writeJSON(t, w, []map[string]any{{"id": "pool-1", "name_label": "lab"}})
		case "/rest/v0/srs":
			requireFields(t, r)
			writeJSON(t, w, []map[string]any{{"id": "sr-1", "name_label": "shared", "size": 1 << 40, "physical_usage": 500 << 30, "$pool": "pool-1"}})
		case "/rest/v0/networks":
			requireFields(t, r)
			writeJSON(t, w, []map[string]any{{"id": "net-1", "name_label": "net", "$pool": "pool-1"}})
		case "/rest/v0/tasks":
			requireFields(t, r)
			writeJSON(t, w, []map[string]any{{"id": "task-1", "status": "success", "start": 1000}})
		case "/rest/v0/hosts/host-1/stats":
			writeJSON(t, w, map[string]any{
				"stats": map[string]any{
					"cpus":       map[string]any{"0": []any{10, 20}, "1": []any{30, 40}},
					"memory":     []any{64 << 30},
					"memoryFree": []any{44 << 30},
				},
			})
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()

	client, err := NewClient(Config{Server: server.URL, Token: "t", Timeout: 5 * time.Second})
	if err != nil {
		t.Fatal(err)
	}
	inv, err := client.Inventory(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(inv.VMs) != 1 || len(inv.Hosts) != 1 || len(inv.Pools) != 1 || len(inv.SRs) != 1 || len(inv.Networks) != 1 || len(inv.Tasks) != 1 {
		t.Fatalf("inventory sizes = %d/%d/%d/%d/%d/%d", len(inv.VMs), len(inv.Hosts), len(inv.Pools), len(inv.SRs), len(inv.Networks), len(inv.Tasks))
	}
	if inv.PoolName("pool-1") != "lab" {
		t.Fatalf("pool name = %q", inv.PoolName("pool-1"))
	}
	if inv.HostName("host-1") != "node-01" {
		t.Fatalf("host name = %q", inv.HostName("host-1"))
	}
	stats := inv.HostStats["host-1"]
	if !stats.Available || stats.CPUPercent != 30 {
		t.Fatalf("host stats = %+v, want CPU 30", stats)
	}
}

func TestStatsWithoutMemoryFree(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		writeJSON(t, w, map[string]any{
			"stats": map[string]any{
				"cpuUsage":     []any{8.0, 9.0},
				"memory":       []any{12 << 30, 12 << 30},
				"memoryTarget": []any{12 << 30, 12 << 30},
			},
		})
	}))
	defer server.Close()

	client, err := NewClient(Config{Server: server.URL, Token: "t"})
	if err != nil {
		t.Fatal(err)
	}
	stats, err := client.VMStats(context.Background(), "vm-1")
	if err != nil {
		t.Fatal(err)
	}
	if stats.CPUPercent != 9 || len(stats.CPU) != 2 {
		t.Fatalf("CPU = %v, series = %d", stats.CPUPercent, len(stats.CPU))
	}
	if len(stats.Memory) != 0 {
		t.Fatalf("memory series = %+v, want empty without memoryFree", stats.Memory)
	}
	if stats.MemTotal != 12<<30 || stats.MemUsed != 0 {
		t.Fatalf("memory = %v/%v", stats.MemUsed, stats.MemTotal)
	}
}

func TestStatsUsesCPUUsageAndMemory(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		writeJSON(t, w, map[string]any{
			"stats": map[string]any{
				"cpuUsage":   []any{12.5, nil, 27.5},
				"memory":     []any{8 << 30},
				"memoryFree": []any{2 << 30},
			},
		})
	}))
	defer server.Close()

	client, err := NewClient(Config{Server: server.URL, Token: "t"})
	if err != nil {
		t.Fatal(err)
	}
	stats, err := client.VMStats(context.Background(), "vm-1")
	if err != nil {
		t.Fatal(err)
	}
	if stats.CPUPercent != 27.5 {
		t.Fatalf("CPU = %v, want 27.5", stats.CPUPercent)
	}
	if stats.MemUsed != 6<<30 || stats.MemTotal != 8<<30 {
		t.Fatalf("memory = %v/%v", stats.MemUsed, stats.MemTotal)
	}
	if len(stats.CPU) != 2 || len(stats.Memory) != 1 {
		t.Fatalf("series sizes = %d/%d", len(stats.CPU), len(stats.Memory))
	}
	if stats.CPU[0].V != 12.5 || stats.CPU[1].V != 27.5 {
		t.Fatalf("CPU series = %+v", stats.CPU)
	}
	if stats.Memory[0].V != 6<<30 {
		t.Fatalf("memory series = %+v", stats.Memory)
	}
	if stats.Interval != time.Minute {
		t.Fatalf("interval = %v", stats.Interval)
	}
}

func TestAPIErrorIsFriendly(t *testing.T) {
	err := apierror.NewFromResponse(
		http.MethodGet, "https://xo.example.org/rest/v0/vms",
		http.StatusUnauthorized, "401 Unauthorized", []byte(`{"error":"unauthorized"}`),
	)
	if got := FriendlyError(err); !strings.Contains(got, "Authentication refused") {
		t.Fatalf("friendly error = %q", got)
	}
	notFound := apierror.NewFromResponse(
		http.MethodGet, "https://xo.example.org/rest/v0/vms",
		http.StatusNotFound, "404 Not Found", nil,
	)
	if !IsUnsupported(notFound) {
		t.Fatal("404 should be unsupported")
	}
	if IsUnsupported(errors.New("network")) {
		t.Fatal("network error is not unsupported")
	}
	if got := FriendlyError(errors.New("invalid credentials")); !strings.Contains(got, "Authentication refused") {
		t.Fatalf("FriendlyError(invalid credentials) = %q", got)
	}
	unprocessable := apierror.NewFromResponse(
		http.MethodGet, "https://xo.example.org/rest/v0/vms/vm-1/stats",
		http.StatusUnprocessableEntity, "422 Unprocessable Entity", nil,
	)
	if !IsUnprocessable(unprocessable) {
		t.Fatal("422 should be unprocessable")
	}
}

func TestDecodeObject(t *testing.T) {
	vm, err := Decode[VM](map[string]any{
		"id":                "vm-1",
		"name_label":        "web",
		"power_state":       "Running",
		"CPUs":              map[string]any{"number": float64(4)},
		"memory":            map[string]any{"size": float64(8 << 30)},
		"auto_poweron":      true,
		"high_availability": "restart",
	})
	if err != nil {
		t.Fatal(err)
	}
	if vm.ID != "vm-1" || vm.CPUs.Number != 4 || !vm.AutoPoweron || vm.HighAvailability != "restart" {
		t.Fatalf("vm = %+v", vm)
	}
}

func requireFields(t *testing.T, r *http.Request) {
	t.Helper()
	if r.URL.Query().Get("fields") == "" {
		t.Errorf("missing fields query for %s", r.URL.Path)
	}
}

func writeJSON(t *testing.T, w http.ResponseWriter, value any) {
	t.Helper()
	w.Header().Set("Content-Type", "application/json")
	if err := json.NewEncoder(w).Encode(value); err != nil {
		t.Errorf("encode: %v", err)
	}
}

func TestVMTemplates(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/rest/v0/vm-templates" {
			http.NotFound(w, r)
			return
		}
		fields := r.URL.Query().Get("fields")
		for _, want := range []string{"$VBDs", "VIFs", "template_info", "boot", "bios_strings", "isDefaultTemplate", "needsVtpm"} {
			if !strings.Contains(fields, want) {
				t.Errorf("fields %q missing %q", fields, want)
			}
		}
		writeJSON(t, w, []map[string]any{{
			"id": "template-1", "name_label": "Debian 12", "CPUs": map[string]any{"number": 2, "max": 4},
			"memory": map[string]any{"size": 2 << 30}, "os_version": map[string]any{"name": "Debian 12"},
			"$VBDs": []string{"vbd-1"}, "VIFs": []string{"vif-1"},
			"template_info": map[string]any{
				"disks": []map[string]any{{
					"bootable": true, "device": "0", "size": 10 << 30, "type": "system", "SR": "",
				}},
				"install_methods": []string{"cdrom"},
			},
			"boot":              map[string]any{"firmware": "uefi", "order": "cdn"},
			"bios_strings":      map[string]string{"bios-vendor": "Xen"},
			"isDefaultTemplate": true,
			"needsVtpm":         true,
		}})
	}))
	defer server.Close()
	client, err := NewClient(Config{Server: server.URL, Token: "t"})
	if err != nil {
		t.Fatal(err)
	}
	templates, err := client.VMTemplates(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(templates) != 1 || templates[0].Name != "Debian 12" || templates[0].CPUs.Number != 2 {
		t.Fatalf("templates = %+v", templates)
	}
	template := templates[0]
	if len(template.VBDs) != 1 || len(template.VIFs) != 1 || len(template.TemplateInfo.Disks) != 1 ||
		template.Boot.Firmware != "uefi" || template.BiosStrings["bios-vendor"] != "Xen" ||
		!template.IsDefaultTemplate || !template.NeedsVtpm {
		t.Fatalf("template metadata = %+v", template)
	}
}

func TestMeDecodesSSHKeys(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/rest/v0/users/me" {
			http.NotFound(w, r)
			return
		}
		writeJSON(t, w, map[string]any{
			"id": "user-1", "name": "admin",
			"preferences": map[string]any{
				"sshKeys": []map[string]string{{"title": "openpgp:0x1234", "key": "ssh-ed25519 AAAA"}},
			},
		})
	}))
	defer server.Close()
	client, err := NewClient(Config{Server: server.URL, Token: "t"})
	if err != nil {
		t.Fatal(err)
	}
	user, err := client.Me(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(user.Preferences.SSHKeys) != 1 || user.Preferences.SSHKeys[0].Title != "openpgp:0x1234" {
		t.Fatalf("SSH keys = %+v", user.Preferences.SSHKeys)
	}
}
func TestClientUsersAndVMCreation(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/rest/v0/users":
			writeJSON(t, w, []map[string]any{
				{"id": "user-1", "name": "Patrice", "username": "patrice", "email": "patrice@example.org", "permission": "admin"},
				{"id": "user-2", "name": "Alice", "username": "alice", "email": "alice@example.org", "permission": "none"},
			})
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()
	client, err := NewClient(Config{Server: server.URL, Token: "t"})
	if err != nil {
		t.Fatal(err)
	}
	users, err := client.Users(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(users) != 2 || users[0].ID != "user-1" || users[1].Email != "alice@example.org" {
		t.Fatalf("users = %+v", users)
	}
	vm, err := Decode[VM](map[string]any{
		"id": "vm-1", "name_label": "web-01",
		"creation": map[string]any{
			"date": "2025-01-31T14:52:39.486Z", "template": "tpl-1", "user": "user-1",
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if vm.Creation.User != "user-1" || vm.Creation.Template != "tpl-1" || vm.Creation.Date == "" {
		t.Fatalf("creation = %+v", vm.Creation)
	}
}
