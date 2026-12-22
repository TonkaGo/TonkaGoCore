package admin_test

import (
	"fmt"
	"testing"

	"github.com/TonkaGo/TonkaGoCore/internal/core"
	"github.com/TonkaGo/TonkaGoCore/internal/store"
	"github.com/TonkaGo/TonkaGoCore/internal/store/dbtest"
)

func TestBrickElementDependenciesAllKinds(t *testing.T) {
	db := dbtest.New(t)
	var sourceID, documentID, assetID, objectID int64
	for _, spec := range []struct {
		query string
		id    *int64
	}{
		{`INSERT INTO documents (site_id,key,path,type) VALUES (1,'source','/source','document') RETURNING id`, &sourceID},
		{`INSERT INTO documents (site_id,key,path,type) VALUES (1,'target','/target','document') RETURNING id`, &documentID},
		{`INSERT INTO assets (filename,path,type) VALUES ('target','/target','folder') RETURNING id`, &assetID},
		{`INSERT INTO objects (key,path,type) VALUES ('target','/target','folder') RETURNING id`, &objectID},
	} {
		if err := db.Pool.QueryRow(db.Ctx, spec.query).Scan(spec.id); err != nil {
			t.Fatal(err)
		}
	}
	data := fmt.Sprintf(`{"bricks":[{"type":"selector","data":{"target":{"type":"asset","id":%d}}},{"type":"selector","data":{"target":{"type":"document","id":%d}}},{"type":"selector","data":{"target":{"type":"object","id":%d}}}]}`, assetID, documentID, objectID)
	if _, err := db.Pool.Exec(db.Ctx, `INSERT INTO document_editables_draft (document_id,name,type,data) VALUES ($1,'areas:content','block',$2::jsonb)`, sourceID, data); err != nil {
		t.Fatal(err)
	}
	dependencies := store.NewDependencies(db.Queries(), store.NewDocuments(db.Pool, db.Queries()), store.NewAssets(db.Pool, db.Queries()), store.NewObjects(db.Pool, db.Queries()))
	dependencies.SetBrickTypes(stubBrickTypes{
		"selector": {Key: "selector", Settings: []core.BrickField{{Name: "target", Type: "element"}}},
	})
	for _, stage := range []string{"draft", "live"} {
		if stage == "live" {
			if _, err := db.Pool.Exec(db.Ctx, `INSERT INTO document_editables (document_id,name,type,data)
				SELECT document_id,name,type,data FROM document_editables_draft WHERE document_id=$1`, sourceID); err != nil {
				t.Fatal(err)
			}
			if _, err := db.Pool.Exec(db.Ctx, `DELETE FROM document_editables_draft WHERE document_id=$1`, sourceID); err != nil {
				t.Fatal(err)
			}
		}
		for _, target := range []struct {
			kind string
			id   int64
		}{{"asset", assetID}, {"document", documentID}, {"object", objectID}} {
			ids, err := dependencies.GridTargets(db.Ctx, target.kind)
			if err != nil || !ids[target.id] {
				t.Fatalf("%s grid %s = %v %v", stage, target.kind, ids, err)
			}
			edges, err := dependencies.RequiredBy(db.Ctx, target.kind, target.id)
			if err != nil || len(edges) != 1 || edges[0].TargetID != sourceID {
				t.Fatalf("%s %s dependency = %v, %v", stage, target.kind, edges, err)
			}
		}
		edges, err := dependencies.Requires(db.Ctx, "document", sourceID)
		if err != nil || len(edges) != 3 {
			t.Fatalf("%s document dependencies = %v, %v", stage, edges, err)
		}
	}
}
