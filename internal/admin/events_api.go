package admin

// Studio event stream (Mercure-style server-sent events) and the
// background job endpoints: GET /admin/api/v1/events (session required,
// streams every hub event as JSON lines), GET /admin/api/v1/jobs and
// POST /admin/api/v1/jobs/{id}/cancel.

import (
	"encoding/json"
	"fmt"
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/tonkago/tonkago/internal/service"
)

// apiEvents streams the hub events as SSE; closed when the client goes
// away or the hub is closed. A heartbeat keeps proxies from closing the
// idle connection.
func apiEvents(state *service.AppState) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if _, _, ok := apiUser(state, w, r); !ok {
			return
		}
		if state.Events == nil {
			writeAPIError(w, http.StatusNotImplemented, "unavailable", "Event-Stream ist nicht aktiv.", nil)
			return
		}
		flusher, ok := w.(http.Flusher)
		if !ok {
			writeAPIError(w, http.StatusInternalServerError, "internal_error", "Streaming wird nicht unterstützt.", nil)
			return
		}
		w.Header().Set("Content-Type", "text/event-stream; charset=utf-8")
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("X-Accel-Buffering", "no")
		w.WriteHeader(http.StatusOK)
		flusher.Flush()

		subscription, events := state.Events.Subscribe()
		defer state.Events.Unsubscribe(subscription)
		heartbeat := time.NewTicker(15 * time.Second)
		defer heartbeat.Stop()

		for {
			select {
			case <-r.Context().Done():
				return
			case event, open := <-events:
				if !open {
					return
				}
				payload, err := json.Marshal(event)
				if err != nil {
					continue
				}
				if _, err := fmt.Fprintf(w, "data: %s\n\n", payload); err != nil {
					return
				}
				flusher.Flush()
			case <-heartbeat.C:
				if _, err := fmt.Fprint(w, ": ping\n\n"); err != nil {
					return
				}
				flusher.Flush()
			}
		}
	}
}

// apiListJobs returns the current job list.
func apiListJobs(state *service.AppState) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if _, _, ok := apiUser(state, w, r); !ok {
			return
		}
		if state.Jobs == nil {
			writeAPIError(w, http.StatusNotImplemented, "unavailable", "Jobs sind nicht aktiv.", nil)
			return
		}
		writeJSON(w, http.StatusOK, state.Jobs.List())
	}
}

// apiCancelJob cancels a running job.
func apiCancelJob(state *service.AppState) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if _, _, ok := apiUser(state, w, r); !ok {
			return
		}
		if state.Jobs == nil {
			writeAPIError(w, http.StatusNotImplemented, "unavailable", "Jobs sind nicht aktiv.", nil)
			return
		}
		id := chi.URLParam(r, "id")
		if !state.Jobs.Cancel(id) {
			writeAPIError(w, http.StatusNotFound, "not_found", "Job nicht gefunden oder nicht lauffähig.", nil)
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"id": id, "cancelled": true})
	}
}
