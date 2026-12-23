package admin

import (
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/TonkaGo/TonkaGoCore/internal/core"
	"github.com/TonkaGo/TonkaGoCore/internal/service"
)

// MaintenanceBypass lets signed-in Studio users see a locked website: those
// who manage its settings or may view its pages.
func MaintenanceBypass(state *service.AppState) func(*http.Request, *core.Site) bool {
	return func(r *http.Request, site *core.Site) bool {
		if state.Sessions == nil || state.Auth == nil {
			return false
		}
		cookie, err := r.Cookie(state.Sessions.Cookie.Name)
		if err != nil || cookie.Value == "" {
			return false
		}
		// Read only: a page view neither extends nor changes the session.
		ctx, err := state.Sessions.Load(r.Context(), cookie.Value)
		if err != nil {
			slog.WarnContext(r.Context(), "maintenance: session not readable", "error", err)
			return false
		}
		_, access, ok := sessionAccess(state, r.WithContext(ctx))
		if !ok {
			return false
		}
		if site == nil {
			return service.CanManageMaintenance(access, 0)
		}
		if service.CanManageMaintenance(access, site.ID) {
			return true
		}
		if site.RootDocumentID == nil {
			return false
		}
		root, err := state.Documents.DocumentPath(ctx, *site.RootDocumentID)
		if err != nil {
			return false
		}
		return viewsBelow(access, root)
	}
}

// viewsBelow reports whether a user may view a page at or below root.
func viewsBelow(access core.UserAccess, root string) bool {
	if access.Allows(core.ElementDocument, root, core.RightView) {
		return true
	}
	root = strings.TrimSuffix(root, "/") + "/"
	for _, grant := range access.Workspaces {
		if grant.ElementType == core.ElementDocument && strings.HasPrefix(grant.PathPrefix, root) &&
			access.Allows(core.ElementDocument, grant.PathPrefix, core.RightView) {
			return true
		}
	}
	return false
}

type maintenanceRow struct {
	SiteID   int64                              `json:"site_id"`
	Name     string                             `json:"name"`
	Enabled  bool                               `json:"enabled"`
	Until    *time.Time                         `json:"until"`
	Texts    map[string]service.MaintenanceText `json:"texts"`
	Editable bool                               `json:"editable"`
}

// apiMaintenance lists the lock of every website the user can see, site_id 0
// stands for all websites.
func apiMaintenance(state *service.AppState) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		_, access, ok := apiUser(state, w, r)
		if !ok {
			return
		}
		scopes, err := state.Maintenance.List(r.Context())
		if err != nil {
			respondError(w, r, err)
			return
		}
		sites, err := state.Documents.ListSites(r.Context())
		if err != nil {
			respondError(w, r, err)
			return
		}
		row := func(id int64, name string) maintenanceRow {
			entry := scopes[id]
			if entry.Texts == nil {
				entry.Texts = map[string]service.MaintenanceText{}
			}
			return maintenanceRow{SiteID: id, Name: name, Enabled: entry.Enabled, Until: entry.Until, Texts: entry.Texts, Editable: service.CanManageMaintenance(access, id)}
		}
		rows := []maintenanceRow{row(0, "")}
		for _, site := range sites {
			if service.CanManageMaintenance(access, site.ID) || siteVisible(access, site.ID) {
				rows = append(rows, row(site.ID, site.Name))
			}
		}
		writeJSON(w, http.StatusOK, rows)
	}
}

func apiSaveMaintenance(state *service.AppState) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		userID, access, ok := apiUser(state, w, r)
		if !ok {
			return
		}
		var request struct {
			SiteID  int64                              `json:"site_id"`
			Enabled bool                               `json:"enabled"`
			Until   *time.Time                         `json:"until"`
			Texts   map[string]service.MaintenanceText `json:"texts"`
		}
		if err := decodeJSON(r, &request); err != nil {
			writeAPIError(w, r, http.StatusBadRequest, "bad_request", "Invalid JSON.", nil)
			return
		}
		// Rights first: the answer must not tell which websites exist.
		if !service.CanManageMaintenance(access, request.SiteID) {
			respondError(w, r, core.ErrForbidden)
			return
		}
		if request.SiteID != 0 {
			sites, err := state.Documents.ListSites(r.Context())
			if err != nil {
				respondError(w, r, err)
				return
			}
			found := false
			for _, site := range sites {
				found = found || site.ID == request.SiteID
			}
			if !found {
				respondError(w, r, core.ErrNotFound)
				return
			}
		}
		if err := state.Maintenance.Save(r.Context(), access, service.Maintenance{
			SiteID: request.SiteID, Enabled: request.Enabled, Until: request.Until, Texts: request.Texts,
		}); err != nil {
			respondError(w, r, err)
			return
		}
		emitSecurityEvent(state, r, "security.maintenance", userID, map[string]any{"site_id": request.SiteID, "enabled": request.Enabled})
		w.WriteHeader(http.StatusNoContent)
	}
}

// siteVisible reports whether a user restricted to websites sees one of them.
func siteVisible(access core.UserAccess, siteID int64) bool {
	if access.Sites == nil || access.IsAdmin || access.AllowsSite(service.PermissionSettingsManage, 0) {
		return true
	}
	for _, root := range access.Sites.Roots {
		if root.ID == siteID && (access.Allows(core.ElementDocument, root.Path, core.RightList) || access.Allows(core.ElementDocument, root.Path, core.RightView)) {
			return true
		}
	}
	return false
}
