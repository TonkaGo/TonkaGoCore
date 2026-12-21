package admin_test

// Role administration endpoints: catalog, save with workspace validation,
// assignment (DB-backed API tests).

import (
	"net/http"
	"testing"
)

func TestAPIRoleLifecycle(t *testing.T) {
	handler, auth, db := testHandler(t)
	if _, err := auth.CreateUser(db.Ctx, "admin", "admin@example.com", "Korrekt-Pferd-42-Batterie!", "Admin", true); err != nil {
		t.Fatalf("create admin: %v", err)
	}
	cookies, token := loggedInAPISession(t, handler)

	// Permission catalog lists the known global permissions.
	code, catalog := apiRequest(t, handler, cookies, http.MethodGet, "/admin/api/v1/permissions", "", nil)
	if code != http.StatusOK {
		t.Fatalf("permissions = %d", code)
	}
	entries, _ := catalog.([]any)
	if len(entries) < 5 {
		t.Fatalf("catalog too small: %v", catalog)
	}

	// Non-admins cannot manage roles.
	code, body := apiRequest(t, handler, cookies, http.MethodPost, "/admin/api/v1/users", token, map[string]any{
		"username": "bob", "email": "bob@example.com", "display_name": "Bob",
		"password": "Korrekt-Pferd-42-Batterie!", "language": "de", "is_admin": false,
	})
	if code != http.StatusCreated {
		t.Fatalf("create user = %d, %v", code, body)
	}
	editorCookies, editorToken := loginAs(t, handler, "bob", "Korrekt-Pferd-42-Batterie!")
	code, body = apiRequest(t, handler, editorCookies, http.MethodGet, "/admin/api/v1/roles", editorToken, nil)
	if code != http.StatusForbidden || parseError(t, apiMap(t, body)).Error.Code != "forbidden" {
		t.Fatalf("denied roles = %d, %v", code, body)
	}
	code, body = apiRequest(t, handler, editorCookies, http.MethodGet, "/admin/api/v1/permissions", editorToken, nil)
	if code != http.StatusForbidden {
		t.Fatalf("denied catalog = %d, %v", code, body)
	}

	// Create a role with permissions and one valid workspace grant.
	code, created := apiRequest(t, handler, cookies, http.MethodPost, "/admin/api/v1/roles", token, map[string]any{
		"name": "Redakteure", "description": "Inhalte pflegen",
		"permissions": []string{"assets.upload", "settings.manage"},
		"workspaces": []map[string]any{
			{"element_type": "document", "path_prefix": "/news", "can_list": true, "can_view": true, "can_save": true},
		},
	})
	if code != http.StatusCreated {
		t.Fatalf("create role = %d, %v", code, created)
	}
	role := apiMap(t, created)
	roleID, ok := role["id"].(float64)
	if !ok || roleID <= 0 {
		t.Fatalf("created role = %v", created)
	}

	// Detail returns permissions and workspaces back.
	code, detail := apiRequest(t, handler, cookies, http.MethodGet, "/admin/api/v1/roles/"+itoa(int(roleID)), "", nil)
	if code != http.StatusOK {
		t.Fatalf("role detail = %d, %v", code, detail)
	}
	detailRole := apiMap(t, detail)
	perms, _ := detailRole["permissions"].([]any)
	if len(perms) != 2 {
		t.Fatalf("permissions = %v", detailRole)
	}
	workspaces, _ := detailRole["workspaces"].([]any)
	if len(workspaces) != 1 {
		t.Fatalf("workspaces = %v", detailRole)
	}

	// Invalid paths, unknown permissions and duplicate grants are rejected.
	code, body = apiRequest(t, handler, cookies, http.MethodPost, "/admin/api/v1/roles", token, map[string]any{
		"name": "Kaputt", "permissions": []string{},
		"workspaces": []map[string]any{{"element_type": "document", "path_prefix": "news"}},
	})
	if code != http.StatusBadRequest || parseError(t, apiMap(t, body)).Error.Code != "bad_request" {
		t.Fatalf("bad path = %d, %v", code, body)
	}
	code, body = apiRequest(t, handler, cookies, http.MethodPost, "/admin/api/v1/roles", token, map[string]any{
		"name": "Kaputt", "permissions": []string{"root.access"},
	})
	if code != http.StatusBadRequest {
		t.Fatalf("unknown permission = %d, %v", code, body)
	}
	code, body = apiRequest(t, handler, cookies, http.MethodPost, "/admin/api/v1/roles", token, map[string]any{
		"name": "Kaputt",
		"workspaces": []map[string]any{
			{"element_type": "asset", "path_prefix": "/a"},
			{"element_type": "asset", "path_prefix": "/a/"},
		},
	})
	if code != http.StatusConflict {
		t.Fatalf("duplicate workspace = %d, %v", code, body)
	}

	code, _ = apiRequest(t, handler, cookies, http.MethodPost, "/admin/api/v1/roles", token, map[string]any{
		"name": "Unknown website", "permissions": []string{"scope.site.999999999"},
	})
	if code != http.StatusBadRequest {
		t.Fatalf("unknown site = %d", code)
	}
	// Update replaces permissions and workspaces.
	code, updated := apiRequest(t, handler, cookies, http.MethodPut, "/admin/api/v1/roles/"+itoa(int(roleID)), token, map[string]any{
		"name": "Redakteure", "description": "Inhalte + Medien",
		"permissions": []string{"assets.upload"},
		"workspaces": []map[string]any{
			{"element_type": "asset", "path_prefix": "/", "can_list": true, "can_create": true, "can_delete": true},
		},
	})
	if code != http.StatusOK {
		t.Fatalf("update role = %d, %v", code, updated)
	}

	// Assignment flows through the user-roles endpoints.
	code, _ = apiRequest(t, handler, cookies, http.MethodPost, "/admin/api/v1/users/2/roles/"+itoa(int(roleID)), token, nil)
	if code != http.StatusOK {
		t.Fatalf("assign role = %d", code)
	}
	code, userRoles := apiRequest(t, handler, cookies, http.MethodGet, "/admin/api/v1/users/2/roles", "", nil)
	if code != http.StatusOK {
		t.Fatalf("user roles = %d, %v", code, userRoles)
	}
	roles, _ := userRoles.([]any)
	if len(roles) != 1 {
		t.Fatalf("user roles = %v", userRoles)
	}
	code, _ = apiRequest(t, handler, cookies, http.MethodDelete, "/admin/api/v1/users/2/roles/"+itoa(int(roleID)), token, nil)
	if code != http.StatusOK {
		t.Fatalf("unassign role = %d", code)
	}
	code, userRoles = apiRequest(t, handler, cookies, http.MethodGet, "/admin/api/v1/users/2/roles", "", nil)
	roles, _ = userRoles.([]any)
	if code != http.StatusOK || len(roles) != 0 {
		t.Fatalf("after unassign = %d, %v", code, userRoles)
	}

	// The updated role shows up in the list with user counts.
	code, list := apiRequest(t, handler, cookies, http.MethodGet, "/admin/api/v1/roles", "", nil)
	if code != http.StatusOK {
		t.Fatalf("list roles = %d", code)
	}
	roles, _ = list.([]any)
	if len(roles) != 1 {
		t.Fatalf("roles = %v", list)
	}

	// Delete removes the role.
	code, _ = apiRequest(t, handler, cookies, http.MethodDelete, "/admin/api/v1/roles/"+itoa(int(roleID)), token, nil)
	if code != http.StatusOK {
		t.Fatalf("delete role = %d", code)
	}
	code, _ = apiRequest(t, handler, cookies, http.MethodGet, "/admin/api/v1/roles/"+itoa(int(roleID)), "", nil)
	if code != http.StatusNotFound {
		t.Fatalf("deleted role = %d", code)
	}
}
