package service

import (
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"testing"

	"github.com/tonkago/tonkago/internal/core"
	"github.com/tonkago/tonkago/internal/store"
	"github.com/tonkago/tonkago/internal/store/dbtest"
	"github.com/tonkago/tonkago/internal/store/sqlc"
)

func TestRelationEditableLifecycleAndDependencies(t *testing.T) {
	db := dbtest.New(t)
	var userID, pageID, firstID, secondID int64
	if err := db.Pool.QueryRow(db.Ctx, `INSERT INTO users (username,email,password_hash,display_name) VALUES ('relation-test','relation@example.test','test','Editor') RETURNING id`).Scan(&userID); err != nil {
		t.Fatal(err)
	}
	for _, row := range []struct {
		key string
		id  *int64
	}{{"relation-page", &pageID}, {"relation-first", &firstID}, {"relation-second", &secondID}} {
		if err := db.Pool.QueryRow(db.Ctx, `INSERT INTO documents (site_id,key,path,type) VALUES (1,$1,$2,'page') RETURNING id`, row.key, "/"+row.key).Scan(row.id); err != nil {
			t.Fatal(err)
		}
	}
	documents := NewDocumentService(store.NewDocuments(db.Pool, db.Queries()), store.NewVersions(db.Queries()))
	access := core.UserAccess{UserID: userID, Workspaces: []core.WorkspaceGrant{
		{ElementType: core.ElementDocument, PathPrefix: "/relation-page", Rights: core.PathRights{View: true, Save: true, Publish: true}},
		{ElementType: core.ElementDocument, PathPrefix: "/relation-first", Rights: core.PathRights{View: true}},
		{ElementType: core.ElementDocument, PathPrefix: "/relation-second", Rights: core.PathRights{View: true}},
	}}
	row := core.DocumentEditable{Name: "relation", Type: core.EditableTypeRelation, Data: json.RawMessage(fmt.Sprintf(`{"value":{"type":"document","id":%d}}`, firstID))}
	version, err := documents.SaveEditables(db.Ctx, access, userID, pageID, []core.DocumentEditable{row})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := documents.Publish(db.Ctx, access, userID, pageID, []core.DocumentEditable{row}); err != nil {
		t.Fatal(err)
	}
	row.Data = json.RawMessage(fmt.Sprintf(`"{\"value\":{\"type\":\"document\",\"id\":%d}}"`, secondID))
	if _, err := documents.SaveEditables(db.Ctx, access, userID, pageID, []core.DocumentEditable{row}); err != nil {
		t.Fatal(err)
	}
	for _, id := range []int64{firstID, secondID} {
		rows, err := db.Queries().DependencyEditableRelationsRequiredBy(db.Ctx, sqlc.DependencyEditableRelationsRequiredByParams{TargetType: "document", TargetID: strconv.FormatInt(id, 10)})
		if err != nil || len(rows) != 1 || rows[0].ID != pageID {
			t.Fatalf("required by %d: %+v, %v", id, rows, err)
		}
	}
	requires, err := db.Queries().DependencyEditableRelationsRequires(db.Ctx, pageID)
	if err != nil || len(requires) != 2 {
		t.Fatalf("requires: %+v, %v", requires, err)
	}
	noTargetAccess := access
	noTargetAccess.Workspaces = access.Workspaces[:1]
	if _, err := documents.SaveEditables(db.Ctx, noTargetAccess, userID, pageID, []core.DocumentEditable{row}); !errors.Is(err, core.ErrForbidden) {
		t.Fatalf("save without target access: %v", err)
	}
	if _, err := documents.Publish(db.Ctx, noTargetAccess, userID, pageID, []core.DocumentEditable{row}); !errors.Is(err, core.ErrForbidden) {
		t.Fatalf("publish without target access: %v", err)
	}
	if _, err := documents.RestoreVersion(db.Ctx, noTargetAccess, userID, pageID, version); !errors.Is(err, core.ErrForbidden) {
		t.Fatalf("restore without target access: %v", err)
	}
	if _, err := documents.RestoreVersion(db.Ctx, access, userID, pageID, version); err != nil {
		t.Fatalf("restore: %v", err)
	}
}
