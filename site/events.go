package site

import (
	"context"
)

// EventEmitter writes an event to the host's event bus (set by the
// host on the request context). internal marks host events (form.*,
// newsletter.*); otherwise the name is put under custom.*.
type EventEmitter func(ctx context.Context, name string, internal bool, data map[string]any) error

type emitterKey struct{}

// WithEventEmitter attaches the event bus emitter to a request context
// (host only).
func WithEventEmitter(ctx context.Context, emit EventEmitter) context.Context {
	return context.WithValue(ctx, emitterKey{}, emit)
}

func emitterFrom(ctx context.Context) EventEmitter {
	emit, _ := ctx.Value(emitterKey{}).(EventEmitter)
	return emit
}

// Emit publishes a custom event "custom.<name>" on the event bus:
// automations (trigger "Ereignis") and subscribers receive it. name is
// lower case with dots ("order.paid"); data must be JSON (≤16 KB).
// Previews emit nothing; without a bus Emit is a no-op. Visitor-driven
// events are rate limited per name.
//
//	func (Shop) Checkout(c *site.Context) error {
//		_ = c.Emit("order.paid", map[string]any{"order": id})
//		return c.Render()
//	}
func (c *Context) Emit(name string, data map[string]any) error {
	if c.Preview {
		return nil
	}
	return emitEvent(c.Context, name, false, data)
}

// Emit publishes a custom event from a form action (see Context.Emit).
func (c *FormContext) Emit(name string, data map[string]any) error {
	return emitEvent(c.Context, name, false, data)
}

// EmitHostEvent publishes a host event (form.*, newsletter.*) from the
// site package and the host router.
func EmitHostEvent(ctx context.Context, name string, data map[string]any) {
	_ = emitEvent(ctx, name, true, data)
}

func emitEvent(ctx context.Context, name string, internal bool, data map[string]any) error {
	if ctx == nil {
		return nil
	}
	emit := emitterFrom(ctx)
	if emit == nil {
		return nil
	}
	return emit(ctx, name, internal, data)
}
