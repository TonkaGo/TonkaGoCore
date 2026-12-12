package admin

// Select option list endpoints (editor-style Select Options):
// GET/POST/PUT/DELETE /select-options — administration with
// classes.manage; the studio uses them for the select-options
// editor, the class editor (options_provider) and the object editor.

import (
	"encoding/json"
	"net/http"

	"github.com/go-chi/chi/v5"

	"github.com/tonkago/tonkago/internal/service"
	"github.com/tonkago/tonkago/internal/store"
)

func selectOptionMap(collection store.SelectOption) map[string]any {
	return map[string]any{
		"key":        collection.Key,
		"title":      collection.Title,
		"options":    json.RawMessage(collection.Options),
		"updated_at": collection.UpdatedAt,
	}
}

// apiListSelectOptions lists all option lists.
func apiListSelectOptions(state *service.AppState) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		_, access, ok := apiUser(state, w, r)
		if !ok {
			return
		}
		if state.SelectOptions == nil {
			writeAPIError(w, http.StatusNotImplemented, "unavailable", "Auswahllisten nicht aktiv.", nil)
			return
		}
		lists, err := state.SelectOptions.List(r.Context(), access)
		if err != nil {
			respondError(w, r, err)
			return
		}
		rows := make([]map[string]any, 0, len(lists))
		for _, collection := range lists {
			rows = append(rows, selectOptionMap(collection))
		}
		writeJSON(w, http.StatusOK, rows)
	}
}

// apiSaveSelectOption creates (no key param) or updates (PUT with
// key in the body path).
func apiSaveSelectOption(state *service.AppState) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		_, access, ok := apiUser(state, w, r)
		if !ok {
			return
		}
		if state.SelectOptions == nil {
			writeAPIError(w, http.StatusNotImplemented, "unavailable", "Auswahllisten nicht aktiv.", nil)
			return
		}
		var request struct {
			Key     string          `json:"key"`
			Title   string          `json:"title"`
			Options json.RawMessage `json:"options"`
		}
		if err := decodeJSON(r, &request); err != nil {
			writeAPIError(w, http.StatusBadRequest, "bad_request", "Ungültiges JSON.", nil)
			return
		}
		if r.Method == http.MethodPost {
			collection, err := state.SelectOptions.Create(r.Context(), access, request.Key, request.Title, request.Options)
			if err != nil {
				respondError(w, r, err)
				return
			}
			writeJSON(w, http.StatusCreated, selectOptionMap(collection))
			return
		}
		key := chi.URLParam(r, "key")
		if key == "" {
			writeAPIError(w, http.StatusBadRequest, "bad_request", "key fehlt.", nil)
			return
		}
		collection, err := state.SelectOptions.Update(r.Context(), access, key, request.Title, request.Options)
		if err != nil {
			respondError(w, r, err)
			return
		}
		writeJSON(w, http.StatusOK, selectOptionMap(collection))
	}
}

// apiDeleteSelectOption removes a definition.
func apiDeleteSelectOption(state *service.AppState) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		_, access, ok := apiUser(state, w, r)
		if !ok {
			return
		}
		if state.SelectOptions == nil {
			writeAPIError(w, http.StatusNotImplemented, "unavailable", "Auswahllisten nicht aktiv.", nil)
			return
		}
		key := chi.URLParam(r, "key")
		if key == "" {
			writeAPIError(w, http.StatusBadRequest, "bad_request", "key fehlt.", nil)
			return
		}
		if err := state.SelectOptions.Delete(r.Context(), access, key); err != nil {
			respondError(w, r, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"ok": true})
	}
}

// registerSelectOptionRoutes adds the endpoints.
func registerSelectOptionRoutes(api chi.Router, state *service.AppState) {
	api.Get("/select-options", apiListSelectOptions(state))
	api.Post("/select-options", apiWithCSRF(state, apiSaveSelectOption(state)))
	api.Put("/select-options/{key}", apiWithCSRF(state, apiSaveSelectOption(state)))
	api.Delete("/select-options/{key}", apiWithCSRF(state, apiDeleteSelectOption(state)))
}
