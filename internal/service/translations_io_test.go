package service_test

// Translation export/import round-trips: CSV (all languages) and
// XLIFF (one language) — parse + validation, DB-backed import.

import (
	"context"
	"strings"
	"testing"

	"github.com/tonkago/tonkago/internal/core"
	"github.com/tonkago/tonkago/internal/service"
	"github.com/tonkago/tonkago/internal/store"
	"github.com/tonkago/tonkago/internal/store/dbtest"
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
	if !strings.HasPrefix(text, "\xEF\xBB\xBFkey;") {
		t.Fatalf("missing BOM/header: %q", text[:40])
	}
	if !strings.Contains(text, "footer.imprint;Impressum;Imprint") && !strings.Contains(text, "footer.imprint;Impressum;") {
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
		{Key: "ungültig", Language: "de", Text: "x"},  // invalid key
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
