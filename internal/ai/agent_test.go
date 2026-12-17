package ai

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"sync"
	"testing"
)

type scriptedProvider struct {
	mu        sync.Mutex
	responses []ChatResponse
	requests  []ChatRequest
	onDelta   []string
}

func (p *scriptedProvider) Chat(ctx context.Context, req ChatRequest, onDelta func(string)) (ChatResponse, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.requests = append(p.requests, req)
	if len(p.responses) == 0 {
		return ChatResponse{}, errors.New("no scripted response")
	}
	resp := p.responses[0]
	p.responses = p.responses[1:]
	if onDelta != nil {
		for _, piece := range chunkString(resp.Content) {
			onDelta(piece)
		}
	}
	return resp, nil
}

func chunkString(text string) []string {
	if text == "" {
		return nil
	}
	// Deliver a couple of fragments so cumulative streaming can be checked.
	middle := len(text) / 2
	return []string{text[:middle], text[middle:]}
}

func (p *scriptedProvider) Models(context.Context) ([]string, error) { return nil, nil }

type recordingBus struct {
	mu     sync.Mutex
	events []Event
}

func (b *recordingBus) Publish(channel string, value any) error {
	if channel != EventChannel {
		return nil
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	b.events = append(b.events, value.(Event))
	return nil
}

func (b *recordingBus) kinds() []EventKind {
	b.mu.Lock()
	defer b.mu.Unlock()
	out := make([]EventKind, 0, len(b.events))
	for _, event := range b.events {
		out = append(out, event.Kind)
	}
	return out
}

func hasKind(kinds []EventKind, wanted EventKind) bool {
	for _, kind := range kinds {
		if kind == wanted {
			return true
		}
	}
	return false
}

func TestAgentStreamsFinalReplyAndReportsUsage(t *testing.T) {
	provider := &scriptedProvider{responses: []ChatResponse{{
		Content: "All **good** here.",
		Usage:   Usage{PromptTokens: 42, CompletionTokens: 7},
	}}}
	bus := &recordingBus{}
	agent := &Agent{Provider: provider, Model: "test-model", SystemPrompt: "sys", ContextNote: "ctx", ResponseLanguage: "French", Bus: bus}
	var deltas []string
	var usages []UsageInfo
	var history []Message
	err := agent.Run(context.Background(), &history, "hello", Hooks{
		OnDelta: func(text string) { deltas = append(deltas, text) },
		OnUsage: func(info UsageInfo) { usages = append(usages, info) },
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(deltas) == 0 || deltas[len(deltas)-1] != "All **good** here." {
		t.Errorf("deltas = %v", deltas)
	}
	if len(history) != 2 || history[0].Role != RoleUser || history[1].Role != RoleAssistant || history[1].Content != "All **good** here." {
		t.Errorf("history = %+v", history)
	}
	if len(provider.requests) != 1 || provider.requests[0].Model != "test-model" {
		t.Fatalf("requests = %+v", provider.requests)
	}
	if !strings.Contains(provider.requests[0].Messages[0].Content, "sys") || !strings.Contains(provider.requests[0].Messages[0].Content, "Current application context:\nctx") {
		t.Errorf("system prompt = %q", provider.requests[0].Messages[0].Content)
	}
	if !strings.Contains(provider.requests[0].Messages[0].Content, "Reply in French") {
		t.Errorf("system prompt misses language instruction: %q", provider.requests[0].Messages[0].Content)
	}
	if len(usages) != 1 || usages[0].PromptTokens != 42 || usages[0].CompletionTokens != 7 || usages[0].ContextWindow != DefaultContextWindow {
		t.Errorf("usage = %+v", usages)
	}
	kinds := bus.kinds()
	if !hasKind(kinds, EventTurnStarted) || !hasKind(kinds, EventTurnFinished) || !hasKind(kinds, EventUsage) {
		t.Errorf("events = %v", kinds)
	}
}

func TestAgentExecutesReadToolWithoutApproval(t *testing.T) {
	provider := &scriptedProvider{responses: []ChatResponse{
		{ToolCalls: []ToolCall{{Name: "list_pods", Arguments: json.RawMessage(`{"namespace":"prod"}`)}}},
		{Content: "There are two pods."},
	}}
	agent := &Agent{Provider: provider, Model: "m", SystemPrompt: "sys", Tools: []Tool{{
		Name:        "list_pods",
		Description: "list pods",
		Summarize:   func(map[string]any) string { return "List pods in prod" },
		Run: func(_ context.Context, args map[string]any) (string, error) {
			if args["namespace"] != "prod" {
				t.Errorf("args = %v", args)
			}
			return "pod-a\npod-b", nil
		},
	}}}
	approvals := 0
	var started, ended []string
	var history []Message
	err := agent.Run(context.Background(), &history, "list pods", Hooks{
		OnApproval: func(context.Context, ApprovalRequest) (bool, error) {
			approvals++
			return false, nil
		},
		OnToolStart: func(name, summary string) { started = append(started, name+":"+summary) },
		OnToolEnd: func(name, summary, result string, err error) {
			if err != nil {
				t.Errorf("tool error: %v", err)
			}
			ended = append(ended, name+":"+result)
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if approvals != 0 {
		t.Errorf("read tool asked approval %d times", approvals)
	}
	if len(started) != 1 || started[0] != "list_pods:List pods in prod" {
		t.Errorf("started = %v", started)
	}
	if len(ended) != 1 || ended[0] != "list_pods:pod-a\npod-b" {
		t.Errorf("ended = %v", ended)
	}
	if len(history) != 4 {
		t.Fatalf("history = %d messages", len(history))
	}
	assistant := history[1]
	toolMsg := history[2]
	if len(assistant.ToolCalls) != 1 || assistant.ToolCalls[0].ID == "" {
		t.Errorf("assistant tool call = %+v", assistant.ToolCalls)
	}
	if toolMsg.Role != RoleTool || toolMsg.ToolCallID != assistant.ToolCalls[0].ID || toolMsg.Name != "list_pods" || toolMsg.Content != "pod-a\npod-b" {
		t.Errorf("tool message = %+v", toolMsg)
	}
	if len(provider.requests) != 2 || provider.requests[1].Messages[len(provider.requests[1].Messages)-1].Role != RoleTool {
		t.Errorf("second request missing tool result: %+v", provider.requests)
	}
}

func TestAgentRequiresApprovalForMutationAndHonorsDenial(t *testing.T) {
	provider := &scriptedProvider{responses: []ChatResponse{
		{ToolCalls: []ToolCall{{ID: "call_scale", Name: "scale", Arguments: json.RawMessage(`{"replicas":5}`)}}},
		{Content: "I did not scale it."},
	}}
	executed := false
	var gotReq ApprovalRequest
	denied := 0
	agent := &Agent{Provider: provider, Model: "m", SystemPrompt: "sys", Tools: []Tool{{
		Name:     "scale",
		Mutating: true,
		Summarize: func(map[string]any) string {
			return "Scale deployment to 5"
		},
		Run: func(context.Context, map[string]any) (string, error) {
			executed = true
			return "scaled", nil
		},
	}}}
	var history []Message
	err := agent.Run(context.Background(), &history, "scale it", Hooks{
		OnApproval: func(_ context.Context, req ApprovalRequest) (bool, error) {
			gotReq = req
			return false, nil
		},
		OnToolDenied: func(string, string) { denied++ },
	})
	if err != nil {
		t.Fatal(err)
	}
	if executed {
		t.Fatal("denied tool executed")
	}
	if gotReq.Tool != "scale" || !gotReq.Mutating || gotReq.Summary != "Scale deployment to 5" || !strings.Contains(gotReq.Arguments, `"replicas": 5`) {
		t.Errorf("approval request = %+v", gotReq)
	}
	if denied != 1 {
		t.Errorf("denied callbacks = %d", denied)
	}
	if len(history) < 3 || history[2].Role != RoleTool || !strings.Contains(history[2].Content, "denied") {
		t.Errorf("denial not reported to model: %+v", history)
	}
	if len(provider.requests) != 2 {
		t.Errorf("requests = %d", len(provider.requests))
	}
}

func TestAgentExecutesApprovedSensitiveRead(t *testing.T) {
	provider := &scriptedProvider{responses: []ChatResponse{
		{ToolCalls: []ToolCall{{ID: "call_secret", Name: "get_secret", Arguments: json.RawMessage(`{"name":"db"}`)}}},
		{Content: "The secret has two keys."},
	}}
	executed := false
	sensitive := false
	agent := &Agent{Provider: provider, Model: "m", SystemPrompt: "sys", Tools: []Tool{{
		Name:      "get_secret",
		Sensitive: func(map[string]any) bool { return true },
		Run: func(context.Context, map[string]any) (string, error) {
			executed = true
			return "keys: user, pass", nil
		},
	}}}
	var history []Message
	err := agent.Run(context.Background(), &history, "read secret", Hooks{
		OnApproval: func(_ context.Context, req ApprovalRequest) (bool, error) {
			if !req.Sensitive || req.Mutating {
				t.Errorf("approval flags = %+v", req)
			}
			return true, nil
		},
		OnToolStart: func(string, string) { sensitive = true },
	})
	if err != nil {
		t.Fatal(err)
	}
	if !executed || !sensitive {
		t.Errorf("executed=%v started=%v", executed, sensitive)
	}
	if history[2].Role != RoleTool || history[2].Content != "keys: user, pass" {
		t.Errorf("tool message = %+v", history[2])
	}
}

func TestAgentCancellationKeepsHistoryValid(t *testing.T) {
	provider := &scriptedProvider{responses: []ChatResponse{{
		ToolCalls: []ToolCall{
			{ID: "call_1", Name: "mutate", Arguments: json.RawMessage(`{}`)},
			{ID: "call_2", Name: "other", Arguments: json.RawMessage(`{}`)},
		},
	}}}
	ctx, cancel := context.WithCancel(context.Background())
	executed := false
	agent := &Agent{Provider: provider, Model: "m", SystemPrompt: "sys", Tools: []Tool{
		{Name: "mutate", Mutating: true, Run: func(context.Context, map[string]any) (string, error) {
			executed = true
			return "ok", nil
		}},
		{Name: "other", Run: func(context.Context, map[string]any) (string, error) { return "ok", nil }},
	}}
	var history []Message
	err := agent.Run(ctx, &history, "do both", Hooks{
		OnApproval: func(ctx context.Context, _ ApprovalRequest) (bool, error) {
			cancel()
			<-ctx.Done()
			return false, ctx.Err()
		},
	})
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("error = %v, want context canceled", err)
	}
	if executed {
		t.Fatal("cancelled approval executed the tool")
	}
	if len(history) != 4 {
		t.Fatalf("history = %d messages: %+v", len(history), history)
	}
	if history[2].Role != RoleTool || history[2].ToolCallID != "call_1" || history[3].Role != RoleTool || history[3].ToolCallID != "call_2" {
		t.Errorf("pending calls were not closed: %+v", history[2:])
	}
}

func TestAgentKeepsConversationAcrossTurns(t *testing.T) {
	provider := &scriptedProvider{responses: []ChatResponse{
		{Content: "first answer"},
		{Content: "second answer"},
	}}
	agent := &Agent{Provider: provider, Model: "m", SystemPrompt: "sys"}
	var history []Message
	if err := agent.Run(context.Background(), &history, "first question", Hooks{}); err != nil {
		t.Fatal(err)
	}
	if err := agent.Run(context.Background(), &history, "second question", Hooks{}); err != nil {
		t.Fatal(err)
	}
	if len(history) != 4 {
		t.Fatalf("history = %d messages: %+v", len(history), history)
	}
	if history[0].Content != "first question" || history[1].Content != "first answer" ||
		history[2].Content != "second question" || history[3].Content != "second answer" {
		t.Errorf("history = %+v", history)
	}
	second := provider.requests[1].Messages
	// system + first question/answer + second question
	if len(second) != 4 || second[2].Content != "first answer" || second[3].Content != "second question" {
		t.Errorf("second request messages = %+v", second)
	}
}

func TestAgentToolErrorIsReturnedToModel(t *testing.T) {
	provider := &scriptedProvider{responses: []ChatResponse{
		{ToolCalls: []ToolCall{{ID: "c1", Name: "broken", Arguments: json.RawMessage(`{}`)}}},
		{Content: "The tool failed."},
	}}
	agent := &Agent{Provider: provider, Model: "m", SystemPrompt: "sys", Tools: []Tool{{
		Name: "broken",
		Run:  func(context.Context, map[string]any) (string, error) { return "", errors.New("boom") },
	}}}
	var history []Message
	err := agent.Run(context.Background(), &history, "check", Hooks{})
	if err != nil {
		t.Fatal(err)
	}
	if history[2].Role != RoleTool || !strings.Contains(history[2].Content, "boom") {
		t.Errorf("tool error message = %+v", history[2])
	}
}
