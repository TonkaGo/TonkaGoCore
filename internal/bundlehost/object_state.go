package bundlehost

import (
	"context"
	"errors"

	"github.com/TonkaGo/TonkaGoCore/bundle"
	"github.com/TonkaGo/TonkaGoCore/internal/core"
)

var _ bundle.ObjectStateHost = (*Host)(nil)

// ObjectState implements bundle.ObjectStateHost.
func (h *Host) ObjectState(ctx context.Context, access bundle.Access, id int64) (*bundle.ObjectState, error) {
	if !access.Valid() {
		return nil, bundle.ErrNoAccess
	}
	coreAccess := h.toCoreAccess(access)
	object, err := h.objects.Get(ctx, coreAccess, id)
	if errors.Is(err, core.ErrForbidden) || errors.Is(err, core.ErrNotFound) {
		return nil, nil
	}
	if err != nil || object == nil || object.Type != core.ObjectTypeObject || object.ClassID == nil {
		return nil, err
	}
	class, err := h.classes.Get(ctx, *object.ClassID)
	if err != nil || class == nil || !classAllowed(coreAccess, class) {
		return nil, err
	}
	// Every ancestor that passes on values has to be visible too.
	working, err := h.objects.InheritedWorkingState(ctx, coreAccess, id)
	if errors.Is(err, core.ErrForbidden) || errors.Is(err, core.ErrNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	for _, data := range []map[string]any{working.EffectiveData, working.Overrides} {
		if err := h.objects.RedactPasswordFields(ctx, class.Key, data); err != nil {
			return nil, err
		}
	}
	return &bundle.ObjectState{
		Object: bundle.Object{
			ID: object.ID, Key: object.Key, Path: object.Path, ClassKey: class.Key, Published: object.Published, Data: working.EffectiveData,
		},
		Inherits: object.InheritParent, Locked: object.Locked, Own: working.Overrides,
	}, nil
}

// ChildStates implements bundle.ObjectStateHost.
func (h *Host) ChildStates(ctx context.Context, access bundle.Access, id int64) ([]bundle.ObjectState, error) {
	if !access.Valid() {
		return nil, bundle.ErrNoAccess
	}
	children, err := h.objects.ListChildren(ctx, h.toCoreAccess(access), id)
	if err != nil {
		return nil, err
	}
	var states []bundle.ObjectState
	for _, child := range children {
		state, err := h.ObjectState(ctx, access, child.ID)
		if err != nil {
			return nil, err
		}
		if state != nil {
			states = append(states, *state)
		}
	}
	return states, nil
}
