package admin

// Field collection endpoints (editor-style Feldsammlungen):
// GET/POST/PUT/DELETE /fieldcollections — administration with
// classes.manage; the studio uses them for the class editor and the
// object editor.

import (
	"encoding/json"
	"net/http"

	"github.com/go-chi/chi/v5"

	"github.com/TonkaGo/TonkaGoCore/internal/service"
	"github.com/TonkaGo/TonkaGoCore/internal/store"
)

func fieldCollectionMap(collection store.FieldCollection) map[string]any {
	return map[string]any{
		"key":        collection.Key,
		"title":      collection.Title,
		"fields":     json.RawMessage(collection.Fields),
		"updated_at": collection.UpdatedAt,
	}
}

// apiListFieldCollections lists all definitions.
func apiListFieldCollections(state *service.AppState) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		_, access, ok := apiUser(state, w, r)
		if !ok {
			return
		}
		if state.FieldCollections == nil {
			writeAPIError(w, r, http.StatusNotImplemented, "unavailable", "Field collections are not enabled.", nil)
			return
		}
		collections, err := state.FieldCollections.List(r.Context(), access)
		if err != nil {
			respondError(w, r, err)
			return
		}
		rows := make([]map[string]any, 0, len(collections))
		for _, collection := range collections {
			rows = append(rows, fieldCollectionMap(collection))
		}
		writeJSON(w, http.StatusOK, rows)
	}
}

// apiSaveFieldCollection creates (no key param) or updates (PUT with
// key in the body path).
func apiSaveFieldCollection(state *service.AppState) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		_, access, ok := apiUser(state, w, r)
		if !ok {
			return
		}
		if state.FieldCollections == nil {
			writeAPIError(w, r, http.StatusNotImplemented, "unavailable", "Field collections are not enabled.", nil)
			return
		}
		var request struct {
			Key       string          `json:"key"`
			Title     string          `json:"title"`
			GroupName string          `json:"group_name"`
			Icon      string          `json:"icon"`
			Fields    json.RawMessage `json:"fields"`
		}
		if err := decodeJSON(r, &request); err != nil {
			writeAPIError(w, r, http.StatusBadRequest, "bad_request", "Invalid JSON.", nil)
			return
		}
		if r.Method == http.MethodPost {
			collection, err := state.FieldCollections.Create(r.Context(), access, request.Key, request.Title, request.GroupName, request.Icon, request.Fields)
			if err != nil {
				respondError(w, r, err)
				return
			}
			writeJSON(w, http.StatusCreated, fieldCollectionMap(collection))
			return
		}
		key := chi.URLParam(r, "key")
		if key == "" {
			writeAPIError(w, r, http.StatusBadRequest, "bad_request", "key is missing.", nil)
			return
		}
		collection, err := state.FieldCollections.Update(r.Context(), access, key, request.Title, request.GroupName, request.Icon, request.Fields)
		if err != nil {
			respondError(w, r, err)
			return
		}
		writeJSON(w, http.StatusOK, fieldCollectionMap(collection))
	}
}

// apiDeleteFieldCollection removes a definition.
func apiDeleteFieldCollection(state *service.AppState) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		_, access, ok := apiUser(state, w, r)
		if !ok {
			return
		}
		if state.FieldCollections == nil {
			writeAPIError(w, r, http.StatusNotImplemented, "unavailable", "Field collections are not enabled.", nil)
			return
		}
		key := chi.URLParam(r, "key")
		if key == "" {
			writeAPIError(w, r, http.StatusBadRequest, "bad_request", "key is missing.", nil)
			return
		}
		if err := state.FieldCollections.Delete(r.Context(), access, key); err != nil {
			respondError(w, r, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"ok": true})
	}
}

// registerFieldCollectionRoutes adds the endpoints.
func registerFieldCollectionRoutes(api chi.Router, state *service.AppState) {
	api.Get("/fieldcollections", apiListFieldCollections(state))
	api.Post("/fieldcollections", apiWithCSRF(state, apiSaveFieldCollection(state)))
	api.Put("/fieldcollections/{key}", apiWithCSRF(state, apiSaveFieldCollection(state)))
	api.Delete("/fieldcollections/{key}", apiWithCSRF(state, apiDeleteFieldCollection(state)))
}
