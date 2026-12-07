package admin

// Email sending endpoints (editor-style): POST /documents/{id}/email/
// send (publish right; body {test_to?} for a test send) and the log
// GET /emails (settings.manage).

import (
	"errors"
	"log/slog"
	"net/http"

	"github.com/go-chi/chi/v5"

	"github.com/tonkago/tonkago/internal/mail"
	"github.com/tonkago/tonkago/internal/service"
	"github.com/tonkago/tonkago/internal/store"
)

// apiSendEmail sends an email document.
func apiSendEmail(state *service.AppState) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		userID, access, ok := apiUser(state, w, r)
		if !ok {
			return
		}
		if state.Mails == nil {
			writeAPIError(w, http.StatusNotImplemented, "unavailable", "Mailversand nicht aktiv.", nil)
			return
		}
		id, ok := apiID(w, r)
		if !ok {
			return
		}
		var request struct {
			TestTo string `json:"test_to"`
		}
		if err := decodeJSON(r, &request); err != nil {
			writeAPIError(w, http.StatusBadRequest, "bad_request", "Ungültiges JSON.", nil)
			return
		}
		entry, err := state.Mails.SendDocument(r.Context(), access, userID, id, request.TestTo)
		if err != nil {
			var unknown *mail.DeliveryUnknown
			if errors.As(err, &unknown) {
				slog.ErrorContext(r.Context(), "email delivery outcome unknown", "error", err)
				writeAPIError(w, http.StatusBadGateway, "delivery_unknown",
					"Der Versandstatus ist unklar. Die E-Mail wurde möglicherweise zugestellt; ein erneuter Versuch kann ein Duplikat erzeugen.", nil)
				return
			}
			respondError(w, r, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{
			"id": entry.ID, "status": entry.Status, "recipients": entry.Recipients,
		})
	}
}

// apiListEmailLog lists the send history.
func apiListEmailLog(state *service.AppState) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		_, access, ok := apiUser(state, w, r)
		if !ok {
			return
		}
		if state.Mails == nil {
			writeAPIError(w, http.StatusNotImplemented, "unavailable", "Mailversand nicht aktiv.", nil)
			return
		}
		entries, err := state.Mails.ListLog(r.Context(), access)
		if err != nil {
			respondError(w, r, err)
			return
		}
		rows := make([]map[string]any, 0, len(entries))
		for _, entry := range entries {
			rows = append(rows, emailLogMap(entry))
		}
		writeJSON(w, http.StatusOK, rows)
	}
}

func emailLogMap(entry store.EmailLogEntry) map[string]any {
	row := map[string]any{
		"id":          entry.ID,
		"document_id": entry.DocumentID,
		"subject":     entry.Subject,
		"recipients":  entry.Recipients,
		"status":      entry.Status,
		"sent_at":     entry.SentAt,
	}
	if entry.Error != "" {
		row["error"] = entry.Error
	}
	if entry.SentBy != nil {
		row["sent_by"] = *entry.SentBy
	}
	if entry.ActorKind != nil {
		row["actor_kind"] = *entry.ActorKind
	}
	return row
}

// registerEmailRoutes adds the email endpoints.
func registerEmailRoutes(api chi.Router, state *service.AppState) {
	api.Post("/documents/{id}/email/send", apiWithCSRF(state, apiSendEmail(state)))
	api.Get("/emails", apiListEmailLog(state))
}
