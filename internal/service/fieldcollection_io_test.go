package service_test

import (
	"errors"
	"testing"

	"github.com/TonkaGo/TonkaGoCore/internal/core"
	"github.com/TonkaGo/TonkaGoCore/internal/service"
	"github.com/TonkaGo/TonkaGoCore/internal/store"
)

func TestFieldCollectionExportImportRoundTrip(t *testing.T) {
	f := newFixtures(t)
	ctx := t.Context()
	collections := service.NewFieldCollectionService(store.NewFieldCollections(f.db.Queries()))
	fields := []byte(`{"fields":[{"name":"probe","type":"input"}]}`)

	created, err := collections.Create(ctx, adminAccess(), "probe", "Probe", "", "", fields)
	if err != nil {
		t.Fatal(err)
	}
	exported, err := collections.Export(ctx, adminAccess(), created.Key)
	if err != nil {
		t.Fatal(err)
	}
	if exported.Key != "probe" || exported.Title != "Probe" {
		t.Fatalf("exported = %+v", exported)
	}
	if _, err := collections.Export(ctx, noAccess(), "probe"); !errors.Is(err, core.ErrForbidden) {
		t.Fatalf("export without permission = %v, want forbidden", err)
	}

	imported, err := collections.ImportCollection(ctx, adminAccess(), "probe2", "Probe Zwei", "", "", exported.Fields)
	if err != nil {
		t.Fatal(err)
	}
	if imported.Key != "probe2" || imported.Title != "Probe Zwei" {
		t.Fatalf("imported = %+v", imported)
	}
	updated, err := collections.ImportCollection(ctx, adminAccess(), "probe2", "Probe Zwei Neu", "", "", exported.Fields)
	if err != nil {
		t.Fatal(err)
	}
	if updated.Title != "Probe Zwei Neu" {
		t.Fatalf("updated title = %q, want Probe Zwei Neu", updated.Title)
	}
}
