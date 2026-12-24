package admin

import (
	"testing"

	"github.com/TonkaGo/TonkaGoCore/internal/core"
	"github.com/TonkaGo/TonkaGoCore/internal/eventbus"
	"github.com/TonkaGo/TonkaGoCore/internal/store/dbtest"
)

func TestEventLogWorkspaceAndSitePagination(t *testing.T) {
	db := dbtest.New(t)
	bus := eventbus.New(db.Pool)
	emit := func(e eventbus.Event) {
		t.Helper()
		if err := bus.Emit(db.Ctx, e); err != nil {
			t.Fatal(err)
		}
	}
	doc := eventbus.Event{Name: "document.save", Kind: "document", Path: "/shop/item", ElementID: 3, Data: map[string]any{"bundle": "visible"}}
	emit(doc)
	doc.ElementID = 4
	emit(doc)
	emit(eventbus.Event{Name: "document.move", Kind: "document", Path: "/shop/moved", Data: map[string]any{"old_path": "/private/from", "bundle": "hidden"}})
	emit(eventbus.Event{Name: "security.bundle_denied", Data: map[string]any{"bundle": "secret"}})
	emit(eventbus.Event{Name: "job.failed"})
	for i := 0; i < 101; i++ {
		emit(eventbus.Event{Name: "document.save", Kind: "document", Path: "/shopping/other"})
	}
	editor := core.UserAccess{GlobalPermissions: map[string]bool{PermissionEventsView: true},
		Workspaces: []core.WorkspaceGrant{{RoleID: 2, ElementType: core.ElementDocument, PathPrefix: "/", Rights: core.RightsAll}},
		Sites: &core.SitePolicy{Roots: []core.SiteBoundary{{ID: 1, Path: "/shop"}, {ID: 2, Path: "/shopping"}},
			Roles: map[int64]map[int64]bool{1: {1: true}}, Permissions: map[string][]int64{PermissionEventsView: {1}}}}
	// Simulate a previously stored event after a site boundary changed.
	historical := eventbus.Event{Kind: "document", Path: "/shop/old", Data: map[string]any{"site_id": float64(2)}}
	if logEntryVisible(editor.ForSitePermission(PermissionEventsView), historical) {
		t.Fatal("historical site restriction ignored")
	}
	keys, err := bus.BundleKeys(db.Ctx, false, func(e eventbus.Event) bool { return logEntryVisible(editor.ForSitePermission(PermissionEventsView), e) })
	if err != nil || len(keys) != 1 || keys[0] != "visible" {
		t.Fatalf("editor bundle list: %v %v", keys, err)
	}
	keys, err = bus.BundleKeys(db.Ctx, true, nil)
	if err != nil || len(keys) != 3 {
		t.Fatalf("admin bundle list: %v %v", keys, err)
	}
	filter := eventbus.Filter{Limit: 1, Security: true}
	for _, id := range []int64{4, 3} {
		rows, err := visibleLogPage(db.Ctx, bus, editor, filter)
		if err != nil || len(rows) != 1 || rows[0].ElementID != id {
			t.Fatalf("expected %d: %+v %v", id, rows, err)
		}
		filter.BeforeID = rows[0].ID
	}
	rows, err := visibleLogPage(db.Ctx, bus, core.UserAccess{IsAdmin: true}, eventbus.Filter{Name: "security.*"})
	if err != nil || len(rows) != 1 {
		t.Fatalf("admin security events: %+v %v", rows, err)
	}
}
