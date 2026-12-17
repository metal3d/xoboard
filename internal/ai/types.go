package ai

import (
	"context"
	"encoding/json"
)

// Role is a chat message role.
type Role string

const (
	RoleSystem    Role = "system"
	RoleUser      Role = "user"
	RoleAssistant Role = "assistant"
	RoleTool      Role = "tool"
)

// ToolCall is one function call requested by the model.
type ToolCall struct {
	ID        string
	Name      string
	Arguments json.RawMessage
}

// Message is one entry of the conversation history. System messages are not
// stored in the history: the prompt is rebuilt on every request so a settings
// change applies to the next turn.
type Message struct {
	Role       Role
	Content    string
	ToolCalls  []ToolCall
	ToolCallID string
	Name       string
}

// ToolDefinition is the JSON schema sent to the provider.
type ToolDefinition struct {
	Name        string         `json:"name"`
	Description string         `json:"description"`
	Parameters  map[string]any `json:"parameters"`
}

// ChatRequest is a single completion request. OnThinking is an internal
// streaming callback for providers that expose reasoning separately from the
// answer (Ollama message.thinking, OpenAI reasoning_content); it is never sent
// over the wire.
type ChatRequest struct {
	Model           string
	Messages        []Message
	Tools           []ToolDefinition
	MaxOutputTokens int
	ContextWindow   int
	OnThinking      func(string)
}

// Usage reports token counts for one request when the provider exposes them.
type Usage struct {
	PromptTokens     int
	CompletionTokens int
}

// ChatResponse is the assembled reply of one model call. Text deltas are
// streamed through the callback passed to Provider.Chat.
type ChatResponse struct {
	Content   string
	ToolCalls []ToolCall
	Usage     Usage
}

// Provider is the minimal contract of an LLM backend.
type Provider interface {
	// Chat streams the assistant text deltas to onDelta and returns the
	// complete message with any requested tool calls.
	Chat(ctx context.Context, req ChatRequest, onDelta func(string)) (ChatResponse, error)
	// Models lists the model identifiers exposed by the provider.
	Models(ctx context.Context) ([]string, error)
}

// ModelInfo describes a model exposed by a provider. ContextWindow is zero
// when the server does not report it.
type ModelInfo struct {
	Name          string
	ContextWindow int
}

// ModelDescriber is implemented by providers that can report model metadata
// such as the trained context length.
type ModelDescriber interface {
	ModelInfos(ctx context.Context) ([]ModelInfo, error)
}

// Tool is an executable capability exposed to the model. The agent enforces
// approval in code: Mutating tools always ask, and Sensitive can request
// approval for a read depending on its arguments. Run executes on a goroutine
// outside the Fyne event loop.
type Tool struct {
	Name        string
	Description string
	Parameters  map[string]any
	Mutating    bool
	Validate    func(args map[string]any) error
	Sensitive   func(args map[string]any) bool
	Summarize   func(args map[string]any) string
	ConfirmName func(args map[string]any) string
	Run         func(ctx context.Context, args map[string]any) (string, error)
}

// Definition converts the tool to its provider schema.
func (t Tool) Definition() ToolDefinition {
	return ToolDefinition{
		Name:        t.Name,
		Description: t.Description,
		Parameters:  t.Parameters,
	}
}

// ApprovalRequest describes an action that requires explicit operator consent.
type ApprovalRequest struct {
	Tool        string
	Summary     string
	Arguments   string
	Mutating    bool
	Sensitive   bool
	ConfirmName string
}

// UsageInfo is reported after each model call with the context occupancy.
type UsageInfo struct {
	PromptTokens     int
	CompletionTokens int
	ContextTokens    int
	ContextWindow    int
	Estimated        bool
}

// Hooks are the UI callbacks of one agent turn. They are invoked from the
// goroutine running Agent.Run.
type Hooks struct {
	// OnDelta receives the cumulative assistant answer text of the current
	// round, with inline thinking tags removed.
	OnDelta func(text string)
	// OnThinking receives the cumulative reasoning text of the current round
	// when the model exposes it. Optional.
	OnThinking func(text string)
	// OnToolStart is called before a tool executes.
	OnToolStart func(name, summary string)
	// OnToolEnd is called after a tool ran, successful or not.
	OnToolEnd func(name, summary, result string, err error)
	// OnToolDenied is called when the operator refused an action.
	OnToolDenied func(name, summary string)
	// OnApproval blocks until the operator approves or denies the action.
	OnApproval func(ctx context.Context, req ApprovalRequest) (bool, error)
	// OnUsage reports token usage for the context gauge.
	OnUsage func(info UsageInfo)
}
