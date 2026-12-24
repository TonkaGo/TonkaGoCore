package service_test

// Language fallback rules (unknown codes, duplicates, self-references,
// cycles) and the mandatory language rule for required localized fields
// (ARCHITECTURE.md §5.2, editor-style system settings).

import (
	"errors"
	"testing"

	"github.com/TonkaGo/TonkaGoCore/internal/core"
	"github.com/TonkaGo/TonkaGoCore/internal/service"
	"github.com/TonkaGo/TonkaGoCore/internal/store"
	"github.com/TonkaGo/TonkaGoCore/internal/store/dbtest"
)

func languageFixtures(t *testing.T) *service.LanguageService {
	t.Helper()
	db := dbtest.New(t)
	queries := db.Queries()
	languages := store.NewLanguages(queries)
	return service.NewLanguageService(languages)
}

func mustLanguage(t *testing.T, languages *service.LanguageService, code, name string, isDefault bool, fallbacks []string, mandatory bool) core.Language {
	t.Helper()
	created, err := languages.Create(t.Context(), adminAccess(), core.Language{
		Code: code, Name: name, IsDefault: isDefault, Active: true,
		Fallbacks: fallbacks, IsMandatory: mandatory,
	})
	if err != nil {
		t.Fatalf("create language %s: %v", code, err)
	}
	return created
}

func TestLanguageFallbackRulesReject(t *testing.T) {
	languages := languageFixtures(t)
	// The seed migration provides de (default); en is created here.
	mustLanguage(t, languages, "en", "English", false, nil, false)

	// Unknown fallback code.
	if _, err := languages.Update(t.Context(), adminAccess(), "en", core.Language{
		Name: "English", Active: true, Fallbacks: []string{"zz"},
	}); err == nil {
		t.Fatal("unknown fallback accepted")
	}
	// Self-reference.
	if _, err := languages.Update(t.Context(), adminAccess(), "en", core.Language{
		Name: "English", Active: true, Fallbacks: []string{"en"},
	}); err == nil {
		t.Fatal("self reference accepted")
	}
	// Duplicates.
	if _, err := languages.Update(t.Context(), adminAccess(), "en", core.Language{
		Name: "English", Active: true, Fallbacks: []string{"de", "de"},
	}); err == nil {
		t.Fatal("duplicate fallback accepted")
	}
	// A valid chain sticks.
	updated, err := languages.Update(t.Context(), adminAccess(), "en", core.Language{
		Name: "English", Active: true, Fallbacks: []string{"de"},
	})
	if err != nil {
		t.Fatalf("valid fallback chain: %v", err)
	}
	if len(updated.Fallbacks) != 1 || updated.Fallbacks[0] != "de" {
		t.Fatalf("fallbacks %v", updated.Fallbacks)
	}

	// Cycle: the default language may not fall back to en.
	if _, err := languages.Update(t.Context(), adminAccess(), "de", core.Language{
		Name: "Deutsch", IsDefault: true, Active: true, Fallbacks: []string{"en"},
	}); err == nil {
		t.Fatal("fallback cycle accepted")
	}
}

func TestMandatoryLanguageValidationBlocksObjectSave(t *testing.T) {
	db := dbtest.New(t)
	queries := db.Queries()
	languages := store.NewLanguages(queries)
	languageService := service.NewLanguageService(languages)
	// The seeded de language becomes mandatory.
	if _, err := languageService.Update(db.Ctx, adminAccess(), "de", core.Language{
		Name: "Deutsch", IsDefault: true, Active: true, IsMandatory: true,
	}); err != nil {
		t.Fatalf("make de mandatory: %v", err)
	}
	if _, err := languageService.Create(db.Ctx, adminAccess(), core.Language{
		Code: "en", Name: "English", Active: true,
	}); err != nil {
		t.Fatalf("create en: %v", err)
	}

	objectService := service.NewObjectService(store.NewObjects(db.Pool, queries), store.NewVersions(queries), store.NewObjectClasses(queries))
	objectService.SetDefaultLanguageProvider(languages)
	objectService.SetMandatoryLanguages(languageService)
	auth := service.NewAuthService(store.NewUsers(queries), store.NewAccess(queries))
	user, err := auth.CreateUser(db.Ctx, "editor", "editor@example.com", "Korrekt-Pferd-42-Batterie!", "Editor", true)
	if err != nil {
		t.Fatalf("create user: %v", err)
	}
	classService := service.NewClassServiceWithMigration(store.NewObjectClasses(queries), store.NewObjects(db.Pool, queries))
	if _, err := classService.Create(db.Ctx, adminAccess(), "NewsArticle", "NewsArticle", []byte(`{
		"name": "NewsArticle",
		"fields": [{ "name": "title", "type": "input", "required": true, "localized": true }]
	}`)); err != nil {
		t.Fatalf("create class: %v", err)
	}

	// Missing mandatory language value: the draft is accepted, but
	// publishing is rejected with the field/language error.
	draft, err := objectService.CreateObject(db.Ctx, adminAccess(), user.ID, nil, "draft", "NewsArticle",
		map[string]any{"title": map[string]any{"en": "Hello"}}, 0)
	if err != nil {
		t.Fatalf("incomplete mandatory-language draft rejected: %v", err)
	}
	if _, err = objectService.Publish(db.Ctx, adminAccess(), user.ID, draft.ID, 1); err == nil {
		t.Fatal("publish without mandatory language value accepted")
	} else if validation := (*service.ValidationError)(nil); !errors.As(err, &validation) {
		t.Fatalf("error type %T, want ValidationError", err)
	}

	// Both mandatory languages filled: accepted and publishable.
	object, err := objectService.CreateObject(db.Ctx, adminAccess(), user.ID, nil, "artikel", "NewsArticle",
		map[string]any{"title": map[string]any{"de": "Hallo", "en": "Hello"}}, 0)
	if err != nil {
		t.Fatalf("save with both languages: %v", err)
	}

	// Dropping a mandatory language in a save is a draft again;
	// publishing that state is rejected.
	if _, err = objectService.Save(db.Ctx, adminAccess(), user.ID, object.ID,
		map[string]any{"title": map[string]any{"en": "Only english"}}, 1, nil); err != nil {
		t.Fatalf("draft dropping mandatory language rejected: %v", err)
	}
	if _, err = objectService.Publish(db.Ctx, adminAccess(), user.ID, object.ID, 2); err == nil {
		t.Fatal("publish dropping mandatory language accepted")
	}
}

func TestMandatoryLanguagesWithoutFlagKeepsOldBehavior(t *testing.T) {
	f := newFixtures(t)
	mustClass(t, f, "NewsArticle", newsClassDefinition)
	// No mandatory languages: a single language value passes.
	if _, err := f.objects.CreateObject(f.db.Ctx, adminAccess(), f.userID, nil, "artikel", "NewsArticle",
		map[string]any{"title": map[string]any{"de": "Hallo"}, "date": "2026-12-03", "category": "Allgemein"}, 0); err != nil {
		t.Fatalf("create with single language: %v", err)
	}
}
