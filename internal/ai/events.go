package ai

import (
	"encoding/gob"
	"time"
)

// EventChannel is the autobus channel where the agent publishes assistant
// lifecycle events. The UI uses it to reflect busy and approval states in the
// sidebar/status bar, and other subscribers (plugins, scripts) can observe the
// assistant without coupling to its widgets. Token deltas are deliberately not
// published: the bus drops messages for slow subscribers and a dropped token
// would corrupt the stream. Text is streamed through Hooks.OnDelta instead.
const EventChannel = "assistant.events"

// EventKind identifies an assistant lifecycle event.
type EventKind string

const (
	EventTurnStarted       EventKind = "turn.started"
	EventToolStarted       EventKind = "tool.started"
	EventToolFinished      EventKind = "tool.finished"
	EventToolDenied        EventKind = "tool.denied"
	EventApprovalRequested EventKind = "approval.requested"
	EventApprovalResolved  EventKind = "approval.resolved"
	EventUsage             EventKind = "usage"
	EventTurnFinished      EventKind = "turn.finished"
)

// Event is published on EventChannel. Values must be gob-registerable so a
// future networked autobus backend can forward them between peers.
type Event struct {
	TurnID   uint64
	Kind     EventKind
	Tool     string
	Summary  string
	OK       bool
	Error    string
	Prompt   int
	Complete int
	Context  int
	Window   int
	At       time.Time
}

func init() {
	gob.Register(Event{})
}

func publishEvent(bus interface {
	Publish(channel string, value any) error
}, event Event) {
	if bus == nil {
		return
	}
	event.At = time.Now()
	_ = bus.Publish(EventChannel, event)
}
