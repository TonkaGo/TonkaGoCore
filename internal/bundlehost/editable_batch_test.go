package bundlehost

import (
	"os"
	"reflect"
	"runtime"
	"slices"
	"testing"
	"time"

	"github.com/TonkaGo/TonkaGoCore/bundle"
	"github.com/TonkaGo/TonkaGoCore/internal/bundleaccess"
	"github.com/TonkaGo/TonkaGoCore/internal/core"
	"github.com/TonkaGo/TonkaGoCore/internal/service"
	"github.com/TonkaGo/TonkaGoCore/internal/store"
	"github.com/TonkaGo/TonkaGoCore/internal/store/dbtest"
	"github.com/TonkaGo/TonkaGoCore/internal/store/sqlc"
)

func editableFixture(t *testing.T, n int) (*dbtest.DB, *Host, *scanCounter, []int64) {
	t.Helper()
	db := dbtest.New(t)
	rows, err := db.Pool.Query(db.Ctx, `INSERT INTO documents(site_id,key,path,type,language,published)
 SELECT site_id,'p'||i,'/p'||i,'document','de',true FROM documents CROSS JOIN generate_series(1,$1::int) i WHERE path='/' RETURNING id`, n)
	if err != nil {
		t.Fatal(err)
	}
	var ids []int64
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			t.Fatal(err)
		}
		ids = append(ids, id)
	}
	if rows.Err() != nil || len(ids) != n {
		t.Fatal(rows.Err(), len(ids))
	}
	for _, query := range []string{
		`INSERT INTO document_editables(document_id,name,type,data) SELECT id,field,'input',jsonb_build_object('text',field||id) FROM documents CROSS JOIN unnest(ARRAY['title','body']) field WHERE path<>'/'`,
		`INSERT INTO document_editables_draft(document_id,name,type,data) SELECT id,'body','input',jsonb_build_object('text','draft'||id) FROM documents WHERE id%2=0 AND path<>'/'`,
	} {
		if _, err := db.Pool.Exec(db.Ctx, query); err != nil {
			t.Fatal(err)
		}
	}
	counter := &scanCounter{DBTX: db.Pool}
	q := sqlc.New(counter)
	return db, &Host{documents: service.NewDocumentService(store.NewDocuments(db.Pool, q), store.NewVersions(q))}, counter, ids
}

func TestEditableReadCost(t *testing.T) {
	if os.Getenv("TONKAGO_EDITABLE_BENCH") != "1" {
		t.Skip("opt-in cost comparison")
	}
	db, h, c, ids := editableFixture(t, 10000)
	a := bundleaccess.FromUser(core.UserAccess{IsAdmin: true})
	for _, mode := range []string{"single", "batch"} {
		for range 3 {
			runtime.GC()
			var start, end runtime.MemStats
			runtime.ReadMemStats(&start)
			c.calls = 0
			began := time.Now()
			count := 0
			if mode == "single" {
				for _, id := range ids {
					fields, err := h.DocumentEditables(db.Ctx, a, id)
					if err != nil {
						t.Fatal(err)
					}
					count += len(fields)
				}
			} else {
				for chunk := range slices.Chunk(ids, bundle.EditableBatchSize) {
					batch, err := h.DocumentEditablesBatch(db.Ctx, a, chunk)
					if err != nil {
						t.Fatal(err)
					}
					for _, id := range chunk {
						count += len(batch[id])
					}
				}
			}
			if mode == "batch" && c.calls != 200 {
				t.Fatal(c.calls)
			}
			elapsed := time.Since(began)
			runtime.ReadMemStats(&end)
			if count != 15000 {
				t.Fatal(count)
			}
			t.Logf("%s queries=%d elapsed=%s allocated=%.1f MiB", mode, c.calls, elapsed, float64(end.TotalAlloc-start.TotalAlloc)/(1<<20))
		}
	}

}

func TestEditableBatchParity(t *testing.T) {
	db, h, c, ids := editableFixture(t, 6)
	_, err := db.Pool.Exec(db.Ctx, `UPDATE document_editables SET data='42'::jsonb WHERE name='body'`)
	if err != nil {
		t.Fatal(err)
	}
	for _, user := range []core.UserAccess{{IsAdmin: true}, {UserID: 7, Workspaces: []core.WorkspaceGrant{{RoleID: 1, ElementType: core.ElementDocument, PathPrefix: "/p1", Rights: core.PathRights{View: true}}}}, {}} {
		a := bundleaccess.FromUser(user)
		want := map[int64][]bundle.Editable{}
		for _, id := range ids {
			if fields, err := h.DocumentEditables(db.Ctx, a, id); err == nil && len(fields) > 0 {
				want[id] = fields
			}
		}
		c.calls = 0
		got, err := h.DocumentEditablesBatch(db.Ctx, a, append(slices.Clone(ids), ids[0], 999999, 1))
		if err != nil || !reflect.DeepEqual(want, got) || c.calls > 2 {
			t.Fatalf("batch mismatch: %v %v %v", err, want, got)
		}
	}
	c.calls = 0
	if _, err := h.DocumentEditablesBatch(db.Ctx, bundle.Access{}, make([]int64, bundle.EditableBatchSize+1)); err == nil || c.calls != 0 {
		t.Fatal("oversized request")
	}
}

func TestEditableBatchRejectsMoveDuringRead(t *testing.T) {
	db, _, _, ids := editableFixture(t, 1)
	repo := store.NewDocuments(db.Pool, db.Queries())
	checked := false
	result, err := repo.WorkingEditableBatch(db.Ctx, ids, func(path string) bool {
		checked = true
		if _, err := db.Pool.Exec(db.Ctx, `UPDATE documents SET path='/hidden/moved' WHERE id=$1`, ids[0]); err != nil {
			t.Fatal(err)
		}
		return path == "/p1"
	})
	if err != nil || !checked || len(result) != 0 {
		t.Fatal("moved document returned", result, err)
	}
}
