package events

import (
	"testing"
	"time"
)

func TestBrokerFansOutAndCancels(t *testing.T) {
	broker := newBroker()
	first, cancelFirst := broker.Subscribe()
	defer cancelFirst()
	second, cancelSecond := broker.Subscribe()
	defer cancelSecond()

	broker.Publish(TurnEvent{ConversationID: "conv-1", Trigger: "cron", At: "2026-11-06T18:00:00Z"})

	for name, ch := range map[string]<-chan TurnEvent{"first": first, "second": second} {
		select {
		case event := <-ch:
			if event.ConversationID != "conv-1" || event.Trigger != "cron" {
				t.Fatalf("%s event = %+v", name, event)
			}
		case <-time.After(time.Second):
			t.Fatalf("%s did not receive the event", name)
		}
	}

	// An empty conversation id is not re-readable, so it is dropped.
	broker.Publish(TurnEvent{Trigger: "cron"})
	select {
	case event := <-first:
		t.Fatalf("empty event was published: %+v", event)
	case <-time.After(50 * time.Millisecond):
	}

	// Cancelling closes that subscriber and stops delivery to it.
	cancelSecond()
	broker.Publish(TurnEvent{ConversationID: "conv-2", Trigger: "heartbeat"})
	select {
	case event := <-first:
		if event.ConversationID != "conv-2" {
			t.Fatalf("first event = %+v", event)
		}
	case <-time.After(time.Second):
		t.Fatal("first subscriber stopped receiving events")
	}
	select {
	case _, ok := <-second:
		if ok {
			t.Fatal("cancelled subscriber still received an event")
		}
	case <-time.After(50 * time.Millisecond):
	}
}

func TestActivityBrokerTracksConcurrentRunsAndIdempotentEnd(t *testing.T) {
	b := newActivityBroker()
	if snap := b.Snapshot(); snap.Busy || snap.ActiveRuns != 0 {
		t.Fatalf("initial snapshot = %+v, want idle", snap)
	}

	ch, cancel := b.Subscribe()
	defer cancel()

	end1 := b.Begin("api", "kanban:proj-1", "kanban")
	ev1 := <-ch
	if !ev1.Busy || ev1.ActiveRuns != 1 || ev1.Trigger != "kanban" {
		t.Fatalf("ev1 = %+v, want busy=true active_runs=1 trigger=kanban", ev1)
	}

	end2 := b.Begin("telegram", "", "")
	ev2 := <-ch
	if !ev2.Busy || ev2.ActiveRuns != 2 {
		t.Fatalf("ev2 = %+v, want active_runs=2", ev2)
	}

	// Double-calling end1 must be idempotent and only decrement once.
	end1()
	end1()
	ev3 := <-ch
	if !ev3.Busy || ev3.ActiveRuns != 1 {
		t.Fatalf("ev3 = %+v, want busy=true active_runs=1", ev3)
	}

	end2()
	ev4 := <-ch
	if ev4.Busy || ev4.ActiveRuns != 0 {
		t.Fatalf("ev4 = %+v, want idle", ev4)
	}
}
