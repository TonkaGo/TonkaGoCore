package bundlehost

import (
	"context"
	"fmt"
	"maps"

	"github.com/TonkaGo/TonkaGoCore/internal/eventbus"
	"github.com/TonkaGo/TonkaGoCore/internal/hooks"
	"github.com/TonkaGo/TonkaGoCore/internal/jobs"
)

// NewEventHooks preserves the registry veto and attaches bundle attribution
// to committed changes before forwarding them to the event bus.
func NewEventHooks(registry *hooks.Registry, bus *eventbus.Bus) eventHooks {
	return eventHooks{registry: registry, bus: bus}
}

// eventHooks runs the lifecycle hooks and writes every after-event to
// the bus (the services call it in place of the bare registry).
type eventHooks struct {
	registry *hooks.Registry
	bus      *eventbus.Bus
}

func (h eventHooks) RunBefore(ctx context.Context, event hooks.Event) error {
	return h.registry.RunBefore(ctx, event)
}

func (h eventHooks) RunAfter(ctx context.Context, event hooks.Event) {
	h.registry.RunAfter(ctx, event)
	record := eventbus.Event{
		Name: event.Kind + "." + event.Action, Kind: event.Kind, ElementID: event.ID,
		Path: event.Path, UserID: event.UserID, Data: event.Data,
	}
	write, fromBundle := ctx.Value(bundleWriteKey{}).(bundleWrite)
	job := jobs.CronName(ctx)
	if fromBundle || job != "" {
		record.Data = make(map[string]any, len(event.Data)+3)
		maps.Copy(record.Data, event.Data)
		if fromBundle {
			record.Source = eventbus.SourceBundle
			record.Data["bundle"] = write.key
			record.Data["operation"] = write.operation
			if record.UserID == 0 {
				record.UserID = write.userID
			}
		}
		if job != "" {
			record.Data["job"] = job
		}
	}
	_ = h.bus.Emit(ctx, record)
}

// emitBundleEvent is bundle.EventHost.EmitEvent: the bundle's own
// namespace, never a host one.
func emitBundleEvent(ctx context.Context, bus *eventbus.Bus, name string, data map[string]any) error {
	if !eventbus.ValidName(name) {
		return fmt.Errorf("%w: %q", eventbus.ErrInvalidName, name)
	}
	if eventbus.ReservedName(name) {
		return fmt.Errorf("%w: %q", eventbus.ErrReserved, name)
	}
	return bus.Emit(ctx, eventbus.Event{Name: name, Source: eventbus.SourceBundle, Data: data})
}

// EmitEvent implements bundle.EventHost: a bundle publishes an event in
// its own namespace (not document., security., custom. …).
func (h *Host) EmitEvent(ctx context.Context, name string, data map[string]any) error {
	if h.bus == nil {
		return nil
	}
	return emitBundleEvent(ctx, h.bus, name, data)
}
