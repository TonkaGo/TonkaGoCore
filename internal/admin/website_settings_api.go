package admin

// Website settings admin API (typed, site-scoped editor values):
// reads and writes need settings.manage — there is no public
// endpoint, templates reach values only through the render view.

import (
	"net/http"
	"strconv"

	"github.com/go-chi/chi/v5"

	"github.com/TonkaGo/TonkaGoCore/internal/service"
	"github.com/TonkaGo/TonkaGoCore/internal/store"
)

func websiteSettingMap(row *store.WebsiteSetting) map[string]any {
	var language any
	if row.Language != nil {
		language = *row.Language
	}
	return map[string]any{
		"id":         row.ID,
		"site_id":    row.SiteID,
		"name":       row.Name,
		"type":       row.Type,
		"language":   language,
		"value":      row.Value,
		"created_at": row.CreatedAt.Time.Format("2006-01-02T15:04:05Z"),
		"updated_at": row.UpdatedAt.Time.Format("2006-01-02T15:04:05Z"),
	}
}

// apiListWebsiteSettings lists the settings of a site (with the
// global rows merged in, site_id null marks them).
func apiListWebsiteSettings(state *service.AppState) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		_, access, ok := apiUser(state, w, r)
		if !ok {
			return
		}
		var siteID *int64
		if raw := r.URL.Query().Get("site_id"); raw != "" {
			parsed, err := strconv.ParseInt(raw, 10, 64)
			if err != nil || parsed < 1 {
				writeAPIError(w, http.StatusBadRequest, "bad_request", "site_id muss eine positive Zahl sein.", nil)
				return
			}
			siteID = &parsed
		}
		rows, err := state.WebsiteSettings.List(r.Context(), access, siteID)
		if err != nil {
			respondError(w, r, err)
			return
		}
		payload := make([]map[string]any, 0, len(rows))
		for index := range rows {
			payload = append(payload, websiteSettingMap(&rows[index]))
		}
		writeJSON(w, http.StatusOK, map[string]any{"settings": payload})
	}
}

// apiSaveWebsiteSetting creates (no id) or updates (id) one setting.
func apiSaveWebsiteSetting(state *service.AppState) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		_, access, ok := apiUser(state, w, r)
		if !ok {
			return
		}
		var request struct {
			ID       int64  `json:"id"`
			SiteID   *int64 `json:"site_id"`
			Name     string `json:"name"`
			Type     string `json:"type"`
			Language string `json:"language"`
			Value    string `json:"value"`
		}
		if err := decodeJSON(r, &request); err != nil {
			writeAPIError(w, http.StatusBadRequest, "bad_request", "Ungültiges JSON.", nil)
			return
		}
		if chi.URLParam(r, "id") != "" {
			parsed, err := strconv.ParseInt(chi.URLParam(r, "id"), 10, 64)
			if err != nil || parsed < 1 {
				writeAPIError(w, http.StatusBadRequest, "bad_request", "id muss eine positive Zahl sein.", nil)
				return
			}
			request.ID = parsed
		}
		row, err := state.WebsiteSettings.Set(r.Context(), access, request.ID, request.SiteID, request.Name, request.Type, request.Language, request.Value)
		if err != nil {
			respondError(w, r, err)
			return
		}
		status := http.StatusOK
		if request.ID == 0 {
			status = http.StatusCreated
		}
		writeJSON(w, status, websiteSettingMap(row))
	}
}

// apiDeleteWebsiteSetting removes one setting.
func apiDeleteWebsiteSetting(state *service.AppState) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		_, access, ok := apiUser(state, w, r)
		if !ok {
			return
		}
		id, ok := apiID(w, r)
		if !ok {
			return
		}
		if err := state.WebsiteSettings.Delete(r.Context(), access, id); err != nil {
			respondError(w, r, err)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}
}

// registerWebsiteSettingRoutes adds the website-settings endpoints.
func registerWebsiteSettingRoutes(api chi.Router, state *service.AppState) {
	api.Get("/website-settings", apiListWebsiteSettings(state))
	api.Post("/website-settings", apiWithCSRF(state, apiSaveWebsiteSetting(state)))
	api.Put("/website-settings/{id}", apiWithCSRF(state, apiSaveWebsiteSetting(state)))
	api.Delete("/website-settings/{id}", apiWithCSRF(state, apiDeleteWebsiteSetting(state)))
}
