package bundlehost

import (
	"context"
	"fmt"
	"github.com/TonkaGo/TonkaGoCore/bundle"
	"github.com/TonkaGo/TonkaGoCore/internal/bundleaccess"
	"maps"
	"strings"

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

// EmitEvent implements bundle.EventHost: a bundle publishes an event in
// its own namespace (not document., security., custom. …).
func (h *Host) EmitEvent(ctx context.Context, name string, data map[string]any) error {
	access, _ := bundleaccess.FromRequest(ctx)
	return h.emit(ctx, access, name, data)
}

// SetActionHooks connects custom actions to the existing lifecycle registry.
func (h *Host) SetActionHooks(registry *hooks.Registry) { h.registry = registry }

func (h *Host) action(name string) (string, error) {
	if !eventbus.ValidName(name) {
		return "", eventbus.ErrInvalidName
	}
	action, ok := strings.CutPrefix(name, h.key+".")
	if !ok || h.key == "" || eventbus.ReservedName(name) {
		return "", eventbus.ErrReserved
	}
	return action, nil
}

type actionDepth struct{}

// BeforeAction runs synchronous veto hooks. Authorization remains with the caller.
func (h *Host) BeforeAction(ctx context.Context, a bundle.Access, name string, data map[string]any) error {
	action, err := h.action(name)
	if err != nil {
		return err
	}
	if !a.Valid() {
		return bundle.ErrNoAccess
	}
	if h.registry == nil {
		return nil
	}
	depth, _ := ctx.Value(actionDepth{}).(int)
	if depth >= eventbus.MaxDepth {
		return fmt.Errorf("nested hook limit reached")
	}
	return h.registry.RunBefore(context.WithValue(ctx, actionDepth{}, depth+1), hooks.Event{
		Kind: h.key, Action: action, UserID: a.UserID(), Data: maps.Clone(data)})
}

// EmitAction records only the opaque caller identity.
func (h *Host) EmitAction(ctx context.Context, a bundle.Access, name string, data map[string]any) error {
	if !a.Valid() {
		return bundle.ErrNoAccess
	}
	return h.emit(ctx, a, name, data)
}
func (h *Host) emit(ctx context.Context, a bundle.Access, name string, data map[string]any) error {
	if _, err := h.action(name); err != nil {
		return err
	}
	if h.bus == nil {
		return nil
	}
	payload := make(map[string]any, len(data)+1)
	maps.Copy(payload, data)
	payload["bundle"] = h.key
	var id int64
	if a.Valid() {
		id = a.UserID()
	}
	return h.bus.Emit(ctx, eventbus.Event{Name: name, Source: eventbus.SourceBundle, UserID: id, Data: payload})
}
