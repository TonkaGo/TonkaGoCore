package admin

// Public login translations: the sign-in page renders before a session
// exists, so it cannot use the authenticated /translations endpoint.
// This route exposes only the `login.*` keys of the studio domain plus
// the languages that have studio texts, cached briefly so anonymous
// requests do not scan the whole translation table each time.

import (
	"net/http"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/TonkaGo/TonkaGoCore/internal/service"
)

const (
	loginTranslationPrefix = "login."
	loginTranslationsTTL   = time.Minute
)

type loginTranslationRow struct {
	Key      string `json:"key"`
	Language string `json:"language"`
	Text     string `json:"text"`
}

type loginTranslationsPayload struct {
	Languages    []string              `json:"languages"`
	Translations []loginTranslationRow `json:"translations"`
}

type loginTranslationsCache struct {
	mu      sync.Mutex
	payload *loginTranslationsPayload
	expires time.Time
}

func apiLoginTranslations(state *service.AppState) http.HandlerFunc {
	cache := &loginTranslationsCache{}
	return func(w http.ResponseWriter, r *http.Request) {
		cache.mu.Lock()
		defer cache.mu.Unlock()
		if cache.payload == nil || time.Now().After(cache.expires) {
			rows, err := state.Settings.Translations(r.Context())
			if err != nil {
				respondError(w, r, err)
				return
			}
			payload := &loginTranslationsPayload{Languages: []string{}, Translations: []loginTranslationRow{}}
			seen := map[string]bool{}
			for _, row := range rows {
				if row.Domain != "studio" || row.Text == "" {
					continue
				}
				if !seen[row.Language] {
					seen[row.Language] = true
					payload.Languages = append(payload.Languages, row.Language)
				}
				if strings.HasPrefix(row.Key, loginTranslationPrefix) {
					payload.Translations = append(payload.Translations, loginTranslationRow{Key: row.Key, Language: row.Language, Text: row.Text})
				}
			}
			sort.Strings(payload.Languages)
			cache.payload = payload
			cache.expires = time.Now().Add(loginTranslationsTTL)
		}
		writeJSON(w, http.StatusOK, cache.payload)
	}
}
