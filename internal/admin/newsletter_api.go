package admin

import (
	"encoding/json"
	"net/http"
	"strconv"

	"github.com/go-chi/chi/v5"

	"github.com/tonkago/tonkago/internal/core"
	"github.com/tonkago/tonkago/internal/service"
)

type newsletterSelectionRequest struct {
	ClassID     int64           `json:"class_id"`
	EmailField  string          `json:"email_field"`
	Published   *bool           `json:"published"`
	Data        json.RawMessage `json:"data"`
	Fingerprint string          `json:"fingerprint"`
}

func newsletterFilter(id int64, request newsletterSelectionRequest) service.NewsletterRecipientFilter {
	return service.NewsletterRecipientFilter{
		DocumentID: id, ClassID: request.ClassID, EmailField: request.EmailField,
		Published: request.Published, Data: request.Data,
	}
}

func newsletterPreviewResponse(preview service.NewsletterRecipientPreview) (map[string]any, error) {
	fingerprint, err := preview.Fingerprint()
	if err != nil {
		return nil, err
	}
	recipients := make([]map[string]any, 0, len(preview.Recipients))
	for _, recipient := range preview.Recipients {
		recipients = append(recipients, map[string]any{
			"object_id": recipient.Object.ID, "path": recipient.Object.Path, "email": recipient.Email,
		})
	}
	excluded := make([]map[string]any, 0, len(preview.Excluded))
	for _, item := range preview.Excluded {
		excluded = append(excluded, map[string]any{"object_id": item.ID, "path": item.Path, "reason": item.Reason})
	}
	duplicates := make([]map[string]any, 0, len(preview.Duplicates))
	for _, duplicate := range preview.Duplicates {
		objects := make([]map[string]any, 0, len(duplicate.Objects))
		for _, object := range duplicate.Objects {
			objects = append(objects, map[string]any{"object_id": object.ID, "path": object.Path})
		}
		duplicates = append(duplicates, map[string]any{"email": duplicate.Email, "objects": objects})
	}
	return map[string]any{"site_id": preview.SiteID, "fingerprint": fingerprint, "recipients": recipients, "excluded": excluded, "duplicates": duplicates}, nil
}

func apiNewsletterSelection(state *service.AppState, start bool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		_, access, ok := apiUser(state, w, r)
		if !ok {
			return
		}
		if !access.HasPermission(service.PermissionNewslettersManage) {
			respondError(w, r, core.ErrForbidden)
			return
		}
		if state.NewsletterSelector == nil || start && state.NewsletterCampaigns == nil {
			writeAPIError(w, http.StatusNotImplemented, "unavailable", "Newsletter ist noch nicht verfügbar.", nil)
			return
		}
		id, ok := apiID(w, r)
		if !ok {
			return
		}
		var request newsletterSelectionRequest
		if err := decodeJSON(r, &request); err != nil {
			writeAPIError(w, http.StatusBadRequest, "bad_request", "Ungültiges JSON.", nil)
			return
		}
		filter := newsletterFilter(id, request)
		if start {
			campaignID, _, err := state.NewsletterCampaigns.Start(r.Context(), access, filter, request.Fingerprint)
			if err != nil {
				respondError(w, r, err)
				return
			}
			writeJSON(w, http.StatusCreated, map[string]any{"id": campaignID})
			return
		}
		preview, err := state.NewsletterSelector.Preview(r.Context(), access, filter)
		if err != nil {
			respondError(w, r, err)
			return
		}
		response, err := newsletterPreviewResponse(preview)
		if err != nil {
			respondError(w, r, err)
			return
		}
		writeJSON(w, http.StatusOK, response)
	}
}

func apiNewsletterManagement(state *service.AppState, action string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		_, access, ok := apiUser(state, w, r)
		if !ok {
			return
		}
		if !access.HasPermission(service.PermissionNewslettersManage) {
			respondError(w, r, core.ErrForbidden)
			return
		}
		if state.NewsletterManagement == nil {
			writeAPIError(w, http.StatusNotImplemented, "unavailable", "Newsletter ist noch nicht verfügbar.", nil)
			return
		}
		id, ok := apiID(w, r)
		if !ok {
			return
		}
		switch action {
		case "list":
			campaigns, err := state.NewsletterManagement.List(r.Context(), access, id)
			if err != nil {
				respondError(w, r, err)
				return
			}
			writeJSON(w, http.StatusOK, campaigns)
		case "get":
			campaign, err := state.NewsletterManagement.Campaign(r.Context(), access, id, false)
			if err != nil {
				respondError(w, r, err)
				return
			}
			writeJSON(w, http.StatusOK, campaign)
		case "pause", "resume":
			var err error
			if action == "pause" {
				err = state.NewsletterManagement.Pause(r.Context(), access, id)
			} else {
				err = state.NewsletterManagement.Resume(r.Context(), access, id)
			}
			if err != nil {
				respondError(w, r, err)
				return
			}
			writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
		case "retry":
			deliveryID, err := strconv.ParseInt(chi.URLParam(r, "deliveryID"), 10, 64)
			if err != nil || deliveryID < 1 {
				respondError(w, r, core.ErrNotFound)
				return
			}
			var request struct {
				AcknowledgeDuplicate bool `json:"acknowledge_duplicate"`
			}
			if err := decodeJSON(r, &request); err != nil {
				writeAPIError(w, http.StatusBadRequest, "bad_request", "Ungültiges JSON.", nil)
				return
			}
			if err := state.NewsletterManagement.Retry(r.Context(), access, id, deliveryID, request.AcknowledgeDuplicate); err != nil {
				respondError(w, r, err)
				return
			}
			writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
		}
	}
}

func registerNewsletterRoutes(api chi.Router, state *service.AppState) {
	api.Post("/documents/{id}/newsletters/preview", apiWithCSRF(state, apiNewsletterSelection(state, false)))
	api.Post("/documents/{id}/newsletters", apiWithCSRF(state, apiNewsletterSelection(state, true)))
	api.Get("/documents/{id}/newsletters", apiNewsletterManagement(state, "list"))
	api.Get("/newsletters/{id}", apiNewsletterManagement(state, "get"))
	api.Post("/newsletters/{id}/pause", apiWithCSRF(state, apiNewsletterManagement(state, "pause")))
	api.Post("/newsletters/{id}/resume", apiWithCSRF(state, apiNewsletterManagement(state, "resume")))
	api.Post("/newsletters/{id}/deliveries/{deliveryID}/retry", apiWithCSRF(state, apiNewsletterManagement(state, "retry")))
}
