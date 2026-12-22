package web

import (
	"strings"
	"testing"

	"github.com/TonkaGo/TonkaGoCore/internal/core"
	"github.com/TonkaGo/TonkaGoCore/internal/render"
	"github.com/TonkaGo/TonkaGoCore/internal/service"
	"github.com/TonkaGo/TonkaGoCore/internal/store"
	"github.com/TonkaGo/TonkaGoCore/internal/store/dbtest"
)

func TestCatalogRefresh(t *testing.T) {
	db := dbtest.New(t)
	ctx := db.Ctx
	settings := store.NewSettings(db.Queries())
	state := &service.AppState{Pool: db.Pool, Settings: service.NewSettingsService(settings), Languages: service.NewLanguageService(store.NewLanguages(db.Queries()))}
	a, b := &SiteRenderer{State: state}, &SiteRenderer{State: state}
	const key = "test.refresh"
	put := func(domain, text string) {
		t.Helper()
		if err := settings.UpsertTranslation(ctx, core.Translation{Domain: domain, Key: key, Language: "de", Text: text}); err != nil {
			t.Fatal(err)
		}
	}
	check := func(r *SiteRenderer, domain, text string) {
		t.Helper()
		catalog := r.languageSupport(ctx, "de")
		if got := catalog.Lookup(domain, key); catalog.LoadError != nil || got != text {
			t.Fatalf("%s got %q want %q: %v", domain, got, text, catalog.LoadError)
		}
	}
	put("shop", "A")
	put("studio", "B")
	check(a, "shop", "A")
	check(b, "studio", "B")
	mark := db.Pool.Stat().AcquireCount()
	check(a, "studio", "B")
	if n := db.Pool.Stat().AcquireCount() - mark; n != 1 {
		t.Fatalf("warm catalog: %d acquisitions", n)
	}
	put("studio", "C")
	check(a, "studio", "C")
	check(b, "studio", "C")
	put("shop", "D")
	check(a, "shop", "D")
	check(b, "shop", "D")
	for _, lang := range []string{"en", "fr", "es", "it", "de"} {
		a.languageSupport(ctx, lang)
	}
	if len(a.catalogs.entries) != 4 {
		t.Fatalf("entries: %d", len(a.catalogs.entries))
	}
}

func TestCatalogSizeLimit(t *testing.T) {
	large := render.LanguageSupport{DomainTexts: map[string]map[string]map[string]string{"messages": {"en": {"title": strings.Repeat("x", 4<<20)}}}}
	if cacheableLanguage(large) {
		t.Fatal("oversized catalog retained")
	}
}
