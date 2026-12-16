package admin_test

// DB hardening round: dependency coverage for document editables
// (image editable / gallery brick → asset) and the role class
// whitelist (users.classes parity).

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"testing"
)

// demoPNG is a minimal valid PNG (full IHDR chunk) as used by the
// asset tests.
func demoPNG() []byte {
	return bytes.Join([][]byte{
		{0x89, 'P', 'N', 'G', 0x0D, 0x0A, 0x1A, 0x0A},
		{0x00, 0x00, 0x00, 0x0D, 'I', 'H', 'D', 'R'},
		{0x00, 0x00, 0x00, 0x10, 0x00, 0x00, 0x00, 0x08, 0x08, 0x02, 0x00, 0x00, 0x00},
		{0x00, 0x00, 0x00, 0x00},
	}, []byte{})
}

func TestAPIDependenciesCoverEditables(t *testing.T) {
	handler, auth, db, _ := testState(t)
	if _, err := auth.CreateUser(db.Ctx, "admin", "admin@example.com", "Korrekt-Pferd-42-Batterie!", "Admin", true); err != nil {
		t.Fatalf("create admin: %v", err)
	}
	cookies, token := loggedInAPISession(t, handler)

	// Upload a demo image (multipart as the studio does).
	png := demoPNG()
	boundary := "tonkagoboundary"
	uploadRequest := httptestRequest(t, http.MethodPost, "/admin/api/v1/assets/upload", cookies, token,
		"multipart/form-data; boundary="+boundary,
		"--"+boundary+"\r\n"+
			"Content-Disposition: form-data; name=\"file\"; filename=\"roesttrommel.png\"\r\n"+
			"Content-Type: image/png\r\n\r\n"+
			string(png)+"\r\n--"+boundary+"--\r\n")
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, uploadRequest)
	if recorder.Code != http.StatusCreated {
		t.Fatalf("upload = %d (%s)", recorder.Code, recorder.Body.String())
	}
	assetID := assetIDOf(recorder.Body.String())
	if assetID < 1 {
		t.Fatalf("asset id missing: %s", recorder.Body.String())
	}

	// A document whose image editable references the asset.
	code, created := apiRequest(t, handler, cookies, http.MethodPost, "/admin/api/v1/documents", token, map[string]any{"parent_id": 1, 
		"site_id": 1, "key": "with-image", "type": "document",
	})
	if code != http.StatusCreated {
		t.Fatalf("create = %d, %v", code, created)
	}
	documentID := int(apiMap(t, created)["id"].(float64))
	code, _ = apiRequest(t, handler, cookies, http.MethodPost,
		"/admin/api/v1/documents/"+itoa(documentID)+"/publish", token, map[string]any{
			"editables": []map[string]any{
				{"name": "hero_image", "type": "image", "data": map[string]any{
					"asset_id": itoa(assetID), "alt": "Rösttrommel",
				}},
			},
		})
	if code != http.StatusOK {
		t.Fatalf("publish = %d", code)
	}

	// The asset's required-by lists the document (delete guard data).
	code, deps := apiRequest(t, handler, cookies, http.MethodGet,
		"/admin/api/v1/dependencies/asset/"+itoa(assetID), "", nil)
	if code != http.StatusOK {
		t.Fatalf("dependencies = %d", code)
	}
	requiredBy, _ := apiMap(t, deps)["required_by"].([]any)
	if len(requiredBy) == 0 {
		t.Fatalf("editable dependency missing: %v", deps)
	}
	edge := apiMap(t, requiredBy[0])
	if edge["target_id"].(float64) != float64(documentID) {
		t.Fatalf("required_by edge = %v", edge)
	}

	// The delete guard refuses to remove the asset while the document
	// references it (no force).
	code, body := apiRequest(t, handler, cookies, http.MethodDelete,
		"/admin/api/v1/assets/"+itoa(assetID), token, nil)
	if code != http.StatusConflict {
		t.Fatalf("delete guard = %d, %v", code, body)
	}

	// The document requires the asset (requires direction).
	code, deps = apiRequest(t, handler, cookies, http.MethodGet,
		"/admin/api/v1/dependencies/document/"+itoa(documentID), "", nil)
	if code != http.StatusOK {
		t.Fatalf("document dependencies = %d", code)
	}
	requires, _ := apiMap(t, deps)["requires"].([]any)
	found := false
	for _, item := range requires {
		requiresEdge := apiMap(t, item)
		if requiresEdge["target_kind"] == "asset" && requiresEdge["target_id"].(float64) == float64(assetID) {
			found = true
		}
	}
	if !found {
		t.Fatalf("requires edge missing: %v", deps)
	}

	// After re-publishing without the editable the edge disappears.
	code, _ = apiRequest(t, handler, cookies, http.MethodPost,
		"/admin/api/v1/documents/"+itoa(documentID)+"/publish", token, map[string]any{"editables": []any{}})
	if code != http.StatusOK {
		t.Fatalf("re-publish = %d", code)
	}
	code, deps = apiRequest(t, handler, cookies, http.MethodGet,
		"/admin/api/v1/dependencies/asset/"+itoa(assetID), "", nil)
	if code != http.StatusOK {
		t.Fatalf("dependencies after republish = %d", code)
	}
	requiredBy, _ = apiMap(t, deps)["required_by"].([]any)
	if len(requiredBy) != 0 {
		t.Fatalf("stale editable edge: %v", deps)
	}
}

func TestAPIRoleAllowedClasses(t *testing.T) {
	handler, auth, db := testHandler(t)
	if _, err := auth.CreateUser(db.Ctx, "admin", "admin@example.com", "Korrekt-Pferd-42-Batterie!", "Admin", true); err != nil {
		t.Fatalf("create admin: %v", err)
	}
	cookies, token := loggedInAPISession(t, handler)

	// Two classes.
	for _, name := range []string{"Product", "Category"} {
		code, _ := apiRequest(t, handler, cookies, http.MethodPost, "/admin/api/v1/classes", token, map[string]any{
			"name": name, "definition": map[string]any{"fields": []any{}},
		})
		if code != http.StatusCreated {
			t.Fatalf("create class %s = %d", name, code)
		}
	}

	// A role whitelisting only Product.
	code, created := apiRequest(t, handler, cookies, http.MethodPost, "/admin/api/v1/roles", token, map[string]any{
		"name": "Produkt-Pflege", "permissions": []string{},
		"workspaces": []map[string]any{
			{"element_type": "object", "path_prefix": "/", "can_list": true, "can_create": true},
		},
		"allowed_classes": []string{"product"},
	})
	if code != http.StatusCreated {
		t.Fatalf("create role = %d, %v", code, created)
	}
	roleID := int(apiMap(t, created)["id"].(float64))

	// Detail returns the whitelist.
	code, detail := apiRequest(t, handler, cookies, http.MethodGet,
		"/admin/api/v1/roles/"+itoa(roleID), "", nil)
	if code != http.StatusOK {
		t.Fatalf("role detail = %d", code)
	}
	allowed, _ := apiMap(t, detail)["allowed_classes"].([]any)
	if len(allowed) != 1 || allowed[0] != "product" {
		t.Fatalf("allowed_classes = %v", detail)
	}

	// A user with that role may create Product objects only.
	code, _ = apiRequest(t, handler, cookies, http.MethodPost, "/admin/api/v1/users", token, map[string]any{
		"username": "pim", "email": "pim@example.com", "display_name": "Pim",
		"password": "Korrekt-Pferd-42-Batterie!", "language": "de", "is_admin": false,
	})
	if code != http.StatusCreated {
		t.Fatalf("create user = %d", code)
	}
	code, _ = apiRequest(t, handler, cookies, http.MethodPost,
		"/admin/api/v1/users/2/roles/"+itoa(roleID), token, nil)
	if code != http.StatusOK {
		t.Fatalf("assign role = %d", code)
	}
	pimCookies, pimToken := loginAs(t, handler, "pim", "Korrekt-Pferd-42-Batterie!")

	code, _ = apiRequest(t, handler, pimCookies, http.MethodPost, "/admin/api/v1/objects", pimToken, map[string]any{
		"kind": "object", "key": "p1", "class": "Product",
	})
	if code != http.StatusCreated {
		t.Fatalf("create allowed class = %d", code)
	}
	code, body := apiRequest(t, handler, pimCookies, http.MethodPost, "/admin/api/v1/objects", pimToken, map[string]any{
		"kind": "object", "key": "c1", "class": "Category",
	})
	if code != http.StatusForbidden || parseError(t, apiMap(t, body)).Error.Code != "forbidden" {
		t.Fatalf("create blocked class = %d, %v", code, body)
	}

	// Removing the whitelist (empty) lifts the restriction; the role
	// editor always sends the full state, so the workspace rides along.
	code, _ = apiRequest(t, handler, cookies, http.MethodPut,
		"/admin/api/v1/roles/"+itoa(roleID), token, map[string]any{
			"name": "Produkt-Pflege", "allowed_classes": []string{},
			"workspaces": []map[string]any{
				{"element_type": "object", "path_prefix": "/", "can_list": true, "can_create": true},
			},
		})
	if code != http.StatusOK {
		t.Fatalf("update role = %d", code)
	}
	code, _ = apiRequest(t, handler, pimCookies, http.MethodPost, "/admin/api/v1/objects", pimToken, map[string]any{
		"kind": "object", "key": "c2", "class": "Category",
	})
	if code != http.StatusCreated {
		t.Fatalf("create after lift = %d", code)
	}
}
