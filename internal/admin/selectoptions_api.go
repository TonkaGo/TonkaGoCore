package admin

// Select option list endpoints (editor-style Select Options):
// GET/POST/PUT/DELETE /select-options — administration with
// classes.manage; the studio uses them for the select-options
// editor, the class editor (options_provider) and the object editor.

import (
	"encoding/json"
	"net/http"

	"github.com/go-chi/chi/v5"

	"github.com/TonkaGo/TonkaGoCore/internal/service"
	"github.com/TonkaGo/TonkaGoCore/internal/store"
)

func selectOptionMap(collection store.SelectOption) map[string]any {
	return map[string]any{
		"key":        collection.Key,
		"title":      collection.Title,
		"group_name": collection.GroupName,
		"admin_only": collection.AdminOnly,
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
			writeAPIError(w, r, http.StatusNotImplemented, "unavailable", "Select lists are not enabled.", nil)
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
			writeAPIError(w, r, http.StatusNotImplemented, "unavailable", "Select lists are not enabled.", nil)
			return
		}
		var request struct {
			Key            string          `json:"key"`
			Title          string          `json:"title"`
			GroupName      string          `json:"group_name"`
			AdminOnly      bool            `json:"admin_only"`
			Options        json.RawMessage `json:"options"`
			SourceClassKey string          `json:"source_class_key"`
			SourceField    string          `json:"source_field"`
			SourceFilter   json.RawMessage `json:"source_filter"`
		}
		if err := decodeJSON(r, &request); err != nil {
			writeAPIError(w, r, http.StatusBadRequest, "bad_request", "Invalid JSON.", nil)
			return
		}
		if r.Method == http.MethodPost {
			collection, err := state.SelectOptions.Create(r.Context(), access, request.Key, request.Title, request.GroupName, request.AdminOnly, request.Options, request.SourceClassKey, request.SourceField, request.SourceFilter)
			if err != nil {
				respondError(w, r, err)
				return
			}
			writeJSON(w, http.StatusCreated, selectOptionMap(collection))
			return
		}
		key := chi.URLParam(r, "key")
		if key == "" {
			writeAPIError(w, r, http.StatusBadRequest, "bad_request", "key is missing.", nil)
			return
		}
		collection, err := state.SelectOptions.Update(r.Context(), access, key, request.Title, request.GroupName, request.AdminOnly, request.Options, request.SourceClassKey, request.SourceField, request.SourceFilter)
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
			writeAPIError(w, r, http.StatusNotImplemented, "unavailable", "Select lists are not enabled.", nil)
			return
		}
		key := chi.URLParam(r, "key")
		if key == "" {
			writeAPIError(w, r, http.StatusBadRequest, "bad_request", "key is missing.", nil)
			return
		}
		if err := state.SelectOptions.Delete(r.Context(), access, key); err != nil {
			respondError(w, r, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"ok": true})
	}
}

// apiListSelectOptionUsage lists the class fields referencing a list.
func apiListSelectOptionUsage(state *service.AppState) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		_, access, ok := apiUser(state, w, r)
		if !ok {
			return
		}
		if state.SelectOptions == nil {
			writeAPIError(w, r, http.StatusNotImplemented, "unavailable", "Select lists are not enabled.", nil)
			return
		}
		key := chi.URLParam(r, "key")
		usage, err := state.SelectOptions.Usage(r.Context(), access, key)
		if err != nil {
			respondError(w, r, err)
			return
		}
		if usage == nil {
			usage = []service.SelectOptionUsage{}
		}
		writeJSON(w, http.StatusOK, usage)
	}
}

// registerSelectOptionRoutes adds the endpoints.
func registerSelectOptionRoutes(api chi.Router, state *service.AppState) {
	api.Get("/select-options", apiListSelectOptions(state))
	api.Get("/select-options/{key}/usage", apiListSelectOptionUsage(state))
	api.Post("/select-options", apiWithCSRF(state, apiSaveSelectOption(state)))
	api.Put("/select-options/{key}", apiWithCSRF(state, apiSaveSelectOption(state)))
	api.Delete("/select-options/{key}", apiWithCSRF(state, apiDeleteSelectOption(state)))
}
