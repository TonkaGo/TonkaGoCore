package core

import "errors"

// Sentinel errors returned by services and mapped onto HTTP statuses
// (ARCHITECTURE.md §14).
var (
	ErrNotFound  = errors.New("not found")
	ErrForbidden = errors.New("forbidden")
	ErrConflict  = errors.New("conflict")
	ErrInvalid   = errors.New("invalid")
	// ErrHookVeto marks a lifecycle hook rejection (Before hooks);
	// hosts map it to a conflict response. The root package re-exports
	// it for bundles.
	ErrHookVeto = errors.New("hook veto")
)

// HookVetoError is the typed rejection of a before hook: hosts answer
// with a conflict response carrying Message. The root package re-exports
// the type for bundles.
type HookVetoError struct {
	Message string
}

func (e *HookVetoError) Error() string { return "hook veto: " + e.Message }

func (e *HookVetoError) Unwrap() error { return ErrHookVeto }
