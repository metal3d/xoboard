package ai

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"sort"
	"strings"

	"github.com/metal3d/xoboard/internal/i18n"
)

type openAIProvider struct {
	baseURL string
	apiKey  string
	client  *http.Client
}

type openAIFunction struct {
	Name      string `json:"name"`
	Arguments string `json:"arguments"`
}

type openAIToolCall struct {
	ID       string         `json:"id,omitempty"`
	Type     string         `json:"type,omitempty"`
	Function openAIFunction `json:"function"`
}

type openAIMessage struct {
	Role       string           `json:"role"`
	Content    string           `json:"content"`
	ToolCalls  []openAIToolCall `json:"tool_calls,omitempty"`
	ToolCallID string           `json:"tool_call_id,omitempty"`
}

type toolCallAccumulator struct {
	call ToolCall
	args strings.Builder
}

type openAIChunk struct {
	Choices []struct {
		Delta struct {
			Content          string `json:"content"`
			ReasoningContent string `json:"reasoning_content"`
			Reasoning        string `json:"reasoning"`
			ToolCalls        []struct {
				Index    int            `json:"index"`
				ID       string         `json:"id"`
				Type     string         `json:"type"`
				Function openAIFunction `json:"function"`
			} `json:"tool_calls"`
		} `json:"delta"`
		FinishReason string `json:"finish_reason"`
	} `json:"choices"`
	Usage *struct {
		PromptTokens     int `json:"prompt_tokens"`
		CompletionTokens int `json:"completion_tokens"`
	} `json:"usage"`
	Error *struct {
		Message string `json:"message"`
	} `json:"error"`
}

func (p *openAIProvider) Chat(ctx context.Context, req ChatRequest, onDelta func(string)) (ChatResponse, error) {
	if err := ensureContext(ctx); err != nil {
		return ChatResponse{}, err
	}
	messages := make([]openAIMessage, 0, len(req.Messages))
	for _, message := range req.Messages {
		out := openAIMessage{Role: string(message.Role), Content: message.Content}
		if message.Role == RoleTool {
			out.ToolCallID = message.ToolCallID
			if out.ToolCallID == "" {
				out.ToolCallID = "call_unknown"
			}
		}
		for _, call := range message.ToolCalls {
			arguments := string(call.Arguments)
			if strings.TrimSpace(arguments) == "" {
				arguments = "{}"
			}
			toolCall := openAIToolCall{
				ID:   call.ID,
				Type: "function",
			}
			if toolCall.ID == "" {
				toolCall.ID = "call_unknown"
			}
			toolCall.Function.Name = call.Name
			toolCall.Function.Arguments = arguments
			out.ToolCalls = append(out.ToolCalls, toolCall)
		}
		messages = append(messages, out)
	}

	body := map[string]any{
		"model":          req.Model,
		"messages":       messages,
		"stream":         true,
		"stream_options": map[string]any{"include_usage": true},
	}
	if req.MaxOutputTokens > 0 {
		body["max_tokens"] = req.MaxOutputTokens
	}
	if len(req.Tools) > 0 {
		tools := make([]map[string]any, 0, len(req.Tools))
		for _, tool := range req.Tools {
			tools = append(tools, map[string]any{
				"type": "function",
				"function": map[string]any{
					"name":        tool.Name,
					"description": tool.Description,
					"parameters":  tool.Parameters,
				},
			})
		}
		body["tools"] = tools
	}
	data, err := json.Marshal(body)
	if err != nil {
		return ChatResponse{}, err
	}
	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, p.baseURL+"/chat/completions", bytes.NewReader(data))
	if err != nil {
		return ChatResponse{}, err
	}
	httpReq.Header.Set("Content-Type", "application/json")
	httpReq.Header.Set("Accept", "text/event-stream")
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

	// Some compatible servers ignore stream=true and answer with a plain JSON
	// completion. Handle both shapes so "OpenAI-compatible" stays broad.
	if contentType := resp.Header.Get("Content-Type"); strings.Contains(contentType, "application/json") {
		return decodeNonStreamingResponse(resp.Body, onDelta, req.OnThinking)
	}

	var result ChatResponse
	var content strings.Builder
	callParts := map[int]*toolCallAccumulator{}
	scanner := bufio.NewScanner(resp.Body)
	scanner.Buffer(make([]byte, 64*1024), 4*1024*1024)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" || strings.HasPrefix(line, ":") {
			continue
		}
		if !strings.HasPrefix(line, "data:") {
			continue
		}
		payload := strings.TrimSpace(strings.TrimPrefix(line, "data:"))
		if payload == "[DONE]" {
			break
		}
		var chunk openAIChunk
		if err := json.Unmarshal([]byte(payload), &chunk); err != nil {
			return ChatResponse{}, fmt.Errorf("%s: %w", i18n.T("decode OpenAI stream"), err)
		}
		if chunk.Error != nil && chunk.Error.Message != "" {
			return ChatResponse{}, errors.New(i18n.Tf("provider error: %s", chunk.Error.Message))
		}
		if chunk.Usage != nil {
			result.Usage = Usage{PromptTokens: chunk.Usage.PromptTokens, CompletionTokens: chunk.Usage.CompletionTokens}
		}
		for _, choice := range chunk.Choices {
			reasoning := choice.Delta.ReasoningContent
			if reasoning == "" {
				reasoning = choice.Delta.Reasoning
			}
			if reasoning != "" && req.OnThinking != nil {
				req.OnThinking(reasoning)
			}
			if choice.Delta.Content != "" {
				content.WriteString(choice.Delta.Content)
				if onDelta != nil {
					onDelta(choice.Delta.Content)
				}
			}
			for _, part := range choice.Delta.ToolCalls {
				entry, ok := callParts[part.Index]
				if !ok {
					entry = &toolCallAccumulator{}
					callParts[part.Index] = entry
				}
				if part.ID != "" {
					entry.call.ID = part.ID
				}
				if part.Function.Name != "" {
					entry.call.Name += part.Function.Name
				}
				entry.args.WriteString(part.Function.Arguments)
			}
		}
	}
	if err := scanner.Err(); err != nil {
		return ChatResponse{}, friendlyTransportError(err)
	}
	result.Content = content.String()
	indexes := make([]int, 0, len(callParts))
	for index := range callParts {
		indexes = append(indexes, index)
	}
	sort.Ints(indexes)
	for _, index := range indexes {
		entry := callParts[index]
		arguments := strings.TrimSpace(entry.args.String())
		if arguments == "" {
			arguments = "{}"
		}
		result.ToolCalls = append(result.ToolCalls, ToolCall{
			ID:        entry.call.ID,
			Name:      entry.call.Name,
			Arguments: json.RawMessage(arguments),
		})
	}
	return result, nil
}

func decodeNonStreamingResponse(body io.Reader, onDelta, onThinking func(string)) (ChatResponse, error) {
	var payload struct {
		Choices []struct {
			Message struct {
				Content          string           `json:"content"`
				ReasoningContent string           `json:"reasoning_content"`
				ToolCalls        []openAIToolCall `json:"tool_calls"`
			} `json:"message"`
		} `json:"choices"`
		Usage *struct {
			PromptTokens     int `json:"prompt_tokens"`
			CompletionTokens int `json:"completion_tokens"`
		} `json:"usage"`
		Error *struct {
			Message string `json:"message"`
		} `json:"error"`
	}
	if err := json.NewDecoder(body).Decode(&payload); err != nil {
		return ChatResponse{}, fmt.Errorf("%s: %w", i18n.T("decode response"), err)
	}
	if payload.Error != nil && payload.Error.Message != "" {
		return ChatResponse{}, errors.New(i18n.Tf("provider error: %s", payload.Error.Message))
	}
	if len(payload.Choices) == 0 {
		return ChatResponse{}, errors.New(i18n.T("provider returned no choices"))
	}
	message := payload.Choices[0].Message
	if message.ReasoningContent != "" && onThinking != nil {
		onThinking(message.ReasoningContent)
	}
	if message.Content != "" && onDelta != nil {
		onDelta(message.Content)
	}
	result := ChatResponse{Content: message.Content}
	if payload.Usage != nil {
		result.Usage = Usage{PromptTokens: payload.Usage.PromptTokens, CompletionTokens: payload.Usage.CompletionTokens}
	}
	for _, call := range message.ToolCalls {
		args := strings.TrimSpace(call.Function.Arguments)
		if args == "" {
			args = "{}"
		}
		result.ToolCalls = append(result.ToolCalls, ToolCall{
			ID:        call.ID,
			Name:      call.Function.Name,
			Arguments: json.RawMessage(args),
		})
	}
	return result, nil
}

func (p *openAIProvider) Models(ctx context.Context) ([]string, error) {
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

func (p *openAIProvider) ModelInfos(ctx context.Context) ([]ModelInfo, error) {
	if err := ensureContext(ctx); err != nil {
		return nil, err
	}
	httpReq, err := http.NewRequestWithContext(ctx, http.MethodGet, p.baseURL+"/models", nil)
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
		Data []struct {
			ID               string `json:"id"`
			ContextLength    int    `json:"context_length"`
			MaxModelLen      int    `json:"max_model_len"`
			NCtx             int    `json:"n_ctx"`
			MaxContextLength int    `json:"max_context_length"`
			Meta             *struct {
				NCtx      int `json:"n_ctx"`
				NCtxTrain int `json:"n_ctx_train"`
			} `json:"meta"`
		} `json:"data"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&payload); err != nil {
		return nil, fmt.Errorf("%s: %w", i18n.T("decode models"), err)
	}
	infos := make([]ModelInfo, 0, len(payload.Data))
	for _, model := range payload.Data {
		if model.ID == "" {
			continue
		}
		contextWindow := 0
		candidates := []int{model.MaxModelLen, model.ContextLength, model.MaxContextLength, model.NCtx}
		if model.Meta != nil {
			candidates = append(candidates, model.Meta.NCtx, model.Meta.NCtxTrain)
		}
		for _, candidate := range candidates {
			if candidate > 0 {
				contextWindow = candidate
				break
			}
		}
		infos = append(infos, ModelInfo{Name: model.ID, ContextWindow: contextWindow})
	}
	sort.Slice(infos, func(i, j int) bool { return infos[i].Name < infos[j].Name })
	return infos, nil
}

func friendlyTransportError(err error) error {
	if err == nil {
		return nil
	}
	message := err.Error()
	if len(message) > 300 {
		message = message[:300] + "…"
	}
	return errors.New(i18n.Tf("request failed: %s", message))
}
