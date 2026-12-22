package admin

// Role administration endpoints (editor-style): roles bundle global
// permissions and per-path workspace grants; users get roles assigned.
// All endpoints require the admin flag (roles define permissions —
// they are admin-only).

import (
	"net/http"
	"strconv"

	"github.com/go-chi/chi/v5"

	"github.com/TonkaGo/TonkaGoCore/internal/core"
	"github.com/TonkaGo/TonkaGoCore/internal/service"
	"github.com/TonkaGo/TonkaGoCore/internal/store"
)

// roleState is the full role payload (view or save).
type roleState struct {
	Name           string                       `json:"name"`
	Description    string                       `json:"description"`
	Permissions    []string                     `json:"permissions"`
	Workspaces     []service.RoleWorkspaceInput `json:"workspaces"`
	Users          []int64                      `json:"users"`
	AllowedClasses []string                     `json:"allowed_classes"`
}

// apiListRoles lists all roles with user counts.
func apiListRoles(state *service.AppState) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		_, access, ok := apiUser(state, w, r)
		if !ok {
			return
		}
		if !access.IsAdmin {
			writeAPIError(w, r, http.StatusForbidden, "forbidden", "Only admins manage roles.", nil)
			return
		}
		roles, err := state.Roles.List(r.Context())
		if err != nil {
			respondError(w, r, err)
			return
		}
		writeJSON(w, http.StatusOK, roles)
	}
}

// apiGetRole returns one role with permissions/workspaces.
func apiGetRole(state *service.AppState) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		_, access, ok := apiUser(state, w, r)
		if !ok {
			return
		}
		if !access.IsAdmin {
			writeAPIError(w, r, http.StatusForbidden, "forbidden", "Only admins manage roles.", nil)
			return
		}
		id, ok := resolveElementIDNamed(w, r, "id")
		if !ok {
			return
		}
		role, err := state.Roles.Get(r.Context(), id)
		if err != nil {
			respondError(w, r, err)
			return
		}
		if role == nil {
			writeAPIError(w, r, http.StatusNotFound, "not_found", "Role not found.", nil)
			return
		}
		permissions, err := state.Roles.Permissions(r.Context(), id)
		if err != nil {
			respondError(w, r, err)
			return
		}
		workspaces, err := state.Roles.Workspaces(r.Context(), id)
		if err != nil {
			respondError(w, r, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{
			"id": role.ID, "name": role.Name, "description": role.Description,
			"user_count": role.UserCount, "permissions": permissions, "workspaces": workspaces,
			"allowed_classes": role.AllowedClasses,
		})
	}
}

// apiSaveRole creates (no id) or updates (id set) a role. The plugin
// manifests' permissions extend the accepted permission keys.
func apiSaveRole(state *service.AppState, plugins ...PluginRegistration) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		_, access, ok := apiUser(state, w, r)
		if !ok {
			return
		}
		if !access.IsAdmin {
			writeAPIError(w, r, http.StatusForbidden, "forbidden", "Only admins manage roles.", nil)
			return
		}
		var body roleState
		if err := decodeJSON(r, &body); err != nil {
			writeAPIError(w, r, http.StatusBadRequest, "bad_request", "Invalid request.", nil)
			return
		}
		extra := make([]string, 0, len(plugins))
		sites, err := roleSites(state, r)
		if err != nil {
			respondError(w, r, err)
			return
		}
		for _, site := range sites {
			extra = append(extra, site.Key)
		}
		for _, plugin := range plugins {
			extra = append(extra, plugin.PermissionKeys()...)
		}
		permissions, err := service.NormalizeRolePermissions(body.Permissions, extra...)
		if err != nil {
			respondError(w, r, err)
			return
		}
		grants, err := service.NormalizeRoleWorkspaces(body.Workspaces)
		if err != nil {
			respondError(w, r, err)
			return
		}
		if err := service.ValidateRoleName(body.Name); err != nil {
			respondError(w, r, err)
			return
		}
		id, status, event := int64(0), http.StatusCreated, "security.role_create"
		if chi.URLParam(r, "id") != "" {
			if id, ok = resolveElementIDNamed(w, r, "id"); !ok {
				return
			}
			status, event = http.StatusOK, "security.role_update"
		}
		saved, err := state.Roles.Save(r.Context(), id, store.RoleDefinition{
			Name: body.Name, Description: body.Description, AllowedClasses: body.AllowedClasses,
			Permissions: permissions, Workspaces: grants,
		})
		if err != nil {
			respondError(w, r, err)
			return
		}
		emitSecurityEvent(state, r, event, access.UserID, map[string]any{
			"role_id": saved.Role.ID, "role": saved.Role.Name,
			"permissions_added": saved.Added, "permissions_removed": saved.Removed,
			"workspaces": len(grants), "allowed_classes": len(saved.Role.AllowedClasses),
		})
		writeJSON(w, status, saved.Role)
	}
}

// apiDeleteRole removes a role.
func apiDeleteRole(state *service.AppState) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		_, access, ok := apiUser(state, w, r)
		if !ok {
			return
		}
		if !access.IsAdmin {
			writeAPIError(w, r, http.StatusForbidden, "forbidden", "Only admins manage roles.", nil)
			return
		}
		id, ok := resolveElementIDNamed(w, r, "id")
		if !ok {
			return
		}
		role, err := state.Roles.Get(r.Context(), id)
		if err != nil {
			respondError(w, r, err)
			return
		}
		if err := state.Roles.Delete(r.Context(), id); err != nil {
			respondError(w, r, err)
			return
		}
		event := map[string]any{"role_id": id}
		if role != nil {
			event["role"], event["users"] = role.Name, role.UserCount
		}
		emitSecurityEvent(state, r, "security.role_delete", access.UserID, event)
		writeJSON(w, http.StatusOK, map[string]any{"ok": true})
	}
}

// apiAssignUserRole assigns/unassignes a role to/from a user (POST /
// DELETE).
func apiAssignUserRole(state *service.AppState) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		_, access, ok := apiUser(state, w, r)
		if !ok {
			return
		}
		if !access.IsAdmin {
			writeAPIError(w, r, http.StatusForbidden, "forbidden", "Only admins manage roles.", nil)
			return
		}
		userID, ok := resolveElementIDNamed(w, r, "userId")
		if !ok {
			return
		}
		roleID, ok := resolveElementIDNamed(w, r, "roleId")
		if !ok {
			return
		}
		var err error
		event := "security.role_assign"
		if r.Method == http.MethodPost {
			err = state.Roles.AssignUser(r.Context(), userID, roleID)
		} else {
			event = "security.role_unassign"
			err = state.Roles.UnassignUser(r.Context(), userID, roleID)
		}
		if err != nil {
			respondError(w, r, err)
			return
		}
		emitSecurityEvent(state, r, event, access.UserID, map[string]any{"target_user_id": userID, "role_id": roleID})
		writeJSON(w, http.StatusOK, map[string]any{"ok": true})
	}
}

// apiListUserRoles lists the roles of one user.
func apiListUserRoles(state *service.AppState) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		_, access, ok := apiUser(state, w, r)
		if !ok {
			return
		}
		if !access.IsAdmin {
			writeAPIError(w, r, http.StatusForbidden, "forbidden", "Only admins manage roles.", nil)
			return
		}
		userID, ok := resolveElementIDNamed(w, r, "userId")
		if !ok {
			return
		}
		roles, err := state.Roles.UserRoles(r.Context(), userID)
		if err != nil {
			respondError(w, r, err)
			return
		}
		writeJSON(w, http.StatusOK, roles)
	}
}

// apiListRolePermissions returns the permission catalog for the studio
// (admin-only; the checkboxes of the roles editor). Plugin permissions
// from the registered bundles extend the static core catalog.
func apiListRolePermissions(state *service.AppState, plugins ...PluginRegistration) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		userID, access, ok := apiUser(state, w, r)
		if !ok {
			return
		}
		if !access.IsAdmin {
			writeAPIError(w, r, http.StatusForbidden, "forbidden", "Only admins manage roles.", nil)
			return
		}
		language := userLanguage(r.Context(), state, userID)
		catalog := service.RolePermissionCatalog()
		for i := range catalog {
			catalog[i].Label, catalog[i].Description = localize(r, catalog[i].Label), localize(r, catalog[i].Description)
		}
		sites, err := roleSites(state, r)
		if err != nil {
			respondError(w, r, err)
			return
		}
		catalog = append(catalog, sites...)
		known := make(map[string]bool, len(catalog))
		for _, entry := range catalog {
			known[entry.Key] = true
		}
		texts := studioLanguage(r.Context(), state, language)
		for _, plugin := range plugins {
			plugin = plugin.localized(texts)
			group := plugin.label(language, plugin.PermissionGroup)
			if group == "" {
				group = plugin.Name
			}
			for _, entry := range plugin.PermissionCatalog {
				if entry.Key == "" || known[entry.Key] {
					continue
				}
				known[entry.Key] = true
				label := entry.Label
				if label == "" {
					label = entry.Key
				}
				catalog = append(catalog, service.RolePermission{
					Key: entry.Key, Label: plugin.label(language, label), Description: plugin.label(language, entry.Description), Group: group,
				})
			}
			for _, permission := range append(append([]string(nil), plugin.Permissions...), plugin.AnyPermissions...) {
				if known[permission] {
					continue
				}
				known[permission] = true
				catalog = append(catalog, service.RolePermission{
					Key:   permission,
					Label: "Plugin: " + plugin.Name,
					Group: group,
				})
			}
		}
		writeJSON(w, http.StatusOK, catalog)
	}
}

// registerRoleRoutes adds the role administration endpoints.
func registerRoleRoutes(api chi.Router, state *service.AppState, plugins ...PluginRegistration) {
	api.Get("/roles", apiListRoles(state))
	api.Get("/roles/{id}", apiGetRole(state))
	api.Post("/roles", apiWithCSRF(state, apiSaveRole(state, plugins...)))
	api.Put("/roles/{id}", apiWithCSRF(state, apiSaveRole(state, plugins...)))
	api.Delete("/roles/{id}", apiWithCSRF(state, apiDeleteRole(state)))
	api.Get("/permissions", apiListRolePermissions(state, plugins...))
	api.Get("/users/{userId}/roles", apiListUserRoles(state))
	api.Post("/users/{userId}/roles/{roleId}", apiWithCSRF(state, apiAssignUserRole(state)))
	api.Delete("/users/{userId}/roles/{roleId}", apiWithCSRF(state, apiAssignUserRole(state)))
}

// roleSites uses the existing role catalog and persistence. Only configured
// roots can constrain document paths. A removed root leaves its grant inert.
func roleSites(state *service.AppState, r *http.Request) ([]service.RolePermission, error) {
	if state.Documents == nil {
		return nil, nil
	}
	sites, err := state.Documents.ListSites(r.Context())
	if err != nil {
		return nil, err
	}
	var options []service.RolePermission
	for _, name := range state.Mails.ProfileNames() {
		options = append(options, service.RolePermission{Key: "smtp.send." + name, Label: name, Group: "SMTP"})
	}
	for _, site := range sites {
		if site.RootDocumentID != nil {
			options = append(options, service.RolePermission{Key: core.SiteScopePrefix + strconv.FormatInt(site.ID, 10), Label: site.Name + " (" + site.Key + ")", Group: "scope.site"})
		}
	}
	return options, nil
}
