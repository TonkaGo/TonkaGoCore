package admin

// Per-user grid column layouts: GET lists them all (the studio loads
// them once), PUT stores one grid, DELETE returns it to the default.
// Every call only touches the signed-in user's own rows.

import (
	"net/http"

	"github.com/go-chi/chi/v5"

	"github.com/TonkaGo/TonkaGoCore/internal/service"
)

func apiListGridPrefs(state *service.AppState) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		userID, _, ok := apiUser(state, w, r)
		if !ok {
			return
		}
		grids, err := state.GridPrefs.List(r.Context(), userID)
		if err != nil {
			respondError(w, r, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"grids": grids})
	}
}

func apiSetGridPref(state *service.AppState) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		userID, _, ok := apiUser(state, w, r)
		if !ok {
			return
		}
		var request struct {
			Columns []string `json:"columns"`
		}
		if err := decodeJSON(r, &request); err != nil {
			writeAPIError(w, http.StatusBadRequest, "bad_request", "Ungültiges JSON.", nil)
			return
		}
		columns, err := state.GridPrefs.Set(r.Context(), userID, chi.URLParam(r, "key"), request.Columns)
		if err != nil {
			respondError(w, r, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"columns": columns})
	}
}

func apiResetGridPref(state *service.AppState) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		userID, _, ok := apiUser(state, w, r)
		if !ok {
			return
		}
		if err := state.GridPrefs.Reset(r.Context(), userID, chi.URLParam(r, "key")); err != nil {
			respondError(w, r, err)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}
}

// registerGridPrefRoutes adds the layout endpoints.
func registerGridPrefRoutes(api chi.Router, state *service.AppState) {
	api.Get("/auth/me/grids", apiListGridPrefs(state))
	api.Put("/auth/me/grids/{key}", apiWithCSRF(state, apiSetGridPref(state)))
	api.Delete("/auth/me/grids/{key}", apiWithCSRF(state, apiResetGridPref(state)))
}
