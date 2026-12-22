package admin

// Field collection import/export endpoints backing the "Mehr"
// menu of the field collection editor footer (mirrors the class
// import/export): GET /fieldcollections/{key}/export downloads
// the portable document, POST /fieldcollections/import creates
// or updates a collection from it.

import (
	"encoding/json"
	"net/http"

	"github.com/go-chi/chi/v5"

	"github.com/TonkaGo/TonkaGoCore/internal/service"
)

func apiExportFieldCollection(state *service.AppState) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		_, access, ok := apiUser(state, w, r)
		if !ok {
			return
		}
		if state.FieldCollections == nil {
			writeAPIError(w, r, http.StatusServiceUnavailable, "unavailable", "Not available.", nil)
			return
		}
		exported, err := state.FieldCollections.Export(r.Context(), access, chi.URLParam(r, "key"))
		if err != nil {
			respondError(w, r, err)
			return
		}
		payload := map[string]any{
			"kind":       "tonkago.fieldcollection",
			"version":    1,
			"key":        exported.Key,
			"title":      exported.Title,
			"group_name": exported.GroupName,
			"icon":       exported.Icon,
			"fields":     json.RawMessage(exported.Fields),
		}
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		w.Header().Set("Content-Disposition",
			`attachment; filename="fieldcollection-`+exported.Key+`.json"`)
		_ = json.NewEncoder(w).Encode(payload)
	}
}

func apiImportFieldCollection(state *service.AppState) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		_, access, ok := apiUser(state, w, r)
		if !ok {
			return
		}
		if state.FieldCollections == nil {
			writeAPIError(w, r, http.StatusServiceUnavailable, "unavailable", "Not available.", nil)
			return
		}
		var request struct {
			Kind      string          `json:"kind"`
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
		if request.Kind != "" && request.Kind != "tonkago.fieldcollection" {
			writeAPIError(w, r, http.StatusBadRequest, "bad_request", "kind must be tonkago.fieldcollection.", nil)
			return
		}
		if len(request.Fields) == 0 {
			writeAPIError(w, r, http.StatusBadRequest, "bad_request", "fields are required", nil)
			return
		}
		collection, err := state.FieldCollections.ImportCollection(r.Context(), access, request.Key, request.Title, request.GroupName, request.Icon, request.Fields)
		if err != nil {
			respondError(w, r, err)
			return
		}
		writeJSON(w, http.StatusCreated, map[string]any{
			"imported": true,
			"key":      collection.Key,
			"title":    collection.Title,
		})
	}
}

// registerFieldCollectionIORoutes adds the import/export endpoints.
func registerFieldCollectionIORoutes(api chi.Router, state *service.AppState) {
	api.Get("/fieldcollections/{key}/export", apiExportFieldCollection(state))
	api.Post("/fieldcollections/import", apiWithCSRF(state, apiImportFieldCollection(state)))
}
