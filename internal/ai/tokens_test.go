package ai

import (
	"strings"
	"testing"
)

func TestConfigNormalize(t *testing.T) {
	tests := []struct {
		name  string
		input Config
		check func(t *testing.T, got Config)
	}{
		{
			name:  "defaults to ollama",
			input: Config{},
			check: func(t *testing.T, got Config) {
				if got.Provider != ProviderOllama || got.BaseURL != DefaultOllamaURL || got.SystemPrompt != DefaultSystemPrompt {
					t.Errorf("got = %+v", got)
				}
				if got.ContextWindow != DefaultContextWindow || got.MaxTokens != DefaultMaxTokens {
					t.Errorf("budget defaults = %d/%d", got.ContextWindow, got.MaxTokens)
				}
			},
		},
		{
			name:  "openai url and clamping",
			input: Config{Provider: " OpenAI ", BaseURL: "https://example.test/v1/", ContextWindow: 999999, MaxTokens: 999999},
			check: func(t *testing.T, got Config) {
				if got.Provider != ProviderOpenAI || got.BaseURL != "https://example.test/v1" {
					t.Errorf("provider=%q url=%q", got.Provider, got.BaseURL)
				}
				if got.ContextWindow != MaxContextWindow || got.MaxTokens != MaxMaxTokens {
					t.Errorf("bounds = %d/%d", got.ContextWindow, got.MaxTokens)
				}
			},
		},
		{
			name:  "output leaves room in the window",
			input: Config{ContextWindow: 2048, MaxTokens: 8192},
			check: func(t *testing.T, got Config) {
				if got.MaxTokens > got.ContextWindow-1024 {
					t.Errorf("maxTokens %d does not leave room in %d", got.MaxTokens, got.ContextWindow)
				}
			},
		},
		{
			name:  "blank prompt falls back to default",
			input: Config{SystemPrompt: "   "},
			check: func(t *testing.T, got Config) {
				if got.SystemPrompt != DefaultSystemPrompt {
					t.Error("blank prompt was not replaced")
				}
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tt.check(t, tt.input.Normalize())
		})
	}
}

func TestPrepareRequestKeepsRecentTurns(t *testing.T) {
	history := []Message{
		{Role: RoleUser, Content: strings.Repeat("old ", 1000)},
		{Role: RoleAssistant, Content: strings.Repeat("old answer ", 1000)},
		{Role: RoleUser, Content: "latest question"},
	}
	messages, estimate := PrepareRequest(history, "system", nil, 2048, 256)
	if messages[0].Role != RoleSystem || messages[0].Content != "system" {
		t.Fatalf("first message = %+v", messages[0])
	}
	last := messages[len(messages)-1]
	if last.Role != RoleUser || last.Content != "latest question" {
		t.Fatalf("latest message = %+v", last)
	}
	if len(messages) != 2 {
		t.Errorf("expected old turn to be dropped, got %d messages", len(messages))
	}
	if estimate != EstimateTokens("system")+EstimateMessageTokens(last) {
		t.Errorf("estimate = %d", estimate)
	}
}

func TestPrepareRequestShrinksLatestToolOutputKeepingTail(t *testing.T) {
	huge := strings.Repeat("line of log output\n", 5000) + "THE END"
	history := []Message{
		{Role: RoleUser, Content: "why does the pod fail?"},
		{Role: RoleAssistant, ToolCalls: []ToolCall{{ID: "call_1", Name: "get_logs", Arguments: []byte(`{"pod":"api"}`)}}},
		{Role: RoleTool, ToolCallID: "call_1", Name: "get_logs", Content: huge},
	}
	messages, _ := PrepareRequest(history, "system", nil, 2048, 256)
	if len(messages) != 4 {
		t.Fatalf("messages = %d, want system + 3 (pairing preserved)", len(messages))
	}
	tool := messages[3]
	if tool.Role != RoleTool || tool.ToolCallID != "call_1" {
		t.Fatalf("tool message = %+v", tool)
	}
	if !strings.Contains(tool.Content, "THE END") {
		t.Errorf("tool tail was lost: %q", tool.Content[len(tool.Content)-60:])
	}
	if !strings.HasPrefix(tool.Content, "…[truncated]") {
		t.Errorf("missing truncation marker: %q", tool.Content[:40])
	}
}

func TestPrepareRequestPreservesToolPairingAcrossTurns(t *testing.T) {
	history := []Message{
		{Role: RoleUser, Content: "first"},
		{Role: RoleAssistant, ToolCalls: []ToolCall{{ID: "c1", Name: "t", Arguments: []byte(`{}`)}}},
		{Role: RoleTool, ToolCallID: "c1", Name: "t", Content: "result"},
		{Role: RoleAssistant, Content: "done"},
		{Role: RoleUser, Content: "second"},
		{Role: RoleAssistant, Content: "final"},
	}
	messages, _ := PrepareRequest(history, "system", nil, 8192, 512)
	if len(messages) != 7 {
		t.Fatalf("messages = %d, want all", len(messages))
	}
	if messages[2].Role != RoleAssistant || messages[3].Role != RoleTool || messages[3].ToolCallID != messages[2].ToolCalls[0].ID {
		t.Errorf("tool pairing broken: %+v", messages)
	}
}

func TestEstimateTokensConservative(t *testing.T) {
	if EstimateTokens("") != 0 {
		t.Error("empty text should cost zero")
	}
	if got := EstimateTokens("abcd"); got != 1 {
		t.Errorf("4 bytes = %d, want 1", got)
	}
	if got := EstimateTokens(strings.Repeat("é", 20)); got < 10 {
		t.Errorf("non-ASCII underestimated: %d", got)
	}
}
