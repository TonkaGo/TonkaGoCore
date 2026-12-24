package service

import (
	"errors"
	"strconv"
	"strings"
	"testing"

	"github.com/TonkaGo/TonkaGoCore/internal/core"
	"github.com/TonkaGo/TonkaGoCore/internal/storage"
	"github.com/TonkaGo/TonkaGoCore/internal/store"
	"github.com/TonkaGo/TonkaGoCore/internal/store/dbtest"
)

func TestComputeAssetUsage(t *testing.T) {
	stats := []core.AssetStat{
		{ID: 1, Path: "/a", Type: core.AssetTypeFolder},
		{ID: 2, Path: "/a/b", Type: core.AssetTypeFolder},
		{ID: 3, Path: "/a/one.jpg", Type: core.AssetTypeImage, SizeBytes: 100, VersionsSize: 300, VersionCount: 3},
		{ID: 4, Path: "/a/b/two.jpg", Type: core.AssetTypeImage, SizeBytes: 10, VersionsSize: 10, VersionCount: 0, RenditionsSize: 5},
		{ID: 5, Path: "/secret/x.jpg", Type: core.AssetTypeImage, SizeBytes: 7, VersionsSize: 7, VersionCount: 1},
		{ID: 6, Path: "/a/hidden.jpg", Type: core.AssetTypeImage, SizeBytes: 1000, VersionsSize: 1000, VersionCount: 1},
	}
	thumbs := map[int64]int64{3: 50, 4: 2}
	usage := computeAssetUsage(stats, thumbs, func(p string) bool { return !strings.HasSuffix(p, "hidden.jpg") })

	if got := usage[3]; got != (core.AssetUsage{SizeBytes: 100, VersionCount: 3, StorageBytes: 350}) {
		t.Fatalf("file usage = %+v", got)
	}
	// A file without version rows still counts as one version.
	if got := usage[4]; got != (core.AssetUsage{SizeBytes: 10, VersionCount: 1, StorageBytes: 17}) {
		t.Fatalf("file without versions = %+v", got)
	}
	if got := usage[2]; got != (core.AssetUsage{SizeBytes: 10, VersionCount: 1, StorageBytes: 17}) {
		t.Fatalf("inner folder = %+v", got)
	}
	// The outer folder sums nested folders; the hidden file is left out.
	if got := usage[1]; got != (core.AssetUsage{SizeBytes: 110, VersionCount: 4, StorageBytes: 367}) {
		t.Fatalf("outer folder = %+v", got)
	}
}

// TestAssetGridUsage: the grid carries per-file and per-folder usage
// (current size, versions, thumbnails) and sorts by it.
func TestAssetGridUsage(t *testing.T) {
	db := dbtest.New(t)
	local, err := storage.NewLocal(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	assets := NewAssetService(store.NewAssets(db.Pool, db.Queries()), nil, local)
	exec := func(query string, args ...any) {
		t.Helper()
		if _, err := db.Pool.Exec(db.Ctx, query, args...); err != nil {
			t.Fatal(err)
		}
	}
	var folderID, bigID, smallID int64
	if err := db.Pool.QueryRow(db.Ctx, `INSERT INTO assets (filename,path,type) VALUES ('f','/f','folder') RETURNING id`).Scan(&folderID); err != nil {
		t.Fatal(err)
	}
	if err := db.Pool.QueryRow(db.Ctx, `INSERT INTO assets (parent_id,filename,path,type,size_bytes,storage_key) VALUES ($1,'big.jpg','/f/big.jpg','image',100,'k-big-2') RETURNING id`, folderID).Scan(&bigID); err != nil {
		t.Fatal(err)
	}
	if err := db.Pool.QueryRow(db.Ctx, `INSERT INTO assets (parent_id,filename,path,type,size_bytes,storage_key) VALUES ($1,'small.jpg','/f/small.jpg','image',10,'k-small') RETURNING id`, folderID).Scan(&smallID); err != nil {
		t.Fatal(err)
	}
	// big.jpg: two versions (an old 400-byte one and the current one).
	exec(`INSERT INTO asset_versions (asset_id,version,kind,storage_key,checksum,size_bytes) VALUES ($1,1,'upload','k-big-1','a',400),($1,2,'replace','k-big-2','b',100)`, bigID)
	exec(`INSERT INTO asset_versions (asset_id,version,kind,storage_key,checksum,size_bytes) VALUES ($1,1,'upload','k-small','c',10)`, smallID)
	if err := local.SaveKey(db.Ctx, "thumbs/"+strconv.FormatInt(bigID, 10)+"/thumb/x.webp", strings.NewReader("12345")); err != nil {
		t.Fatal(err)
	}

	admin := core.UserAccess{UserID: 1, IsAdmin: true}
	for _, sortKey := range []string{"filename", "storage"} {
		scoped, e := assets.Grid(db.Ctx, admin, core.AssetGridFilter{FolderID: &folderID, Sort: sortKey, Direction: "asc", Page: 1, PerPage: 1})
		if e != nil || scoped.Total != 2 || scoped.Pages != 2 || len(scoped.Items) != 1 || scoped.Items[0].ID == folderID {
			t.Fatalf("folder grid %+v %v", scoped, e)
		}
	}
	if _, e := assets.Grid(db.Ctx, core.UserAccess{}, core.AssetGridFilter{FolderID: &folderID, Page: 1, PerPage: 1}); !errors.Is(e, core.ErrForbidden) {
		t.Fatalf("folder access %v", e)
	}
	for _, tc := range []struct {
		page int
		id   int64
	}{{1, smallID}, {2, bigID}, {3, 0}} {
		got, e := assets.Grid(db.Ctx, admin, core.AssetGridFilter{Query: "jpg", Type: "image", Sort: "filename", Direction: "desc", Page: tc.page, PerPage: 1})
		if e != nil || got.Total != 2 || got.Pages != 2 || (tc.id == 0 && len(got.Items) != 0) || (tc.id != 0 && (len(got.Items) != 1 || got.Items[0].ID != tc.id)) {
			t.Fatalf("page %d %+v %v", tc.page, got, e)
		}
	}
	grid, err := assets.Grid(db.Ctx, admin, core.AssetGridFilter{Sort: "storage", Direction: "desc", Page: 1, PerPage: 25})
	if err != nil {
		t.Fatal(err)
	}
	if len(grid.Items) != 3 || grid.Items[0].ID != folderID || grid.Items[1].ID != bigID || grid.Items[2].ID != smallID {
		t.Fatalf("storage desc order = %+v", grid.Items)
	}
	if got := *grid.Items[1].Usage; got != (core.AssetUsage{SizeBytes: 100, VersionCount: 2, StorageBytes: 505}) {
		t.Fatalf("big usage = %+v", got)
	}
	if got := *grid.Items[0].Usage; got != (core.AssetUsage{SizeBytes: 110, VersionCount: 3, StorageBytes: 515}) {
		t.Fatalf("folder usage = %+v", got)
	}
	bySize, err := assets.Grid(db.Ctx, admin, core.AssetGridFilter{Sort: "size", Direction: "asc", Page: 1, PerPage: 2})
	if err != nil {
		t.Fatal(err)
	}
	if bySize.Total != 3 || len(bySize.Items) != 2 || bySize.Items[0].ID != smallID {
		t.Fatalf("size asc page = total %d %+v", bySize.Total, bySize.Items)
	}

	deps := NewDependenciesService(store.NewDependencies(db.Queries(), nil, nil, nil))
	deps.SetTreeServices(nil, assets)
	exec(`INSERT INTO relations(source_type,source_id,field_name,target_type,target_id) VALUES('document',10,'hero','asset',$1)`, bigID)
	for dir, id := range map[string]int64{"asc": smallID, "desc": bigID} {
		got, e := assets.Grid(db.Ctx, admin, core.AssetGridFilter{Sort: "linked", Direction: dir, Page: 1, PerPage: 1})
		if e != nil || len(got.Items) != 1 || got.Items[0].ID != id || got.Items[0].Usage.Linked == nil || *got.Items[0].Usage.Linked != (id == bigID) {
			t.Fatalf("linked %s: %+v %v", dir, got, e)
		}
	}
	if ids, e := deps.gridTargets(db.Ctx, core.UserAccess{}, "asset"); ids != nil || e != nil {
		t.Fatal("restricted grid exposed references")
	}
}
