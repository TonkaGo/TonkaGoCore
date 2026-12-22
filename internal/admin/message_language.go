package admin

import (
	"context"
	"net/http"
	"sync"

	"github.com/TonkaGo/TonkaGoCore/internal/messages"
	"github.com/TonkaGo/TonkaGoCore/internal/service"
)

type messageLanguageKey struct{}

// withMessageLanguage makes the language of server texts available to
// the handlers: the Studio language of the signed-in user, otherwise
// the browser language (sign-in page). It is resolved only when a text
// is needed, because most requests need none.
func withMessageLanguage(state *service.AppState) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			ctx := r.Context()
			accept := r.Header.Get("Accept-Language")
			load := sync.OnceValue(func() string {
				if userID := state.Sessions.GetInt64(ctx, sessionUserID); userID != 0 {
					if language := userLanguage(ctx, state, userID); language != "" {
						return language
					}
				}
				return messages.Match(accept)
			})
			next.ServeHTTP(w, r.WithContext(context.WithValue(ctx, messageLanguageKey{}, load)))
		})
	}
}

// messageLanguage is the language of server texts for this request.
func messageLanguage(r *http.Request) string {
	if load, ok := r.Context().Value(messageLanguageKey{}).(func() string); ok {
		return load()
	}
	return "en"
}

// localize translates one server text for the reader of the response.
func localize(r *http.Request, text string) string {
	return messages.Localize(messageLanguage(r), text)
}
