package admin

// Studio dashboard: GET /admin/api/v1/dashboard returns the overview
// figures and recent activity the signed-in user may see.

import (
	"net/http"

	"github.com/go-chi/chi/v5"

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

// registerDashboardRoutes adds the dashboard endpoint.
func registerDashboardRoutes(api chi.Router, state *service.AppState) {
	api.Get("/dashboard", apiDashboard(state))
}
