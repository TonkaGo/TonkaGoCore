package admin

// Notifications inbox + workflow endpoints (editor-style):
// GET /notifications (+ unread count), POST /notifications/{id}/read,
// DELETE /notifications/{id}; GET /workflows (definitions),
// GET /elements/{kind}/{id}/workflows/{key} (state),
// POST .../transitions/{to} (move, rights of the element apply).

import (
	"net/http"

	"github.com/go-chi/chi/v5"

	"github.com/TonkaGo/TonkaGoCore/internal/core"
	"github.com/TonkaGo/TonkaGoCore/internal/service"
)

// apiListNotifications lists the inbox of the session user.
func apiListNotifications(state *service.AppState) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		userID, access, ok := apiUser(state, w, r)
		if !ok {
			return
		}
		if state.Notifications == nil {
			writeJSON(w, http.StatusOK, []core.Notification{})
			return
		}
		notifications, err := state.Notifications.List(r.Context(), access.WithUserID(userID))
		if err != nil {
			respondError(w, r, err)
			return
		}
		writeJSON(w, http.StatusOK, notifications)
	}
}

// apiUnreadNotifications returns the unread count.
func apiUnreadNotifications(state *service.AppState) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		userID, access, ok := apiUser(state, w, r)
		if !ok {
			return
		}
		if state.Notifications == nil {
			writeJSON(w, http.StatusOK, map[string]any{"unread": 0})
			return
		}
		count, err := state.Notifications.UnreadCount(r.Context(), access.WithUserID(userID))
		if err != nil {
			respondError(w, r, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"unread": count})
	}
}

// apiMarkNotificationRead marks one entry read.
func apiMarkNotificationRead(state *service.AppState) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		userID, access, ok := apiUser(state, w, r)
		if !ok {
			return
		}
		id, ok := resolveElementIDNamed(w, r, "id")
		if !ok {
			return
		}
		if err := state.Notifications.MarkRead(r.Context(), access.WithUserID(userID), id); err != nil {
			respondError(w, r, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"read": true})
	}
}

// apiDeleteNotification removes one entry.
func apiDeleteNotification(state *service.AppState) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		userID, access, ok := apiUser(state, w, r)
		if !ok {
			return
		}
		id, ok := resolveElementIDNamed(w, r, "id")
		if !ok {
			return
		}
		if err := state.Notifications.Delete(r.Context(), access.WithUserID(userID), id); err != nil {
			respondError(w, r, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"ok": true})
	}
}

// apiListWorkflows returns the configured workflow definitions.
func apiListWorkflows(state *service.AppState) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if _, _, ok := apiUser(state, w, r); !ok {
			return
		}
		if state.Workflows == nil {
			writeJSON(w, http.StatusOK, []core.WorkflowDefinition{})
			return
		}
		writeJSON(w, http.StatusOK, state.Workflows.List())
	}
}

// apiWorkflowState returns the state of one element in one workflow.
func apiWorkflowState(state *service.AppState) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		_, access, ok := apiUser(state, w, r)
		if !ok {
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
		path, ok := resolveElementPath(state, w, r, kind, id)
		if !ok {
			return
		}
		if err := requireWorkflowView(access, kind, path); err != nil {
			respondError(w, r, err)
			return
		}
		workflowKey := chi.URLParam(r, "key")
		stateRow, err := state.Workflows.State(r.Context(), access, kind, workflowKey, id)
		if err != nil {
			respondError(w, r, err)
			return
		}
		writeJSON(w, http.StatusOK, stateRow)
	}
}

// apiWorkflowTransition moves an element along a transition
// ({ "to": "place" } or the place as URL param).
func apiWorkflowTransition(state *service.AppState) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		userID, access, ok := apiUser(state, w, r)
		if !ok {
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
		path, ok := resolveElementPath(state, w, r, kind, id)
		if !ok {
			return
		}
		if err := requireWorkflowView(access, kind, path); err != nil {
			respondError(w, r, err)
			return
		}
		// Persisting a transition is a write: viewers may read the
		// state but only save-right holders move the workflow.
		if !access.IsAdmin && !access.Allows(core.ElementType(kind), path, core.RightSave) {
			respondError(w, r, core.ErrForbidden)
			return
		}
		var body struct {
			To string `json:"to"`
		}
		if err := decodeJSON(r, &body); err != nil || body.To == "" {
			writeAPIError(w, r, http.StatusBadRequest, "bad_request", "The field \"to\" is required.", nil)
			return
		}
		newState, err := state.Workflows.Transition(r.Context(), access, userID, kind, chi.URLParam(r, "key"), id, path, body.To)
		if err != nil {
			respondError(w, r, err)
			return
		}
		writeJSON(w, http.StatusOK, newState)
	}
}

// requireWorkflowView reuses the element view right (the workflow
// state follows the element rights).
func requireWorkflowView(access core.UserAccess, kind, path string) error {
	if !access.IsAdmin && !access.Allows(core.ElementType(kind), path, core.RightView) {
		return core.ErrForbidden
	}
	return nil
}

// registerWorkflowRoutes adds the notification + workflow endpoints.
func registerWorkflowRoutes(api chi.Router, state *service.AppState) {
	api.Get("/notifications", apiListNotifications(state))
	api.Get("/notifications/unread", apiUnreadNotifications(state))
	api.Post("/notifications/{id}/read", apiWithCSRF(state, apiMarkNotificationRead(state)))
	api.Delete("/notifications/{id}", apiWithCSRF(state, apiDeleteNotification(state)))
	api.Get("/workflows", apiListWorkflows(state))
	api.Get("/elements/{kind}/{id}/workflows/{key}", apiWorkflowState(state))
	api.Post("/elements/{kind}/{id}/workflows/{key}/transition", apiWithCSRF(state, apiWorkflowTransition(state)))
}
