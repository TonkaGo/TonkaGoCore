package admin

// Cache maintenance endpoint (editor-style cache actions):
// POST /admin/api/v1/cache/clear (settings.manage) flushes the shared
// cache (SSR output and tagged entries) without a restart.

import (
	"net/http"

	"github.com/tonkago/tonkago/internal/render"
	"github.com/tonkago/tonkago/internal/service"
)

// apiClearCache flushes the shared cache and reloads the templates
// from disk (like the extension reload for bricks/editables).
func apiClearCache(state *service.AppState, themes *render.ThemeResolver) http.HandlerFunc {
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
		themes.Reload()
		if _, err := themes.Default(); err != nil {
			respondError(w, r, err)
			return
		}
		// Cache clear is the editor's "refresh everything" button:
		// brick and editable definitions reload here too, not only
		// at startup (the dedicated /extensions/reload stays).
		if state.Bricks != nil {
			if err := state.Bricks.Reload(state.Config.BricksDir); err != nil {
				respondError(w, r, err)
				return
			}
		}
		if state.Editables != nil {
			if err := state.Editables.Reload(state.Config.EditablesDir); err != nil {
				respondError(w, r, err)
				return
			}
		}
		writeJSON(w, http.StatusOK, map[string]any{"ok": true})
	}
}
