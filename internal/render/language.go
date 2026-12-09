package render

// Language resolution of one render (§5.2, system settings): display
// fallback chains per language, preloaded translation texts of the
// chain and the translation debug flag. The builder here keeps the
// per-request cost bounded: translation texts load once per chain
// language, not per key.

import (
	"github.com/tonkago/tonkago/internal/core"
)

// BuildLanguageSupport assembles the render language resolution from
// the language settings (§5.2): the display chain per language, the
// preloaded translation texts of the chain and the translation debug
// flag.
//
// languages is the full language list; textsByLanguage loads the
// translation texts of one language; setting reads one system setting
// as string.
func BuildLanguageSupport(
	languages []core.Language,
	textsByLanguage func(code string) ([]core.Translation, error),
	setting func(key string) string,
	language string,
) LanguageSupport {
	support := LanguageSupport{
		Language:  language,
		Fallbacks: map[string][]string{},
		Texts:     map[string]map[string]string{},
	}
	defaultLanguage := ""
	for _, entry := range languages {
		support.Fallbacks[entry.Code] = entry.Fallbacks
		if entry.IsDefault {
			defaultLanguage = entry.Code
		}
	}
	support.DefaultLanguage = defaultLanguage
	support.DebugTranslations = setting("translations.debug") == "true"
	// Preload the texts of the chain; unknown languages load nothing.
	loaded := map[string]bool{}
	for _, code := range support.Chain(language) {
		if loaded[code] {
			continue
		}
		loaded[code] = true
		rows, err := textsByLanguage(code)
		if err != nil || len(rows) == 0 {
			continue
		}
		texts := make(map[string]string, len(rows))
		for _, row := range rows {
			texts[row.Key] = row.Text
		}
		support.Texts[code] = texts
	}
	return support
}
