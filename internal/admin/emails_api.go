package admin

// Email sending endpoints (editor-style): POST /documents/{id}/email/
// send (publish right; body {test_to?} for a test send) and the log
// GET /emails, /emails/{id}, /emails/{id}/preview (settings.manage).

import (
	"errors"
	"io"
	"log/slog"
	"net/http"
	"regexp"
	"strconv"

	"github.com/go-chi/chi/v5"

	"github.com/TonkaGo/TonkaGoCore/internal/mail"
	"github.com/TonkaGo/TonkaGoCore/internal/service"
	"github.com/TonkaGo/TonkaGoCore/internal/store"
)

// apiSendEmail sends an email document.
func apiSendEmail(state *service.AppState) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		userID, access, ok := apiUser(state, w, r)
		if !ok {
			return
		}
		if state.Mails == nil {
			writeAPIError(w, r, http.StatusNotImplemented, "unavailable", "Mail delivery is not enabled.", nil)
			return
		}
		id, ok := apiID(w, r)
		if !ok {
			return
		}
		var request struct {
			TestTo string `json:"test_to"`
			// Recipients are the addresses the user confirmed; a
			// document changed by someone else in the meantime is
			// not sent.
			Recipients *service.ConfirmedRecipients `json:"recipients"`
		}
		if err := decodeJSON(r, &request); err != nil {
			writeAPIError(w, r, http.StatusBadRequest, "bad_request", "Invalid JSON.", nil)
			return
		}
		entry, err := state.Mails.SendDocument(r.Context(), access, userID, id, request.TestTo, request.Recipients)
		if err != nil {
			var unknown *mail.DeliveryUnknown
			if errors.As(err, &unknown) {
				slog.ErrorContext(r.Context(), "email delivery outcome unknown", "error", err)
				writeAPIError(w, r, http.StatusBadGateway, "delivery_unknown",
					"The delivery status is unclear. The email may have been delivered; trying again can create a duplicate.", nil)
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

// apiListEmailLog lists the send history, newest first: ?q= searches
// subject and addresses, ?before=<id> continues after a page, ?limit= is
// at most 500. X-Total-Count carries the number of matching mails.
func apiListEmailLog(state *service.AppState) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		_, access, ok := apiUser(state, w, r)
		if !ok {
			return
		}
		if state.Mails == nil {
			writeAPIError(w, r, http.StatusNotImplemented, "unavailable", "Mail delivery is not enabled.", nil)
			return
		}
		query := r.URL.Query()
		before, _ := strconv.ParseInt(query.Get("before"), 10, 64)
		limit, _ := strconv.Atoi(query.Get("limit"))
		entries, total, err := state.Mails.ListLog(r.Context(), access, store.EmailLogFilter{
			Search: query.Get("q"), Before: max(before, 0), Limit: limit,
		})
		if err != nil {
			respondError(w, r, err)
			return
		}
		w.Header().Set("X-Total-Count", strconv.FormatInt(total, 10))
		rows := make([]map[string]any, 0, len(entries))
		for _, entry := range entries {
			rows = append(rows, emailLogMap(entry))
		}
		writeJSON(w, http.StatusOK, rows)
	}
}

// emailLogEntry loads the entry of the request (nil: answer is written).
func emailLogEntry(state *service.AppState, w http.ResponseWriter, r *http.Request) *store.EmailLogEntry {
	_, access, ok := apiUser(state, w, r)
	if !ok {
		return nil
	}
	if state.Mails == nil {
		writeAPIError(w, r, http.StatusNotImplemented, "unavailable", "Mail delivery is not enabled.", nil)
		return nil
	}
	id, ok := apiID(w, r)
	if !ok {
		return nil
	}
	entry, err := state.Mails.LogEntry(r.Context(), access, id)
	if err != nil {
		respondError(w, r, err)
		return nil
	}
	return entry
}

// apiGetEmailLog returns one mail with its parameters and attachments.
func apiGetEmailLog(state *service.AppState) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		entry := emailLogEntry(state, w, r)
		if entry == nil {
			return
		}
		row := emailLogMap(*entry)
		row["params"] = entry.Params
		row["attachments"] = entry.Attachments
		writeJSON(w, http.StatusOK, row)
	}
}

// emailPreviewCSP shows the mail like a mail program: no scripts, forms,
// frames or windows, and no access to the studio session.
const emailPreviewCSP = "sandbox; default-src 'none'; img-src http: https: data:; style-src 'unsafe-inline' http: https:; font-src http: https: data:; frame-ancestors 'self'"

var emailHead = regexp.MustCompile(`(?i)<head[^>]*>`)

// emailPreviewHTML opens links in a new window, which the sandbox
// blocks: a click in the preview never reaches a page behind a link.
func emailPreviewHTML(body string) string {
	const base = `<base target="_blank">`
	if at := emailHead.FindStringIndex(body); at != nil {
		return body[:at[1]] + base + body[at[1]:]
	}
	return "<!doctype html>" + base + body
}

// apiPreviewEmailLog renders the stored HTML of one mail.
func apiPreviewEmailLog(state *service.AppState) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		entry := emailLogEntry(state, w, r)
		if entry == nil {
			return
		}
		w.Header().Set("Content-Security-Policy", emailPreviewCSP)
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("Referrer-Policy", "no-referrer")
		_, _ = io.WriteString(w, emailPreviewHTML(entry.HTML))
	}
}

func emailLogMap(entry store.EmailLogEntry) map[string]any {
	row := map[string]any{
		"id":          entry.ID,
		"document_id": entry.DocumentID,
		"subject":     entry.Subject,
		"sender":      entry.Sender,
		"recipients":  entry.Recipients,
		"reply_to":    entry.ReplyTo,
		"cc":          entry.Cc,
		"bcc":         entry.Bcc,
		"has_content": entry.HasContent,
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
	api.Get("/emails/{id}", apiGetEmailLog(state))
	api.Get("/emails/{id}/preview", apiPreviewEmailLog(state))
}
