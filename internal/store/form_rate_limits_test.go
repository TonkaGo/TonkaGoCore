package store_test

import (
	"context"
	"sync"
	"testing"

	"github.com/TonkaGo/TonkaGoCore/internal/store"
	"github.com/TonkaGo/TonkaGoCore/internal/store/dbtest"
)

func TestFormRateLimitConcurrentAndExpiry(t *testing.T) {
	db := dbtest.New(t)
	limits := store.NewFormRateLimits(db.Queries())
	const requests, maximum = 30, 7
	var wg sync.WaitGroup
	type result struct {
		allowed bool
		err     error
	}
	results := make(chan result, requests)
	for range requests {
		wg.Add(1)
		go func() {
			defer wg.Done()
			allowed, _, err := limits.Consume(db.Ctx, "test-key", maximum, 60)
			results <- result{allowed, err}
		}()
	}
	wg.Wait()
	close(results)
	count := 0
	for r := range results {
		if r.err != nil {
			t.Fatal(r.err)
		}
		if r.allowed {
			count++
		}
	}
	if count != maximum {
		t.Fatalf("allowed %d, want %d", count, maximum)
	}
	allowed, _, err := limits.Consume(db.Ctx, "another-key", maximum, 60)
	if err != nil || !allowed {
		t.Fatalf("independent key: allowed %v, error %v", allowed, err)
	}
	if _, err := db.Pool.Exec(db.Ctx, "UPDATE form_rate_limits SET attempts = 2147483647 WHERE key = $1", "test-key"); err != nil {
		t.Fatal(err)
	}
	allowed, _, err = limits.Consume(db.Ctx, "test-key", maximum, 60)
	if err != nil || allowed {
		t.Fatalf("over limit: allowed %v, error %v", allowed, err)
	}
	if _, err := db.Pool.Exec(db.Ctx, "UPDATE form_rate_limits SET expires_at = now() - interval '1 second' WHERE key = $1", "test-key"); err != nil {
		t.Fatal(err)
	}
	allowed, expires, err := limits.Consume(db.Ctx, "test-key", maximum, 60)
	if err != nil || !allowed || expires.IsZero() {
		t.Fatalf("expired key: allowed %v, expires %v, error %v", allowed, expires, err)
	}
	if _, err := db.Pool.Exec(db.Ctx, "UPDATE form_rate_limits SET expires_at = now() - interval '1 second' WHERE key = $1", "test-key"); err != nil {
		t.Fatal(err)
	}
	deleted, err := limits.DeleteExpired(db.Ctx)
	if err != nil || deleted != 1 {
		t.Fatalf("cleanup: deleted %d, error %v", deleted, err)
	}
	allowed, _, err = limits.Consume(db.Ctx, "another-key", maximum, 60)
	if err != nil || !allowed {
		t.Fatalf("live key after cleanup: allowed %v, error %v", allowed, err)
	}
}

func TestFormRateLimitErrorsFailClosed(t *testing.T) {
	db := dbtest.New(t)
	limits := store.NewFormRateLimits(db.Queries())
	for _, args := range []struct {
		key    string
		limit  int32
		window int32
	}{{"", 1, 1}, {"test-key", 0, 1}, {"test-key", 1, 0}, {"test-key", 2147483647, 1}} {
		allowed, _, err := limits.Consume(db.Ctx, args.key, args.limit, args.window)
		if err == nil || allowed {
			t.Fatalf("invalid parameters %+v: allowed %v, error %v", args, allowed, err)
		}
	}
	ctx, cancel := context.WithCancel(db.Ctx)
	cancel()
	if allowed, _, err := limits.Consume(ctx, "test-key", 1, 1); err == nil || allowed {
		t.Fatalf("database error: allowed %v, error %v", allowed, err)
	}
	if _, err := limits.DeleteExpired(ctx); err == nil {
		t.Fatal("expected cleanup error")
	}
}
