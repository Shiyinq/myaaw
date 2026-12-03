// Package events is a small in-process fan-out for conversation updates.
//
// The agent server publishes a turn after it is persisted; SSE clients
// subscribed through the control plane receive a "conversation.updated" event
// and re-read the authoritative transcript. The broker is process-wide on
// purpose: one agent process serves one agent, so no routing table is needed.
package events

import (
	"sync"
	"time"

	"myaaw/internal/channel/api"
	"myaaw/internal/provider"
)

// TurnEvent says one conversation gained a persisted turn.
// Group-scoped triggered turns (cron, heartbeat, subagent) also include the
// rendered assistant turn so the control plane can persist and broadcast it
// into the shared group room without an extra round-trip.
type TurnEvent struct {
	ConversationID string                  `json:"conversation_id"`
	Scope          string                  `json:"scope,omitempty"`
	Trigger        string                  `json:"trigger"`
	At             string                  `json:"at"`
	MessageID      string                  `json:"message_id,omitempty"`
	Text           string                  `json:"text,omitempty"`
	Timeline       []api.TimelineItem           `json:"timeline,omitempty"`
	Attachments    []provider.MessageAttachment `json:"attachments,omitempty"`
	ExtraMessages  []provider.ExtraMessage      `json:"extra_messages,omitempty"`
}

// Broker fans one event out to every subscriber without blocking the publisher.
type Broker struct {
	mu   sync.Mutex
	next int
	subs map[int]chan TurnEvent
}

func newBroker() *Broker {
	return &Broker{subs: make(map[int]chan TurnEvent)}
}

// Subscribe returns a channel of events and a cancel function. A subscriber
// that falls behind loses events instead of stalling a turn; it re-syncs by
// re-reading the transcript when it reconnects.
func (b *Broker) Subscribe() (<-chan TurnEvent, func()) {
	b.mu.Lock()
	id := b.next
	b.next++
	ch := make(chan TurnEvent, 16)
	b.subs[id] = ch
	b.mu.Unlock()

	cancel := func() {
		b.mu.Lock()
		if existing, ok := b.subs[id]; ok {
			delete(b.subs, id)
			close(existing)
		}
		b.mu.Unlock()
	}
	return ch, cancel
}

// Publish delivers the event to every subscriber. An empty conversation id is
// ignored: nothing could be re-read from it.
func (b *Broker) Publish(event TurnEvent) {
	if event.ConversationID == "" {
		return
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	for _, ch := range b.subs {
		select {
		case ch <- event:
		default:
		}
	}
}

var defaultBroker = newBroker()

// Default is the process-wide broker shared by the bot service (publisher) and
// the SSE handler (subscriber).
func Default() *Broker { return defaultBroker }

// ActivityEvent reports whether this agent process is currently executing one
// or more turns across any channel (chat, Kanban, group, Telegram, Discord, cron).
type ActivityEvent struct {
	ActiveRuns int    `json:"active_runs"`
	Busy       bool   `json:"busy"`
	Channel    string `json:"channel,omitempty"`
	Scope      string `json:"scope,omitempty"`
	Trigger    string `json:"trigger,omitempty"`
	At         string `json:"at"`
}

// ActivityBroker tracks live in-flight turns in this agent process and fans out
// state transitions to SSE subscribers without blocking callers.
type ActivityBroker struct {
	mu          sync.Mutex
	activeRuns  int
	lastChannel string
	lastScope   string
	lastTrigger string
	next        int
	subs        map[int]chan ActivityEvent
}

func newActivityBroker() *ActivityBroker {
	return &ActivityBroker{subs: make(map[int]chan ActivityEvent)}
}

// Snapshot returns the current live activity state for newly connected SSE clients.
func (b *ActivityBroker) Snapshot() ActivityEvent {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.snapshotLocked()
}

func (b *ActivityBroker) snapshotLocked() ActivityEvent {
	ev := ActivityEvent{
		ActiveRuns: b.activeRuns,
		Busy:       b.activeRuns > 0,
		At:         time.Now().UTC().Format(time.RFC3339Nano),
	}
	if b.activeRuns > 0 {
		ev.Channel = b.lastChannel
		ev.Scope = b.lastScope
		ev.Trigger = b.lastTrigger
	}
	return ev
}

// Subscribe registers an SSE subscriber for live activity transitions.
func (b *ActivityBroker) Subscribe() (<-chan ActivityEvent, func()) {
	b.mu.Lock()
	id := b.next
	b.next++
	ch := make(chan ActivityEvent, 16)
	b.subs[id] = ch
	b.mu.Unlock()

	cancel := func() {
		b.mu.Lock()
		if existing, ok := b.subs[id]; ok {
			delete(b.subs, id)
			close(existing)
		}
		b.mu.Unlock()
	}
	return ch, cancel
}

// Begin marks one turn as active and returns an idempotent completion callback.
func (b *ActivityBroker) Begin(channelName, scope, trigger string) func() {
	b.mu.Lock()
	b.activeRuns++
	b.lastChannel = channelName
	b.lastScope = scope
	b.lastTrigger = trigger
	ev := b.snapshotLocked()
	b.broadcastLocked(ev)
	b.mu.Unlock()

	var once sync.Once
	return func() {
		once.Do(func() {
			b.mu.Lock()
			if b.activeRuns > 0 {
				b.activeRuns--
			}
			if b.activeRuns == 0 {
				b.lastChannel = ""
				b.lastScope = ""
				b.lastTrigger = ""
			}
			doneEv := b.snapshotLocked()
			b.broadcastLocked(doneEv)
			b.mu.Unlock()
		})
	}
}

func (b *ActivityBroker) broadcastLocked(ev ActivityEvent) {
	for _, ch := range b.subs {
		select {
		case ch <- ev:
		default:
		}
	}
}

var defaultActivity = newActivityBroker()

// DefaultActivity is the process-wide activity tracker shared by the bot
// service and the SSE handler.
func DefaultActivity() *ActivityBroker { return defaultActivity }
