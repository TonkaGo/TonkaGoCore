package service

import (
	"errors"
	"testing"

	"github.com/TonkaGo/TonkaGoCore/internal/core"
	"github.com/TonkaGo/TonkaGoCore/internal/store"
	"github.com/TonkaGo/TonkaGoCore/internal/store/dbtest"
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
	var nestedImageID int64
	if err := db.Pool.QueryRow(db.Ctx, `INSERT INTO assets (parent_id, filename, path, type)
		VALUES ($1, 'nested.jpg', '/gallery/nested/nested.jpg', 'image') RETURNING id`, nestedFolderID).Scan(&nestedImageID); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Pool.Exec(db.Ctx, `INSERT INTO assets (parent_id, filename, path, type)
		VALUES ($1, 'file.pdf', '/gallery/file.pdf', 'document')`, folderID); err != nil {
		t.Fatal(err)
	}
	assets := NewAssetService(store.NewAssets(db.Pool, db.Queries()), nil, nil)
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
	direct, err := assets.FolderAssets(db.Ctx, access, folderID, false, "image")
	if err != nil || len(direct) != 1 || direct[0].ID != imageID {
		t.Fatalf("filtered direct assets = %v, %v", direct, err)
	}
	descendants, err := assets.FolderAssets(db.Ctx, access, folderID, true, "image")
	if err != nil || len(descendants) != 2 || descendants[0].ID != imageID || descendants[1].ID != nestedImageID {
		t.Fatalf("filtered descendants = %v, %v", descendants, err)
	}
	denied := access
	denied.Workspaces = append(append([]core.WorkspaceGrant{}, access.Workspaces...), core.WorkspaceGrant{
		RoleID: 1, ElementType: core.ElementAsset, PathPrefix: "/gallery/nested", Rights: core.PathRights{View: true},
	})
	descendants, err = assets.FolderAssets(db.Ctx, denied, folderID, true, "image")
	if err != nil || len(descendants) != 1 || descendants[0].ID != imageID {
		t.Fatalf("inaccessible subtree = %v, %v", descendants, err)
	}
	if _, err := assets.FolderAssets(db.Ctx, access, folderID, true, "unknown"); !errors.Is(err, core.ErrInvalid) {
		t.Fatalf("invalid type = %v", err)
	}
}
