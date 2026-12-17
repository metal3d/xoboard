package ai

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strings"
	"sync/atomic"
	"time"

	"github.com/metal3d/xoboard/internal/i18n"
)

const (
	defaultMaxToolRounds = 12
	toolRunTimeout       = 60 * time.Second
	streamEmitInterval   = 80 * time.Millisecond
)

var turnCounter atomic.Uint64

// EventBus is the subset of autobus.Bus used to publish lifecycle events.
type EventBus interface {
	Publish(channel string, value any) error
}

// Agent runs one conversation turn: it calls the provider, streams the reply,
// executes tool calls (asking approval when required) and loops until the
// model produces a final answer.
type Agent struct {
	Provider         Provider
	Model            string
	Tools            []Tool
	SystemPrompt     string
	ContextNote      string
	ResponseLanguage string
	ContextWindow    int
	MaxOutputTokens  int
	MaxToolRounds    int
	Bus              EventBus

	tools map[string]Tool
}

// Run appends the user input to history, executes the tool loop and updates
// history with every assistant and tool message. The history stays valid even
// when the context is cancelled mid-turn.
func (a *Agent) Run(ctx context.Context, history *[]Message, userInput string, hooks Hooks) error {
	if ctx == nil {
		ctx = context.Background()
	}
	if a.Provider == nil {
		return errors.New(i18n.T("assistant provider is not configured"))
	}
	if history == nil {
		return errors.New(i18n.T("missing conversation history"))
	}
	if a.tools == nil {
		a.tools = make(map[string]Tool, len(a.Tools))
		for _, tool := range a.Tools {
			a.tools[tool.Name] = tool
		}
	}
	turnID := turnCounter.Add(1)
	publishEvent(a.Bus, Event{TurnID: turnID, Kind: EventTurnStarted})
	err := a.run(ctx, history, userInput, hooks, turnID)
	event := Event{TurnID: turnID, Kind: EventTurnFinished, OK: err == nil}
	if err != nil {
		event.Error = err.Error()
	}
	publishEvent(a.Bus, event)
	return err
}

func (a *Agent) run(ctx context.Context, history *[]Message, userInput string, hooks Hooks, turnID uint64) error {
	*history = append(*history, Message{Role: RoleUser, Content: userInput})

	window := a.ContextWindow
	if window <= 0 {
		window = DefaultContextWindow
	}
	maxOutput := a.MaxOutputTokens
	if maxOutput <= 0 {
		maxOutput = DefaultMaxTokens
	}
	maxRounds := a.MaxToolRounds
	if maxRounds <= 0 {
		maxRounds = defaultMaxToolRounds
	}
	system := a.SystemPrompt
	if strings.TrimSpace(system) == "" {
		system = DefaultSystemPrompt
	}
	if strings.TrimSpace(a.ContextNote) != "" {
		system += "\n\nCurrent application context:\n" + a.ContextNote
	}
	if language := strings.TrimSpace(a.ResponseLanguage); language != "" {
		system += fmt.Sprintf("\n\nReply in %s (the interface language) unless the operator writes in another language.", language)
	}
	definitions := make([]ToolDefinition, 0, len(a.Tools))
	for _, tool := range a.Tools {
		definitions = append(definitions, tool.Definition())
	}
	sort.Slice(definitions, func(i, j int) bool { return definitions[i].Name < definitions[j].Name })

	for round := 0; round < maxRounds; round++ {
		if err := ctx.Err(); err != nil {
			return err
		}
		messages, promptEstimate := PrepareRequest(*history, system, definitions, window, maxOutput)
		req := ChatRequest{
			Model:           a.Model,
			Messages:        messages,
			Tools:           definitions,
			MaxOutputTokens: maxOutput,
			ContextWindow:   window,
		}

		var answerText strings.Builder
		var thinkingText strings.Builder
		var lastAnswer, lastThinking string
		lastEmit := time.Time{}
		emit := func(force bool) {
			if !force && time.Since(lastEmit) < streamEmitInterval {
				return
			}
			answer := answerText.String()
			thinking := thinkingText.String()
			if answer == lastAnswer && thinking == lastThinking {
				return
			}
			lastEmit = time.Now()
			if thinking != lastThinking {
				lastThinking = thinking
				if hooks.OnThinking != nil {
					hooks.OnThinking(thinking)
				}
			}
			if answer != lastAnswer {
				lastAnswer = answer
				if hooks.OnDelta != nil {
					hooks.OnDelta(answer)
				}
			}
		}
		filter := &thinkFilter{}
		sawDelta := false
		handleContent := func(delta string) {
			if delta == "" {
				return
			}
			sawDelta = true
			answer, thinking := filter.Write(delta)
			answerText.WriteString(answer)
			thinkingText.WriteString(thinking)
			emit(false)
		}
		flushFilter := func() {
			answer, thinking := filter.Flush()
			answerText.WriteString(answer)
			thinkingText.WriteString(thinking)
		}
		req.OnThinking = func(delta string) {
			if delta == "" {
				return
			}
			thinkingText.WriteString(delta)
			emit(false)
		}
		resp, err := a.Provider.Chat(ctx, req, handleContent)
		if err != nil {
			if ctxErr := ctx.Err(); ctxErr != nil {
				return ctxErr
			}
			return err
		}
		if !sawDelta && resp.Content != "" {
			handleContent(resp.Content)
		}
		flushFilter()
		emit(true)

		assistant := Message{
			Role:      RoleAssistant,
			Content:   answerText.String(),
			ToolCalls: resp.ToolCalls,
		}
		for index := range assistant.ToolCalls {
			call := &assistant.ToolCalls[index]
			if call.ID == "" {
				call.ID = fmt.Sprintf("call_%d_%d_%d", turnID, round, index)
			}
			if len(call.Arguments) == 0 {
				call.Arguments = json.RawMessage("{}")
			}
		}
		*history = append(*history, assistant)

		usage := resp.Usage
		estimated := false
		if usage.PromptTokens <= 0 {
			usage.PromptTokens = promptEstimate
			estimated = true
		}
		if usage.CompletionTokens <= 0 {
			usage.CompletionTokens = EstimateMessageTokens(assistant)
			estimated = true
		}
		info := UsageInfo{
			PromptTokens:     usage.PromptTokens,
			CompletionTokens: usage.CompletionTokens,
			ContextTokens:    usage.PromptTokens,
			ContextWindow:    window,
			Estimated:        estimated,
		}
		if hooks.OnUsage != nil {
			hooks.OnUsage(info)
		}
		publishEvent(a.Bus, Event{
			TurnID:   turnID,
			Kind:     EventUsage,
			Prompt:   info.PromptTokens,
			Complete: info.CompletionTokens,
			Context:  info.ContextTokens,
			Window:   info.ContextWindow,
		})

		if len(assistant.ToolCalls) == 0 {
			return nil
		}

		for index, call := range assistant.ToolCalls {
			if ctxErr := ctx.Err(); ctxErr != nil {
				cancelRemaining(history, assistant.ToolCalls[index:])
				return ctxErr
			}
			tool, ok := a.tools[call.Name]
			if !ok {
				message := Message{
					Role:       RoleTool,
					ToolCallID: call.ID,
					Name:       call.Name,
					Content:    fmt.Sprintf("Error: unknown tool %q.", call.Name),
				}
				*history = append(*history, message)
				if hooks.OnToolStart != nil {
					hooks.OnToolStart(call.Name, call.Name)
				}
				err := errors.New(i18n.Tf("unknown tool %q", call.Name))
				if hooks.OnToolEnd != nil {
					hooks.OnToolEnd(call.Name, call.Name, "", err)
				}
				publishEvent(a.Bus, Event{TurnID: turnID, Kind: EventToolFinished, Tool: call.Name, OK: false, Error: err.Error()})
				continue
			}
			args, err := decodeArguments(call.Arguments)
			if err != nil {
				message := Message{
					Role:       RoleTool,
					ToolCallID: call.ID,
					Name:       call.Name,
					Content:    "Error: invalid tool arguments: " + err.Error(),
				}
				*history = append(*history, message)
				if hooks.OnToolStart != nil {
					hooks.OnToolStart(call.Name, call.Name)
				}
				if hooks.OnToolEnd != nil {
					hooks.OnToolEnd(call.Name, call.Name, "", err)
				}
				publishEvent(a.Bus, Event{TurnID: turnID, Kind: EventToolFinished, Tool: call.Name, OK: false, Error: err.Error()})
				continue
			}
			if tool.Validate != nil {
				if validateErr := tool.Validate(args); validateErr != nil {
					*history = append(*history, Message{
						Role:       RoleTool,
						ToolCallID: call.ID,
						Name:       call.Name,
						Content:    "Error: " + validateErr.Error(),
					})
					if hooks.OnToolStart != nil {
						hooks.OnToolStart(call.Name, call.Name)
					}
					if hooks.OnToolEnd != nil {
						hooks.OnToolEnd(call.Name, call.Name, "", validateErr)
					}
					publishEvent(a.Bus, Event{TurnID: turnID, Kind: EventToolFinished, Tool: call.Name, OK: false, Error: validateErr.Error()})
					continue
				}
			}
			summary := call.Name
			if tool.Summarize != nil {
				if text := strings.TrimSpace(tool.Summarize(args)); text != "" {
					summary = text
				}
			}
			sensitive := tool.Sensitive != nil && tool.Sensitive(args)
			needsApproval := tool.Mutating || sensitive

			if needsApproval {
				pretty, _ := json.MarshalIndent(args, "", "  ")
				request := ApprovalRequest{
					Tool:      call.Name,
					Summary:   summary,
					Arguments: string(pretty),
					Mutating:  tool.Mutating,
					Sensitive: sensitive,
				}
				if tool.ConfirmName != nil {
					request.ConfirmName = tool.ConfirmName(args)
				}
				publishEvent(a.Bus, Event{TurnID: turnID, Kind: EventApprovalRequested, Tool: call.Name, Summary: summary})
				approved := false
				var approvalErr error
				if hooks.OnApproval != nil {
					approved, approvalErr = hooks.OnApproval(ctx, request)
				} else {
					approvalErr = errors.New(i18n.T("approval is unavailable"))
				}
				if approvalErr != nil {
					publishEvent(a.Bus, Event{TurnID: turnID, Kind: EventApprovalResolved, Tool: call.Name, Summary: summary, OK: false, Error: approvalErr.Error()})
					if errors.Is(ctx.Err(), context.Canceled) || errors.Is(ctx.Err(), context.DeadlineExceeded) {
						cancelRemaining(history, assistant.ToolCalls[index:])
						return ctx.Err()
					}
					reason := i18n.Tf("approval failed: %v", approvalErr)
					*history = append(*history, Message{Role: RoleTool, ToolCallID: call.ID, Name: call.Name, Content: "Error: " + reason})
					if hooks.OnToolDenied != nil {
						hooks.OnToolDenied(call.Name, summary)
					}
					publishEvent(a.Bus, Event{TurnID: turnID, Kind: EventToolDenied, Tool: call.Name, Summary: summary, Error: reason})
					continue
				}
				publishEvent(a.Bus, Event{TurnID: turnID, Kind: EventApprovalResolved, Tool: call.Name, Summary: summary, OK: approved})
				if !approved {
					*history = append(*history, Message{
						Role:       RoleTool,
						ToolCallID: call.ID,
						Name:       call.Name,
						Content:    "Action denied by the user. Do not retry it; acknowledge the refusal or suggest an alternative.",
					})
					if hooks.OnToolDenied != nil {
						hooks.OnToolDenied(call.Name, summary)
					}
					publishEvent(a.Bus, Event{TurnID: turnID, Kind: EventToolDenied, Tool: call.Name, Summary: summary})
					continue
				}
			}

			if hooks.OnToolStart != nil {
				hooks.OnToolStart(call.Name, summary)
			}
			publishEvent(a.Bus, Event{TurnID: turnID, Kind: EventToolStarted, Tool: call.Name, Summary: summary})
			toolCtx, cancel := context.WithTimeout(ctx, toolRunTimeout)
			result, runErr := tool.Run(toolCtx, args)
			cancel()
			content := result
			if runErr != nil {
				if ctx.Err() != nil {
					// The user cancelled while the tool ran: still close the
					// tool call in history and cancel the remaining ones.
					*history = append(*history, Message{Role: RoleTool, ToolCallID: call.ID, Name: call.Name, Content: "Cancelled by the user."})
					if hooks.OnToolEnd != nil {
						hooks.OnToolEnd(call.Name, summary, "", ctx.Err())
					}
					publishEvent(a.Bus, Event{TurnID: turnID, Kind: EventToolFinished, Tool: call.Name, Summary: summary, OK: false, Error: ctx.Err().Error()})
					cancelRemaining(history, assistant.ToolCalls[index+1:])
					return ctx.Err()
				}
				content = "Error: " + runErr.Error()
			}
			if strings.TrimSpace(content) == "" {
				if runErr != nil {
					content = "Error: " + runErr.Error()
				} else {
					content = "OK"
				}
			}
			*history = append(*history, Message{
				Role:       RoleTool,
				ToolCallID: call.ID,
				Name:       call.Name,
				Content:    content,
			})
			if hooks.OnToolEnd != nil {
				hooks.OnToolEnd(call.Name, summary, result, runErr)
			}
			event := Event{TurnID: turnID, Kind: EventToolFinished, Tool: call.Name, Summary: summary, OK: runErr == nil}
			if runErr != nil {
				event.Error = runErr.Error()
			}
			publishEvent(a.Bus, event)
		}
	}
	return errors.New(i18n.Tf("assistant stopped after %d tool rounds without a final answer", maxRounds))
}

func decodeArguments(raw json.RawMessage) (map[string]any, error) {
	trimmed := strings.TrimSpace(string(raw))
	if trimmed == "" || trimmed == "null" {
		return map[string]any{}, nil
	}
	var args map[string]any
	if err := json.Unmarshal([]byte(trimmed), &args); err != nil {
		return nil, err
	}
	if args == nil {
		args = map[string]any{}
	}
	return args, nil
}

func cancelRemaining(history *[]Message, calls []ToolCall) {
	for _, call := range calls {
		*history = append(*history, Message{
			Role:       RoleTool,
			ToolCallID: call.ID,
			Name:       call.Name,
			Content:    "Cancelled by the user.",
		})
	}
}
