package ui

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/test"
	"fyne.io/fyne/v2/widget"

	"github.com/metal3d/xoboard/internal/ai"
	"github.com/metal3d/xoboard/internal/xo"
)

func TestAssistantMarkdownAndThinkingRendering(t *testing.T) {
	app := test.NewApp()
	defer app.Quit()
	app.Settings().SetTheme(NewTheme())

	page := newAssistantPage(&App{})
	stream := newAssistantStream(page)
	stream.setThinking("checking the VM power state")
	stream.setAnswer("# Summary\n\n- **Running**\n- 4 vCPUs\n\n```sh\nxe vm-list\n```\n")
	stream.finalize()

	if stream.raw == "" || stream.rich.Segments == nil {
		t.Fatal("markdown was not rendered")
	}
	hasCodeBlock := false
	for _, segment := range stream.rich.Segments {
		if _, ok := segment.(*widget.CodeBlockSegment); ok {
			hasCodeBlock = true
		}
	}
	if !hasCodeBlock {
		t.Errorf("markdown code block missing from segments: %#v", stream.rich.Segments)
	}
	if !stream.thinkingBtn.Visible() {
		t.Error("reasoning toggle should be visible when thinking text exists")
	}
	if stream.thinkingLabel.Visible() {
		t.Error("reasoning text should stay collapsed by default")
	}
	stream.thinkingBtn.OnTapped()
	if !stream.thinkingLabel.Visible() || stream.thinkingLabel.Text != "checking the VM power state" {
		t.Errorf("reasoning toggle did not reveal text: visible=%v text=%q",
			stream.thinkingLabel.Visible(), stream.thinkingLabel.Text)
	}
}

func TestAssistantDockSurvivesNavigationAndKeepsCurrentView(t *testing.T) {
	a := newRenderApp(t, sampleInventory())
	defer a.win.Close()
	a.win.Resize(fyne.NewSize(1440, 900))
	a.saveAssistantConfig(ai.Config{
		Enabled:  true,
		Provider: ai.ProviderOllama,
		Model:    "qwen3:14b",
	})

	a.selectView("vms")
	viewWidget := a.content.Objects[0]
	a.selectAssistant()
	if !a.onAssistant || !a.dockOpen || !a.dockLayer.Visible() {
		t.Fatal("assistant tab did not open")
	}
	if a.dockTabs.Selected() != a.dockAssistant {
		t.Fatal("assistant tab not selected")
	}
	if len(a.content.Objects) != 1 || a.content.Objects[0] != viewWidget {
		t.Fatal("opening the assistant replaced the current view")
	}
	if a.sidebar == nil || a.sidebar.rows["assistant"] == nil {
		t.Fatal("assistant row missing from the sidebar")
	}

	a.assistant.conv = []ai.Message{{Role: ai.RoleUser, Content: "hello"}}
	a.assistant.addUserItem("hello")
	a.selectView("hosts")
	if !a.onAssistant || !a.dockOpen || !a.dockLayer.Visible() {
		t.Fatal("navigating closed the assistant dock")
	}
	if len(a.assistant.conv) != 1 || a.assistant.conv[0].Content != "hello" {
		t.Fatalf("conversation after navigation = %+v", a.assistant.conv)
	}

	a.closeAssistant()
	if a.onAssistant || a.dockOpen || a.dockLayer.Visible() {
		t.Fatal("assistant dock did not close")
	}
	if len(a.assistant.conv) != 1 || a.assistant.conv[0].Content != "hello" {
		t.Fatalf("conversation lost after closing: %+v", a.assistant.conv)
	}

	a.selectView("assistant")
	if !a.onAssistant || !a.dockOpen {
		t.Fatal("sidebar assistant selection did not reopen the dock")
	}
	if len(a.assistant.conv) != 1 || a.assistant.conv[0].Content != "hello" {
		t.Fatalf("conversation after reopening = %+v", a.assistant.conv)
	}

	a.sidebar.SetAssistantStatus("•", "warning")
	if row := a.sidebar.rows["assistant"]; row == nil || row.Badge != "•" {
		t.Fatalf("assistant badge was not applied: %+v", row)
	}
}

func TestDockOverlayLayoutClampsWidth(t *testing.T) {
	tests := []struct {
		name        string
		width       float32
		available   float32
		maxWidth    float32
		minWidth    float32
		wantRight   bool
		wantClamped bool
	}{
		{
			name: "wide dock is clamped to fraction", width: 1200, available: 1200,
			maxWidth: 1200 * maxDockFraction, wantRight: true, wantClamped: true,
		},
		{
			name: "narrow dock keeps minimum", width: 200, available: 1000,
			minWidth: minDockWidth, wantRight: true,
		},
		{
			name: "dock never exceeds available width", width: 600, available: 500,
			maxWidth: 500, wantRight: true, wantClamped: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			width := tt.width
			child := widget.NewLabel("dock")
			dockOverlayLayout{width: &width}.Layout([]fyne.CanvasObject{child}, fyne.NewSize(tt.available, 800))
			got := child.Size().Width
			if tt.wantClamped && got > tt.maxWidth+0.1 {
				t.Errorf("width = %.1f, want at most %.1f", got, tt.maxWidth)
			}
			if tt.minWidth > 0 && got < tt.minWidth {
				t.Errorf("width = %.1f, want at least %.1f", got, tt.minWidth)
			}
			if got > tt.available {
				t.Errorf("width = %.1f exceeds available %.1f", got, tt.available)
			}
			if tt.wantRight && child.Position().X != tt.available-got {
				t.Errorf("x = %.1f, want right-aligned at %.1f", child.Position().X, tt.available-got)
			}
		})
	}
}

func TestAssistantToolsAreReadOnlyAndDescribed(t *testing.T) {
	app := &App{}
	tools := app.buildAssistantTools(nil, sampleInventory(), "")
	want := []string{
		"get_current_user", "get_overview", "get_resource", "get_stats",
		"get_vm_devices", "list_resources", "list_users", "navigate", "open_resource",
	}
	if got := sortedToolNames(tools); !slices.Equal(got, want) {
		t.Fatalf("tools = %v, want %v", got, want)
	}
	for _, tool := range tools {
		if tool.Description == "" || tool.Parameters == nil || tool.Run == nil || tool.Validate == nil {
			t.Errorf("tool %q is incomplete", tool.Name)
		}
		if tool.Mutating {
			t.Errorf("tool %q must be read-only", tool.Name)
		}
		if tool.Sensitive != nil && tool.Sensitive(map[string]any{}) {
			t.Errorf("tool %q should not require approval", tool.Name)
		}
	}
}

func findAssistantTool(t *testing.T, tools []ai.Tool, name string) *ai.Tool {
	t.Helper()
	for i := range tools {
		if tools[i].Name == name {
			return &tools[i]
		}
	}
	t.Fatalf("tool %q not found", name)
	return nil
}

func runAssistantTool(t *testing.T, tool *ai.Tool, args map[string]any) (string, error) {
	t.Helper()
	if err := tool.Validate(args); err != nil {
		return "", err
	}
	return tool.Run(context.Background(), args)
}

func TestAssistantToolsOutput(t *testing.T) {
	shell := &App{user: xo.User{
		ID: "user-patrice", Name: "Patrice", Username: "patrice",
		Email: "patrice@example.org", Permission: "admin",
	}}
	tools := shell.buildAssistantTools(nil, sampleInventory(), "")

	tests := []struct {
		name       string
		tool       string
		args       map[string]any
		wantSubstr []string
		wantNot    []string
		wantErr    string
	}{
		{
			name: "list virtual machines",
			tool: "list_resources",
			args: map[string]any{"kind": "VM"},
			wantSubstr: []string{
				"Virtual machines:", "web-01", "api-01", "Running",
			},
		},
		{
			name: "list hosts filtered by pool",
			tool: "list_resources",
			args: map[string]any{"kind": "hosts", "pool": "lab"},
			wantSubstr: []string{
				"Hosts:", "node-01", "node-02", "XCP-ng",
			},
		},
		{
			name: "list VMs created by current user",
			tool: "list_resources",
			args: map[string]any{"kind": "VM", "owner": "me"},
			wantSubstr: []string{
				"Virtual machines:", "web-01", "web-02", "ci-01", "Patrice", "creator: Patrice",
			},
			wantNot: []string{"api-01", "test-01", "db-01"},
		},
		{
			name: "list VMs shows creators and imported marker",
			tool: "list_resources",
			args: map[string]any{"kind": "VM"},
			wantSubstr: []string{
				"Creator", "Patrice", "user-alice", "no creator (imported/legacy)",
			},
		},
		{
			name:       "owner filter accepts current account email",
			tool:       "list_resources",
			args:       map[string]any{"kind": "VM", "owner": "patrice@example.org"},
			wantSubstr: []string{"web-01", "creator: Patrice"},
			wantNot:    []string{"api-01"},
		},
		{
			name: "get current user exposes UUID",
			tool: "get_current_user",
			args: map[string]any{},
			wantSubstr: []string{
				"ID: user-patrice", "Name: Patrice", "creation.user",
			},
		},
		{
			name:    "owner filter rejects non VM",
			tool:    "list_resources",
			args:    map[string]any{"kind": "Host", "owner": "me"},
			wantErr: "owner filter is only supported for VM",
		},
		{
			name:    "unknown owner is rejected",
			tool:    "list_resources",
			args:    map[string]any{"kind": "VM", "owner": "nobody"},
			wantErr: "unknown user",
		},
		{
			name: "overview lists attention items",
			tool: "get_overview",
			args: map[string]any{},
			wantSubstr: []string{
				"VMs:", "Hosts:", "Attention list:", "archive", "ci-01",
			},
		},
		{
			name:    "unknown kind is rejected",
			tool:    "list_resources",
			args:    map[string]any{"kind": "switch"},
			wantErr: "unknown resource kind",
		},
		{
			name:    "unknown pool is rejected",
			tool:    "get_overview",
			args:    map[string]any{"pool": "missing"},
			wantErr: "unknown pool",
		},
		{
			name:    "stats only supports VM and Host",
			tool:    "get_stats",
			args:    map[string]any{"kind": "Pool", "name": "lab"},
			wantErr: "only supports VM and Host",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tool := findAssistantTool(t, tools, tt.tool)
			out, err := runAssistantTool(t, tool, tt.args)
			if err != nil {
				if tt.wantErr == "" || !strings.Contains(err.Error(), tt.wantErr) {
					t.Fatalf("error = %v, want %q", err, tt.wantErr)
				}
				return
			}
			if tt.wantErr != "" {
				t.Fatalf("error = nil, want %q (output: %s)", tt.wantErr, out)
			}
			for _, want := range tt.wantSubstr {
				if !strings.Contains(out, want) {
					t.Errorf("output missing %q:\n%s", want, out)
				}
			}
			for _, reject := range tt.wantNot {
				if strings.Contains(out, reject) {
					t.Errorf("output unexpectedly contains %q:\n%s", reject, out)
				}
			}
		})
	}
}

func TestAssistantUsersDirectoryAndOwnerTools(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/rest/v0/users" {
			http.NotFound(w, r)
			return
		}
		_ = json.NewEncoder(w).Encode([]map[string]any{
			{"id": "user-patrice", "name": "Patrice", "username": "patrice", "email": "patrice@example.org", "permission": "admin"},
			{"id": "user-alice", "name": "Alice", "username": "alice", "email": "alice@example.org", "permission": "none"},
		})
	}))
	defer server.Close()
	client, err := xo.NewClient(xo.Config{Server: server.URL, Token: "t"})
	if err != nil {
		t.Fatal(err)
	}
	shell := &App{user: xo.User{ID: "user-patrice", Name: "Patrice", Username: "patrice", Email: "patrice@example.org"}}
	tools := shell.buildAssistantTools(client, sampleInventory(), "")

	out, err := runAssistantTool(t, findAssistantTool(t, tools, "list_users"), nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"user-alice", "Alice", "alice@example.org", "user-patrice"} {
		if !strings.Contains(out, want) {
			t.Errorf("list_users output missing %q:\n%s", want, out)
		}
	}

	out, err = runAssistantTool(t, findAssistantTool(t, tools, "list_resources"), map[string]any{
		"kind": "VM", "owner": "Alice",
	})
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"api-01", "db-01", "Alice <alice@example.org>"} {
		if !strings.Contains(out, want) {
			t.Errorf("owner filtered output missing %q:\n%s", want, out)
		}
	}
	if strings.Contains(out, "web-01") {
		t.Errorf("owner filtered output should not contain another user's VM:\n%s", out)
	}
}

func TestAssistantNavigateAppliesUIFilter(t *testing.T) {
	a := newRenderApp(t, sampleInventory())
	defer a.win.Close()
	client, err := xo.NewClient(xo.Config{Server: "http://127.0.0.1:1", Token: "t"})
	if err != nil {
		t.Fatal(err)
	}
	a.client = client
	tools := a.buildAssistantTools(client, a.inv, "")
	out, err := runAssistantTool(t, findAssistantTool(t, tools, "navigate"), map[string]any{
		"view": "vms", "filter": "Patrice",
	})
	if err != nil {
		t.Fatal(err)
	}
	if a.currentKey != "vms" || a.list.FilterText() != "Patrice" {
		t.Fatalf("view=%q filter=%q output=%q", a.currentKey, a.list.FilterText(), out)
	}
	if got := a.list.VisibleCount(); got != 3 {
		t.Fatalf("visible VMs after creator filter = %d, want 3", got)
	}
}

func TestAssistantConfigRoundTripAndEnvKey(t *testing.T) {
	fyneApp := test.NewApp()
	defer fyneApp.Quit()
	shell := &App{fyneApp: fyneApp}
	cfg := ai.Config{
		Enabled:       true,
		Provider:      ai.ProviderOpenAI,
		BaseURL:       "https://llm.home/v1",
		APIKey:        "prefs-key",
		Model:         "Qwen4",
		SystemPrompt:  "custom prompt",
		ContextWindow: 524288,
		MaxTokens:     4096,
	}
	shell.saveAssistantConfig(cfg)
	got := shell.assistantStoredConfig()
	if !got.Enabled || got.Provider != ai.ProviderOpenAI || got.BaseURL != "https://llm.home/v1" ||
		got.Model != "Qwen4" || got.SystemPrompt != "custom prompt" ||
		got.ContextWindow != 524288 || got.MaxTokens != 4096 || got.APIKey != "prefs-key" {
		t.Fatalf("stored config = %+v", got)
	}
	t.Setenv(assistantAPIKeyEnv, "env-key")
	if effective := shell.assistantConfig(); effective.APIKey != "env-key" {
		t.Errorf("env key did not override prefs: %q", effective.APIKey)
	}
	if stored := shell.assistantStoredConfig(); stored.APIKey != "prefs-key" {
		t.Errorf("env key leaked into stored config: %q", stored.APIKey)
	}
}

func TestAssistantHelperFunctions(t *testing.T) {
	if got := formatTokenCount(524288); got != "524.2k" {
		t.Errorf("formatTokenCount = %q", got)
	}
	if got := truncateInline("a  b\n c", 10); got != "a b c" {
		t.Errorf("truncateInline = %q", got)
	}

	kindTests := []struct {
		input   string
		want    string
		wantErr bool
	}{
		{"VM", "vms", false}, {"virtual machines", "vms", false}, {"host", "hosts", false},
		{"Storage", "srs", false}, {"network", "networks", false}, {"tasks", "tasks", false},
		{"switch", "", true},
	}
	for _, tt := range kindTests {
		got, err := normalizeAssistantKind(tt.input)
		if (err != nil) != tt.wantErr || got != tt.want {
			t.Errorf("normalizeAssistantKind(%q) = %q, %v; want %q, err=%v", tt.input, got, err, tt.want, tt.wantErr)
		}
	}

	inv := sampleInventory()
	poolTests := []struct {
		args      map[string]any
		current   string
		wantID    string
		wantScope string
		wantErr   bool
	}{
		{map[string]any{}, "", "", "all pools", false},
		{map[string]any{}, "pool-lab", "pool-lab", "pool lab", false},
		{map[string]any{"pool": "lab"}, "", "pool-lab", "pool lab", false},
		{map[string]any{"pool": "*"}, "pool-lab", "", "all pools", false},
		{map[string]any{"pool": "missing"}, "", "", "", true},
	}
	for _, tt := range poolTests {
		id, scope, _, err := resolveAssistantPool(inv, tt.args, tt.current)
		if (err != nil) != tt.wantErr || id != tt.wantID || scope != tt.wantScope {
			t.Errorf("resolveAssistantPool(%v, %q) = %q, %q, %v; want %q, %q err=%v",
				tt.args, tt.current, id, scope, err, tt.wantID, tt.wantScope, tt.wantErr)
		}
	}

	if resource, err := findAssistantResource(inv, "VM", "web-01"); err != nil || resource.ID != "vm-web-01" {
		t.Errorf("findAssistantResource by name = %+v, %v", resource, err)
	}
	if resource, err := findAssistantResource(inv, "SR", "sr-maint"); err != nil || resource.Name != "archive" {
		t.Errorf("findAssistantResource by ID = %+v, %v", resource, err)
	}
	if _, err := findAssistantResource(inv, "VM", "missing"); err == nil {
		t.Error("unknown resource accepted")
	}
	if _, err := findAssistantResource(nil, "VM", "web-01"); err == nil {
		t.Error("nil inventory accepted")
	}

	shell := &App{
		server: "https://xo.example.org", poolID: "pool-lab", onOverview: true, inv: inv,
		user: xo.User{ID: "user-patrice", Name: "Patrice", Email: "patrice@example.org"},
	}
	note := shell.assistantContextNote()
	for _, want := range []string{
		"Xen Orchestra server: https://xo.example.org", "id user-patrice",
		"VM ownership: creation.user", "pool filter: lab", "active main view: Overview",
	} {
		if !strings.Contains(note, want) {
			t.Errorf("context note missing %q:\n%s", want, note)
		}
	}
}

func TestAssistantToolsRequireData(t *testing.T) {
	tools := (&App{}).buildAssistantTools(nil, nil, "")
	dataTools := map[string]bool{
		"get_overview": true, "list_resources": true, "get_resource": true,
		"get_stats": true, "get_vm_devices": true, "open_resource": true,
	}
	for _, tool := range tools {
		if !dataTools[tool.Name] {
			continue
		}
		if err := tool.Validate(map[string]any{"kind": "VM", "name": "web-01"}); err == nil {
			t.Errorf("tool %q accepted nil client and inventory", tool.Name)
		}
	}
}

func TestAssistantSettingsPanelApply(t *testing.T) {
	app := test.NewApp()
	defer app.Quit()
	shell := &App{fyneApp: app}
	panel := shell.newAssistantSettingsPanel()
	panel.enabled.SetChecked(true)
	panel.provider.SetSelected(assistantProviderLabel(ai.ProviderOpenAI))
	panel.baseURL.SetText("https://llm.example/v1")
	panel.apiKey.SetText("secret-key")
	panel.model.SetText("model-x")
	panel.systemPrompt.SetText("be concise")
	panel.contextWindow.SetValue(32768)
	panel.maxTokens.SetValue(1024)
	panel.apply(shell)
	if panel.cancel != nil {
		panel.cancel()
	}

	got := shell.assistantStoredConfig()
	if !got.Enabled || got.Provider != ai.ProviderOpenAI || got.BaseURL != "https://llm.example/v1" ||
		got.APIKey != "secret-key" || got.Model != "model-x" || got.SystemPrompt != "be concise" ||
		got.ContextWindow != 32768 || got.MaxTokens != 1024 {
		t.Fatalf("stored config = %+v", got)
	}
}

func TestDockWideRestoresWidth(t *testing.T) {
	a := newRenderApp(t, sampleInventory())
	defer a.win.Close()
	a.win.Resize(fyne.NewSize(1440, 900))
	a.inspectorWidth = defaultInspectorWidth
	a.toggleDockWide()
	if !a.dockWide || a.inspectorWidth <= defaultInspectorWidth {
		t.Fatalf("wide dock width = %.0f wide=%v", a.inspectorWidth, a.dockWide)
	}
	a.toggleDockWide()
	if a.dockWide || a.inspectorWidth != defaultInspectorWidth {
		t.Fatalf("restored width = %.0f wide=%v, want %.0f", a.inspectorWidth, a.dockWide, float32(defaultInspectorWidth))
	}
}

func TestAssistantSidebarAlwaysVisibleAndOpensSettingsWhenUnconfigured(t *testing.T) {
	tests := []struct {
		name    string
		prepare func(*App)
	}{
		{name: "disabled by default"},
		{
			name: "enabled without model",
			prepare: func(a *App) {
				a.saveAssistantConfig(ai.Config{
					Enabled:  true,
					Provider: ai.ProviderOllama,
				})
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			a := newRenderApp(t, sampleInventory())
			defer a.win.Close()
			a.win.Resize(fyne.NewSize(1440, 900))
			if tt.prepare != nil {
				tt.prepare(a)
			}

			row := a.sidebar.rows["assistant"]
			if row == nil || !row.Visible() {
				t.Fatal("assistant sidebar row should always be visible")
			}

			a.selectView("assistant")
			if a.onAssistant || a.dockOpen {
				t.Fatal("assistant dock should stay closed until the assistant is configured")
			}
			if !a.pendingAssistant {
				t.Fatal("selecting assistant should request the assistant settings")
			}
			top := a.win.Canvas().Overlays().Top()
			if top == nil {
				t.Fatal("settings dialog did not open")
			}
			tabs := findAppTabs(top)
			if tabs == nil {
				t.Fatal("settings tabs were not found in the dialog")
			}
			if tabs.CurrentTabIndex() != 1 || tabs.CurrentTab().Text != tr("Assistant") {
				t.Fatalf("selected settings tab = %d %q, want Assistant", tabs.CurrentTabIndex(), tabs.CurrentTab().Text)
			}
		})
	}
}

func TestAssistantSettingsConfirmOpensDockWhenConfigured(t *testing.T) {
	a := newRenderApp(t, sampleInventory())
	defer a.win.Close()
	a.win.Resize(fyne.NewSize(1440, 900))

	a.pendingAssistant = true
	panel := a.newAssistantSettingsPanel()
	panel.enabled.SetChecked(true)
	panel.model.SetText("qwen3:14b")
	a.applyAssistantSettings(panel, true)
	if panel.cancel != nil {
		panel.cancel()
	}

	if !a.onAssistant || !a.dockOpen || !a.dockLayer.Visible() {
		t.Fatal("assistant dock did not open after enabling and configuring the assistant")
	}
	if a.pendingAssistant {
		t.Fatal("pending assistant request was not cleared")
	}
	if a.assistant.setupBtn.Visible() {
		t.Fatal("setup button should hide once the assistant is configured")
	}
	if a.assistant.input.Disabled() {
		t.Fatal("prompt should be enabled once the assistant is configured")
	}
	if a.win.Canvas().Focused() != a.assistant.input {
		t.Fatalf("focused object = %T, want assistant prompt", a.win.Canvas().Focused())
	}
}

func TestAssistantSidebarRowStaysVisibleWhenDisabled(t *testing.T) {
	a := newRenderApp(t, sampleInventory())
	defer a.win.Close()
	a.win.Resize(fyne.NewSize(1440, 900))
	row := a.sidebar.rows["assistant"]
	if row == nil || !row.Visible() {
		t.Fatal("assistant sidebar row should be visible while the assistant is disabled")
	}

	a.saveAssistantConfig(ai.Config{
		Enabled:  true,
		Provider: ai.ProviderOllama,
		Model:    "qwen3:14b",
	})
	a.selectAssistant()
	if !a.onAssistant || !a.dockOpen {
		t.Fatal("configured assistant dock did not open")
	}
	panel := a.newAssistantSettingsPanel()
	panel.enabled.SetChecked(false)
	panel.apply(a)
	if panel.cancel != nil {
		panel.cancel()
	}
	if !row.Visible() {
		t.Fatal("assistant sidebar row should stay visible when disabled")
	}
	if a.onAssistant || a.dockOpen {
		t.Fatal("disabling the assistant should close an open assistant dock")
	}
}

func findAppTabs(object fyne.CanvasObject) *container.AppTabs {
	switch typed := object.(type) {
	case *container.AppTabs:
		return typed
	case *fyne.Container:
		for _, child := range typed.Objects {
			if tabs := findAppTabs(child); tabs != nil {
				return tabs
			}
		}
	case fyne.Widget:
		renderer := test.WidgetRenderer(typed)
		if renderer == nil {
			return nil
		}
		for _, child := range renderer.Objects() {
			if tabs := findAppTabs(child); tabs != nil {
				return tabs
			}
		}
	}
	return nil
}
