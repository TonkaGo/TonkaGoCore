package tonkago

import (
	"context"
	"fmt"
	"strings"

	"github.com/tonkago/tonkago/internal/eventbus"
	"github.com/tonkago/tonkago/internal/events"
	"github.com/tonkago/tonkago/site"
)

// Event bus (docs/events.md): every after-event is written to the
// outbox (event_log) and delivered durably to the subscriptions.
// Before-events stay synchronous lifecycle hooks with veto right
// (WithHook / HookProvider).

// Event is one bus event (element mutations are named
// "<kind>.<action>", e.g. "document.save" or "asset.move").
type Event = eventbus.Event

// EventHandler processes one delivered event; an error retries it with
// backoff (at most 5 attempts, then the event is skipped and logged).
type EventHandler = eventbus.Handler

// EventSubscription receives the events matching Pattern: a comma list
// of names or "prefix.*" ("*" = all). security.* events reach only
// subscriptions with Security set. Delivery is at-least-once and in
// order; a new subscription starts after the newest event.
type EventSubscription = eventbus.Subscription

// EventSubscriber is an optional Bundle extension point: bundles
// implementing it receive bus events.
type EventSubscriber interface {
	EventSubscriptions() []EventSubscription
}

// WithEventSubscription subscribes the project to bus events.
func WithEventSubscription(subscriptions ...EventSubscription) RunOption {
	return func(options *runOptions) {
		options.eventSubscriptions = append(options.eventSubscriptions, subscriptions...)
	}
}

// MatchEventPattern reports whether name matches a subscription
// pattern (comma list of names, "prefix.*", "*").
func MatchEventPattern(pattern, name string) bool {
	return eventbus.MatchPattern(pattern, name)
}

// WithEventOrigin marks work caused by an event (e.g. an automation
// run): events emitted under the returned context carry origin and
// depth; chains deeper than 8 are dropped.
func WithEventOrigin(ctx context.Context, origin string, depth int) context.Context {
	return eventbus.WithOrigin(ctx, origin, depth)
}

// EventOrigin returns the origin and depth set with WithEventOrigin.
func EventOrigin(ctx context.Context) (string, int) {
	return eventbus.OriginFrom(ctx)
}

// hubToBus forwards hub events the hooks do not cover (type conversion,
// edit locks, failed background jobs) to the bus.
func hubToBus(ctx context.Context, bus *eventbus.Bus, event events.Event) {
	switch {
	case event.Type == events.TypeDocumentConverted:
		_ = bus.Emit(ctx, eventbus.Event{Name: "document.convert", Kind: event.Kind, ElementID: event.ID, Data: event.Data})
	case event.Type == events.TypeDocumentLocked:
		_ = bus.Emit(ctx, eventbus.Event{Name: "document.lock", Kind: event.Kind, ElementID: event.ID, Data: event.Data})
	case event.Type == events.TypeJobProgress && event.Data["status"] == "error":
		_ = bus.Emit(ctx, eventbus.Event{Name: "job.failed", Data: map[string]any{
			"job": event.Data["name"], "job_id": event.Data["job_id"], "error": event.Data["error"],
		}})
	}
}

// siteEmitter is the emitter page controllers reach through
// site.Context.Emit: custom.* names only, rate limited.
func siteEmitter(bus *eventbus.Bus) site.EventEmitter {
	return func(ctx context.Context, name string, internal bool, data map[string]any) error {
		source := eventbus.SourceController
		if internal {
			source = eventbus.SourcePublic
		} else {
			name = "custom." + strings.TrimPrefix(name, "custom.")
		}
		if !eventbus.ValidName(name) {
			return fmt.Errorf("%w: %q", eventbus.ErrInvalidName, name)
		}
		return bus.Emit(ctx, eventbus.Event{Name: name, Source: source, Data: data})
	}
}

// clipEventText bounds a text for event data.
func clipEventText(value string, max int) string {
	if runes := []rune(value); len(runes) > max {
		return string(runes[:max])
	}
	return value
}

// subscribeAll registers the project and bundle subscriptions.
func subscribeAll(bus *eventbus.Bus, project []EventSubscription, bundles []Bundle) error {
	for _, subscription := range project {
		if err := bus.Subscribe(subscription); err != nil {
			return err
		}
	}
	for _, bundleImpl := range bundles {
		subscriber, ok := bundleImpl.(EventSubscriber)
		if !ok {
			continue
		}
		for _, subscription := range subscriber.EventSubscriptions() {
			if err := bus.Subscribe(subscription); err != nil {
				return fmt.Errorf("bundle %s: %w", bundleImpl.Manifest().Name, err)
			}
		}
	}
	return nil
}
