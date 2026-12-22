package bundlehost

import (
	"context"
	"errors"
	"github.com/TonkaGo/TonkaGoCore/internal/bundleaccess"
	"github.com/TonkaGo/TonkaGoCore/internal/hooks"
	"testing"
)

func TestActionScopeAndVeto(t *testing.T) {
	reg := hooks.NewRegistry()
	veto := errors.New("veto")
	if err := reg.RegisterBefore(hooks.Registration{Name: "policy", Hook: func(_ context.Context, e hooks.Event) error {
		if e.Kind == "ai" && e.Action == "request" {
			return veto
		}
		return nil
	}}); err != nil {
		t.Fatal(err)
	}
	host := (&Host{}).ForBundle("ai")
	host.SetActionHooks(reg)
	a := bundleaccess.System("test")
	if !errors.Is(host.BeforeAction(t.Context(), a, "ai.request", nil), veto) {
		t.Fatal("missing veto")
	}
	if host.BeforeAction(t.Context(), bundleaccess.Access{}, "ai.request", nil) == nil {
		t.Fatal("missing identity")
	}
	for _, n := range []string{"newsletter.sent", "security.login", "aiX.request", "ai.", "ai"} {
		if host.EmitEvent(t.Context(), n, nil) == nil {
			t.Fatalf("accepted %q", n)
		}
	}
	if err := host.EmitAction(t.Context(), a, "ai.request.started", nil); err != nil {
		t.Fatal(err)
	}
}
