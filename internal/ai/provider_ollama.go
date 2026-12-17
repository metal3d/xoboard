package ai

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"sort"
	"strings"

	"github.com/metal3d/xoboard/internal/i18n"
)

type ollamaProvider struct {
	baseURL string
	apiKey  string
	client  *http.Client
}

type ollamaToolCall struct {
	ID       string `json:"id,omitempty"`
	Function struct {
		Name      string          `json:"name"`
		Arguments json.RawMessage `json:"arguments"`
	} `json:"function"`
}

type ollamaMessage struct {
	Role      string           `json:"role"`
	Content   string           `json:"content"`
	Thinking  string           `json:"thinking,omitempty"`
	ToolCalls []ollamaToolCall `json:"tool_calls,omitempty"`
	ToolName  string           `json:"tool_name,omitempty"`
}

type ollamaChunk struct {
	Message         ollamaMessage `json:"message"`
	Done            bool          `json:"done"`
	Error           string        `json:"error"`
	PromptEvalCount int           `json:"prompt_eval_count"`
	EvalCount       int           `json:"eval_count"`
}

type ollamaRequest struct {
	Model    string           `json:"model"`
	Messages []ollamaMessage  `json:"messages"`
	Tools    []map[string]any `json:"tools,omitempty"`
	Stream   bool             `json:"stream"`
	Options  map[string]any   `json:"options,omitempty"`
}

func (p *ollamaProvider) Chat(ctx context.Context, req ChatRequest, onDelta func(string)) (ChatResponse, error) {
	if err := ensureContext(ctx); err != nil {
		return ChatResponse{}, err
	}
	messages := make([]ollamaMessage, 0, len(req.Messages))
	for _, message := range req.Messages {
		out := ollamaMessage{Role: string(message.Role), Content: message.Content}
		if message.Role == RoleTool {
			out.ToolName = message.Name
		}
		for _, call := range message.ToolCalls {
			var args any
			if len(call.Arguments) > 0 {
				_ = json.Unmarshal(call.Arguments, &args)
			}
			if args == nil {
				args = map[string]any{}
			}
			toolCall := ollamaToolCall{ID: call.ID}
			toolCall.Function.Name = call.Name
			raw, _ := json.Marshal(args)
			toolCall.Function.Arguments = raw
			out.ToolCalls = append(out.ToolCalls, toolCall)
		}
		messages = append(messages, out)
	}

	body := ollamaRequest{
		Model:    req.Model,
		Messages: messages,
		Stream:   true,
	}
	if len(req.Tools) > 0 {
		body.Tools = make([]map[string]any, 0, len(req.Tools))
		for _, tool := range req.Tools {
			body.Tools = append(body.Tools, map[string]any{
				"type": "function",
				"function": map[string]any{
					"name":        tool.Name,
					"description": tool.Description,
					"parameters":  tool.Parameters,
				},
			})
		}
	}
	options := map[string]any{}
	if req.ContextWindow > 0 {
		options["num_ctx"] = req.ContextWindow
	}
	if req.MaxOutputTokens > 0 {
		options["num_predict"] = req.MaxOutputTokens
	}
	if len(options) > 0 {
		body.Options = options
	}

	data, err := json.Marshal(body)
	if err != nil {
		return ChatResponse{}, err
	}
	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, p.baseURL+"/api/chat", bytes.NewReader(data))
	if err != nil {
		return ChatResponse{}, err
	}
	httpReq.Header.Set("Content-Type", "application/json")
	httpReq.Header.Set("Accept", "application/x-ndjson")
	if p.apiKey != "" {
		httpReq.Header.Set("Authorization", "Bearer "+p.apiKey)
	}
	resp, err := p.client.Do(httpReq)
	if err != nil {
		return ChatResponse{}, friendlyTransportError(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return ChatResponse{}, providerHTTPError(resp)
	}

	var result ChatResponse
	var content strings.Builder
	scanner := bufio.NewScanner(resp.Body)
	scanner.Buffer(make([]byte, 64*1024), 4*1024*1024)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" {
			continue
		}
		var chunk ollamaChunk
		if err := json.Unmarshal([]byte(line), &chunk); err != nil {
			return ChatResponse{}, fmt.Errorf("%s: %w", i18n.T("decode Ollama response"), err)
		}
		if chunk.Error != "" {
			return ChatResponse{}, errors.New(i18n.Tf("Ollama: %s", chunk.Error))
		}
		if chunk.Message.Thinking != "" && req.OnThinking != nil {
			req.OnThinking(chunk.Message.Thinking)
		}
		if chunk.Message.Content != "" {
			content.WriteString(chunk.Message.Content)
			if onDelta != nil {
				onDelta(chunk.Message.Content)
			}
		}
		for _, call := range chunk.Message.ToolCalls {
			args := normalizeToolArguments(call.Function.Arguments)
			result.ToolCalls = append(result.ToolCalls, ToolCall{
				ID:        call.ID,
				Name:      call.Function.Name,
				Arguments: args,
			})
		}
		if chunk.Done {
			result.Usage = Usage{PromptTokens: chunk.PromptEvalCount, CompletionTokens: chunk.EvalCount}
			break
		}
	}
	if err := scanner.Err(); err != nil {
		return ChatResponse{}, friendlyTransportError(err)
	}
	result.Content = content.String()
	return result, nil
}

// normalizeToolArguments turns the object (or stringified JSON) Ollama sends
// into a raw JSON object for the internal tool loop.
func normalizeToolArguments(raw json.RawMessage) json.RawMessage {
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) == 0 {
		return json.RawMessage("{}")
	}
	if trimmed[0] == '"' {
		var inner string
		if json.Unmarshal(trimmed, &inner) == nil {
			trimmed = bytes.TrimSpace([]byte(inner))
		}
	}
	if len(trimmed) == 0 || trimmed[0] != '{' {
		return json.RawMessage("{}")
	}
	return append(json.RawMessage(nil), trimmed...)
}

func (p *ollamaProvider) Models(ctx context.Context) ([]string, error) {
	infos, err := p.ModelInfos(ctx)
	if err != nil {
		return nil, err
	}
	names := make([]string, 0, len(infos))
	for _, info := range infos {
		names = append(names, info.Name)
	}
	return names, nil
}

func (p *ollamaProvider) ModelInfos(ctx context.Context) ([]ModelInfo, error) {
	if err := ensureContext(ctx); err != nil {
		return nil, err
	}
	httpReq, err := http.NewRequestWithContext(ctx, http.MethodGet, p.baseURL+"/api/tags", nil)
	if err != nil {
		return nil, err
	}
	if p.apiKey != "" {
		httpReq.Header.Set("Authorization", "Bearer "+p.apiKey)
	}
	resp, err := p.client.Do(httpReq)
	if err != nil {
		return nil, friendlyTransportError(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, providerHTTPError(resp)
	}
	var payload struct {
		Models []struct {
			Name  string `json:"name"`
			Model string `json:"model"`
		} `json:"models"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&payload); err != nil {
		return nil, fmt.Errorf("%s: %w", i18n.T("decode Ollama models"), err)
	}
	seen := map[string]bool{}
	var infos []ModelInfo
	for _, model := range payload.Models {
		name := model.Name
		if name == "" {
			name = model.Model
		}
		if name == "" || seen[name] {
			continue
		}
		seen[name] = true
		infos = append(infos, ModelInfo{Name: name})
	}
	sort.Slice(infos, func(i, j int) bool { return infos[i].Name < infos[j].Name })
	return infos, nil
}
