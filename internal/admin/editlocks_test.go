package admin_test

// Edit locks: acquire/renew/release flow with the foreign-holder
// conflict and admin takeover.

import (
	"errors"
	"net/http"
	"testing"

	"github.com/TonkaGo/TonkaGoCore/internal/bundlehost"
	"github.com/TonkaGo/TonkaGoCore/internal/core"
)

func TestAPIEditLocks(t *testing.T) {
	handler, auth, db, app := testState(t)
	if _, err := auth.CreateUser(db.Ctx, "admin", "admin@example.com", "Korrekt-Pferd-42-Batterie!", "Admin", true); err != nil {
		t.Fatalf("create admin: %v", err)
	}
	cookies, token := loggedInAPISession(t, handler)

	// A document to lock.
	code, created := apiRequest(t, handler, cookies, http.MethodPost, "/admin/api/v1/documents", token, map[string]any{"parent_id": 1,
		"site_id": 1, "key": "locked-doc", "type": "document",
	})
	if code != http.StatusCreated {
		t.Fatalf("create document = %d, %v", code, created)
	}
	documentID := int(apiMap(t, created)["id"].(float64))
	lockPath := "/admin/api/v1/elements/document/" + itoa(documentID) + "/editlock"

	// Free: not locked.
	code, body := apiRequest(t, handler, cookies, http.MethodGet, lockPath, "", nil)
	if code != http.StatusOK || apiMap(t, body)["locked"] != false {
		t.Fatalf("initial lock state = %d, %v", code, body)
	}

	// The admin acquires the lock.
	code, body = apiRequest(t, handler, cookies, http.MethodPost, lockPath, token, nil)
	if code != http.StatusOK || apiMap(t, body)["mine"] != true {
		t.Fatalf("acquire = %d, %v", code, body)
	}

	// A second user sees a foreign lock.
	code, _ = apiRequest(t, handler, cookies, http.MethodPost, "/admin/api/v1/users", token, map[string]any{
		"username": "second", "email": "second@example.com", "display_name": "Second",
		"password": "Korrekt-Pferd-42-Batterie!", "language": "de", "is_admin": false,
	})
	if code != http.StatusCreated {
		t.Fatalf("create second user = %d", code)
	}
	secondCookies, secondToken := loginAs(t, handler, "second", "Korrekt-Pferd-42-Batterie!")

	// Without list rights the lock read is forbidden.
	code, body = apiRequest(t, handler, secondCookies, http.MethodGet, lockPath, secondToken, nil)
	if code != http.StatusForbidden {
		t.Fatalf("denied lock read = %d, %v", code, body)
	}

	// Grant the editor a workspace covering the document.
	code, created = apiRequest(t, handler, cookies, http.MethodPost, "/admin/api/v1/roles", token, map[string]any{
		"name": "Editor", "permissions": []string{},
		"workspaces": []map[string]any{
			{"element_type": "document", "path_prefix": "/", "can_list": true, "can_view": true, "can_save": true},
		},
	})
	if code != http.StatusCreated {
		t.Fatalf("create role = %d, %v", code, created)
	}
	roleID := int(apiMap(t, created)["id"].(float64))
	code, _ = apiRequest(t, handler, cookies, http.MethodPost, "/admin/api/v1/users/2/roles/"+itoa(roleID), token, nil)
	if code != http.StatusOK {
		t.Fatalf("assign role = %d", code)
	}

	// Now the second user reads the foreign lock (holder shown).
	code, body = apiRequest(t, handler, secondCookies, http.MethodGet, lockPath, secondToken, nil)
	if code != http.StatusOK {
		t.Fatalf("foreign lock read = %d, %v", code, body)
	}
	state := apiMap(t, body)
	if state["locked"] != true || state["mine"] != false {
		t.Fatalf("foreign state = %v", state)
	}
	if state["username"] != "admin" {
		t.Fatalf("holder = %v", state)
	}

	// Acquisition by the second user conflicts (409).
	code, body = apiRequest(t, handler, secondCookies, http.MethodPost, lockPath, secondToken, nil)
	if code != http.StatusConflict {
		t.Fatalf("foreign acquire = %d, %v", code, body)
	}

	// Takeover moves the lock to the second user.
	code, body = apiRequest(t, handler, secondCookies, http.MethodPost, lockPath+"/takeover", secondToken, nil)
	if code != http.StatusOK || apiMap(t, body)["mine"] != true {
		t.Fatalf("takeover = %d, %v", code, body)
	}

	// The old owner must not overwrite the new editor, even as an admin.
	path := "/admin/api/v1/documents/" + itoa(documentID)
	payload := map[string]any{"editables": []any{map[string]any{"name": "title", "type": "input", "data": map[string]any{"text": "A"}}}}
	for _, action := range []string{"/save", "/publish"} {
		code, body = apiRequest(t, handler, cookies, http.MethodPost, path+action, token, payload)
		if code != http.StatusConflict {
			t.Fatalf("old editor %s = %d, %v", action, code, body)
		}
	}
	code, body = apiRequest(t, handler, secondCookies, http.MethodPost, path+"/save", secondToken, payload)
	if code != http.StatusOK || apiMap(t, body)["version"] != float64(1) {
		t.Fatalf("new editor save = %d, %v", code, body)
	}
	host := bundlehost.New(app, nil, nil, nil, nil).ForBundle("test-automation")
	system := host.SystemAccess("offline edit conflict test")
	if err := host.SaveDocumentEditables(db.Ctx, system, int64(documentID), nil); !errors.Is(err, core.ErrConflict) {
		t.Fatalf("automation save: %v", err)
	}
	if err := host.PublishDocument(db.Ctx, system, int64(documentID), nil); !errors.Is(err, core.ErrConflict) {
		t.Fatalf("automation publish: %v", err)
	}
	code, body = apiRequest(t, handler, cookies, http.MethodPost, path+"/restore", token, map[string]any{"version": 1})
	if code != http.StatusConflict {
		t.Fatalf("restore while locked = %d, %v", code, body)
	}
	// Revoke the role while the editor still owns the lock and session.
	if _, err := db.Pool.Exec(db.Ctx, "DELETE FROM user_roles WHERE role_id=$1", roleID); err != nil {
		t.Fatal(err)
	}
	code, body = apiRequest(t, handler, secondCookies, http.MethodPost, path+"/save", secondToken, payload)
	if code != http.StatusForbidden {
		t.Fatalf("revoked editor = %d, %v", code, body)
	}
	// The owner releases the lock.
	code, body = apiRequest(t, handler, secondCookies, http.MethodDelete, lockPath, secondToken, nil)
	if code != http.StatusOK {
		t.Fatalf("release = %d, %v", code, body)
	}
	code, body = apiRequest(t, handler, cookies, http.MethodGet, lockPath, "", nil)
	if code != http.StatusOK || apiMap(t, body)["locked"] != false {
		t.Fatalf("after release = %d, %v", code, body)
	}

	// Releasing a lock the user does not hold is idempotent.
	code, _ = apiRequest(t, handler, cookies, http.MethodDelete, lockPath, token, nil)
	if code != http.StatusOK {
		t.Fatalf("idempotent release = %d", code)
	}
}
