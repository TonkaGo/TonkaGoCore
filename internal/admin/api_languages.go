package admin

import (
	"net/http"
	"strings"

	"github.com/go-chi/chi/v5"

	"github.com/TonkaGo/TonkaGoCore/internal/core"
	"github.com/TonkaGo/TonkaGoCore/internal/service"
)

// --- languages ---

func languageMap(language core.Language) map[string]any {
	if language.Fallbacks == nil {
		language.Fallbacks = []string{}
	}
	return map[string]any{
		"code":         language.Code,
		"name":         language.Name,
		"is_default":   language.IsDefault,
		"active":       language.Active,
		"fallbacks":    language.Fallbacks,
		"is_mandatory": language.IsMandatory,
	}
}

func apiListLanguages(state *service.AppState) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if _, _, ok := apiUser(state, w, r); !ok {
			return
		}
		languages, err := state.Languages.List(r.Context())
		if err != nil {
			respondError(w, r, err)
			return
		}
		rows := make([]map[string]any, 0, len(languages))
		for _, language := range languages {
			rows = append(rows, languageMap(language))
		}
		writeJSON(w, http.StatusOK, rows)
	}
}

func apiCreateLanguage(state *service.AppState) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		_, access, ok := apiUser(state, w, r)
		if !ok {
			return
		}
		var request struct {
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
		created, err := state.Languages.Create(r.Context(), access, core.Language{
			Code:        strings.ToLower(strings.TrimSpace(request.Code)),
			Name:        request.Name,
			IsDefault:   request.IsDefault,
			Active:      request.Active,
			Fallbacks:   request.Fallbacks,
			IsMandatory: request.IsMandatory,
		})
		if err != nil {
			respondError(w, r, err)
			return
		}
		writeJSON(w, http.StatusCreated, languageMap(created))
	}
}

func apiUpdateLanguage(state *service.AppState) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		_, access, ok := apiUser(state, w, r)
		if !ok {
			return
		}
		code := chi.URLParam(r, "code")
		var request struct {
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
		updated, err := state.Languages.Update(r.Context(), access, code, core.Language{
			Name:        request.Name,
			IsDefault:   request.IsDefault,
			Active:      request.Active,
			Fallbacks:   request.Fallbacks,
			IsMandatory: request.IsMandatory,
		})
		if err != nil {
			respondError(w, r, err)
			return
		}
		writeJSON(w, http.StatusOK, languageMap(updated))
	}
}

func apiDeleteLanguage(state *service.AppState) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		_, access, ok := apiUser(state, w, r)
		if !ok {
			return
		}
		if err := state.Languages.Delete(r.Context(), access, chi.URLParam(r, "code")); err != nil {
			respondError(w, r, err)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}
}
