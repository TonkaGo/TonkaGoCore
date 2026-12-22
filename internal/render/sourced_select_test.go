package render

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/TonkaGo/TonkaGoCore/internal/core"
)

func TestEntryOfResolvesSourcedSelectToObject(t *testing.T) {
	resolver := func(_ context.Context, _ core.ObjectSummary, data map[string]any) map[string]any {
		data["ref"] = &core.ObjectSummary{ID: 42, Key: "alpha", Data: json.RawMessage(`{"title":"Alpha"}`)}
		return data
	}
	summary := core.ObjectSummary{
		ID: 7, Key: "holder", ClassKey: "Holder",
		Data: json.RawMessage(`{"ref":"42"}`),
	}
	entry := entryOf(context.Background(), summary, nil, resolver, 0)
	resolved, ok := entry.Data["ref"].(*ObjectEntry)
	if !ok {
		t.Fatalf("sourced field type = %T, want *ObjectEntry", entry.Data["ref"])
	}
	if resolved.ID != 42 || resolved.Key != "alpha" {
		t.Fatalf("resolved entry = %+v", resolved)
	}

	// Depth guard: nested entries do not resolve again.
	calls := 0
	counting := func(_ context.Context, _ core.ObjectSummary, data map[string]any) map[string]any {
		calls++
		data["ref"] = &core.ObjectSummary{ID: 43, Key: "beta", Data: json.RawMessage(`{"ref":"42"}`)}
		return data
	}
	entry = entryOf(context.Background(), summary, nil, counting, 0)
	if calls != 1 {
		t.Fatalf("resolver calls = %d, want exactly 1 (no recursion)", calls)
	}
	nested, ok := entry.Data["ref"].(*ObjectEntry)
	if !ok {
		t.Fatalf("nested type = %T", entry.Data["ref"])
	}
	if nested.Data["ref"] != "42" {
		t.Fatalf("nested sourced value must stay raw, got %#v", nested.Data["ref"])
	}
}
