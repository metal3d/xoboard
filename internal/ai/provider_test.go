package ai

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"
)

func TestOllamaProviderStreamsContentAndToolCalls(t *testing.T) {
	var got struct {
		Model    string          `json:"model"`
		Messages []ollamaMessage `json:"messages"`
		Tools    []map[string]any
		Stream   bool                       `json:"stream"`
		Options  map[string]json.RawMessage `json:"options"`
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/chat" {
			t.Fatalf("path = %s", r.URL.Path)
		}
		if err := json.NewDecoder(r.Body).Decode(&got); err != nil {
			t.Fatalf("decode request: %v", err)
		}
		w.Header().Set("Content-Type", "application/x-ndjson")
		fmt.Fprintln(w, `{"message":{"role":"assistant","content":"Here "},"done":false}`)
		fmt.Fprintln(w, `{"message":{"role":"assistant","content":"you go","tool_calls":[{"function":{"name":"list_pods","arguments":{"namespace":"prod"}}}]},"done":false}`)
		fmt.Fprintln(w, `{"message":{"role":"assistant","content":""},"done":true,"prompt_eval_count":120,"eval_count":30}`)
	}))
	defer server.Close()

	provider, err := NewProvider(Config{Provider: ProviderOllama, BaseURL: server.URL + "/api"})
	if err != nil {
		t.Fatal(err)
	}
	var deltas []string
	resp, err := provider.Chat(context.Background(), ChatRequest{
		Model:           "llama3.2",
		ContextWindow:   8192,
		MaxOutputTokens: 512,
		Tools:           []ToolDefinition{{Name: "list_pods", Description: "List pods", Parameters: map[string]any{"type": "object"}}},
		Messages: []Message{
			{Role: RoleSystem, Content: "system"},
			{Role: RoleUser, Content: "what is running?"},
			{Role: RoleAssistant, ToolCalls: []ToolCall{{ID: "call_1", Name: "list_pods", Arguments: json.RawMessage(`{"namespace":"prod"}`)}}},
			{Role: RoleTool, ToolCallID: "call_1", Name: "list_pods", Content: "pod-list"},
		},
	}, func(delta string) { deltas = append(deltas, delta) })
	if err != nil {
		t.Fatalf("Chat: %v", err)
	}
	if resp.Content != "Here you go" {
		t.Errorf("content = %q", resp.Content)
	}
	if len(resp.ToolCalls) != 1 || resp.ToolCalls[0].Name != "list_pods" || string(resp.ToolCalls[0].Arguments) != `{"namespace":"prod"}` {
		t.Errorf("tool calls = %+v", resp.ToolCalls)
	}
	if resp.Usage.PromptTokens != 120 || resp.Usage.CompletionTokens != 30 {
		t.Errorf("usage = %+v", resp.Usage)
	}
	if strings.Join(deltas, "") != "Here you go" {
		t.Errorf("deltas = %v", deltas)
	}
	if got.Model != "llama3.2" || !got.Stream {
		t.Errorf("request model=%q stream=%v", got.Model, got.Stream)
	}
	if string(got.Options["num_ctx"]) != "8192" || string(got.Options["num_predict"]) != "512" {
		t.Errorf("options = %v", got.Options)
	}
	if len(got.Tools) != 1 {
		t.Errorf("tools = %v", got.Tools)
	}
	if got.Messages[3].Role != "tool" || got.Messages[3].ToolName != "list_pods" {
		t.Errorf("tool message = %+v", got.Messages[3])
	}
	if len(got.Messages[2].ToolCalls) != 1 {
		t.Errorf("assistant tool calls = %+v", got.Messages[2].ToolCalls)
	}
}

func TestOllamaModels(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/tags" {
			t.Fatalf("path = %s", r.URL.Path)
		}
		fmt.Fprintln(w, `{"models":[{"name":"qwen2.5:7b"},{"name":"llama3.2:3b"},{"name":"llama3.2:3b"}]}`)
	}))
	defer server.Close()
	provider, _ := NewProvider(Config{Provider: ProviderOllama, BaseURL: server.URL})
	models, err := provider.Models(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"llama3.2:3b", "qwen2.5:7b"}
	if !reflect.DeepEqual(models, want) {
		t.Errorf("models = %v, want %v", models, want)
	}
}

func TestOpenAIProviderStreamsContentAndToolCalls(t *testing.T) {
	var got struct {
		Model    string           `json:"model"`
		Messages []openAIMessage  `json:"messages"`
		Tools    []map[string]any `json:"tools"`
		Stream   bool             `json:"stream"`
		Max      int              `json:"max_tokens"`
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/chat/completions" {
			t.Fatalf("path = %s", r.URL.Path)
		}
		if r.Header.Get("Authorization") != "Bearer secret" {
			t.Errorf("authorization = %q", r.Header.Get("Authorization"))
		}
		if err := json.NewDecoder(r.Body).Decode(&got); err != nil {
			t.Fatalf("decode request: %v", err)
		}
		w.Header().Set("Content-Type", "text/event-stream")
		fmt.Fprintln(w, `data: {"choices":[{"delta":{"content":"Hel"}}]}`)
		fmt.Fprintln(w, "")
		fmt.Fprintln(w, `data: {"choices":[{"delta":{"content":"lo"},"tool_calls":[]}]}`)
		fmt.Fprintln(w, `data: {"choices":[{"delta":{"tool_calls":[{"index":0,"id":"call_a","type":"function","function":{"name":"get_resource","arguments":"{\"kind\":"}}]}}]}`)
		fmt.Fprintln(w, `data: {"choices":[{"delta":{"tool_calls":[{"index":0,"function":{"arguments":"\"pods\"}"}}]}}]}`)
		fmt.Fprintln(w, `data: {"choices":[],"usage":{"prompt_tokens":50,"completion_tokens":12}}`)
		fmt.Fprintln(w, `data: [DONE]`)
	}))
	defer server.Close()

	provider, err := NewProvider(Config{Provider: ProviderOpenAI, BaseURL: server.URL + "/v1/", APIKey: "secret"})
	if err != nil {
		t.Fatal(err)
	}
	var deltas []string
	resp, err := provider.Chat(context.Background(), ChatRequest{
		Model:           "gpt-test",
		MaxOutputTokens: 512,
		Tools:           []ToolDefinition{{Name: "get_resource", Description: "Get", Parameters: map[string]any{"type": "object"}}},
		Messages: []Message{
			{Role: RoleUser, Content: "hi"},
			{Role: RoleAssistant, ToolCalls: []ToolCall{{ID: "call_1", Name: "get_resource", Arguments: json.RawMessage(`{"kind":"pods"}`)}}},
			{Role: RoleTool, ToolCallID: "call_1", Name: "get_resource", Content: "result"},
		},
	}, func(delta string) { deltas = append(deltas, delta) })
	if err != nil {
		t.Fatalf("Chat: %v", err)
	}
	if resp.Content != "Hello" || strings.Join(deltas, "") != "Hello" {
		t.Errorf("content = %q deltas = %v", resp.Content, deltas)
	}
	if len(resp.ToolCalls) != 1 || resp.ToolCalls[0].ID != "call_a" || resp.ToolCalls[0].Name != "get_resource" || string(resp.ToolCalls[0].Arguments) != `{"kind":"pods"}` {
		t.Errorf("tool calls = %+v", resp.ToolCalls)
	}
	if resp.Usage.PromptTokens != 50 || resp.Usage.CompletionTokens != 12 {
		t.Errorf("usage = %+v", resp.Usage)
	}
	if got.Model != "gpt-test" || !got.Stream || got.Max != 512 {
		t.Errorf("request model=%q stream=%v max=%d", got.Model, got.Stream, got.Max)
	}
	if len(got.Messages) != 3 || got.Messages[2].ToolCallID != "call_1" {
		t.Errorf("messages = %+v", got.Messages)
	}
	if got.Messages[1].ToolCalls[0].Function.Arguments != `{"kind":"pods"}` {
		t.Errorf("assistant tool call args = %+v", got.Messages[1].ToolCalls)
	}
}

func TestOpenAIProviderHandlesPlainJSON(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprint(w, `{"choices":[{"message":{"content":"plain reply"}}],"usage":{"prompt_tokens":5,"completion_tokens":2}}`)
	}))
	defer server.Close()
	provider, _ := NewProvider(Config{Provider: ProviderOpenAI, BaseURL: server.URL})
	var seen string
	resp, err := provider.Chat(context.Background(), ChatRequest{Model: "m", Messages: []Message{{Role: RoleUser, Content: "hi"}}}, func(delta string) { seen += delta })
	if err != nil {
		t.Fatal(err)
	}
	if resp.Content != "plain reply" || seen != "plain reply" {
		t.Errorf("content = %q seen = %q", resp.Content, seen)
	}
	if resp.Usage.PromptTokens != 5 {
		t.Errorf("usage = %+v", resp.Usage)
	}
}

func TestProviderHTTPError(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, `{"error":{"message":"model not found"}}`, http.StatusNotFound)
	}))
	defer server.Close()
	provider, _ := NewProvider(Config{Provider: ProviderOpenAI, BaseURL: server.URL})
	_, err := provider.Chat(context.Background(), ChatRequest{Model: "missing", Messages: []Message{{Role: RoleUser, Content: "hi"}}}, nil)
	if err == nil || !strings.Contains(err.Error(), "model not found") {
		t.Fatalf("error = %v", err)
	}
}

func TestOpenAIModels(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/models" {
			t.Fatalf("path = %s", r.URL.Path)
		}
		fmt.Fprintln(w, `{"data":[{"id":"b-model"},{"id":"a-model"}]}`)
	}))
	defer server.Close()
	provider, _ := NewProvider(Config{Provider: ProviderOpenAI, BaseURL: server.URL})
	models, err := provider.Models(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(models, []string{"a-model", "b-model"}) {
		t.Errorf("models = %v", models)
	}
}

func TestOpenAIModelInfosReadContextWindow(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprintln(w, `{"data":[
			{"id":"qwen4","max_model_len":null,"meta":{"n_ctx":null,"n_ctx_train":1048576}},
			{"id":"qwen3.8","meta":{"n_ctx_train":262144}},
			{"id":"gpt","context_length":128000},
			{"id":"configured","max_model_len":32768,"meta":{"n_ctx_train":1048576}}
		]}`)
	}))
	defer server.Close()
	provider, _ := NewProvider(Config{Provider: ProviderOpenAI, BaseURL: server.URL})
	describer, ok := provider.(ModelDescriber)
	if !ok {
		t.Fatal("provider does not implement ModelDescriber")
	}
	infos, err := describer.ModelInfos(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]int{
		"qwen4":      1048576,
		"qwen3.8":    262144,
		"gpt":        128000,
		"configured": 32768,
	}
	if len(infos) != len(want) {
		t.Fatalf("infos = %+v", infos)
	}
	for _, info := range infos {
		if want[info.Name] != info.ContextWindow {
			t.Errorf("%s context = %d, want %d", info.Name, info.ContextWindow, want[info.Name])
		}
	}
}

func TestProviderReportsThinking(t *testing.T) {
	ollama := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprintln(w, `{"message":{"role":"assistant","thinking":"step one","content":""},"done":false}`)
		fmt.Fprintln(w, `{"message":{"role":"assistant","thinking":" step two","content":"answer"},"done":true}`)
	}))
	defer ollama.Close()
	provider, _ := NewProvider(Config{Provider: ProviderOllama, BaseURL: ollama.URL})
	var thinking, answer string
	req := ChatRequest{Model: "m", Messages: []Message{{Role: RoleUser, Content: "hi"}}, OnThinking: func(delta string) { thinking += delta }}
	resp, err := provider.Chat(context.Background(), req, func(delta string) { answer += delta })
	if err != nil {
		t.Fatal(err)
	}
	if thinking != "step one step two" {
		t.Errorf("ollama thinking = %q", thinking)
	}
	if answer != "answer" || resp.Content != "answer" {
		t.Errorf("ollama answer = %q / %q", answer, resp.Content)
	}

	openai := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		fmt.Fprintln(w, `data: {"choices":[{"delta":{"reasoning_content":"thought "}}]}`)
		fmt.Fprintln(w, `data: {"choices":[{"delta":{"reasoning":"more","content":"ok"}}]}`)
		fmt.Fprintln(w, `data: [DONE]`)
	}))
	defer openai.Close()
	provider, _ = NewProvider(Config{Provider: ProviderOpenAI, BaseURL: openai.URL})
	thinking, answer = "", ""
	req = ChatRequest{Model: "m", Messages: []Message{{Role: RoleUser, Content: "hi"}}, OnThinking: func(delta string) { thinking += delta }}
	resp, err = provider.Chat(context.Background(), req, func(delta string) { answer += delta })
	if err != nil {
		t.Fatal(err)
	}
	if thinking != "thought more" {
		t.Errorf("openai thinking = %q", thinking)
	}
	if answer != "ok" || resp.Content != "ok" {
		t.Errorf("openai answer = %q / %q", answer, resp.Content)
	}
}
