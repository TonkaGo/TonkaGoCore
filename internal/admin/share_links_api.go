package admin

import (
	"net/http"
	"strconv"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/TonkaGo/TonkaGoCore/internal/core"
	"github.com/TonkaGo/TonkaGoCore/internal/service"
)

func registerShareLinks(api chi.Router, state *service.AppState) {
	for prefix, kind := range map[string]core.ElementType{"/documents": core.ElementDocument, "/assets": core.ElementAsset} {
		api.Get(prefix+"/{id}/share-links", apiShareLinks(state, kind))
		api.Post(prefix+"/{id}/share-links", apiWithCSRF(state, apiCreateShareLink(state, kind)))
	}
	api.Delete("/share-links/{id}", apiWithCSRF(state, apiDeleteShareLink(state)))
}

func shareLinkView(link core.ShareLink) map[string]any {
	return map[string]any{
		"id": link.ID, "label": link.Label, "has_password": link.PasswordHash != "", "created_by": link.CreatedByName,
		"created_at": link.CreatedAt.UTC().Format(time.RFC3339), "expires_at": link.ExpiresAt.UTC().Format(time.RFC3339),
		"uses": link.Uses, "last_used_at": link.LastUsedAt,
	}
}

func apiShareLinks(state *service.AppState, kind core.ElementType) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		_, access, ok := apiUser(state, w, r)
		if !ok {
			return
		}
		id, ok := apiID(w, r)
		if !ok {
			return
		}
		links, err := state.ShareLinks.List(r.Context(), access, kind, id)
		if err != nil {
			respondError(w, r, err)
			return
		}
		items := make([]map[string]any, 0, len(links))
		for _, link := range links {
			items = append(items, shareLinkView(link))
		}
		writeJSON(w, http.StatusOK, map[string]any{"items": items})
	}
}

// apiCreateShareLink answers with the address once; only its hash is kept.
func apiCreateShareLink(state *service.AppState, kind core.ElementType) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		userID, access, ok := apiUser(state, w, r)
		if !ok {
			return
		}
		id, ok := apiID(w, r)
		if !ok {
			return
		}
		var request struct {
			Label     string    `json:"label"`
			Password  string    `json:"password"`
			ExpiresAt time.Time `json:"expires_at"`
		}
		r.Body = http.MaxBytesReader(w, r.Body, 8<<10)
		if err := decodeJSON(r, &request); err != nil {
			writeAPIError(w, r, http.StatusBadRequest, "invalid", "Invalid request.", nil)
			return
		}
		link, token, err := state.ShareLinks.Create(r.Context(), access, userID, service.NewShareLink{
			Kind: kind, ID: id, Label: request.Label, Password: request.Password, ExpiresAt: request.ExpiresAt,
		})
		if err != nil {
			respondError(w, r, err)
			return
		}
		emitShareEvent(state, r, "security.share_create", userID, link)
		view := shareLinkView(link)
		view["path"] = SharePrefix + token
		w.Header().Set("Cache-Control", "no-store")
		writeJSON(w, http.StatusCreated, view)
	}
}

func apiDeleteShareLink(state *service.AppState) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		userID, access, ok := apiUser(state, w, r)
		if !ok {
			return
		}
		id, ok := apiID(w, r)
		if !ok {
			return
		}
		link, err := state.ShareLinks.Delete(r.Context(), access, id)
		if err != nil {
			respondError(w, r, err)
			return
		}
		emitShareEvent(state, r, "security.share_delete", userID, link)
		w.WriteHeader(http.StatusNoContent)
	}
}

func emitShareEvent(state *service.AppState, r *http.Request, name string, userID int64, link core.ShareLink) {
	kind, id := service.ShareLinkElement(link)
	emitSecurityEvent(state, r, name, userID, map[string]any{
		"link_id": strconv.FormatInt(link.ID, 10), "kind": kind, "element_id": id, "has_password": link.PasswordHash != "",
		"expires_at": link.ExpiresAt.UTC().Format(time.RFC3339),
	})
}
