package admin

// Schedule endpoints (planned publishing): GET/POST/DELETE
// /elements/{kind}/{id}/schedules — the dispatcher executes them in the
// background.

import (
	"net/http"
	"strconv"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/TonkaGo/TonkaGoCore/internal/service"
	"github.com/TonkaGo/TonkaGoCore/internal/store"
)

// apiListElementSchedules lists the schedules of an element (view right).
func apiListElementSchedules(state *service.AppState) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		_, access, ok := apiUser(state, w, r)
		if !ok {
			return
		}
		if state.Schedules == nil {
			writeAPIError(w, r, http.StatusNotImplemented, "unavailable", "Schedules are not enabled.", nil)
			return
		}
		kind, ok := resolveElementKind(w, r)
		if !ok {
			return
		}
		id, ok := resolveElementIDNamed(w, r, "id")
		if !ok {
			return
		}
		schedules, err := state.Schedules.List(r.Context(), access, kind, id)
		if err != nil {
			respondError(w, r, err)
			return
		}
		rows := make([]map[string]any, 0, len(schedules))
		for _, schedule := range schedules {
			rows = append(rows, scheduleMap(r, schedule))
		}
		writeJSON(w, http.StatusOK, rows)
	}
}

func scheduleMap(r *http.Request, schedule store.Schedule) map[string]any {
	row := map[string]any{
		"id":           schedule.ID,
		"element_kind": schedule.ElementKind,
		"element_id":   schedule.ElementID,
		"action":       schedule.Action,
		"scheduled_at": schedule.ScheduledAt,
		"created_at":   schedule.CreatedAt,
	}
	if schedule.UserID != nil {
		row["user_id"] = *schedule.UserID
	}
	if schedule.VersionNumber != nil {
		row["version_number"] = *schedule.VersionNumber
	}
	if schedule.ExecutedAt != nil {
		row["executed_at"] = *schedule.ExecutedAt
	}
	if schedule.Error != nil {
		row["error"] = localize(r, *schedule.Error)
	}
	return row
}

// apiAddElementSchedule plans one action (save right).
func apiAddElementSchedule(state *service.AppState) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		userID, access, ok := apiUser(state, w, r)
		if !ok {
			return
		}
		if state.Schedules == nil {
			writeAPIError(w, r, http.StatusNotImplemented, "unavailable", "Schedules are not enabled.", nil)
			return
		}
		kind, ok := resolveElementKind(w, r)
		if !ok {
			return
		}
		id, ok := resolveElementIDNamed(w, r, "id")
		if !ok {
			return
		}
		var request struct {
			Action        string `json:"action"`
			ScheduledAt   string `json:"scheduled_at"`
			VersionNumber *int32 `json:"version_number,omitempty"`
		}
		if err := decodeJSON(r, &request); err != nil {
			writeAPIError(w, r, http.StatusBadRequest, "bad_request", "Invalid JSON.", nil)
			return
		}
		scheduledAt, err := time.Parse(time.RFC3339, request.ScheduledAt)
		if err != nil {
			writeAPIError(w, r, http.StatusBadRequest, "bad_request", "scheduled_at must be RFC3339.", nil)
			return
		}
		schedule, err := state.Schedules.Add(r.Context(), access, userID, kind, id, request.Action, scheduledAt, request.VersionNumber)
		if err != nil {
			respondError(w, r, err)
			return
		}
		writeJSON(w, http.StatusCreated, scheduleMap(r, schedule))
	}
}

// apiDeleteElementSchedule removes one pending schedule (save right).
func apiDeleteElementSchedule(state *service.AppState) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		_, access, ok := apiUser(state, w, r)
		if !ok {
			return
		}
		if state.Schedules == nil {
			writeAPIError(w, r, http.StatusNotImplemented, "unavailable", "Schedules are not enabled.", nil)
			return
		}
		kind, ok := resolveElementKind(w, r)
		if !ok {
			return
		}
		id, ok := resolveElementIDNamed(w, r, "id")
		if !ok {
			return
		}
		scheduleID, err := strconv.ParseInt(chi.URLParam(r, "scheduleId"), 10, 64)
		if err != nil || scheduleID < 1 {
			writeAPIError(w, r, http.StatusBadRequest, "bad_request", "scheduleId must be a positive number.", nil)
			return
		}
		if err := state.Schedules.Delete(r.Context(), access, kind, id, scheduleID); err != nil {
			respondError(w, r, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"ok": true})
	}
}

// apiUpdateElementSchedule changes one pending schedule (save right).
func apiUpdateElementSchedule(state *service.AppState) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		userID, access, ok := apiUser(state, w, r)
		if !ok {
			return
		}
		_ = userID
		if state.Schedules == nil {
			writeAPIError(w, r, http.StatusNotImplemented, "unavailable", "Schedules are not enabled.", nil)
			return
		}
		kind, ok := resolveElementKind(w, r)
		if !ok {
			return
		}
		id, ok := resolveElementIDNamed(w, r, "id")
		if !ok {
			return
		}
		scheduleID, err := strconv.ParseInt(chi.URLParam(r, "scheduleId"), 10, 64)
		if err != nil || scheduleID < 1 {
			writeAPIError(w, r, http.StatusBadRequest, "bad_request", "scheduleId must be a positive number.", nil)
			return
		}
		var request struct {
			Action        string `json:"action"`
			ScheduledAt   string `json:"scheduled_at"`
			VersionNumber *int32 `json:"version_number,omitempty"`
		}
		if err := decodeJSON(r, &request); err != nil {
			writeAPIError(w, r, http.StatusBadRequest, "bad_request", "Invalid JSON.", nil)
			return
		}
		scheduledAt, err := time.Parse(time.RFC3339, request.ScheduledAt)
		if err != nil {
			writeAPIError(w, r, http.StatusBadRequest, "bad_request", "scheduled_at must be RFC3339.", nil)
			return
		}
		schedule, err := state.Schedules.Update(r.Context(), access, kind, id, scheduleID, request.Action, scheduledAt, request.VersionNumber)
		if err != nil {
			respondError(w, r, err)
			return
		}
		writeJSON(w, http.StatusOK, scheduleMap(r, schedule))
	}
}

// registerScheduleRoutes adds the schedule endpoints.
func registerScheduleRoutes(api chi.Router, state *service.AppState) {
	api.Get("/elements/{kind}/{id}/schedules", apiListElementSchedules(state))
	api.Post("/elements/{kind}/{id}/schedules", apiWithCSRF(state, apiAddElementSchedule(state)))
	api.Put("/elements/{kind}/{id}/schedules/{scheduleId}", apiWithCSRF(state, apiUpdateElementSchedule(state)))
	api.Delete("/elements/{kind}/{id}/schedules/{scheduleId}", apiWithCSRF(state, apiDeleteElementSchedule(state)))
}
