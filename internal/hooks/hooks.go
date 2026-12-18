// Package hooks runs ordered lifecycle hooks around element mutations
// (ARCHITECTURE.md §Erweiterbarkeit). Before hooks are synchronous and
// abort the mutation with the first error; After hooks are best-effort
// and only log failures. This replaces exception-based event
// listeners with a plain error return.
package hooks

import (
	"context"
	"fmt"
	"log/slog"
	"sync"
)

// Kind names the element type a hook event refers to (same values as
// the studio event hub).
const (
	KindDocument = "document"
	KindObject   = "object"
	KindAsset    = "asset"
)

// Action names the mutation the hook runs around. Restoring a version
// is reported as a save; creating through a recycle-bin restore as a
// create.
const (
	ActionCreate    = "create"
	ActionSave      = "save"
	ActionPublish   = "publish"
	ActionUnpublish = "unpublish"
	ActionDelete    = "delete"
	ActionMove      = "move"
	ActionRename    = "rename"
)

// Event describes one element mutation for the hooks.
type Event struct {
	Kind   string
	Action string
	ID     int64
	Path   string
	UserID int64 // 0 = system identity
	// Data carries details of the mutation (JSON values): old_path on
	// move/rename, changed field or editable names on save. It is
	// written to the event log with the after-event.
	Data map[string]any
}

// Func is one lifecycle hook. A before hook vetoes the mutation by
// returning an error; an after hook observes the completed mutation.
type Func func(ctx context.Context, event Event) error

// Registration is a named hook; names must be unique per registry.
type Registration struct {
	Name string
	Hook Func
}

// Registry holds the registered hooks. Hooks run in registration
// order, before hooks before after hooks; the order is deterministic.
type Registry struct {
	mu     sync.RWMutex
	before []Registration
	after  []Registration
}

// NewRegistry creates an empty hook registry.
func NewRegistry() *Registry {
	return &Registry{}
}

// RegisterBefore adds a veto hook (synchronous, first error aborts the
// mutation). Duplicate names are refused.
func (r *Registry) RegisterBefore(registration Registration) error {
	return r.register(&r.before, registration)
}

// RegisterAfter adds an observation hook (best-effort, failures are
// logged). Duplicate names are refused.
func (r *Registry) RegisterAfter(registration Registration) error {
	return r.register(&r.after, registration)
}

func (r *Registry) register(target *[]Registration, registration Registration) error {
	if registration.Name == "" {
		return fmt.Errorf("hook registration needs a name")
	}
	if registration.Hook == nil {
		return fmt.Errorf("hook %s needs a function", registration.Name)
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, existing := range *target {
		if existing.Name == registration.Name {
			return fmt.Errorf("hook %s already registered", registration.Name)
		}
	}
	*target = append(*target, registration)
	return nil
}

// RunBefore runs all before hooks in registration order and aborts with
// the first error (wrapped with the hook name).
func (r *Registry) RunBefore(ctx context.Context, event Event) error {
	r.mu.RLock()
	hooksList := make([]Registration, len(r.before))
	copy(hooksList, r.before)
	r.mu.RUnlock()
	for _, registration := range hooksList {
		if err := registration.Hook(ctx, event); err != nil {
			return fmt.Errorf("before hook %s: %w", registration.Name, err)
		}
	}
	return nil
}

// RunAfter runs all after hooks in registration order; failures are
// logged and never affect the completed mutation.
func (r *Registry) RunAfter(ctx context.Context, event Event) {
	r.mu.RLock()
	hooksList := make([]Registration, len(r.after))
	copy(hooksList, r.after)
	r.mu.RUnlock()
	for _, registration := range hooksList {
		if err := registration.Hook(ctx, event); err != nil {
			slog.WarnContext(ctx, "after hook failed", "hook", registration.Name,
				"kind", event.Kind, "action", event.Action, "id", event.ID, "error", err)
		}
	}
}

// Before and After report the registered hook names in run order.
func (r *Registry) Before() []string { return r.names(&r.before) }
func (r *Registry) After() []string  { return r.names(&r.after) }

func (r *Registry) names(target *[]Registration) []string {
	r.mu.RLock()
	defer r.mu.RUnlock()
	names := make([]string, 0, len(*target))
	for _, registration := range *target {
		names = append(names, registration.Name)
	}
	return names
}
