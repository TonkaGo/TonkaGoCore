package service

import (
	"encoding/json"
	"errors"
	"fmt"
	"testing"

	"github.com/tonkago/tonkago/internal/core"
	"github.com/tonkago/tonkago/internal/store"
	"github.com/tonkago/tonkago/internal/store/dbtest"
)

func TestPDFEditableSavePublishRestore(t *testing.T) {
	db := dbtest.New(t)
	var documentID, userID, pdfID, imageID int64
	if err := db.Pool.QueryRow(db.Ctx, `INSERT INTO users (username,email,password_hash,display_name) VALUES ('pdf-editor','pdf@example.test','test','Editor') RETURNING id`).Scan(&userID); err != nil {
		t.Fatal(err)
	}
	if err := db.Pool.QueryRow(db.Ctx, `INSERT INTO documents (site_id,key,path,type) VALUES (1,'pdf-page','/pdf-page','page') RETURNING id`).Scan(&documentID); err != nil {
		t.Fatal(err)
	}
	for _, asset := range []struct {
		name, kind, mime string
		id               *int64
	}{
		{"file.pdf", "document", "application/pdf", &pdfID},
		{"image.png", "image", "image/png", &imageID},
	} {
		if err := db.Pool.QueryRow(db.Ctx, `INSERT INTO assets (filename,path,type,mime_type) VALUES ($1,$2,$3,$4) RETURNING id`,
			asset.name, "/"+asset.name, asset.kind, asset.mime).Scan(asset.id); err != nil {
			t.Fatal(err)
		}
	}
	documents := NewDocumentService(store.NewDocuments(db.Pool, db.Queries()), store.NewVersions(db.Queries()))
	documents.SetBrickAssets(NewAssetService(store.NewAssets(db.Queries()), nil, nil))
	access := core.UserAccess{UserID: userID, Workspaces: []core.WorkspaceGrant{
		{ElementType: core.ElementDocument, PathPrefix: "/pdf-page", Rights: core.PathRights{View: true, Save: true, Publish: true}},
		{ElementType: core.ElementAsset, PathPrefix: "/file.pdf", Rights: core.PathRights{View: true}},
	}}
	rows := []core.DocumentEditable{{Name: "pdf", Type: core.EditableTypePDF, Data: json.RawMessage(fmt.Sprintf(`{"asset_id":"%d"}`, pdfID))}}
	version, err := documents.SaveEditables(db.Ctx, access, userID, documentID, rows)
	if err != nil {
		t.Fatalf("save: %v", err)
	}
	if _, err := documents.Publish(db.Ctx, access, userID, documentID, rows); err != nil {
		t.Fatalf("publish: %v", err)
	}
	if _, err := documents.RestoreVersion(db.Ctx, access, userID, documentID, version); err != nil {
		t.Fatalf("restore: %v", err)
	}
	withoutAsset := access
	withoutAsset.Workspaces = access.Workspaces[:1]
	if _, err := documents.SaveEditables(db.Ctx, withoutAsset, userID, documentID, rows); !errors.Is(err, core.ErrForbidden) {
		t.Fatalf("save without asset access: %v", err)
	}
	if _, err := documents.Publish(db.Ctx, withoutAsset, userID, documentID, rows); !errors.Is(err, core.ErrForbidden) {
		t.Fatalf("publish without asset access: %v", err)
	}
	if _, err := documents.RestoreVersion(db.Ctx, withoutAsset, userID, documentID, version); !errors.Is(err, core.ErrForbidden) {
		t.Fatalf("restore without asset access: %v", err)
	}
	admin := core.UserAccess{IsAdmin: true}
	rows[0].Data = json.RawMessage(fmt.Sprintf(`{"asset_id":"%d"}`, imageID))
	if _, err := documents.SaveEditables(db.Ctx, admin, userID, documentID, rows); !errors.Is(err, core.ErrInvalid) {
		t.Fatalf("non-PDF asset: %v", err)
	}
	rows[0].Data = json.RawMessage(`{"asset_id":"999999999"}`)
	if _, err := documents.Publish(db.Ctx, admin, userID, documentID, rows); !errors.Is(err, core.ErrInvalid) {
		t.Fatalf("missing asset: %v", err)
	}
}
