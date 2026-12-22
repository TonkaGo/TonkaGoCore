package admin

// Saved grid filters of the signed-in user. Every call only touches the
// user's own rows.

import (
	"encoding/json"
	"net/http"

	"github.com/go-chi/chi/v5"

	"github.com/TonkaGo/TonkaGoCore/internal/service"
)

func apiListGridFilters(state *service.AppState) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		userID, _, ok := apiUser(state, w, r)
		if !ok {
			return
		}
		filters, err := state.GridFilters.List(r.Context(), userID)
		if err != nil {
			respondError(w, r, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"filters": filters})
	}
}

func apiSaveGridFilter(state *service.AppState) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		userID, _, ok := apiUser(state, w, r)
		if !ok {
			return
		}
		var request struct {
			Grid   string          `json:"grid"`
			Name   string          `json:"name"`
			Filter json.RawMessage `json:"filter"`
		}
		if err := decodeJSON(r, &request); err != nil {
			writeAPIError(w, r, http.StatusBadRequest, "bad_request", "Invalid JSON.", nil)
			return
		}
		filter, err := state.GridFilters.Save(r.Context(), userID, request.Grid, request.Name, request.Filter)
		if err != nil {
			respondError(w, r, err)
			return
		}
		writeJSON(w, http.StatusOK, filter)
	}
}

func apiDeleteGridFilter(state *service.AppState) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		userID, _, ok := apiUser(state, w, r)
		if !ok {
			return
		}
		id, ok := apiID(w, r)
		if !ok {
			return
		}
		if err := state.GridFilters.Delete(r.Context(), userID, id); err != nil {
			respondError(w, r, err)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}
}

func registerGridFilterRoutes(api chi.Router, state *service.AppState) {
	api.Get("/auth/me/grid-filters", apiListGridFilters(state))
	api.Post("/auth/me/grid-filters", apiWithCSRF(state, apiSaveGridFilter(state)))
	api.Delete("/auth/me/grid-filters/{id}", apiWithCSRF(state, apiDeleteGridFilter(state)))
}
