package store

import (
	"context"
	"fmt"
	"sort"
	"sync"

	"github.com/jackc/pgx/v5/pgxpool"
)

type dependencyKey struct{}
type dependencies struct {
	sync.Mutex
	scopes map[string]bool
}

// ObservePage records dependencies only during cacheable public renders.
func ObservePage(ctx context.Context, siteID, docID int64) context.Context {
	return context.WithValue(ctx, dependencyKey{}, &dependencies{scopes: map[string]bool{
		"shared": true, fmt.Sprintf("site:%d", siteID): true, fmt.Sprintf("doc:%d", docID): true,
	}})
}

func PageDependsOn(ctx context.Context, scope string, ids ...int64) {
	d, _ := ctx.Value(dependencyKey{}).(*dependencies)
	if d == nil {
		return
	}
	if len(ids) > 0 {
		scope = fmt.Sprintf("%s:%d", scope, ids[0])
	}
	d.Lock()
	d.scopes[scope] = true
	d.Unlock()
}

func PageScopes(ctx context.Context) []string {
	d, _ := ctx.Value(dependencyKey{}).(*dependencies)
	if d == nil {
		return nil
	}
	d.Lock()
	defer d.Unlock()
	keys := make([]string, 0, len(d.scopes))
	for k := range d.scopes {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

// PageSnapshot captures transactions in flight as well as the next XID.
// A change committed during a slow render must invalidate its output.
func PageSnapshot(ctx context.Context, pool *pgxpool.Pool) string {
	if pool == nil {
		return ""
	}
	var snapshot string
	if err := pool.QueryRow(ctx, "SELECT pg_current_snapshot()::text").Scan(&snapshot); err != nil {
		return ""
	}
	return snapshot
}
func PageCurrent(ctx context.Context, pool *pgxpool.Pool, snapshot string, keys []string) bool {
	if pool == nil || snapshot == "" || len(keys) == 0 {
		return false
	}
	var valid bool
	err := pool.QueryRow(ctx, `SELECT NOT EXISTS (
 SELECT FROM public.page_cache_changes WHERE scope=ANY($1::text[])
 AND NOT pg_visible_in_snapshot(changed,$2::text::pg_snapshot))`, keys, snapshot).Scan(&valid)
	return err == nil && valid
}
