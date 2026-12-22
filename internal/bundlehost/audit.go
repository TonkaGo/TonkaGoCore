package bundlehost

import (
	"context"
	"errors"

	"github.com/TonkaGo/TonkaGoCore/bundle"
	"github.com/TonkaGo/TonkaGoCore/internal/core"
	"github.com/TonkaGo/TonkaGoCore/internal/eventbus"
	"github.com/TonkaGo/TonkaGoCore/internal/jobs"
)

type bundleWriteKey struct{}
type bundleWrite struct {
	key, operation string
	userID         int64
}

// Only host-controlled metadata crosses the service boundary. Never put
// input values, free-form system reasons or error text in audit data.
func (h *Host) writeContext(ctx context.Context, access bundle.Access, operation string) context.Context {
	return context.WithValue(ctx, bundleWriteKey{}, bundleWrite{h.key, operation, access.UserID()})
}

func (h *Host) deniedWrite(ctx context.Context, err *error) {
	if !errors.Is(*err, core.ErrForbidden) && !errors.Is(*err, bundle.ErrNoAccess) {
		return
	}
	h.securityWrite(ctx, "security.bundle_denied", nil)
}

// Operations with no lifecycle event (theme files and private drafts)
// use the existing administrator-only event stream.
func (h *Host) securityWrite(ctx context.Context, name string, data map[string]any) {
	if h.bus == nil {
		return
	}
	meta := ctx.Value(bundleWriteKey{}).(bundleWrite)
	if data == nil {
		data = map[string]any{}
	}
	data["bundle"] = meta.key
	data["operation"] = meta.operation
	if job := jobs.CronName(ctx); job != "" {
		data["job"] = job
	}
	_ = h.bus.Emit(ctx, eventbus.Event{Name: name, Source: eventbus.SourceBundle, UserID: meta.userID, Data: data})
}
