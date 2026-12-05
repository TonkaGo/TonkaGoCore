package admin

// Cache maintenance endpoint (ReferenceCMS-style cache actions):
// POST /admin/api/v1/cache/clear (settings.manage) flushes the shared
// cache (SSR output and tagged entries) without a restart.

import (
	"net/http"

	"github.com/tonkago/tonkago/internal/service"
)

// apiClearCache flushes the shared cache.
func apiClearCache(state *service.AppState) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		_, access, ok := apiUser(state, w, r)
		if !ok {
			return
		}
		if !access.HasPermission(service.PermissionSettingsManage) {
			writeAPIError(w, http.StatusForbidden, "forbidden", "Kein Recht, den Cache zu leeren.", nil)
			return
		}
		if state.Cache == nil {
			writeAPIError(w, http.StatusServiceUnavailable, "unavailable", "Cache nicht aktiv.", nil)
			return
		}
		if err := state.Cache.Clear(r.Context()); err != nil {
			respondError(w, r, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"ok": true})
	}
}
