package eventbus

import (
	"context"
	"errors"
	"strings"
	"testing"
)

func TestMatchPattern(t *testing.T) {
	cases := []struct {
		pattern, name string
		want          bool
	}{
		{"*", "document.save", true},
		{"document.*", "document.save", true},
		{"document.*", "documents.save", false},
		{"form.submitted, custom.*", "custom.order.paid", true},
		{"form.submitted", "form.submitted", true},
		{"form.submitted", "form.submitted.extra", false},
		{"", "document.save", false},
	}
	for _, c := range cases {
		if got := MatchPattern(c.pattern, c.name); got != c.want {
			t.Errorf("MatchPattern(%q, %q) = %v", c.pattern, c.name, got)
		}
	}
	plain := Subscription{Pattern: "*"}
	if plain.Matches("security.login_failed") {
		t.Fatal("security event reached a subscription without Security")
	}
	if !(Subscription{Pattern: "security.*", Security: true}).Matches("security.login_failed") {
		t.Fatal("security subscription missed the event")
	}
}

func TestNames(t *testing.T) {
	for _, name := range []string{"document.save", "custom.order.paid", "ai.flow.finished", "page.not_found"} {
		if !ValidName(name) {
			t.Errorf("%s rejected", name)
		}
	}
	for _, name := range []string{"", "document", "Document.save", "custom..x", "a.b.c.d.e.f.g", "x.y z", strings.Repeat("a", 60) + "." + strings.Repeat("b", 61)} {
		if ValidName(name) {
			t.Errorf("%q accepted", name)
		}
	}
	if !ReservedName("security.login") || !ReservedName("custom.x") || ReservedName("ai.flow") {
		t.Fatal("reserved namespaces wrong")
	}
}

func TestLimiterAndPayload(t *testing.T) {
	l := newLimiter(3, 0)
	for i := 0; i < 3; i++ {
		if !l.allow("page.not_found") {
			t.Fatalf("call %d limited", i)
		}
	}
	if l.allow("page.not_found") {
		t.Fatal("burst not enforced")
	}
	if !l.allow("search.no_results") {
		t.Fatal("limit is not per name")
	}
	raw, err := encodeData(map[string]any{"text": strings.Repeat("x", maxDataBytes)})
	if err != nil || !strings.Contains(string(raw), `"truncated":true`) {
		t.Fatalf("oversized payload kept: %.60s %v", raw, err)
	}
	if _, err := encodeData(map[string]any{"bad": func() {}}); err == nil {
		t.Fatal("non-JSON payload accepted")
	}
	if got := clip("ääää", 3); got != "ä" {
		t.Fatalf("clip cut a rune: %q", got)
	}
}

func TestEmitWithoutPoolAndDepth(t *testing.T) {
	bus := New(nil)
	if err := bus.Emit(context.Background(), Event{Name: "Bad"}); !errors.Is(err, ErrInvalidName) {
		t.Fatalf("invalid name: %v", err)
	}
	ctx := WithOrigin(context.Background(), "ai.flow:3", MaxDepth+1)
	if err := bus.Emit(ctx, Event{Name: "document.save"}); err != nil {
		t.Fatalf("deep event: %v", err)
	}
	if name, depth := OriginFrom(ctx); name != "ai.flow:3" || depth != MaxDepth+1 {
		t.Fatalf("origin: %s %d", name, depth)
	}
	if err := bus.Subscribe(Subscription{Name: "core.search", Pattern: "document.*", Handle: func(context.Context, Event) error { return nil }}); err != nil {
		t.Fatal(err)
	}
	if bus.Subscribe(Subscription{Name: "core.search", Pattern: "*", Handle: func(context.Context, Event) error { return nil }}) == nil {
		t.Fatal("duplicate subscription accepted")
	}
}
