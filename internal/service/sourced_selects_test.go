package service_test

import (
	"encoding/json"
	"strconv"
	"testing"

	"github.com/TonkaGo/TonkaGoCore/internal/core"
	"github.com/TonkaGo/TonkaGoCore/internal/service"
	"github.com/TonkaGo/TonkaGoCore/internal/store"
)

func TestResolveSourcedSelectsReturnsObjectSummary(t *testing.T) {
	f := newFixtures(t)
	ctx := t.Context()

	mustClass(t, f, "SrcProduct", `{"fields":[{"name":"title","type":"input"}]}`)
	source := mustCreateObject(t, f, "alpha", "SrcProduct", `{"title":"Alpha"}`)
	if _, err := f.objects.Publish(ctx, adminAccess(), f.userID, source.ID, 1); err != nil {
		t.Fatal(err)
	}

	lists := service.NewSelectOptionService(store.NewSelectOptions(f.db.Queries()))
	lists.SetObjectLister(f.objects)
	if _, err := lists.Create(ctx, adminAccess(), "srcprobe", "Src Probe", "", false, json.RawMessage(`[]`), "srcproduct", "title", json.RawMessage(`{}`)); err != nil {
		t.Fatal(err)
	}
	f.objects.SetSelectOptions(lists)
	mustClass(t, f, "Holder", `{"fields":[{"name":"ref","type":"select","options_provider":"srcprobe"}]}`)

	// Validation resolves the sourced list: the object ID (as
	// string) is an accepted value, other strings are not.
	values := lists.ValuesFor(ctx, "srcprobe")
	if len(values) != 1 || values[0] != strconv.FormatInt(source.ID, 10) {
		t.Fatalf("sourced values = %v, want [%d]", values, source.ID)
	}

	data := map[string]any{"ref": strconv.FormatInt(source.ID, 10)}
	resolved := f.objects.ResolveSourcedSelects(ctx, core.ObjectSummary{
		ID: 99, Key: "holder", ClassKey: "holder",
	}, data)
	summary, ok := data["ref"].(*core.ObjectSummary)
	if !ok {
		t.Fatalf("resolved type = %T, want *core.ObjectSummary", data["ref"])
	}
	if summary.ID != source.ID {
		t.Fatalf("resolved id = %d, want %d", summary.ID, source.ID)
	}
	_ = resolved
}
