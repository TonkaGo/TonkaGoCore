package service_test

import (
	"errors"
	"testing"

	"github.com/TonkaGo/TonkaGoCore/internal/core"
	"github.com/TonkaGo/TonkaGoCore/internal/service"
	"github.com/TonkaGo/TonkaGoCore/internal/store"
)

func TestLanguageExportImportRoundTrip(t *testing.T) {
	f := newFixtures(t)
	ctx := t.Context()
	languages := service.NewLanguageService(store.NewLanguages(f.db.Queries()))

	if _, err := languages.ImportLanguage(ctx, noAccess(), core.Language{Code: "xx", Name: "Probe", Active: true}); !errors.Is(err, core.ErrForbidden) {
		t.Fatalf("import without permission = %v, want forbidden", err)
	}
	created, err := languages.ImportLanguage(ctx, adminAccess(), core.Language{Code: "xx", Name: "Probe", Active: true})
	if err != nil {
		t.Fatal(err)
	}
	if created.Code != "xx" || created.Name != "Probe" {
		t.Fatalf("created = %+v", created)
	}
	exported, err := languages.ExportLanguage(ctx, "xx")
	if err != nil {
		t.Fatal(err)
	}
	if exported.Name != "Probe" {
		t.Fatalf("exported = %+v", exported)
	}
	updated, err := languages.ImportLanguage(ctx, adminAccess(), core.Language{Code: "xx", Name: "Probe Neu", Active: true})
	if err != nil {
		t.Fatal(err)
	}
	if updated.Name != "Probe Neu" {
		t.Fatalf("updated name = %q, want Probe Neu", updated.Name)
	}
	if _, err := languages.ExportLanguage(ctx, "zz"); !errors.Is(err, core.ErrNotFound) {
		t.Fatalf("export missing = %v, want not found", err)
	}
}
