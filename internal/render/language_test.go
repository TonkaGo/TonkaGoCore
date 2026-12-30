package render

// Language fallback and translation debug resolution (§5.2).
import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"html/template"
	"testing"

	"github.com/TonkaGo/TonkaGoCore/internal/core"
)

func supportFixture(debug bool) LanguageSupport {
	return LanguageSupport{
		Language:          "en",
		Fallbacks:         map[string][]string{"en": {"fr", "de"}},
		Texts:             map[string]map[string]string{"de": {"greeting": "Hallo"}, "fr": {"greeting": "Bonjour", "farewell": "Salut"}},
		DefaultLanguage:   "de",
		DebugTranslations: debug,
	}
}

func TestTranslateDomainsAndRegistration(t *testing.T) {
	view := testView(t, nil, false)
	view.SetLanguageSupport(BuildLanguageSupport(
		[]core.Language{{Code: "de", IsDefault: true}, {Code: "en"}},
		func(code string) ([]core.Translation, error) {
			if code == "en" {
				return []core.Translation{
					{Domain: "messages", Key: "Hello", Text: "Website"},
					{Domain: "studio", Key: "Hello", Text: "Studio"},
				}, nil
			}
			return nil, nil
		}, func(string) string { return "" }, "en",
	))
	registered := 0
	view.SetTranslationRecorder(func(_ context.Context, domain, key, language string) error {
		if domain != "shop" || key != "Fehlt" || language != "de" {
			t.Fatalf("record = %s/%s/%s", domain, key, language)
		}
		registered++
		return nil
	})
	for domain, want := range map[string]string{"messages": "Website", "studio": "Studio", "shop": "Fehlt"} {
		got, err := view.Translation().Translate(map[bool]string{true: "Fehlt", false: "Hello"}[domain == "shop"], domain)
		if err != nil || got != want {
			t.Fatalf("%s = %q, %v; want %q", domain, got, err, want)
		}
	}
	if _, err := view.Translation().Translate("Fehlt", "shop"); err != nil || registered != 1 {
		t.Fatalf("duplicate registration count = %d, err = %v", registered, err)
	}
	view.SetTranslationRecorder(func(context.Context, string, string, string) error { return errors.New("db down") })
	if _, err := view.Translation().Translate("Other"); err == nil {
		t.Fatal("expected recorder error")
	}
}

func TestTResolvesThroughFallbackChain(t *testing.T) {
	view := testView(t, nil, false)
	view.SetLanguageSupport(supportFixture(false))

	// Direct hit in the render language has priority over the chain.
	view.languageSupport.Texts["en"] = map[string]string{"greeting": "Hello"}
	if got := view.Translation().T("greeting"); got != "Hello" {
		t.Fatalf("T = %q, want Hello", got)
	}
	delete(view.languageSupport.Texts, "en")

	// Chain order: fr before de.
	if got := view.Translation().T("greeting"); got != "Bonjour" {
		t.Fatalf("T = %q, want Bonjour", got)
	}
	if got := view.Translation().T("farewell"); got != "Salut" {
		t.Fatalf("T = %q, want Salut", got)
	}
	// Missing everywhere: empty.
	if got := view.Translation().T("missing"); got != "" {
		t.Fatalf("T = %q, want empty", got)
	}
	// Without support wired: empty.
	if got := testView(t, nil, false).Translation().T("greeting"); got != "" {
		t.Fatalf("unwired T = %q, want empty", got)
	}
}

func TestTDebugMarksTheKey(t *testing.T) {
	view := testView(t, nil, false)
	view.SetLanguageSupport(supportFixture(true))
	if got := view.Translation().T("farewell"); got != "[farewell] Salut" {
		t.Fatalf("T = %q", got)
	}
	if got := view.Translation().T("missing"); got != "[missing]" {
		t.Fatalf("missing T = %q", got)
	}
}

func TestTranslationNamespaceInPageAndBrickTemplates(t *testing.T) {
	view := testView(t, nil, false)
	support := supportFixture(false)
	support.DomainTexts = map[string]map[string]map[string]string{
		"shop": {"en": {"Hello": "Shop"}, "fr": {"items": "{count} pour {name}"}},
	}
	support.Texts["fr"]["welcome"] = "Bonjour {name}"
	view.SetLanguageSupport(support)
	page := view
	brick := &BrickDocumentView{view: view}
	for name, doc := range map[string]any{"page": page, "brick": brick} {
		t.Run(name, func(t *testing.T) {
			for source, want := range map[string]string{
				`{{ .Doc.Translation.Translate "Hello" "shop" }}|{{ .Doc.Translation.T "greeting" }}`: "Shop|Bonjour",
				`{{ .Doc.Translation.Translate "items" "shop" (dict "name" "<Sam>" "count" 0) }}`:     "0 pour &lt;Sam&gt;",
				`{{ .Doc.Translation.T "welcome" (dict "name" "Sam") }}`:                              "Bonjour Sam",
				`{{ .Doc.Translation.Translate "Hi {name} {unknown}" (dict "name" "{unknown}") }}`:    "Hi {unknown} {unknown}",
				`{{ .Doc.Translation.Translate "Hello" "shop" "extra" }}`:                             "",
				`{{ .Doc.Translate "Hello" }}`:                                                        "",
				`{{ .Doc.T "Hello" "shop" }}|{{ .Doc.T "missing" }}`:                                  "Shop|missing",
				`{{ .Doc.T "items" "shop" (dict "name" "<Sam>" "count" 0) }}`:                         "0 pour &lt;Sam&gt;",
				`{{ .Doc.T "Hi {name}" (dict "name" "Sam") }}`:                                        "Hi Sam",
				`{{ .Doc.T "Hello" "shop" "extra" }}`:                                                 "",
			} {
				tmpl := template.Must(template.New("translation").Funcs(TemplateFuncs()).Parse(source))
				var output bytes.Buffer
				err := tmpl.Execute(&output, map[string]any{"Doc": doc})
				if want == "" {
					if err == nil {
						t.Fatalf("template %q unexpectedly succeeded", source)
					}
				} else if err != nil || output.String() != want {
					t.Fatalf("template %q: output = %q, err = %v", source, output.String(), err)
				}
			}
		})
	}
}

func TestObjectLocalizedFallsBackForDisplay(t *testing.T) {
	view := testView(t, nil, false)
	view.SetLanguageSupport(supportFixture(false))
	entry := entryOf(context.Background(), core.ObjectSummary{
		ID: 7, Key: "artikel", Path: "/artikel", ClassKey: "news", Published: true,
		Data: mustJSON(t, map[string]any{
			"title":   map[string]any{"de": "Hallo"},
			"summary": map[string]any{"en": "English only", "de": ""},
			"count":   float64(5),
		}),
	}, view.languageSupport, nil, 0)

	tmpl := template.Must(template.New("object").Funcs(TemplateFuncs()).Parse(`{{ with .Product }}{{ $.Doc.Translation.Translate "{title} ({count})" (dict "title" (.Localized "title") "count" .Data.count) }}{{ end }}`))
	var output bytes.Buffer
	if err := tmpl.Execute(&output, map[string]any{"Doc": view, "Product": entry}); err != nil || output.String() != "Hallo (5)" {
		t.Fatalf("object translation: %q, %v", output.String(), err)
	}
	if got := entry.Localized("title"); got != "Hallo" {
		t.Fatalf("title = %v, want Hallo (fallback)", got)
	}
	// Empty render-language value resolves through the chain; en-only
	// value wins over an empty chain value? No: en is the render
	// language with a value, it has priority.
	if got := entry.Localized("summary"); got != "English only" {
		t.Fatalf("summary = %v, want English only", got)
	}
	// Non-localized values pass through untouched.
	if got := entry.Localized("count"); got != float64(5) {
		t.Fatalf("count = %v", got)
	}
	// Missing field: empty.
	if got := entry.Localized("nothing"); got != "" {
		t.Fatalf("nothing = %v", got)
	}
}

func mustJSON(t *testing.T, value any) []byte {
	t.Helper()
	encoded, err := json.Marshal(value)
	if err != nil {
		t.Fatal(err)
	}
	return encoded
}

func TestTranslateRecordsOnlyStaticKey(t *testing.T) {
	view := testView(t, nil, false)
	view.SetLanguageSupport(supportFixture(false))
	calls := 0
	view.SetTranslationRecorder(func(_ context.Context, domain, key, language string) error {
		if domain != "messages" || key != "Hello {name}" || language != "de" {
			t.Fatal(domain, key, language)
		}
		calls++
		return nil
	})
	for _, name := range []string{"Alice", "Bob"} {
		got, err := view.Translation().Translate("Hello {name}", map[string]any{"name": name})
		if err != nil || got != "Hello "+name {
			t.Fatal(got, err)
		}
	}
	if calls != 1 {
		t.Fatal(calls)
	}
}
