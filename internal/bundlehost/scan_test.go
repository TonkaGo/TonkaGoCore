package bundlehost

import (
	"context"
	"errors"
	"os"
	"reflect"
	"runtime"
	"testing"
	"time"

	"github.com/TonkaGo/TonkaGoCore/bundle"
	"github.com/TonkaGo/TonkaGoCore/internal/bundleaccess"
	"github.com/TonkaGo/TonkaGoCore/internal/core"
	"github.com/TonkaGo/TonkaGoCore/internal/service"
	"github.com/TonkaGo/TonkaGoCore/internal/store"
	"github.com/TonkaGo/TonkaGoCore/internal/store/dbtest"
	"github.com/TonkaGo/TonkaGoCore/internal/store/sqlc"
	"github.com/jackc/pgx/v5"
)

type scanCounter struct {
	sqlc.DBTX
	calls int
}

func (c *scanCounter) Query(ctx context.Context, s string, a ...any) (pgx.Rows, error) {
	c.calls++
	return c.DBTX.Query(ctx, s, a...) //nolint:rowserrcheck // the caller reads the rows
}
func (c *scanCounter) QueryRow(ctx context.Context, s string, a ...any) pgx.Row {
	c.calls++
	return c.DBTX.QueryRow(ctx, s, a...)
}

func TestDocumentScanCost(t *testing.T) {
	if os.Getenv("TONKAGO_SCAN_BENCH") != "1" {
		t.Skip("set TONKAGO_SCAN_BENCH=1 for 10000 documents")
	}
	db := dbtest.New(t)
	_, err := db.Pool.Exec(db.Ctx, `INSERT INTO documents(site_id,key,path,type,language,published)
 SELECT site_id,'d'||i,'/d'||i,'document','de',true FROM documents CROSS JOIN generate_series(1,9999) i WHERE path='/'`)
	if err != nil {
		t.Fatal(err)
	}
	counter := &scanCounter{DBTX: db.Pool}
	q := sqlc.New(counter)
	host := &Host{documents: service.NewDocumentService(store.NewDocuments(db.Pool, q), store.NewVersions(q))}
	access := bundleaccess.FromUser(core.UserAccess{IsAdmin: true})
	published := true
	filter := bundle.DocumentFilter{Type: bundle.DocumentTypeDocument, IncludeSite: true, Published: &published, PerPage: 500}
	for range 3 {
		runtime.GC()
		var before, after runtime.MemStats
		runtime.ReadMemStats(&before)
		counter.calls = 0
		start := time.Now()
		var docs []bundle.Document
		err := bundle.EachDocument(db.Ctx, host, access, filter, func(d bundle.Document) bool { docs = append(docs, d); return true })
		if err != nil {
			t.Fatal(err)
		}
		if counter.calls > 22 {
			t.Fatalf("expected a single traversal, got %d queries", counter.calls)
		}
		elapsed := time.Since(start)
		runtime.ReadMemStats(&after)
		if len(docs) != 10000 {
			t.Fatal(len(docs))
		}
		t.Logf("documents=%d queries=%d time=%v allocated=%.1f MiB", len(docs), counter.calls, elapsed, float64(after.TotalAlloc-before.TotalAlloc)/(1<<20))
	}
}

func TestDocumentScanVisibilityAndPaging(t *testing.T) {
	db := dbtest.New(t)
	_, err := db.Pool.Exec(db.Ctx, `INSERT INTO documents(site_id,key,path,type,language,published,nav_name,seo_title)
 SELECT site_id,'test'||i,CASE WHEN i<=500 THEN '/a/' ELSE '/z/' END||i,'document','de',i%2=0,'Entry','Title'
 FROM documents CROSS JOIN generate_series(1,1002) i WHERE path='/'`)
	if err != nil {
		t.Fatal(err)
	}
	repo := store.NewDocuments(db.Pool, db.Queries())
	host := &Host{documents: service.NewDocumentService(repo, store.NewVersions(db.Queries()))}
	all, err := repo.SearchGrid(db.Ctx, "", "", 2000, 0)
	if err != nil {
		t.Fatal(err)
	}
	scoped := core.UserAccess{UserID: 7, Workspaces: []core.WorkspaceGrant{{RoleID: 1, ElementType: core.ElementDocument, PathPrefix: "/z", Rights: core.PathRights{View: true}}}}
	for _, user := range []core.UserAccess{{IsAdmin: true}, scoped, {}} {
		var want, got []bundle.Document
		for _, d := range all {
			if user.Allows(core.ElementDocument, d.Path, core.RightView) {
				want = append(want, toBundleDocument(d))
			}
		}
		err := bundle.EachDocument(db.Ctx, host, bundleaccess.FromUser(user), bundle.DocumentFilter{Page: 8, PerPage: 1}, func(d bundle.Document) bool { got = append(got, d); return true })
		if err != nil || !reflect.DeepEqual(want, got) {
			t.Fatalf("grid mismatch: want %d, got %d: %v", len(want), len(got), err)
		}
	}
	live := true
	filter := bundle.DocumentFilter{Published: &live, Language: "de", Query: "entry", SiteKey: "default", PathPrefix: "/z/", ExcludeTypes: []string{"folder"}, Page: 2, PerPage: 250}
	page, err := host.ListDocuments(db.Ctx, bundleaccess.FromUser(scoped), filter)
	if err != nil || page.Total != 251 || len(page.Items) != 1 || page.Items[0].SiteKey != "default" {
		t.Fatal(page.Total, len(page.Items), err)
	}
	filter.UpdatedSince = page.Items[0].UpdatedAt
	page, err = host.ListDocuments(db.Ctx, bundleaccess.FromUser(scoped), filter)
	if err != nil || page.Total != 0 {
		t.Fatal("strict cutoff", page.Total, err)
	}
	ctx, cancel := context.WithCancel(db.Ctx)
	defer cancel()
	n := 0
	err = host.EachDocument(ctx, bundleaccess.FromUser(scoped), bundle.DocumentFilter{}, func(bundle.Document) bool { n++; cancel(); return true })
	if !errors.Is(err, context.Canceled) || n != 1 {
		t.Fatal("cancel", n, err)
	}
}

type pageOnlyHost struct {
	bundle.Host
	calls int
}

func (h *pageOnlyHost) ListDocuments(_ context.Context, _ bundle.Access, f bundle.DocumentFilter) (bundle.DocumentPage, error) {
	h.calls++
	return bundle.DocumentPage{Items: []bundle.Document{{ID: int64(f.Page)}}, Total: 3}, nil
}
func TestDocumentScanFallback(t *testing.T) {
	h := &pageOnlyHost{}
	err := bundle.EachDocument(t.Context(), h, bundle.Access{}, bundle.DocumentFilter{Page: 8}, func(d bundle.Document) bool { return d.ID < 2 })
	if err != nil || h.calls != 2 {
		t.Fatal(h.calls, err)
	}
}
