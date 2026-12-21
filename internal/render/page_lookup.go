package render

import (
	"context"
	"sync"
)

// PageLookup is owned by one render. Bound retained entries on large lists,
// retry failures and never keep a request context in a shared service.
func PageLookup[K comparable, V any](load func(context.Context, K) (V, error)) func(context.Context, K) (V, error) {
	var mu sync.Mutex
	var values map[K]V
	return func(ctx context.Context, key K) (V, error) {
		if err := ctx.Err(); err != nil {
			var zero V
			return zero, err
		}
		mu.Lock()
		defer mu.Unlock()
		if value, ok := values[key]; ok {
			return value, nil
		}
		v, err := load(ctx, key)
		if err == nil && len(values) < 128 {
			if values == nil {
				values = make(map[K]V)
			}
			values[key] = v
		}
		return v, err
	}
}
