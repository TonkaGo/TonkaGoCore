package service_test

import (
	"testing"

	"github.com/TonkaGo/TonkaGoCore/internal/core"
	"github.com/TonkaGo/TonkaGoCore/internal/service"
	"github.com/TonkaGo/TonkaGoCore/internal/store"
	"github.com/TonkaGo/TonkaGoCore/internal/store/dbtest"
)

func TestInstallBrickTranslationsKeepsExistingEdits(t *testing.T) {
	db := dbtest.New(t)
	settings := service.NewSettingsService(store.NewSettings(db.Queries()))
	brick := core.BrickType{Key: "headline", Label: "Headline"}
	rows, err := service.BrickTranslationRows([]core.BrickType{brick})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := settings.InstallCatalog(db.Ctx, rows, false); err != nil {
		t.Fatal(err)
	}
	if err := settings.UpsertTranslation(db.Ctx, adminAccess(), core.Translation{
		Domain: "studio", Key: "brick.headline.label", Language: "en", Text: "Custom heading",
	}); err != nil {
		t.Fatal(err)
	}
	brick.Label = "New default"
	rows, err = service.BrickTranslationRows([]core.BrickType{brick})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := settings.InstallCatalog(db.Ctx, rows, false); err != nil {
		t.Fatal(err)
	}
	rows, err = settings.TranslationsByLanguage(db.Ctx, "en")
	if err != nil || len(rows) != 1 || rows[0].Text != "Custom heading" {
		t.Fatalf("translations = %+v, %v", rows, err)
	}
}

func TestInstallCatalogKeepsEditsAndOverwrites(t *testing.T) {
	db := dbtest.New(t)
	settings := service.NewSettingsService(store.NewSettings(db.Queries()))
	rows := []core.Translation{
		{Domain: "studio", Key: "common.save", Language: "en", Text: "Save"},
		{Domain: "studio", Key: "common.save", Language: "de", Text: "Speichern"},
		{Domain: "shop", Key: "checkout.title", Language: "en", Text: "Checkout"},
	}
	// The shop row uses "en", which is not a configured site language in
	// a fresh database: catalog rows for missing site languages are
	// skipped instead of failing the startup.
	installed, err := settings.InstallCatalog(db.Ctx, rows, false)
	if err != nil || installed != 2 {
		t.Fatalf("install = %d, %v", installed, err)
	}
	if err := settings.UpsertTranslation(db.Ctx, adminAccess(), core.Translation{
		Domain: "studio", Key: "common.save", Language: "de", Text: "Geändert",
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := settings.InstallCatalog(db.Ctx, rows, false); err != nil {
		t.Fatal(err)
	}
	german, err := settings.TranslationsByLanguage(db.Ctx, "de")
	if err != nil || len(german) != 1 || german[0].Text != "Geändert" {
		t.Fatalf("german rows = %+v, %v", german, err)
	}
	if _, err := settings.InstallCatalog(db.Ctx, rows, true); err != nil {
		t.Fatal(err)
	}
	german, err = settings.TranslationsByLanguage(db.Ctx, "de")
	if err != nil || len(german) != 1 || german[0].Text != "Speichern" {
		t.Fatalf("german rows after overwrite = %+v, %v", german, err)
	}
	english, err := settings.TranslationsByLanguage(db.Ctx, "en")
	if err != nil || len(english) != 1 || english[0].Text != "Save" {
		t.Fatalf("english rows = %+v, %v", english, err)
	}
	// Invalid rows abort the installation.
	if _, err := settings.InstallCatalog(db.Ctx, []core.Translation{
		{Domain: "invalid domain!", Key: "x", Language: "en", Text: "x"},
	}, false); err == nil {
		t.Fatal("invalid domain must fail")
	}
	if _, err := settings.InstallCatalog(db.Ctx, []core.Translation{
		{Domain: "studio", Key: "common.save", Language: "en", Text: "  "},
	}, false); err == nil {
		t.Fatal("empty text must fail")
	}
}

// A page records an unknown text with its key as placeholder. The catalog
// fills it in, a later edit stays.
func TestInstallCatalogFillsRecordedTexts(t *testing.T) {
	db := dbtest.New(t)
	settings := service.NewSettingsService(store.NewSettings(db.Queries()))
	if err := settings.RecordTranslation(db.Ctx, "messages", "Read the docs", "de"); err != nil {
		t.Fatal(err)
	}
	for _, step := range []struct{ edit, want string }{
		{"", "Zur Dokumentation"},
		{"Mehr lesen", "Mehr lesen"},
		{"Read the docs", "Read the docs"},
	} {
		if step.edit != "" {
			edited := core.Translation{Domain: "messages", Key: "Read the docs", Language: "de", Text: step.edit}
			if err := settings.UpsertTranslation(db.Ctx, adminAccess(), edited); err != nil {
				t.Fatal(err)
			}
		}
		row := core.Translation{Domain: "messages", Key: "Read the docs", Language: "de", Text: "Zur Dokumentation"}
		if _, err := settings.InstallCatalog(db.Ctx, []core.Translation{row}, false); err != nil {
			t.Fatal(err)
		}
		rows, err := settings.TranslationsByLanguage(db.Ctx, "de")
		if err != nil || len(rows) != 1 || rows[0].Text != step.want {
			t.Fatalf("after %q: %+v, %v", step.edit, rows, err)
		}
	}
}

func TestInstallCatalogUpdatesUneditedTexts(t *testing.T) {
	db := dbtest.New(t)
	settings := service.NewSettingsService(store.NewSettings(db.Queries()))
	install := func(domain, text string) {
		t.Helper()
		if _, err := settings.InstallCatalog(db.Ctx, []core.Translation{{Domain: domain, Key: "share.valid", Language: "de", Text: text}}, false); err != nil {
			t.Fatal(err)
		}
	}
	text := func() string {
		t.Helper()
		rows, err := settings.TranslationsByLanguage(db.Ctx, "de")
		if err != nil || len(rows) != 1 {
			t.Fatalf("rows = %+v, %v", rows, err)
		}
		return rows[0].Text
	}
	for _, domain := range []string{"studio", "shop"} {
		install(domain, "Gültig")
		install(domain, "Gültig bis")
		if got := text(); got != "Gültig bis" {
			t.Errorf("%s: unedited text = %q", domain, got)
		}
		edited := core.Translation{Domain: domain, Key: "share.valid", Language: "de", Text: "Endet am"}
		if err := settings.UpsertTranslation(db.Ctx, adminAccess(), edited); err != nil {
			t.Fatal(err)
		}
		install(domain, "Gültig bis")
		install(domain, "Läuft ab")
		install(domain, "Läuft bald ab")
		if got := text(); got != "Endet am" {
			t.Errorf("%s: edited text = %q", domain, got)
		}
		// Rows from before the column: unknown, so they are kept.
		table := map[string]string{"studio": "studio_translations", "shop": "translations"}[domain]
		if _, err := db.Pool.Exec(db.Ctx, "UPDATE "+table+" SET delivered = NULL, text = 'Alt'"); err != nil {
			t.Fatal(err)
		}
		install(domain, "Neu")
		install(domain, "Neuer")
		if got := text(); got != "Alt" {
			t.Errorf("%s: old text = %q", domain, got)
		}
		if err := settings.DeleteTranslation(db.Ctx, adminAccess(), "share.valid", domain); err != nil {
			t.Fatal(err)
		}
	}
}
