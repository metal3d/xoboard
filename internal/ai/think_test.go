package ai

import (
	"context"
	"strings"
	"testing"
)

func TestThinkFilterHandlesSplitTags(t *testing.T) {
	filter := &thinkFilter{}
	chunks := []string{"Hello ", "<thi", "nk>let me ", "check</th", "ink>world", "!"}
	var answer, thinking strings.Builder
	for _, chunk := range chunks {
		a, th := filter.Write(chunk)
		answer.WriteString(a)
		thinking.WriteString(th)
	}
	a, th := filter.Flush()
	answer.WriteString(a)
	thinking.WriteString(th)
	if got := answer.String(); got != "Hello world!" {
		t.Errorf("answer = %q", got)
	}
	if got := thinking.String(); got != "let me check" {
		t.Errorf("thinking = %q", got)
	}
}

func TestThinkFilterHandlesThinkingTagAndStrayClosing(t *testing.T) {
	filter := &thinkFilter{}
	var answer, thinking strings.Builder
	for _, chunk := range []string{"<thinking>plan</thinking>answer", " and </think>more"} {
		a, th := filter.Write(chunk)
		answer.WriteString(a)
		thinking.WriteString(th)
	}
	a, th := filter.Flush()
	answer.WriteString(a)
	thinking.WriteString(th)
	if got := answer.String(); got != "answer and more" {
		t.Errorf("answer = %q", got)
	}
	if got := thinking.String(); got != "plan" {
		t.Errorf("thinking = %q", got)
	}
}

func TestThinkFilterFlushesUnclosedTagAsThinking(t *testing.T) {
	filter := &thinkFilter{}
	a, th := filter.Write("<think>still reasoning")
	a2, th2 := filter.Flush()
	if a+a2 != "" {
		t.Errorf("answer = %q, want empty", a+a2)
	}
	if th+th2 != "still reasoning" {
		t.Errorf("thinking = %q", th+th2)
	}
}

func TestAgentStripsThinkTagsFromAnswer(t *testing.T) {
	provider := &scriptedProvider{responses: []ChatResponse{
		{Content: "<think>hard thought</think>The pod is OOMKilled."},
	}}
	agent := &Agent{Provider: provider, Model: "m", SystemPrompt: "sys"}
	var answers, thoughts []string
	var history []Message
	err := agent.Run(context.Background(), &history, "why?", Hooks{
		OnDelta:    func(text string) { answers = append(answers, text) },
		OnThinking: func(text string) { thoughts = append(thoughts, text) },
	})
	if err != nil {
		t.Fatal(err)
	}
	if got := answers[len(answers)-1]; got != "The pod is OOMKilled." {
		t.Errorf("final answer = %q", got)
	}
	if strings.Contains(strings.Join(answers, ""), "think") || strings.Contains(strings.Join(answers, ""), "hard thought") {
		t.Errorf("thinking leaked into answer deltas: %v", answers)
	}
	if len(thoughts) == 0 || thoughts[len(thoughts)-1] != "hard thought" {
		t.Errorf("thoughts = %v", thoughts)
	}
	if history[1].Content != "The pod is OOMKilled." {
		t.Errorf("history content = %q", history[1].Content)
	}
}
