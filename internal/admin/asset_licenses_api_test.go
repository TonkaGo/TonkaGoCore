package admin_test

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/TonkaGo/TonkaGoCore/internal/core"
	"github.com/TonkaGo/TonkaGoCore/internal/service"
	"github.com/TonkaGo/TonkaGoCore/internal/store"
)

func TestAPIAssetDuplicatesAndLicenses(t *testing.T) {
	handler, auth, db, state := testState(t)
	admin, err := auth.CreateUser(db.Ctx, "admin", "admin@example.com", "Korrekt-Pferd-42-Batterie!", "Admin", true)
	if err != nil {
		t.Fatal(err)
	}
	editor, err := auth.CreateUser(db.Ctx, "editor", "editor@example.com", "Korrekt-Pferd-42-Batterie!", "Editor", false)
	if err != nil {
		t.Fatal(err)
	}
	const api = "/admin/api/v1"
	cookies, token := loggedInAPISession(t, handler)
	now := time.Now()
	day := func(offset int) string { return now.AddDate(0, 0, offset).Format(time.DateOnly) }
	insert := func(path, checksum, until string) int64 {
		t.Helper()
		metadata, _ := json.Marshal(map[string]string{"license_until": until})
		var id int64
		if err := db.Pool.QueryRow(db.Ctx, `INSERT INTO assets (filename, path, type, checksum, metadata, created_by) VALUES ($1, $2, 'image', $3, $4, $5) RETURNING id`,
			path[strings.LastIndex(path, "/")+1:], path, checksum, metadata, editor.ID).Scan(&id); err != nil {
			t.Fatal(err)
		}
		return id
	}
	first := insert("/open/a.jpg", "same", day(-1))
	insert("/open/b.jpg", "same", day(0))
	insert("/open/c.jpg", "half", day(30))
	insert("/secret/d.jpg", "half", day(31))
	insert("/open/e.jpg", "", "")

	call := func(method, path string, body any, want int) map[string]any {
		t.Helper()
		code, result := apiRequest(t, handler, cookies, method, api+path, token, body)
		if code != want {
			t.Fatalf("%s %s = %d, want %d: %v", method, path, code, want, result)
		}
		return apiMap(t, result)
	}
	grid := func(query string) []string {
		t.Helper()
		found := []string{}
		for _, item := range call(http.MethodGet, "/assets/grid?"+query, nil, http.StatusOK)["items"].([]any) {
			found = append(found, apiMap(t, item)["path"].(string))
		}
		return found
	}
	for query, want := range map[string][]string{
		"duplicates=true":                 {"/open/c.jpg", "/secret/d.jpg", "/open/a.jpg", "/open/b.jpg"},
		"license=expired":                 {"/open/a.jpg"},
		"license=soon":                    {"/open/b.jpg", "/open/c.jpg"},
		"license=soon&duplicates=true":    {"/open/c.jpg", "/open/b.jpg"},
		"license=soon&missing=copyright&": {"/open/b.jpg", "/open/c.jpg"},
	} {
		if got := grid(query); !slices.Equal(got, want) {
			t.Errorf("%s = %v, want %v", query, got, want)
		}
	}
	call(http.MethodGet, "/assets/grid?license=never", nil, http.StatusBadRequest)

	path := fmt.Sprintf("/assets/%d", first)
	twins, _ := call(http.MethodGet, path, nil, http.StatusOK)["duplicates"].([]any)
	if len(twins) != 1 || apiMap(t, twins[0])["path"] != "/open/b.jpg" {
		t.Fatalf("duplicates = %v", twins)
	}
	for _, value := range []any{"2027-02-30", "soon", 5} {
		call(http.MethodPut, path+"/metadata", map[string]any{"metadata": map[string]any{"license_until": value}}, http.StatusBadRequest)
	}
	for _, value := range []any{"", day(-1)} {
		call(http.MethodPut, path+"/metadata", map[string]any{"metadata": map[string]any{"license_until": value}}, http.StatusOK)
	}

	// A duplicate in a folder without the view right stays unknown.
	restricted := core.UserAccess{UserID: editor.ID, Workspaces: []core.WorkspaceGrant{
		{RoleID: 1, ElementType: core.ElementAsset, PathPrefix: "/", Rights: core.PathRights{List: true, View: true}},
		{RoleID: 1, ElementType: core.ElementAsset, PathPrefix: "/secret", Rights: core.PathRights{}},
	}}
	page, err := state.Assets.Grid(db.Ctx, restricted, core.AssetGridFilter{Duplicates: true})
	if err != nil || page.Total != 2 || page.Items[0].Path != "/open/a.jpg" {
		t.Fatalf("restricted duplicates = %+v, %v", page, err)
	}
	if hidden, err := state.Assets.Duplicates(db.Ctx, restricted, core.Asset{ID: 0, Type: "image", Checksum: "half"}); err != nil || len(hidden) != 1 {
		t.Fatalf("restricted twins = %+v, %v", hidden, err)
	}

	sent := map[int64]string{}
	notices := service.LicenseNotices{
		Store: store.NewAssets(db.Pool, db.Queries()), Users: store.NewUsers(db.Queries()),
		Access: func(_ context.Context, id int64) (core.UserAccess, error) {
			if id == admin.ID {
				return core.UserAccess{UserID: id, IsAdmin: true}, nil
			}
			return core.UserAccess{UserID: id}, nil
		},
		Notify: func(_ context.Context, id int64, title, body, _ string) (core.Notification, error) {
			sent[id] = title + "\n" + body
			return core.Notification{}, nil
		},
	}
	if count, err := notices.Run(db.Ctx, now); err != nil || count != 3 {
		t.Fatalf("notices = %d, %v", count, err)
	}
	if len(sent) != 1 || strings.Count(sent[admin.ID], "\n") != 3 || !strings.Contains(sent[admin.ID], day(-1)+": /open/a.jpg") {
		t.Fatalf("sent = %v", sent)
	}
	if count, err := notices.Run(db.Ctx, now); err != nil || count != 0 {
		t.Fatalf("second run = %d, %v", count, err)
	}
	// The day after, b.jpg has ended and d.jpg is due for the first time.
	if count, err := notices.Run(db.Ctx, now.AddDate(0, 0, 1)); err != nil || count != 2 {
		t.Fatalf("next day = %d, %v", count, err)
	}
}
