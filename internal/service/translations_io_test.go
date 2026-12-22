package service_test

// Translation export/import round-trips: CSV (all languages) and
// XLIFF (one language) — parse + validation, DB-backed import.

import (
	"context"
	"slices"
	"strings"
	"testing"

	"github.com/TonkaGo/TonkaGoCore/internal/core"
	"github.com/TonkaGo/TonkaGoCore/internal/service"
	"github.com/TonkaGo/TonkaGoCore/internal/store"
	"github.com/TonkaGo/TonkaGoCore/internal/store/dbtest"
)

func seedTranslations(t *testing.T) *service.SettingsService {
	t.Helper()
	db := dbtest.New(t)
	settings := service.NewSettingsService(store.NewSettings(db.Queries()))
	admin := adminAccess()
	// 'de' is seeded by migration 0007; 'en' must exist for the FK.
	languages := service.NewLanguageService(store.NewLanguages(db.Queries()))
	if _, err := languages.Create(db.Ctx, admin, core.Language{Code: "en", Name: "English", Active: true}); err != nil {
		t.Fatalf("create en: %v", err)
	}
	for _, row := range []core.Translation{
		{Key: "footer.imprint", Language: "de", Text: "Impressum"},
		{Key: "footer.imprint", Language: "en", Text: "Imprint"},
		{Key: "nav.home", Language: "de", Text: "Startseite"},
	} {
		if err := settings.UpsertTranslation(db.Ctx, admin, row); err != nil {
			t.Fatalf("seed %v: %v", row, err)
		}
	}
	return settings
}

func TestExportCSVAndRoundtrip(t *testing.T) {
	settings := seedTranslations(t)
	data, err := settings.ExportCSV(context.Background())
	if err != nil {
		t.Fatalf("export csv: %v", err)
	}
	text := string(data)
	if !strings.HasPrefix(text, "\xEF\xBB\xBFdomain;key;") {
		t.Fatalf("missing BOM/header: %q", text[:40])
	}
	if !strings.Contains(text, "messages;footer.imprint;Impressum;Imprint") && !strings.Contains(text, "messages;footer.imprint;Impressum;") {
		t.Fatalf("csv rows wrong: %s", text)
	}

	// Roundtrip: parse the export and compare.
	rows, err := service.ParseTranslationCSV(data)
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	if len(rows) != 3 {
		t.Fatalf("rows = %+v", rows)
	}

	// A text that a spreadsheet would run is protected and comes back.
	formula := core.Translation{Key: "footer.note", Language: "de", Text: "=1+1;=2"}
	if err := settings.UpsertTranslation(t.Context(), core.UserAccess{IsAdmin: true}, formula); err != nil {
		t.Fatal(err)
	}
	if data, err = settings.ExportCSV(t.Context()); err != nil || !strings.Contains(string(data), `"'=1+1;'=2"`) {
		t.Fatalf("protected export = %s, %v", data, err)
	}
	if rows, err = service.ParseTranslationCSV(data); err != nil || !slices.ContainsFunc(rows, func(row core.Translation) bool { return row.Text == formula.Text }) {
		t.Fatalf("protected round trip = %+v, %v", rows, err)
	}
}

func TestExportXLIFFAndRoundtrip(t *testing.T) {
	settings := seedTranslations(t)
	data, err := settings.ExportXLIFF(context.Background(), "en")
	if err != nil {
		t.Fatalf("export xliff: %v", err)
	}
	text := string(data)
	if !strings.Contains(text, `xmlns="urn:oasis:names:tc:xliff:document:1.2"`) ||
		!strings.Contains(text, `target-language="en"`) ||
		!strings.Contains(text, `resname="footer.imprint"`) {
		t.Fatalf("xliff structure wrong: %s", text)
	}

	rows, err := service.ParseTranslationXLIFF(data)
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	// nav.home has no English text: the language export carries exactly
	// one unit.
	if len(rows) != 1 {
		t.Fatalf("rows = %+v", rows)
	}
	for _, row := range rows {
		if row.Language != "en" {
			t.Fatalf("language = %q", row.Language)
		}
	}
}

func TestImportValidatesAndSkipsBadRows(t *testing.T) {
	settings := seedTranslations(t)
	admin := adminAccess()
	rows := []core.Translation{
		{Key: "footer.imprint", Language: "de", Text: "Impressum (neu)"},
		{Key: " ", Language: "de", Text: "x"},         // invalid key
		{Key: "nav.new", Language: "nope", Text: "x"}, // unknown language
		{Key: "nav.empty", Language: "de", Text: ""},  // empty text
		{Key: "nav.neu", Language: "de", Text: "Neu"}, // valid new key
	}
	imported, skipped, err := settings.ImportTranslations(context.Background(), admin, rows)
	if err != nil {
		t.Fatalf("import: %v", err)
	}
	if imported != 2 || skipped != 3 {
		t.Fatalf("imported=%d skipped=%d", imported, skipped)
	}
	rowsOut, _ := settings.TranslationsByLanguage(context.Background(), "de")
	found := map[string]string{}
	for _, row := range rowsOut {
		found[row.Key] = row.Text
	}
	if found["footer.imprint"] != "Impressum (neu)" || found["nav.neu"] != "Neu" {
		t.Fatalf("upserts missing: %v", found)
	}
}

func TestDetectFormat(t *testing.T) {
	if got := service.DetectTranslationFormat([]byte("<xliff version=\"1.2\"")); got != "xliff" {
		t.Fatalf("xliff detect = %q", got)
	}
	if got := service.DetectTranslationFormat([]byte("\xEF\xBB\xBFkey;de\n")); got != "csv" {
		t.Fatalf("csv detect = %q", got)
	}
}

func TestTranslationDomainsDoNotOverwrite(t *testing.T) {
	settings := seedTranslations(t)
	ctx := context.Background()
	admin := adminAccess()
	for _, row := range []core.Translation{
		{Domain: "studio", Key: "Keine Bilder gewählt.", Language: "de", Text: "Studio"},
		{Domain: "shop", Key: "Keine Bilder gewählt.", Language: "de", Text: "Shop"},
	} {
		if err := settings.UpsertTranslation(ctx, admin, row); err != nil {
			t.Fatal(err)
		}
	}
	if err := settings.RecordTranslation(ctx, "shop", "Keine Bilder gewählt.", "de"); err != nil {
		t.Fatal(err)
	}
	data, err := settings.ExportCSV(ctx, "shop")
	if err != nil || !strings.Contains(string(data), "Shop") || strings.Contains(string(data), "Studio") {
		t.Fatalf("shop CSV = %q, %v", data, err)
	}
	csvRows, err := service.ParseTranslationCSV(data)
	if err != nil || len(csvRows) != 1 || csvRows[0].Domain != "shop" {
		t.Fatalf("shop CSV roundtrip = %+v, %v", csvRows, err)
	}
	xliff, err := settings.ExportXLIFF(ctx, "de", "studio")
	if err != nil || !strings.Contains(string(xliff), "Studio") || strings.Contains(string(xliff), "Shop") {
		t.Fatalf("studio XLIFF = %q, %v", xliff, err)
	}
	xliffRows, err := service.ParseTranslationXLIFF(xliff)
	if err != nil || len(xliffRows) != 1 || xliffRows[0].Domain != "studio" {
		t.Fatalf("studio XLIFF roundtrip = %+v, %v", xliffRows, err)
	}
	if err := settings.DeleteTranslation(ctx, admin, "Keine Bilder gewählt.", "studio"); err != nil {
		t.Fatal(err)
	}
	data, err = settings.ExportCSV(ctx, "shop")
	if err != nil || !strings.Contains(string(data), "Shop") {
		t.Fatalf("shop after studio delete = %q, %v", data, err)
	}
}

func TestStudioLanguagesAreIndependentOfSiteLanguages(t *testing.T) {
	db := dbtest.New(t)
	settings := service.NewSettingsService(store.NewSettings(db.Queries()))
	admin := adminAccess()
	ctx := db.Ctx

	for _, row := range []core.Translation{
		{Domain: "studio", Key: "example", Language: "fr", Text: "Exemple"},
		{Domain: "studio", Key: "example", Language: "de", Text: "Beispiel"},
		{Domain: "messages", Key: "example", Language: "de", Text: "Seite"},
	} {
		if err := settings.UpsertTranslation(ctx, admin, row); err != nil {
			t.Fatalf("upsert %v: %v", row, err)
		}
	}
	if err := settings.UpsertTranslation(ctx, admin, core.Translation{Domain: "messages", Key: "example", Language: "fr", Text: "Site"}); err == nil {
		t.Fatal("site language must exist independently")
	}
	if err := settings.RecordTranslation(ctx, "studio", "example", "fr"); err != nil {
		t.Fatal(err)
	}
	rows, err := settings.TranslationsByLanguage(ctx, "fr")
	if err != nil || len(rows) != 1 || rows[0].Text != "Exemple" {
		t.Fatalf("studio rows = %+v, %v", rows, err)
	}
	if err := settings.DeleteTranslation(ctx, admin, "example", "studio"); err != nil {
		t.Fatal(err)
	}
	rows, err = settings.TranslationsByLanguage(ctx, "de")
	if err != nil || len(rows) != 1 || rows[0].Domain != "messages" || rows[0].Text != "Seite" {
		t.Fatalf("site rows = %+v, %v", rows, err)
	}
}
