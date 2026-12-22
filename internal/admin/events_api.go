package admin

// Studio event stream (Mercure-style server-sent events) and the
// background job endpoints: GET /admin/api/v1/events (session required,
// streams every hub event as JSON lines), GET /admin/api/v1/jobs and
// POST /admin/api/v1/jobs/{id}/cancel.

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/TonkaGo/TonkaGoCore/internal/core"
	"github.com/TonkaGo/TonkaGoCore/internal/events"
	"github.com/TonkaGo/TonkaGoCore/internal/jobs"
	"github.com/TonkaGo/TonkaGoCore/internal/service"
)

// apiEvents streams the hub events as SSE; closed when the client goes
// away or the hub is closed. A heartbeat keeps proxies from closing the
// idle connection.
func apiEvents(state *service.AppState) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		_, access, ok := apiUser(state, w, r)
		if !ok {
			return
		}
		if state.Events == nil {
			writeAPIError(w, r, http.StatusNotImplemented, "unavailable", "The event stream is not enabled.", nil)
			return
		}
		flusher, ok := w.(http.Flusher)
		if !ok {
			writeAPIError(w, r, http.StatusInternalServerError, "internal_error", "Streaming is not supported.", nil)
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

		// Events carry element ids only; restricted subscribers receive
		// only events whose element they may view (path resolved once
		// per event), without the event payload.
		for {
			select {
			case <-r.Context().Done():
				return
			case event, open := <-events:
				if !open {
					return
				}
				if !eventVisible(state, access, event) {
					continue
				}
				if !access.IsAdmin {
					event.Data = nil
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
				// Reload the subscriber's rights on every
				// heartbeat: an open stream must not keep
				// yesterday's permissions. Logout, deactivation,
				// password change or a role change ends (or
				// narrows) the stream within one heartbeat
				// interval instead of at reconnect time.
				_, freshAccess, ok := sessionAccess(state, r)
				if !ok {
					return
				}
				access = freshAccess
				if _, err := fmt.Fprint(w, ": ping\n\n"); err != nil {
					return
				}
				flusher.Flush()
			}
		}
	}
}

// eventVisible resolves the element path of an event and checks the
// subscriber's view right; unresolvable (deleted) events pass only
// to admins (fail closed for other subscribers).
func eventVisible(state *service.AppState, access core.UserAccess, event events.Event) bool {
	switch event.Kind {
	case events.KindDocument, events.KindObject, events.KindAsset:
	default:
		return true
	}
	var path string
	var err error
	switch event.Kind {
	case events.KindDocument:
		document, docErr := state.Documents.Get(context.Background(), core.UserAccess{IsAdmin: true}, event.ID)
		err = docErr
		if document != nil {
			path = document.Path
		}
	case events.KindObject:
		object, objErr := state.Objects.Get(context.Background(), core.UserAccess{IsAdmin: true}, event.ID)
		err = objErr
		if object != nil {
			path = object.Path
		}
	case events.KindAsset:
		asset, assetErr := state.Assets.Get(context.Background(), core.UserAccess{IsAdmin: true}, event.ID)
		err = assetErr
		if asset != nil {
			path = asset.Path
		}
	}
	if err != nil || path == "" {
		return access.IsAdmin
	}
	elementType, parseErr := core.ParseElementType(event.Kind)
	if parseErr != nil {
		return true
	}
	return access.Allows(elementType, path, core.RightView)
}

// apiListSchedules returns the registered cron jobs with their
// last-run state (admins see all; others only jobs of bundles whose
// manifest permissions they hold).
func apiListSchedules(state *service.AppState) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		_, access, ok := apiUser(state, w, r)
		if !ok {
			return
		}
		if state.Scheduler == nil {
			writeAPIError(w, r, http.StatusNotImplemented, "unavailable", "The scheduler is not enabled.", nil)
			return
		}
		status := state.Scheduler.Status()
		if !access.IsAdmin {
			visible := make([]jobs.ScheduledJob, 0, len(status))
			for _, job := range status {
				if scheduleVisible(state, access, job.Bundle) {
					visible = append(visible, job)
				}
			}
			status = visible
		}
		writeJSON(w, http.StatusOK, status)
	}
}

// apiRunSchedule triggers one immediate run of a cron job.
func apiRunSchedule(state *service.AppState) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		_, access, ok := apiUser(state, w, r)
		if !ok {
			return
		}
		if state.Scheduler == nil {
			writeAPIError(w, r, http.StatusNotImplemented, "unavailable", "The scheduler is not enabled.", nil)
			return
		}
		name := chi.URLParam(r, "name")
		var bundleKey string
		found := false
		for _, job := range state.Scheduler.Status() {
			if job.Name == name {
				bundleKey = job.Bundle
				found = true
				break
			}
		}
		if !found || !scheduleVisible(state, access, bundleKey) {
			writeAPIError(w, r, http.StatusNotFound, "not_found", "Cron job not found.", nil)
			return
		}
		if err := state.Scheduler.RunNow(name); err != nil {
			switch {
			case errors.Is(err, jobs.ErrJobNotFound):
				writeAPIError(w, r, http.StatusNotFound, "not_found", "Cron job not found.", nil)
			case errors.Is(err, jobs.ErrJobRunning):
				writeAPIError(w, r, http.StatusConflict, "conflict", "The cron job is already running.", nil)
			default:
				respondError(w, r, err)
			}
			return
		}
		emitSecurityEvent(state, r, "security.job_started", access.UserID, map[string]any{"job": name, "bundle": bundleKey})
		w.WriteHeader(http.StatusAccepted)
	}
}

func scheduleVisible(state *service.AppState, access core.UserAccess, bundleKey string) bool {
	if access.IsAdmin {
		return true
	}
	if bundleKey == "" || bundleKey == "core" {
		return false
	}
	// A bundle that declares no permissions gives non-admins no way to
	// prove they may see (and start) its jobs: deny by default.
	permissions := state.BundlePermissions[bundleKey]
	anyOf := state.BundleAnyPermissions[bundleKey]
	if len(permissions) == 0 && len(anyOf) == 0 {
		return false
	}
	return access.HasAllPermissions(permissions) && access.HasAnyPermission(anyOf)
}

// apiListScheduleLogs returns the scheduler debug log (newest first),
// filtered by the same bundle visibility as the schedule list.
func apiListScheduleLogs(state *service.AppState) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		_, access, ok := apiUser(state, w, r)
		if !ok {
			return
		}
		if state.Scheduler == nil {
			writeAPIError(w, r, http.StatusNotImplemented, "unavailable", "The scheduler is not enabled.", nil)
			return
		}
		limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
		entries := state.Scheduler.Logs(limit)
		if !access.IsAdmin {
			visible := make([]jobs.LogEntry, 0, len(entries))
			for _, entry := range entries {
				if scheduleVisible(state, access, entry.Bundle) {
					visible = append(visible, entry)
				}
			}
			entries = visible
		}
		writeJSON(w, http.StatusOK, entries)
	}
}

// apiListJobs returns the current job list.
func apiListJobs(state *service.AppState) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		userID, access, ok := apiUser(state, w, r)
		if !ok {
			return
		}
		if state.Jobs == nil {
			writeAPIError(w, r, http.StatusNotImplemented, "unavailable", "Jobs are not enabled.", nil)
			return
		}
		list := state.Jobs.List()
		if !access.IsAdmin {
			own := list[:0]
			for _, job := range list {
				if job.UserID == userID {
					own = append(own, job)
				}
			}
			list = own
		}
		for i := range list {
			list[i].Name, list[i].Message, list[i].Error = localize(r, list[i].Name), localize(r, list[i].Message), localize(r, list[i].Error)
		}
		writeJSON(w, http.StatusOK, list)
	}
}

// apiCancelJob cancels a running job.
func apiCancelJob(state *service.AppState) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		userID, access, ok := apiUser(state, w, r)
		if !ok {
			return
		}
		if state.Jobs == nil {
			writeAPIError(w, r, http.StatusNotImplemented, "unavailable", "Jobs are not enabled.", nil)
			return
		}
		id := chi.URLParam(r, "id")
		job, found := state.Jobs.Get(id)
		if !found {
			writeAPIError(w, r, http.StatusNotFound, "not_found", "Job not found or cannot be run.", nil)
			return
		}
		if !access.IsAdmin && job.UserID != userID {
			writeAPIError(w, r, http.StatusForbidden, "forbidden", "Job belongs to someone else.", nil)
			return
		}
		if !state.Jobs.Cancel(id) {
			writeAPIError(w, r, http.StatusNotFound, "not_found", "Job not found or cannot be run.", nil)
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"id": id, "cancelled": true})
	}
}
