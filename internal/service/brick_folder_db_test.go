package service

import (
	"errors"
	"testing"

	"github.com/tonkago/tonkago/internal/core"
	"github.com/tonkago/tonkago/internal/store"
	"github.com/tonkago/tonkago/internal/store/dbtest"
)

func TestBrickFolderImagesDirectAndAuthorized(t *testing.T) {
	db := dbtest.New(t)
	var folderID, imageID, hiddenID, nestedFolderID int64
	if err := db.Pool.QueryRow(db.Ctx, `INSERT INTO assets (filename, path, type)
		VALUES ('gallery', '/gallery', 'folder') RETURNING id`).Scan(&folderID); err != nil {
		t.Fatal(err)
	}
	if err := db.Pool.QueryRow(db.Ctx, `INSERT INTO assets (parent_id, filename, path, type)
		VALUES ($1, 'one.jpg', '/gallery/one.jpg', 'image') RETURNING id`, folderID).Scan(&imageID); err != nil {
		t.Fatal(err)
	}
	if err := db.Pool.QueryRow(db.Ctx, `INSERT INTO assets (parent_id, filename, path, type)
		VALUES ($1, 'hidden.jpg', '/gallery/hidden.jpg', 'image') RETURNING id`, folderID).Scan(&hiddenID); err != nil {
		t.Fatal(err)
	}
	if err := db.Pool.QueryRow(db.Ctx, `INSERT INTO assets (parent_id, filename, path, type)
		VALUES ($1, 'nested', '/gallery/nested', 'folder') RETURNING id`, folderID).Scan(&nestedFolderID); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Pool.Exec(db.Ctx, `INSERT INTO assets (parent_id, filename, path, type)
		VALUES ($1, 'nested.jpg', '/gallery/nested/nested.jpg', 'image'), ($2, 'file.pdf', '/gallery/file.pdf', 'document')`, nestedFolderID, folderID); err != nil {
		t.Fatal(err)
	}
	assets := NewAssetService(store.NewAssets(db.Queries()), nil, nil)
	access := core.UserAccess{Workspaces: []core.WorkspaceGrant{
		{RoleID: 1, ElementType: core.ElementAsset, PathPrefix: "/gallery", Rights: core.PathRights{View: true, List: true}},
		{RoleID: 1, ElementType: core.ElementAsset, PathPrefix: "/gallery/hidden.jpg", Rights: core.PathRights{}},
	}}
	ids, err := assets.FolderImages(db.Ctx, access, folderID)
	if err != nil || len(ids) != 1 || ids[0] != imageID {
		t.Fatalf("direct visible images = %v, %v", ids, err)
	}
	ids, err = assets.FolderImages(db.Ctx, core.UserAccess{IsAdmin: true}, folderID)
	if err != nil || len(ids) != 2 || (ids[0] != imageID && ids[1] != imageID) || (ids[0] != hiddenID && ids[1] != hiddenID) {
		t.Fatalf("public direct images = %v, %v", ids, err)
	}
	if _, err := assets.FolderImages(db.Ctx, access, imageID); !errors.Is(err, core.ErrInvalid) {
		t.Fatalf("image is not a folder: %v", err)
	}
	if _, err := assets.FolderImages(db.Ctx, core.UserAccess{}, folderID); !errors.Is(err, core.ErrForbidden) {
		t.Fatalf("folder rights = %v", err)
	}
}
