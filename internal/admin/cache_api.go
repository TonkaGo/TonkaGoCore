package admin

// Cache maintenance endpoint (editor-style cache actions):
// POST /admin/api/v1/cache/clear (settings.manage) flushes the shared
// cache (SSR output and tagged entries) without a restart.

import (
	"fmt"
	"net/http"

	"github.com/TonkaGo/TonkaGoCore/bundle"
	"github.com/TonkaGo/TonkaGoCore/internal/core"
	"github.com/TonkaGo/TonkaGoCore/internal/web"

	"github.com/TonkaGo/TonkaGoCore/internal/render"
	"github.com/TonkaGo/TonkaGoCore/internal/service"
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
			writeAPIError(w, r, http.StatusForbidden, "forbidden", "No permission to clear the cache.", nil)
			return
		}
		if state.Cache == nil {
			writeAPIError(w, r, http.StatusServiceUnavailable, "unavailable", "Cache is not enabled.", nil)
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

func apiPageCache(state *service.AppState, themes *render.ThemeResolver) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		_, access, ok := apiUser(state, w, r)
		if !ok {
			return
		}
		id, ok := apiID(w, r)
		if !ok {
			return
		}
		ctx := r.Context()
		d, err := state.Documents.Get(ctx, access, id)
		if err != nil {
			respondError(w, r, err)
			return
		}
		if d == nil || d.Type != core.DocumentTypeDocument {
			writeAPIError(w, r, 404, "not_found", "Document unavailable", nil)
			return
		}
		sites, err := state.Documents.ListSites(ctx)
		if err != nil {
			respondError(w, r, err)
			return
		}
		var current *core.Site
		for i := range sites {
			if sites[i].ID == d.SiteID {
				current = &sites[i]
				break
			}
		}
		if current == nil || !cacheSiteMatches(access, d) {
			writeAPIError(w, r, 403, "forbidden", "Site unavailable", nil)
			return
		}
		canPage, canSite := pageCacheRights(access, d)
		action := ""
		if r.Method == http.MethodPost {
			var body struct {
				Action string `json:"action"`
			}
			if decodeJSON(r, &body) != nil || body.Action != "clear" && body.Action != "warm" && body.Action != "site" {
				writeAPIError(w, r, 400, "bad_request", "Invalid cache action", nil)
				return
			}
			action = body.Action
			if action == "site" && !canSite || action != "site" && !canPage {
				writeAPIError(w, r, 403, "forbidden", "Cache permission required", nil)
				return
			}
			switch action {
			case "clear":
				err = bundle.InvalidatePage(ctx, state.Pool, id)
			case "site":
				_, err = state.Pool.Exec(ctx, "SELECT public.touch_page_cache($1)", fmt.Sprintf("site:%d", d.SiteID))
			}
			if err != nil {
				respondError(w, r, err)
				return
			}
		}
		renderer := web.SiteRenderer{State: state, Themes: themes}
		info, err := renderer.PageCache(ctx, d, current, action == "warm")
		if err != nil {
			respondError(w, r, err)
			return
		}
		w.Header().Set("Cache-Control", "no-store")
		writeJSON(w, http.StatusOK, struct {
			web.PageCacheInfo
			CanPage bool   `json:"can_page"`
			CanSite bool   `json:"can_site"`
			Site    string `json:"site"`
		}{info, canPage, canSite, current.Name})
	}
}

func pageCacheRights(access core.UserAccess, d *core.Document) (bool, bool) {
	if !cacheSiteMatches(access, d) {
		return false, false
	}
	page := access.Allows(core.ElementDocument, d.Path, core.RightView) && access.Allows(core.ElementDocument, d.Path, core.RightPublish)
	return page, page && access.AllowsSite(service.PermissionSettingsManage, d.SiteID)
}

func cacheSiteMatches(access core.UserAccess, d *core.Document) bool {
	if !access.SiteMatches(d.SiteID) {
		return false
	}
	if access.IsAdmin || access.Sites == nil {
		return true
	}
	matched := access.Sites.Match(d.Path).ID
	return matched == 0 || matched == d.SiteID
}
