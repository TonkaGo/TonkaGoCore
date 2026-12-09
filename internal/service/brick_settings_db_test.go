package service

import (
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"testing"

	"github.com/tonkago/tonkago/internal/core"
	"github.com/tonkago/tonkago/internal/store"
	"github.com/tonkago/tonkago/internal/store/dbtest"
)

func TestBrickSettingsSavePublishAndRestore(t *testing.T) {
	db := dbtest.New(t)
	var documentID, userID, folderID int64
	if err := db.Pool.QueryRow(db.Ctx, `INSERT INTO users (username, email, password_hash, display_name)
		VALUES ('brick-editor', 'brick@example.test', 'test-only', 'Editor') RETURNING id`).Scan(&userID); err != nil {
		t.Fatal(err)
	}
	if err := db.Pool.QueryRow(db.Ctx, `INSERT INTO documents (site_id, key, path, type)
		VALUES (1, 'brick-page', '/brick-page', 'page') RETURNING id`).Scan(&documentID); err != nil {
		t.Fatal(err)
	}
	if err := db.Pool.QueryRow(db.Ctx, `INSERT INTO assets (filename, path, type)
		VALUES ('gallery', '/gallery', 'folder') RETURNING id`).Scan(&folderID); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Pool.Exec(db.Ctx, `INSERT INTO assets (parent_id, filename, path, type)
		VALUES ($1, 'one.jpg', '/gallery/one.jpg', 'image')`, folderID); err != nil {
		t.Fatal(err)
	}
	assets := NewAssetService(store.NewAssets(db.Queries()), nil, nil)
	documents := NewDocumentService(store.NewDocuments(db.Pool, db.Queries()), store.NewVersions(db.Queries()))
	documents.SetBrickAssets(assets)
	documents.SetBricks(testBrickSettingsRegistry{})
	access := core.UserAccess{UserID: userID, Workspaces: []core.WorkspaceGrant{
		{RoleID: 1, ElementType: core.ElementDocument, PathPrefix: "/brick-page", Rights: core.PathRights{View: true, Save: true, Publish: true}},
		{RoleID: 1, ElementType: core.ElementAsset, PathPrefix: "/gallery", Rights: core.PathRights{View: true, List: true}},
	}}
	raw := fmt.Sprintf(`{"bricks":[{"id":"a","type":"gallery","data":{"folder_id":"%d","color":"dark"}}]}`, folderID)
	rows := []core.DocumentEditable{
		{Name: "areas:content", Type: "block", Data: json.RawMessage(raw)},
		{Name: "custom", Type: "plugin-checkbox", Data: json.RawMessage(`{"value":false}`)},
	}
	version, err := documents.SaveEditables(db.Ctx, access, userID, documentID, rows)
	if err != nil {
		t.Fatalf("save: %v", err)
	}
	if _, err := documents.Publish(db.Ctx, access, userID, documentID, rows); err != nil {
		t.Fatalf("publish: %v", err)
	}
	access.Workspaces = append(access.Workspaces, core.WorkspaceGrant{
		RoleID: 1, ElementType: core.ElementAsset, PathPrefix: "/gallery/one.jpg", Rights: core.PathRights{},
	})
	if _, err := documents.SaveEditables(db.Ctx, access, userID, documentID, rows); !errors.Is(err, core.ErrForbidden) {
		t.Fatalf("save with inaccessible image: %v", err)
	}
	if _, err := documents.Publish(db.Ctx, access, userID, documentID, rows); !errors.Is(err, core.ErrForbidden) {
		t.Fatalf("publish with inaccessible image: %v", err)
	}
	if _, err := documents.RestoreVersion(db.Ctx, access, userID, documentID, version); !errors.Is(err, core.ErrForbidden) {
		t.Fatalf("restore with inaccessible image: %v", err)
	}
	access.Workspaces = access.Workspaces[:2]
	if _, err := documents.RestoreVersion(db.Ctx, access, userID, documentID, version); err != nil {
		t.Fatalf("restore: %v", err)
	}
	draft, err := documents.ListEditablesDraft(db.Ctx, access, documentID)
	if err != nil || len(draft) != 2 || draft[0].Type != "block" || draft[1].Type != "plugin-checkbox" {
		t.Fatalf("restored draft = %+v, %v", draft, err)
	}
	var custom map[string]any
	if err := json.Unmarshal(draft[1].Data, &custom); err != nil || custom["value"] != false {
		t.Fatalf("restored custom editable = %s, %v", draft[1].Data, err)
	}
	if _, err := documents.WorkingEditables(db.Ctx, core.UserAccess{UserID: userID}, documentID); !errors.Is(err, core.ErrForbidden) {
		t.Fatalf("working editables without view permission: %v", err)
	}
	var restored, expected any
	if err := json.Unmarshal(draft[0].Data, &restored); err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(rows[0].Data, &expected); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(restored, expected) {
		t.Fatalf("restored draft = %s, want %s", draft[0].Data, rows[0].Data)
	}
}
