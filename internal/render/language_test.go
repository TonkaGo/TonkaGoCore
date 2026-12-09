package render

// Language fallback and translation debug resolution (§5.2).
import (
	"encoding/json"
	"testing"

	"github.com/tonkago/tonkago/internal/core"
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

func TestTResolvesThroughFallbackChain(t *testing.T) {
	view := testView(t, nil, false)
	view.SetLanguageSupport(supportFixture(false))

	// Direct hit in the render language has priority over the chain.
	view.languageSupport.Texts["en"] = map[string]string{"greeting": "Hello"}
	if got := view.T("greeting"); got != "Hello" {
		t.Fatalf("T = %q, want Hello", got)
	}
	delete(view.languageSupport.Texts, "en")

	// Chain order: fr before de.
	if got := view.T("greeting"); got != "Bonjour" {
		t.Fatalf("T = %q, want Bonjour", got)
	}
	if got := view.T("farewell"); got != "Salut" {
		t.Fatalf("T = %q, want Salut", got)
	}
	// Missing everywhere: empty.
	if got := view.T("missing"); got != "" {
		t.Fatalf("T = %q, want empty", got)
	}
	// Without support wired: empty.
	if got := testView(t, nil, false).T("greeting"); got != "" {
		t.Fatalf("unwired T = %q, want empty", got)
	}
}

func TestTDebugMarksTheKey(t *testing.T) {
	view := testView(t, nil, false)
	view.SetLanguageSupport(supportFixture(true))
	if got := view.T("farewell"); got != "[farewell] Salut" {
		t.Fatalf("T = %q", got)
	}
	if got := view.T("missing"); got != "[missing]" {
		t.Fatalf("missing T = %q", got)
	}
}

func TestObjectLocalizedFallsBackForDisplay(t *testing.T) {
	view := testView(t, nil, false)
	view.SetLanguageSupport(supportFixture(false))
	entry := entryOf(core.ObjectSummary{
		ID: 7, Key: "artikel", Path: "/artikel", ClassKey: "news", Published: true,
		Data: mustJSON(t, map[string]any{
			"title":   map[string]any{"de": "Hallo"},
			"summary": map[string]any{"en": "English only", "de": ""},
			"count":   float64(5),
		}),
	}, view.languageSupport)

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
