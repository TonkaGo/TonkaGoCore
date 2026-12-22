package admin

import (
	"fmt"
	"net/http"

	"github.com/go-chi/chi/v5"

	"github.com/TonkaGo/TonkaGoCore/internal/core"
	"github.com/TonkaGo/TonkaGoCore/internal/service"
)

// --- settings and translations ---

func apiSettingsCatalog(state *service.AppState) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		_, access, ok := apiUser(state, w, r)
		if !ok {
			return
		}
		catalog, err := state.Settings.Catalog(r.Context())
		if err != nil {
			respondError(w, r, err)
			return
		}
		for _, row := range catalog {
			if label, ok := row["label"].(string); ok {
				row["label"] = localize(r, label)
			}
		}
		// Non-managers only receive the few catalog values the studio
		// reads for everyone (tree pager, autosave); everything else,
		// including mail.debug_to, stays reserved to settings managers.
		if !access.IsAdmin && !access.HasPermission(service.PermissionSettingsManage) {
			allowed := map[string]bool{"tree.page_size": true, "documents.autosave_enabled": true}
			rows := make([]map[string]any, 0, len(catalog))
			for _, row := range catalog {
				if key, _ := row["key"].(string); allowed[key] {
					rows = append(rows, row)
				}
			}
			catalog = rows
		}
		if state.Config.StudioStyles.Fixed {
			for _, row := range catalog {
				if row["key"] == "studio.style" {
					row["effective_source"] = "env"
				}
			}
		}
		// The debug mail redirect shows its effective source (ENV wins
		// over the studio value); nil-safe for test states without a
		// mail service.
		if state.Mails != nil {
			if recipients, source, redirectErr := state.Mails.DebugRedirectSource(r.Context()); redirectErr == nil && len(recipients) > 0 {
				for _, row := range catalog {
					if row["key"] == "mail.debug_to" {
						row["effective_source"] = source
					}
				}
			}
		}
		writeJSON(w, http.StatusOK, catalog)
	}
}

func apiUpdateSetting(state *service.AppState) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		_, access, ok := apiUser(state, w, r)
		if !ok {
			return
		}
		key := chi.URLParam(r, "key")
		var request struct {
			Value any `json:"value"`
		}
		if err := decodeJSON(r, &request); err != nil {
			writeAPIError(w, r, http.StatusBadRequest, "bad_request", "Invalid JSON.", nil)
			return
		}
		if err := state.Settings.UpdateSetting(r.Context(), access, key, request.Value); err != nil {
			respondError(w, r, err)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}
}

func apiListTranslations(state *service.AppState) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if _, _, ok := apiUser(state, w, r); !ok {
			return
		}
		if r.URL.Query().Get("domains") == "true" {
			translations, err := state.Settings.Translations(r.Context())
			if err != nil {
				respondError(w, r, err)
				return
			}
			domains := []string{"messages", "studio"}
			seen := map[string]bool{"messages": true, "studio": true}
			for _, row := range translations {
				if !seen[row.Domain] {
					domains = append(domains, row.Domain)
					seen[row.Domain] = true
				}
			}
			writeJSON(w, http.StatusOK, domains)
			return
		}
		domain := r.URL.Query().Get("domain")
		if domain == "" {
			domain = "messages"
		}
		if language := r.URL.Query().Get("language"); language != "" {
			translations, err := state.Settings.TranslationsByLanguage(r.Context(), language)
			if err != nil {
				respondError(w, r, err)
				return
			}
			rows := make([]map[string]any, 0, len(translations))
			for _, translation := range translations {
				if translation.Domain != domain {
					continue
				}
				rows = append(rows, map[string]any{
					"domain":   translation.Domain,
					"key":      translation.Key,
					"language": translation.Language,
					"text":     translation.Text,
				})
			}
			writeJSON(w, http.StatusOK, rows)
			return
		}
		translations, err := state.Settings.Translations(r.Context())
		if err != nil {
			respondError(w, r, err)
			return
		}
		rows := make([]map[string]any, 0, len(translations))
		for _, translation := range translations {
			if translation.Domain != domain {
				continue
			}
			rows = append(rows, map[string]any{
				"domain":   translation.Domain,
				"key":      translation.Key,
				"language": translation.Language,
				"text":     translation.Text,
			})
		}
		writeJSON(w, http.StatusOK, rows)
	}
}

func apiUpsertTranslation(state *service.AppState) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		_, access, ok := apiUser(state, w, r)
		if !ok {
			return
		}
		var request struct {
			Domain   string `json:"domain"`
			Key      string `json:"key"`
			Language string `json:"language"`
			Text     string `json:"text"`
		}
		if err := decodeJSON(r, &request); err != nil {
			writeAPIError(w, r, http.StatusBadRequest, "bad_request", "Invalid JSON.", nil)
			return
		}
		if err := state.Settings.UpsertTranslation(r.Context(), access, core.Translation{
			Domain:   request.Domain,
			Key:      request.Key,
			Language: request.Language,
			Text:     request.Text,
		}); err != nil {
			respondError(w, r, err)
			return
		}
		if state.Cache != nil {
			if err := state.Cache.InvalidateTags(r.Context(), "ssr"); err != nil {
				respondError(w, r, fmt.Errorf("translation saved but cache invalidation failed: %w", err))
				return
			}
		}
		w.WriteHeader(http.StatusNoContent)
	}
}

func apiDeleteTranslation(state *service.AppState) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		_, access, ok := apiUser(state, w, r)
		if !ok {
			return
		}
		key := chi.URLParam(r, "key")
		if key == "" {
			key = r.URL.Query().Get("key")
		}
		// Catalog keys are managed by the shipped catalogs: they can be
		// translated but never deleted (the shipped value stays the
		// fallback).
		catalogRows, err := service.ShippedCatalogRows(state.TranslationCatalogs, state.Bricks.Types())
		if err != nil {
			respondError(w, r, err)
			return
		}
		domain := r.URL.Query().Get("domain")
		if domain == "" {
			domain = "messages"
		}
		for _, row := range catalogRows {
			if row.Domain == domain && row.Key == key {
				writeAPIError(w, r, http.StatusConflict, "conflict", "Catalog keys cannot be deleted.", nil)
				return
			}
		}
		if err := state.Settings.DeleteTranslation(r.Context(), access, key, r.URL.Query().Get("domain")); err != nil {
			respondError(w, r, err)
			return
		}
		if state.Cache != nil {
			if err := state.Cache.InvalidateTags(r.Context(), "ssr"); err != nil {
				respondError(w, r, fmt.Errorf("translation deleted but cache invalidation failed: %w", err))
				return
			}
		}
		w.WriteHeader(http.StatusNoContent)
	}
}
