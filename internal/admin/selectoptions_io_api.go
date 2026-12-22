package admin

// Select option list import/export endpoints backing the "Mehr"
// menu of the select options editor (mirrors the class io).

import (
	"encoding/json"
	"net/http"

	"github.com/go-chi/chi/v5"

	"github.com/TonkaGo/TonkaGoCore/internal/service"
)

func apiExportSelectOption(state *service.AppState) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		_, access, ok := apiUser(state, w, r)
		if !ok {
			return
		}
		if state.SelectOptions == nil {
			writeAPIError(w, r, http.StatusServiceUnavailable, "unavailable", "Not available.", nil)
			return
		}
		exported, err := state.SelectOptions.ExportList(r.Context(), access, chi.URLParam(r, "key"))
		if err != nil {
			respondError(w, r, err)
			return
		}
		payload := map[string]any{
			"kind":             "tonkago.selectoption",
			"version":          1,
			"key":              exported.Key,
			"title":            exported.Title,
			"group_name":       exported.GroupName,
			"admin_only":       exported.AdminOnly,
			"options":          json.RawMessage(exported.Options),
			"source_class_key": exported.SourceClassKey,
			"source_field":     exported.SourceField,
			"source_filter":    json.RawMessage(exported.SourceFilter),
		}
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		w.Header().Set("Content-Disposition",
			`attachment; filename="selectoption-`+exported.Key+`.json"`)
		_ = json.NewEncoder(w).Encode(payload)
	}
}

func apiImportSelectOption(state *service.AppState) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		_, access, ok := apiUser(state, w, r)
		if !ok {
			return
		}
		if state.SelectOptions == nil {
			writeAPIError(w, r, http.StatusServiceUnavailable, "unavailable", "Not available.", nil)
			return
		}
		var request struct {
			Kind           string          `json:"kind"`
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
		if request.Kind != "" && request.Kind != "tonkago.selectoption" {
			writeAPIError(w, r, http.StatusBadRequest, "bad_request", "kind must be tonkago.selectoption.", nil)
			return
		}
		if len(request.Options) == 0 {
			writeAPIError(w, r, http.StatusBadRequest, "bad_request", "options are required", nil)
			return
		}
		list, err := state.SelectOptions.ImportList(r.Context(), access, request.Key, request.Title, request.GroupName, request.AdminOnly, request.Options, request.SourceClassKey, request.SourceField, request.SourceFilter)
		if err != nil {
			respondError(w, r, err)
			return
		}
		writeJSON(w, http.StatusCreated, map[string]any{
			"imported": true,
			"key":      list.Key,
			"title":    list.Title,
		})
	}
}

func apiResolvedSelectOptions(state *service.AppState) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		_, access, ok := apiUser(state, w, r)
		if !ok {
			return
		}
		if state.SelectOptions == nil {
			writeAPIError(w, r, http.StatusServiceUnavailable, "unavailable", "Not available.", nil)
			return
		}
		options, err := state.SelectOptions.ResolvedOptions(r.Context(), access, chi.URLParam(r, "key"))
		if err != nil {
			respondError(w, r, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"options": options})
	}
}

// registerSelectOptionIORoutes adds the import/export endpoints.
func registerSelectOptionIORoutes(api chi.Router, state *service.AppState) {
	api.Get("/select-options/{key}/export", apiExportSelectOption(state))
	api.Get("/select-options/{key}/resolved", apiResolvedSelectOptions(state))
	api.Post("/select-options/import", apiWithCSRF(state, apiImportSelectOption(state)))
}
