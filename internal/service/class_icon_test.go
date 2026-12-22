package service_test

import (
	"errors"
	"testing"

	"github.com/TonkaGo/TonkaGoCore/internal/core"
)

func TestClassSetIconValidatesAndPersists(t *testing.T) {
	f := newFixtures(t)
	ctx := t.Context()
	class := mustClass(t, f, "IconProbe", `{"fields":[{"name":"title","type":"input"}]}`)

	if _, err := f.classes.SetIcon(ctx, noAccess(), class.ID, "image"); !errors.Is(err, core.ErrForbidden) {
		t.Fatalf("set icon without permission = %v, want forbidden", err)
	}
	if _, err := f.classes.SetIcon(ctx, adminAccess(), class.ID, "Bad Icon!"); err == nil {
		t.Fatal("invalid icon name must fail")
	}
	updated, err := f.classes.SetIcon(ctx, adminAccess(), class.ID, "photo_camera")
	if err != nil {
		t.Fatal(err)
	}
	if updated.Icon != "photo_camera" {
		t.Fatalf("icon = %q, want photo_camera", updated.Icon)
	}
	reloaded, err := f.classes.Get(ctx, class.ID)
	if err != nil || reloaded == nil || reloaded.Icon != "photo_camera" {
		t.Fatalf("persisted icon = %+v, %v", reloaded, err)
	}
	cleared, err := f.classes.SetIcon(ctx, adminAccess(), class.ID, "")
	if err != nil {
		t.Fatal(err)
	}
	if cleared.Icon != "" {
		t.Fatalf("cleared icon = %q, want empty", cleared.Icon)
	}
}
