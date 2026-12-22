package bundlehost

import (
	"context"
	"errors"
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

func assetCheckFixture(t *testing.T, n int) (*Host, *scanCounter, []int64) {
	t.Helper()
	db := dbtest.New(t)
	rows, err := db.Pool.Query(db.Ctx, `INSERT INTO assets(filename,path,type,mime_type,width,height)
 SELECT 'p'||i||'.png', (CASE WHEN i%2=0 THEN '/media/' ELSE '/media-other/' END)||i||'.png','image','image/png',800,600 FROM generate_series(1,$1::int) i RETURNING id`, n)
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
	c := &scanCounter{DBTX: db.Pool}
	assets := store.NewAssets(db.Pool, sqlc.New(c))
	return &Host{assets: service.NewAssetService(assets, assets, nil)}, c, ids
}

func TestAssetAvailabilityMatchesGet(t *testing.T) {
	h, c, ids := assetCheckFixture(t, 6)
	ids = append(ids, ids[0], 999999)
	scoped := core.UserAccess{UserID: 7, Workspaces: []core.WorkspaceGrant{{RoleID: 1, ElementType: core.ElementAsset, PathPrefix: "/media", Rights: core.PathRights{View: true}}}}
	for _, user := range []core.UserAccess{{IsAdmin: true}, scoped, {}} {
		a := bundleaccess.FromUser(user)
		want := map[int64]bool{}
		for _, id := range ids {
			asset, err := h.GetAsset(t.Context(), a, id)
			if err == nil {
				want[id] = asset != nil
			} else if !errors.Is(err, core.ErrForbidden) {
				t.Fatal(err)
			}
		}
		c.calls = 0
		got, err := h.AssetAvailability(t.Context(), a, ids)
		if err != nil || !reflect.DeepEqual(got, want) || c.calls != 1 {
			t.Fatal(got, want, err, c.calls)
		}
	}
	c.calls = 0
	if _, err := h.AssetAvailability(t.Context(), bundle.Access{}, make([]int64, bundle.AssetCheckBatchSize+1)); !errors.Is(err, core.ErrInvalid) {
		t.Fatal(err)
	}
	if got, err := h.AssetAvailability(t.Context(), bundle.Access{}, nil); err != nil || len(got) != 0 {
		t.Fatal(got, err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := h.AssetAvailability(ctx, bundle.Access{}, ids); !errors.Is(err, context.Canceled) || c.calls != 0 {
		t.Fatal(err, c.calls)
	}
}

func TestAssetAvailabilityCost(t *testing.T) {
	if os.Getenv("TONKAGO_ASSET_BENCH") != "1" {
		t.Skip("opt-in asset cost comparison")
	}
	h, c, ids := assetCheckFixture(t, 10000)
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
					asset, err := h.GetAsset(t.Context(), a, id)
					if err != nil {
						t.Fatal(err)
					}
					if asset != nil {
						count++
					}
				}
			} else {
				for chunk := range slices.Chunk(ids, bundle.AssetCheckBatchSize) {
					rows, err := h.AssetAvailability(t.Context(), a, chunk)
					if err != nil {
						t.Fatal(err)
					}
					for _, id := range chunk {
						if rows[id] {
							count++
						}
					}
				}
			}
			elapsed := time.Since(began)
			runtime.ReadMemStats(&end)
			if count != len(ids) || mode == "batch" && c.calls != 100 {
				t.Fatal(count, c.calls)
			}
			t.Logf("%s queries=%d elapsed=%s allocated=%.1f MiB", mode, c.calls, elapsed, float64(end.TotalAlloc-start.TotalAlloc)/(1<<20))
		}
	}
}
