package admin

// Named routes API: CRUD under /routes (settings.manage, like the
// redirects: the table is configuration).

import (
	"net/http"
	"strconv"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/TonkaGo/TonkaGoCore/internal/service"
	"github.com/TonkaGo/TonkaGoCore/internal/store"
)

func staticRouteMap(route *store.StaticRoute) map[string]any {
	return map[string]any{
		"id":            route.ID,
		"site_id":       route.SiteID,
		"name":          route.Name,
		"pattern":       route.Pattern,
		"variables":     route.Variables,
		"reverse":       route.Reverse,
		"document_id":   route.DocumentID,
		"document_path": route.DocumentPath,
		"controller":    route.Controller,
		"view":          route.View,
		"priority":      route.Priority,
		"created_at":    route.CreatedAt.Format(time.RFC3339),
		"updated_at":    route.UpdatedAt.Format(time.RFC3339),
	}
}

type staticRouteBody struct {
	SiteID     *int64 `json:"site_id"`
	Name       string `json:"name"`
	Pattern    string `json:"pattern"`
	Variables  string `json:"variables"`
	Reverse    string `json:"reverse"`
	DocumentID *int64 `json:"document_id"`
	Controller string `json:"controller"`
	View       string `json:"view"`
	Priority   int    `json:"priority"`
}

func (b staticRouteBody) input() store.StaticRouteInput {
	return store.StaticRouteInput{SiteID: b.SiteID, Name: b.Name, Pattern: b.Pattern, Variables: b.Variables, Reverse: b.Reverse, DocumentID: b.DocumentID, Controller: b.Controller, View: b.View, Priority: b.Priority}
}

// staticRouteAccess answers the shared permission check.
func staticRouteAccess(state *service.AppState, w http.ResponseWriter, r *http.Request) bool {
	_, access, ok := apiUser(state, w, r)
	if !ok {
		return false
	}
	if !access.HasPermission(service.PermissionSettingsManage) || state.StaticRoutes == nil {
		writeAPIError(w, r, http.StatusForbidden, "forbidden", "No permission.", nil)
		return false
	}
	return true
}

func apiListStaticRoutes(state *service.AppState) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !staticRouteAccess(state, w, r) {
			return
		}
		routes, err := state.StaticRoutes.List(r.Context())
		if err != nil {
			respondError(w, r, err)
			return
		}
		rows := make([]map[string]any, 0, len(routes))
		for index := range routes {
			rows = append(rows, staticRouteMap(&routes[index]))
		}
		writeJSON(w, http.StatusOK, map[string]any{"routes": rows})
	}
}

func apiSaveStaticRoute(state *service.AppState, create bool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !staticRouteAccess(state, w, r) {
			return
		}
		var body staticRouteBody
		if err := decodeJSON(r, &body); err != nil {
			writeAPIError(w, r, http.StatusBadRequest, "bad_request", "Invalid JSON.", nil)
			return
		}
		var (
			route *store.StaticRoute
			err   error
		)
		if create {
			route, err = state.StaticRoutes.Create(r.Context(), body.input())
		} else {
			id, parseErr := strconv.ParseInt(chi.URLParam(r, "id"), 10, 64)
			if parseErr != nil {
				writeAPIError(w, r, http.StatusBadRequest, "bad_request", "Invalid ID.", nil)
				return
			}
			route, err = state.StaticRoutes.Update(r.Context(), id, body.input())
		}
		if err != nil {
			respondError(w, r, err)
			return
		}
		status := http.StatusOK
		if create {
			status = http.StatusCreated
		}
		writeJSON(w, status, staticRouteMap(route))
	}
}

func apiDeleteStaticRoute(state *service.AppState) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !staticRouteAccess(state, w, r) {
			return
		}
		id, err := strconv.ParseInt(chi.URLParam(r, "id"), 10, 64)
		if err != nil {
			writeAPIError(w, r, http.StatusBadRequest, "bad_request", "Invalid ID.", nil)
			return
		}
		if err := state.StaticRoutes.Delete(r.Context(), id); err != nil {
			respondError(w, r, err)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}
}

// registerStaticRouteRoutes adds the endpoints.
func registerStaticRouteRoutes(api chi.Router, state *service.AppState) {
	api.Get("/routes", apiListStaticRoutes(state))
	api.Post("/routes", apiWithCSRF(state, apiSaveStaticRoute(state, true)))
	api.Put("/routes/{id}", apiWithCSRF(state, apiSaveStaticRoute(state, false)))
	api.Delete("/routes/{id}", apiWithCSRF(state, apiDeleteStaticRoute(state)))
}
