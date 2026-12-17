package ai

import (
	"encoding/json"
	"strings"
	"unicode/utf8"
)

// EstimateTokens gives a conservative token estimate for a piece of text.
// Providers do not expose a portable tokenizer, so bytes/4 is used: it
// overestimates non-ASCII text, which leaves headroom instead of overflowing.
func EstimateTokens(text string) int {
	if text == "" {
		return 0
	}
	return max(1, (len(text)+3)/4)
}

// EstimateMessageTokens estimates the cost of one message including its
// framing and tool call arguments.
func EstimateMessageTokens(m Message) int {
	tokens := 4 + EstimateTokens(m.Content) + EstimateTokens(string(m.Role))
	if m.Name != "" {
		tokens += EstimateTokens(m.Name) + 1
	}
	if m.ToolCallID != "" {
		tokens += EstimateTokens(m.ToolCallID) + 1
	}
	for _, call := range m.ToolCalls {
		tokens += 6 + EstimateTokens(call.Name) + EstimateTokens(call.ID) + EstimateTokens(string(call.Arguments))
	}
	return tokens
}

// EstimateToolsTokens estimates the JSON tool schema cost.
func EstimateToolsTokens(tools []ToolDefinition) int {
	if len(tools) == 0 {
		return 0
	}
	data, err := json.Marshal(tools)
	if err != nil {
		return 0
	}
	return EstimateTokens(string(data)) + 16
}

type messageUnit struct {
	messages []Message
}

func unitTokens(messages []Message) int {
	total := 0
	for _, m := range messages {
		total += EstimateMessageTokens(m)
	}
	return total
}

// PrepareRequest builds the message list sent to the provider for a given
// context window: the system prompt, then as much recent history as fits. When
// the latest user turn alone is too large, its content is shrunk while keeping
// assistant tool calls and their tool results paired. It also returns the
// estimated total prompt tokens (system + tools + messages).
func PrepareRequest(history []Message, system string, tools []ToolDefinition, contextWindow, maxOutput int) ([]Message, int) {
	if contextWindow <= 0 {
		contextWindow = DefaultContextWindow
	}
	if maxOutput <= 0 {
		maxOutput = DefaultMaxTokens
	}

	fixed := EstimateTokens(system) + EstimateToolsTokens(tools) + 64
	budget := contextWindow - maxOutput - fixed - 96
	if budget < 256 {
		budget = 256
	}

	// Drop any caller-provided system entries; the prompt is always rebuilt.
	filtered := make([]Message, 0, len(history))
	for _, m := range history {
		if m.Role == RoleSystem {
			continue
		}
		filtered = append(filtered, m)
	}

	units := splitUnits(filtered)
	kept := []messageUnit{}
	used := 0
	for i := len(units) - 1; i >= 0; i-- {
		cost := unitTokens(units[i].messages)
		if i == len(units)-1 && cost > budget {
			kept = append(kept, messageUnit{messages: shrinkUnit(units[i].messages, budget)})
			used = unitTokens(kept[0].messages)
			break
		}
		if used+cost > budget {
			break
		}
		kept = append([]messageUnit{units[i]}, kept...)
		used += cost
	}
	if len(kept) == 0 && len(units) > 0 {
		// Nothing fit (unexpected with the 256 floor); keep a shrunk latest turn.
		latest := units[len(units)-1].messages
		kept = append(kept, messageUnit{messages: shrinkUnit(latest, budget)})
	}

	messages := make([]Message, 0, len(kept)+1)
	messages = append(messages, Message{Role: RoleSystem, Content: system})
	for _, unit := range kept {
		messages = append(messages, unit.messages...)
	}
	estimate := EstimateTokens(system) + EstimateToolsTokens(tools)
	for _, m := range messages[1:] {
		estimate += EstimateMessageTokens(m)
	}
	return messages, estimate
}

func splitUnits(messages []Message) []messageUnit {
	var units []messageUnit
	var current []Message
	for _, m := range messages {
		if m.Role == RoleUser && len(current) > 0 {
			units = append(units, messageUnit{messages: current})
			current = nil
		}
		if m.Role == RoleUser || len(current) > 0 {
			current = append(current, m)
		}
	}
	if len(current) > 0 {
		units = append(units, messageUnit{messages: current})
	}
	return units
}

// shrinkUnit trims message contents in place until the unit fits the budget.
// Tool calls and tool results are never removed, only their text is shortened.
// Every step strictly shortens one message, so the loop always terminates even
// when the budget cannot be met (for example a batch of huge tool schemas).
func shrinkUnit(messages []Message, budget int) []Message {
	const maxSteps = 512
	out := make([]Message, len(messages))
	copy(out, messages)
	total := unitTokens(out)
	for step := 0; total > budget && step < maxSteps; step++ {
		index := -1
		largest := 0
		for i := range out {
			if size := len(out[i].Content); size > largest {
				largest = size
				index = i
			}
		}
		if index < 0 {
			break
		}
		msg := &out[index]
		oldLen := len(msg.Content)
		keepTail := msg.Role == RoleTool
		overflowTokens := total - budget
		allowedTokens := EstimateMessageTokens(*msg) - overflowTokens - 4
		if allowedTokens < 4 {
			allowedTokens = 4
		}
		allowedBytes := allowedTokens * 4
		if allowedBytes >= oldLen {
			allowedBytes = oldLen / 2
		}
		if allowedBytes >= oldLen {
			allowedBytes = oldLen - 1
		}
		if allowedBytes < 0 {
			allowedBytes = 0
		}
		truncated := truncateContent(msg.Content, allowedBytes, keepTail)
		if len(truncated) >= oldLen {
			if keepTail {
				truncated = tailUTF8(msg.Content, oldLen/2)
			} else {
				truncated = headUTF8(msg.Content, oldLen/2)
			}
			if len(truncated) >= oldLen {
				truncated = ""
			}
		}
		msg.Content = truncated
		total = unitTokens(out)
	}
	return out
}

// truncateContent keeps the head of a message, or its tail for tool results
// where the most recent log lines are usually the useful ones. The result is
// never longer than maxBytes.
func truncateContent(text string, maxBytes int, keepTail bool) string {
	if maxBytes <= 0 || len(text) <= maxBytes {
		if maxBytes <= 0 {
			return ""
		}
		return text
	}
	marker := "…[truncated]"
	if maxBytes <= len(marker)+1 {
		if keepTail {
			return tailUTF8(text, maxBytes)
		}
		return headUTF8(text, maxBytes)
	}
	budget := maxBytes - len(marker) - 1
	if keepTail {
		cut := tailUTF8(text, budget)
		return marker + "\n" + cut
	}
	cut := headUTF8(text, budget)
	return strings.TrimRight(cut, "\n ") + "\n" + marker
}

func headUTF8(text string, maxBytes int) string {
	if len(text) <= maxBytes {
		return text
	}
	cut := text[:maxBytes]
	for len(cut) > 0 && !utf8.ValidString(cut) {
		cut = cut[:len(cut)-1]
	}
	return cut
}

func tailUTF8(text string, maxBytes int) string {
	if len(text) <= maxBytes {
		return text
	}
	start := len(text) - maxBytes
	for start < len(text) && !utf8.RuneStart(text[start]) {
		start++
	}
	return text[start:]
}
