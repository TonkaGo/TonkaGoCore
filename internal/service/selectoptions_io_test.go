package service_test

import (
	"encoding/json"
	"testing"

	"github.com/TonkaGo/TonkaGoCore/internal/service"
	"github.com/TonkaGo/TonkaGoCore/internal/store"
)

func TestSelectOptionExportImportRoundTrip(t *testing.T) {
	f := newFixtures(t)
	ctx := t.Context()
	lists := service.NewSelectOptionService(store.NewSelectOptions(f.db.Queries()))
	options := json.RawMessage(`[{"value":"a","label":"A"}]`)

	created, err := lists.ImportList(ctx, adminAccess(), "probe", "Probe", "Grp", false, options, "", "", json.RawMessage("{}"))
	if err != nil {
		t.Fatal(err)
	}
	if created.Key != "probe" {
		t.Fatalf("created = %+v", created)
	}
	exported, err := lists.ExportList(ctx, adminAccess(), "probe")
	if err != nil {
		t.Fatal(err)
	}
	if exported.Title != "Probe" || exported.GroupName != "Grp" {
		t.Fatalf("exported = %+v", exported)
	}
	updated, err := lists.ImportList(ctx, adminAccess(), "probe", "Probe Neu", "Grp", true, options, "", "", json.RawMessage("{}"))
	if err != nil {
		t.Fatal(err)
	}
	if updated.Title != "Probe Neu" || !updated.AdminOnly {
		t.Fatalf("updated = %+v", updated)
	}
}
