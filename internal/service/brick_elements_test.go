package service

import (
	"encoding/json"
	"errors"
	"fmt"
	"testing"

	"github.com/TonkaGo/TonkaGoCore/internal/core"
	"github.com/TonkaGo/TonkaGoCore/internal/store"
	"github.com/TonkaGo/TonkaGoCore/internal/store/dbtest"
)

type elementSettingsRegistry struct {
	field core.BrickField
}

func (r elementSettingsRegistry) Type(key string) (core.BrickType, bool) {
	return core.BrickType{Key: key, Settings: []core.BrickField{r.field}}, key == "selector"
}

func TestBrickElementSettingsValidationAndLifecycle(t *testing.T) {
	db := dbtest.New(t)
	var userID, pageID, assetID, videoID, classID, objectID int64
	queries := []struct {
		sql string
		id  *int64
	}{
		{`INSERT INTO users (username,email,password_hash,display_name) VALUES ('selector-editor','selector@example.test','test','Editor') RETURNING id`, &userID},
		{`INSERT INTO documents (site_id,key,path,type) VALUES (1,'selector-page','/selector-page','document') RETURNING id`, &pageID},
		{`INSERT INTO assets (filename,path,type) VALUES ('selector-image','/selector-image','image') RETURNING id`, &assetID},
		{`INSERT INTO assets (filename,path,type) VALUES ('selector-video','/selector-video','video') RETURNING id`, &videoID},
		{`INSERT INTO object_classes (key,name,definition) VALUES ('selectorclass','SelectorClass','{"fields":[]}') RETURNING id`, &classID},
	}
	for _, query := range queries {
		if err := db.Pool.QueryRow(db.Ctx, query.sql).Scan(query.id); err != nil {
			t.Fatal(err)
		}
	}
	if err := db.Pool.QueryRow(db.Ctx, `INSERT INTO objects (key,path,type,class_id) VALUES ('selector-object','/selector-object','object',$1) RETURNING id`, classID).Scan(&objectID); err != nil {
		t.Fatal(err)
	}
	classes := store.NewObjectClasses(db.Queries())
	objects := NewObjectService(store.NewObjects(db.Pool, db.Queries()), store.NewVersions(db.Queries()), classes)
	documents := NewDocumentService(store.NewDocuments(db.Pool, db.Queries()), store.NewVersions(db.Queries()))
	documents.SetBrickAssets(NewAssetService(store.NewAssets(db.Pool, db.Queries()), nil, nil))
	documents.SetBrickObjects(objects, NewClassService(classes))
	field := core.BrickField{Name: "target", Type: "element", Allowed: []string{"asset", "object"},
		AllowedAssetTypes: []string{"image"}, AllowedObjectTypes: []string{"object"}, AllowedClasses: []string{"selectorclass"}}
	documents.SetBricks(elementSettingsRegistry{field: field})
	admin := core.UserAccess{UserID: userID, IsAdmin: true}
	for _, test := range []struct {
		name string
		data string
		want error
	}{
		{"allowed image", fmt.Sprintf(`{"type":"asset","id":%d}`, assetID), nil},
		{"allowed object", fmt.Sprintf(`{"type":"object","id":%d}`, objectID), nil},
		{"wrong subtype", fmt.Sprintf(`{"type":"asset","id":%d}`, videoID), core.ErrInvalid},
		{"wrong kind", fmt.Sprintf(`{"type":"document","id":%d}`, pageID), core.ErrInvalid},
		{"missing", `{"type":"asset","id":999999}`, core.ErrInvalid},
		{"malformed", `{"type":"asset","id":"1"}`, core.ErrInvalid},
	} {
		t.Run(test.name, func(t *testing.T) {
			if err := documents.validateBrickElementSetting(db.Ctx, admin, field, json.RawMessage(test.data)); !errors.Is(err, test.want) {
				t.Fatalf("validation = %v, want %v", err, test.want)
			}
		})
	}
	data := fmt.Sprintf(`{"bricks":[{"type":"selector","data":{"target":{"type":"asset","id":%d}}}]}`, assetID)
	rows := []core.DocumentEditable{{Name: "areas:content", Type: "block", Data: json.RawMessage(data)}}
	version, err := documents.SaveEditables(db.Ctx, admin, userID, pageID, rows)
	if err != nil {
		t.Fatalf("save: %v", err)
	}
	if _, err := documents.Publish(db.Ctx, admin, userID, pageID, rows); err != nil {
		t.Fatalf("publish: %v", err)
	}
	restricted := core.UserAccess{UserID: userID, Workspaces: []core.WorkspaceGrant{{
		RoleID: 1, ElementType: core.ElementDocument, PathPrefix: "/selector-page",
		Rights: core.PathRights{View: true, Save: true, Publish: true},
	}}}
	if _, err := documents.SaveEditables(db.Ctx, restricted, userID, pageID, rows); !errors.Is(err, core.ErrForbidden) {
		t.Fatalf("save without target rights = %v", err)
	}
	if _, err := documents.Publish(db.Ctx, restricted, userID, pageID, rows); !errors.Is(err, core.ErrForbidden) {
		t.Fatalf("publish without target rights = %v", err)
	}
	if _, err := documents.RestoreVersion(db.Ctx, restricted, userID, pageID, version); !errors.Is(err, core.ErrForbidden) {
		t.Fatalf("restore without target rights = %v", err)
	}
}
