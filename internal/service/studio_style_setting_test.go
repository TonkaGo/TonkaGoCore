package service

import (
	"context"
	"encoding/json"
	"errors"
	"testing"

	"github.com/TonkaGo/TonkaGoCore/internal/core"
)

type styleSettings struct {
	SettingsStore
	value json.RawMessage
}

func (s *styleSettings) List(context.Context) ([]core.Setting, error) {
	return []core.Setting{{Key: settingStudioStyle, Value: s.value}}, nil
}

func (s *styleSettings) Upsert(_ context.Context, _ string, value json.RawMessage) error {
	s.value = value
	return nil
}

func TestDefaultStudioStyle(t *testing.T) {
	ctx, admin := t.Context(), core.UserAccess{IsAdmin: true}
	file := StudioStyles{Default: "slate", Styles: []StudioStyle{{Key: "acme", Name: "Acme", Accent: "#0a7d5a"}}}
	settings := NewSettingsService(&styleSettings{value: json.RawMessage(`null`)})
	settings.UseStudioStyles(file)
	state := &AppState{Settings: settings, Config: Config{StudioStyles: file}}
	want := func(key string) {
		t.Helper()
		if got := state.StudioStyles(ctx).Default; got != key {
			t.Fatalf("default style %q, want %q", got, key)
		}
	}
	want("slate")
	for _, key := range []string{"acme", "berry"} {
		if err := settings.UpdateSetting(ctx, admin, settingStudioStyle, key); err != nil {
			t.Fatal(err)
		}
		want(key)
	}
	for _, value := range []any{"missing", "red;}", 3, nil} {
		if err := settings.UpdateSetting(ctx, admin, settingStudioStyle, value); err == nil {
			t.Errorf("accepted %v", value)
		}
	}
	if err := settings.UpdateSetting(ctx, core.UserAccess{}, settingStudioStyle, "acme"); !errors.Is(err, core.ErrForbidden) {
		t.Fatalf("a user without the permission changed the style: %v", err)
	}
	want("berry")
	if err := settings.UpdateSetting(ctx, admin, settingStudioStyle, ""); err != nil {
		t.Fatal(err)
	}
	want("slate")
	state.Config.StudioStyles.Default, state.Config.StudioStyles.Fixed = "forest", true
	_ = settings.UpdateSetting(ctx, admin, settingStudioStyle, "acme")
	want("forest")
}
