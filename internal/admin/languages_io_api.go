package admin

// Language import/export endpoints backing the "Mehr" menu of
// the language editor (mirrors the class/fieldcollection io).

import (
	"encoding/json"
	"net/http"

	"github.com/go-chi/chi/v5"

	"github.com/TonkaGo/TonkaGoCore/internal/core"
	"github.com/TonkaGo/TonkaGoCore/internal/service"
)

func apiExportLanguage(state *service.AppState) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if _, _, ok := apiUser(state, w, r); !ok {
			return
		}
		if state.Languages == nil {
			writeAPIError(w, r, http.StatusServiceUnavailable, "unavailable", "Not available.", nil)
			return
		}
		language, err := state.Languages.ExportLanguage(r.Context(), chi.URLParam(r, "code"))
		if err != nil {
			respondError(w, r, err)
			return
		}
		payload := map[string]any{
			"kind":         "tonkago.language",
			"version":      1,
			"code":         language.Code,
			"name":         language.Name,
			"is_default":   language.IsDefault,
			"active":       language.Active,
			"fallbacks":    language.Fallbacks,
			"is_mandatory": language.IsMandatory,
		}
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		w.Header().Set("Content-Disposition",
			`attachment; filename="language-`+language.Code+`.json"`)
		_ = json.NewEncoder(w).Encode(payload)
	}
}

func apiImportLanguage(state *service.AppState) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		_, access, ok := apiUser(state, w, r)
		if !ok {
			return
		}
		if state.Languages == nil {
			writeAPIError(w, r, http.StatusServiceUnavailable, "unavailable", "Not available.", nil)
			return
		}
		var request struct {
			Kind        string   `json:"kind"`
			Code        string   `json:"code"`
			Name        string   `json:"name"`
			IsDefault   bool     `json:"is_default"`
			Active      bool     `json:"active"`
			Fallbacks   []string `json:"fallbacks"`
			IsMandatory bool     `json:"is_mandatory"`
		}
		if err := decodeJSON(r, &request); err != nil {
			writeAPIError(w, r, http.StatusBadRequest, "bad_request", "Invalid JSON.", nil)
			return
		}
		if request.Kind != "" && request.Kind != "tonkago.language" {
			writeAPIError(w, r, http.StatusBadRequest, "bad_request", "kind must be tonkago.language.", nil)
			return
		}
		if request.Code == "" {
			writeAPIError(w, r, http.StatusBadRequest, "bad_request", "code is required", nil)
			return
		}
		language, err := state.Languages.ImportLanguage(r.Context(), access, core.Language{
			Code: request.Code, Name: request.Name, IsDefault: request.IsDefault,
			Active: request.Active, Fallbacks: request.Fallbacks, IsMandatory: request.IsMandatory,
		})
		if err != nil {
			respondError(w, r, err)
			return
		}
		writeJSON(w, http.StatusCreated, map[string]any{
			"imported": true,
			"code":     language.Code,
			"name":     language.Name,
		})
	}
}

// registerLanguageIORoutes adds the import/export endpoints.
func registerLanguageIORoutes(api chi.Router, state *service.AppState) {
	api.Get("/languages/{code}/export", apiExportLanguage(state))
	api.Post("/languages/import", apiWithCSRF(state, apiImportLanguage(state)))
}
