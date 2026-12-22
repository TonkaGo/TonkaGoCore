package events_test

import (
	"testing"
	"time"

	"github.com/TonkaGo/TonkaGoCore/internal/events"
)

func TestHubFansOutToSubscribers(t *testing.T) {
	hub := events.NewHub()
	defer hub.Close()

	idA, chA := hub.Subscribe()
	idB, chB := hub.Subscribe()
	defer hub.Unsubscribe(idA)

	hub.Publish(events.Event{Type: events.TypeDocumentPublished, Kind: events.KindDocument, ID: 7})

	for _, ch := range []<-chan events.Event{chA, chB} {
		select {
		case event := <-ch:
			if event.Type != events.TypeDocumentPublished || event.ID != 7 {
				t.Fatalf("event = %+v", event)
			}
			if event.Time.IsZero() {
				t.Fatal("publish must stamp the time")
			}
		case <-time.After(time.Second):
			t.Fatal("subscriber did not receive the event")
		}
	}

	// Unsubscribe closes the channel and stops delivery.
	hub.Unsubscribe(idB)
	if _, open := <-chB; open {
		t.Fatal("unsubscribed channel must be closed")
	}
}

func TestHubDropsSlowSubscribersInsteadOfBlocking(t *testing.T) {
	hub := events.NewHub()
	defer hub.Close()

	_, slow := hub.Subscribe()
	// No consumer drains the buffer (32).
	for range 64 {
		hub.Publish(events.Event{Type: "test.fill"})
	}
	// Publish must have returned for every event (no deadlock) and the
	// subscriber still holds up to 32 of them.
	received := 0
	for received < 32 {
		select {
		case <-slow:
			received++
		case <-time.After(time.Second):
			t.Fatalf("only %d buffered events", received)
		}
	}
	select {
	case extra := <-slow:
		t.Fatalf("unexpected extra event %v", extra)
	default:
	}
}

func TestHubCloseClosesSubscriberChannels(t *testing.T) {
	hub := events.NewHub()
	_, ch := hub.Subscribe()
	hub.Close()
	if _, open := <-ch; open {
		t.Fatal("hub close must close subscriber channels")
	}
	// Publishing after close must not panic.
	hub.Publish(events.Event{Type: "after.close"})
}
