package admin_test

// The /plugins endpoint filters by manifest permissions: a user without
// the permission does not see the plugin, admins and permitted users
// do (pairs with the route guard, ARCHITECTURE.md §Erweiterbarkeit).

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/TonkaGo/TonkaGoCore/internal/admin"
)

func TestPluginsEndpointFiltersByPermissions(t *testing.T) {
	handler, adminCookie, _, creds := pluginGuardFixtures(t)
	editorCookie, plainCookie, _ := strings.Cut(creds, "\x00")

	for _, test := range []struct {
		name   string
		cookie string
		seen   bool
	}{
		{"admin", adminCookie, true},
		{"editor with demo.manage", editorCookie, true},
		{"plain user", plainCookie, false},
	} {
		request := httptest.NewRequest(http.MethodGet, "/admin/api/v1/plugins", nil)
		request.Header.Set("Cookie", test.cookie)
		recorder := httptest.NewRecorder()
		handler.ServeHTTP(recorder, request)
		if recorder.Code != http.StatusOK {
			t.Fatalf("%s: status = %d", test.name, recorder.Code)
		}
		var plugins []admin.PluginRegistration
		if err := json.Unmarshal(recorder.Body.Bytes(), &plugins); err != nil {
			t.Fatalf("%s: decode: %v", test.name, err)
		}
		seen := false
		for _, plugin := range plugins {
			if plugin.Key == "demo" {
				seen = true
			}
		}
		if seen != test.seen {
			t.Fatalf("%s: plugin visible = %v, want %v", test.name, seen, test.seen)
		}
	}
}
