package admin

// Studio dashboard: GET /admin/api/v1/dashboard returns the overview
// figures and recent activity the signed-in user may see.

import (
	"net/http"

	"github.com/go-chi/chi/v5"

	"github.com/TonkaGo/TonkaGoCore/internal/core"
	"github.com/TonkaGo/TonkaGoCore/internal/service"
)

func apiDashboard(state *service.AppState) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		userID, access, ok := apiUser(state, w, r)
		if !ok {
			return
		}
		overview, err := state.Dashboard.Overview(r.Context(), userID, access)
		if err != nil {
			respondError(w, r, err)
			return
		}
		writeJSON(w, http.StatusOK, overview)
	}
}

// apiDashboardServer returns the size of the database and the load of the
// server, for administrators only.
func apiDashboardServer(state *service.AppState) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		_, access, ok := apiUser(state, w, r)
		if !ok {
			return
		}
		if !access.IsAdmin {
			respondError(w, r, core.ErrForbidden)
			return
		}
		stats, err := state.ServerStats.Stats(r.Context())
		if err != nil {
			respondError(w, r, err)
			return
		}
		w.Header().Set("Cache-Control", "no-store")
		writeJSON(w, http.StatusOK, stats)
	}
}

// apiDashboardUpdates returns the newer versions of the installed parts, for
// administrators only: the installed versions are nobody else's business.
func apiDashboardUpdates(state *service.AppState) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		_, access, ok := apiUser(state, w, r)
		if !ok {
			return
		}
		if !access.IsAdmin {
			respondError(w, r, core.ErrForbidden)
			return
		}
		updates := []service.AvailableUpdate{}
		if state.Updates != nil {
			var err error
			if updates, err = state.Updates.Available(r.Context()); err != nil {
				respondError(w, r, err)
				return
			}
		}
		w.Header().Set("Cache-Control", "no-store")
		writeJSON(w, http.StatusOK, updates)
	}
}

// apiDashboardVersions returns all installed parts with their versions, for
// administrators only. Without the public list only the versions are known.
func apiDashboardVersions(state *service.AppState) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		_, access, ok := apiUser(state, w, r)
		if !ok {
			return
		}
		if !access.IsAdmin {
			respondError(w, r, core.ErrForbidden)
			return
		}
		parts := service.PartVersions(state.Installed, nil, nil)
		if state.Updates != nil {
			var err error
			if parts, err = state.Updates.Versions(r.Context()); err != nil {
				respondError(w, r, err)
				return
			}
		}
		w.Header().Set("Cache-Control", "no-store")
		writeJSON(w, http.StatusOK, map[string]any{"checked": state.Updates != nil, "parts": parts})
	}
}

// registerDashboardRoutes adds the dashboard endpoints.
func registerDashboardRoutes(api chi.Router, state *service.AppState) {
	api.Get("/dashboard", apiDashboard(state))
	api.Get("/dashboard/server", apiDashboardServer(state))
	api.Get("/dashboard/updates", apiDashboardUpdates(state))
	api.Get("/dashboard/versions", apiDashboardVersions(state))
}
