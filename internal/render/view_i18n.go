// DocumentView is the template-facing API of a document render
// (ARCHITECTURE.md §6.2): page templates place editables and areas
// freely, editor-style — {{ .Doc.Editable.Input "headline" }}, {{ .Doc.Editable.Area
// "content" }} — with options (placeholder, class, thumbnail, store).
// In editmode (studio preview) every placement renders a marker the
// studio can attach inputs and drop targets to; the public render is
// one pass of plain HTML.
package render

import (
	"context"
	"fmt"
	"strings"
)

// LanguageSupport carries the display-language resolution of one render
// (§5.2, system settings): the language of the document, the fallback
// chains of the language settings, the preloaded translation texts and
// the translation debug flag.
type LanguageSupport struct {
	Language string
	// Fallbacks maps every configured language to its ordered fallback
	// chain (languages table).
	Fallbacks map[string][]string
	// Texts maps language -> key -> text, preloaded for the render
	// language and its fallback chain.
	Texts             map[string]map[string]string
	DomainTexts       map[string]map[string]map[string]string
	DefaultLanguage   string
	DebugTranslations bool
	LoadError         error
}

// Chain returns the display chain of one language: the language itself,
// its fallbacks and finally the default language.
func (s LanguageSupport) Chain(language string) []string {
	chain := []string{}
	if language != "" {
		chain = append(chain, language)
	}
	seen := map[string]bool{}
	for _, code := range chain {
		seen[code] = true
	}
	for _, code := range s.Fallbacks[language] {
		if !seen[code] {
			seen[code] = true
			chain = append(chain, code)
		}
	}
	if s.DefaultLanguage != "" && !seen[s.DefaultLanguage] {
		chain = append(chain, s.DefaultLanguage)
	}
	return chain
}

// Lookup returns the text of a key in a domain ("messages" when
// empty) through the fallback chain; "" when missing.
func (s LanguageSupport) Lookup(domain, key string) string {
	if domain == "" {
		domain = "messages"
	}
	for _, code := range s.Chain(s.Language) {
		if text := s.DomainTexts[domain][code][key]; text != "" {
			return text
		}
	}
	return ""
}

// SetLanguageSupport wires the language fallback and translation
// resolution (optional; without it Translation.T resolves nothing and localized
// object values render raw).
func (v *DocumentView) SetLanguageSupport(support LanguageSupport) {
	v.languageSupport = &support
}

// SetTranslationRecorder enables registration of explicitly translated texts.
func (v *DocumentView) SetTranslationRecorder(record func(context.Context, string, string, string) error) {
	v.recordTranslation = record
}

// translationText resolves one translation text for the render language through the
// fallback chain (§5.2). Unknown keys render empty; with the debug
// switch the key prefixes the text so missing translations are visible.
func (v *DocumentView) translationText(key string) string {
	if v.languageSupport == nil {
		return ""
	}

	for _, code := range v.languageSupport.Chain(v.languageSupport.Language) {
		if text, ok := v.languageSupport.Texts[code][key]; ok {
			return v.markTranslation(key, text)
		}
	}
	return v.markTranslation(key, "")
}

// translate resolves and records an explicitly requested source text.
func (v *DocumentView) translate(key string, domains ...string) (string, error) {
	if v.languageSupport == nil {
		return "", fmt.Errorf("translation support unavailable")
	}
	if v.languageSupport.LoadError != nil {
		return "", fmt.Errorf("load translations: %w", v.languageSupport.LoadError)
	}
	if len(domains) > 1 {
		return "", fmt.Errorf("translate accepts at most one domain")
	}
	domain := "messages"
	if len(domains) == 1 {
		domain = domains[0]
	}
	key = strings.TrimSpace(key)
	if key == "" || len(key) > 1024 || strings.ContainsRune(key, 0) || domain == "" {
		return "", fmt.Errorf("invalid translation key or domain")
	}
	for _, code := range v.languageSupport.Chain(v.languageSupport.Language) {
		if text, ok := v.languageSupport.DomainTexts[domain][code][key]; ok && text != "" {
			return v.markTranslation(key, text), nil
		}
	}
	if v.recordTranslation == nil {
		// No recorder wired (anonymous public rendering): fall back
		// to the key text instead of failing the render; recording
		// missing keys stays an authenticated-preview feature.
		return v.markTranslation(key, key), nil
	}
	language := v.languageSupport.DefaultLanguage
	if language == "" {
		return "", fmt.Errorf("default translation language unavailable")
	}
	recordKey := domain + "\x00" + key
	if !v.recordedTranslations[recordKey] {
		if len(v.recordedTranslations) >= 128 {
			return "", fmt.Errorf("too many missing translations in one render")
		}
		if err := v.recordTranslation(v.ctx, domain, key, language); err != nil {
			return "", fmt.Errorf("register translation: %w", err)
		}
		if v.recordedTranslations == nil {
			v.recordedTranslations = make(map[string]bool)
		}
		v.recordedTranslations[recordKey] = true
	}
	return v.markTranslation(key, key), nil
}

func (v *DocumentView) markTranslation(key, text string) string {
	if v.languageSupport == nil || !v.languageSupport.DebugTranslations {
		return text
	}
	if text == "" {
		return "[" + key + "]"
	}
	return "[" + key + "] " + text
}
