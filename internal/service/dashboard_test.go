package service

import (
	"context"
	"errors"
	"testing"

	"github.com/TonkaGo/TonkaGoCore/internal/core"
	"github.com/TonkaGo/TonkaGoCore/internal/store"
	"github.com/TonkaGo/TonkaGoCore/internal/store/dbtest"
)

// TestDashboardOverviewRespectsRights: admins see every figure; a user
// without rights sees no counts and only elements they may view.
func TestDashboardOverviewRespectsRights(t *testing.T) {
	db := dbtest.New(t)
	svc := NewDashboardService(store.NewDashboard(db.Pool))
	// The schema seeds a start document: compare changes, not absolutes.
	base, err := svc.Overview(db.Ctx, 1, core.UserAccess{UserID: 1, IsAdmin: true})
	if err != nil {
		t.Fatal(err)
	}
	for _, query := range []string{
		`INSERT INTO documents (site_id,key,path,type,published) VALUES (1,'open','/open','document',true)`,
		`INSERT INTO documents (site_id,key,path,type) VALUES (1,'secret','/secret','document')`,
		`INSERT INTO assets (filename,path,type,size_bytes) VALUES ('a.jpg','/a.jpg','image',100)`,
	} {
		if _, err := db.Pool.Exec(db.Ctx, query); err != nil {
			t.Fatal(err)
		}
	}
	admin, err := svc.Overview(db.Ctx, 1, core.UserAccess{UserID: 1, IsAdmin: true})
	if err != nil {
		t.Fatal(err)
	}
	if admin.Documents == nil || admin.Documents.Published != base.Documents.Published+1 || admin.Documents.Total != base.Documents.Total+2 {
		t.Fatalf("documents = %+v", admin.Documents)
	}
	if admin.Assets == nil || admin.Assets.Bytes != 100 || len(admin.Assets.ByType) != 1 || admin.Classes == nil {
		t.Fatalf("assets/classes = %+v / %v", admin.Assets, admin.Classes)
	}
	if len(admin.Recent) < 3 {
		t.Fatalf("admin recent = %+v", admin.Recent)
	}

	viewer := core.UserAccess{UserID: 2, Workspaces: []core.WorkspaceGrant{{
		RoleID: 1, ElementType: core.ElementDocument, PathPrefix: "/open", Rights: core.PathRights{View: true},
	}}}
	limited, err := svc.Overview(db.Ctx, 2, viewer)
	if err != nil {
		t.Fatal(err)
	}
	if limited.Documents != nil || limited.Assets != nil || limited.Classes != nil {
		t.Fatalf("limited sees counts: %+v %+v %v", limited.Documents, limited.Assets, limited.Classes)
	}
	if len(limited.Recent) != 1 || limited.Recent[0].Path != "/open" {
		t.Fatalf("limited recent = %+v", limited.Recent)
	}
}

// TestDashboardWidgets: provider cards are merged; a failing provider
// only drops its own card.
func TestDashboardWidgets(t *testing.T) {
	db := dbtest.New(t)
	svc := NewDashboardService(store.NewDashboard(db.Pool))
	var seen int64
	svc.SetWidgetSources([]core.DashboardWidgetSource{
		func(_ context.Context, userID int64) ([]core.DashboardWidget, error) {
			seen = userID
			return []core.DashboardWidget{{Key: "seo", Title: "SEO", Stats: []core.DashboardStat{{Label: "Visits", Value: "12"}}}}, nil
		},
		func(context.Context, int64) ([]core.DashboardWidget, error) { return nil, errors.New("boom") },
	})
	overview, err := svc.Overview(db.Ctx, 7, core.UserAccess{UserID: 7, IsAdmin: true})
	if err != nil {
		t.Fatal(err)
	}
	if seen != 7 || len(overview.Widgets) != 1 || overview.Widgets[0].Key != "seo" {
		t.Fatalf("widgets = %+v (user %d)", overview.Widgets, seen)
	}
}
