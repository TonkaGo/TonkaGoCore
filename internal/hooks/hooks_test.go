package hooks_test

import (
	"context"
	"errors"
	"slices"
	"testing"

	"github.com/TonkaGo/TonkaGoCore/internal/hooks"
)

func TestRunBeforeRunsInRegistrationOrderAndAborts(t *testing.T) {
	registry := hooks.NewRegistry()
	var calls []string
	firstErr := errors.New("veto")
	if err := registry.RegisterBefore(hooks.Registration{Name: "one", Hook: func(ctx context.Context, event hooks.Event) error {
		calls = append(calls, "one")
		return nil
	}}); err != nil {
		t.Fatalf("register one: %v", err)
	}
	if err := registry.RegisterBefore(hooks.Registration{Name: "two", Hook: func(ctx context.Context, event hooks.Event) error {
		calls = append(calls, "two")
		return firstErr
	}}); err != nil {
		t.Fatalf("register two: %v", err)
	}
	if err := registry.RegisterBefore(hooks.Registration{Name: "three", Hook: func(ctx context.Context, event hooks.Event) error {
		calls = append(calls, "three")
		return nil
	}}); err != nil {
		t.Fatalf("register three: %v", err)
	}

	err := registry.RunBefore(t.Context(), hooks.Event{Kind: hooks.KindDocument, Action: hooks.ActionPublish, ID: 7})
	if !errors.Is(err, firstErr) {
		t.Fatalf("RunBefore: %v, want %v", err, firstErr)
	}
	if !slices.Equal(calls, []string{"one", "two"}) {
		t.Fatalf("calls %v, want stop after the veto", calls)
	}
}

func TestRunAfterIsolatesErrorsAndKeepsOrder(t *testing.T) {
	registry := hooks.NewRegistry()
	var calls []string
	if err := registry.RegisterAfter(hooks.Registration{Name: "one", Hook: func(ctx context.Context, event hooks.Event) error {
		calls = append(calls, "one")
		return errors.New("must not abort anything")
	}}); err != nil {
		t.Fatalf("register one: %v", err)
	}
	if err := registry.RegisterAfter(hooks.Registration{Name: "two", Hook: func(ctx context.Context, event hooks.Event) error {
		calls = append(calls, "two")
		return nil
	}}); err != nil {
		t.Fatalf("register two: %v", err)
	}

	registry.RunAfter(t.Context(), hooks.Event{Kind: hooks.KindObject, Action: hooks.ActionSave, ID: 3, Path: "/x"})
	if !slices.Equal(calls, []string{"one", "two"}) {
		t.Fatalf("calls %v, want every after hook to run", calls)
	}
}

func TestRegisterRefusesDuplicatesAndEmptyNames(t *testing.T) {
	registry := hooks.NewRegistry()
	if err := registry.RegisterBefore(hooks.Registration{Name: "guard", Hook: func(ctx context.Context, event hooks.Event) error { return nil }}); err != nil {
		t.Fatalf("register: %v", err)
	}
	if err := registry.RegisterBefore(hooks.Registration{Name: "guard", Hook: func(ctx context.Context, event hooks.Event) error { return nil }}); err == nil {
		t.Fatal("duplicate before hook accepted")
	}
	if err := registry.RegisterAfter(hooks.Registration{Name: "guard", Hook: func(ctx context.Context, event hooks.Event) error { return nil }}); err != nil {
		t.Fatalf("same name in after list should be allowed: %v", err)
	}
	if err := registry.RegisterAfter(hooks.Registration{Hook: func(ctx context.Context, event hooks.Event) error { return nil }}); err == nil {
		t.Fatal("empty name accepted")
	}
	if err := registry.RegisterBefore(hooks.Registration{Name: "nil", Hook: nil}); err == nil {
		t.Fatal("nil hook accepted")
	}
}

func TestRegistryReportsRunOrder(t *testing.T) {
	registry := hooks.NewRegistry()
	if err := registry.RegisterBefore(hooks.Registration{Name: "b1", Hook: func(ctx context.Context, event hooks.Event) error { return nil }}); err != nil {
		t.Fatalf("register b1: %v", err)
	}
	if err := registry.RegisterAfter(hooks.Registration{Name: "a1", Hook: func(ctx context.Context, event hooks.Event) error { return nil }}); err != nil {
		t.Fatalf("register a1: %v", err)
	}
	if !slices.Equal(registry.Before(), []string{"b1"}) || !slices.Equal(registry.After(), []string{"a1"}) {
		t.Fatalf("order report wrong: %v / %v", registry.Before(), registry.After())
	}
}
