package service_test

// DB tests for the login rate limiter: failures accumulate, the lock
// holds (no early unlock by further failures) and Clear resets.

import (
	"context"
	"testing"
	"time"

	"github.com/TonkaGo/TonkaGoCore/internal/service"
	"github.com/TonkaGo/TonkaGoCore/internal/store/dbtest"
)

func newRateLimiter(t *testing.T) (*service.LoginRateLimiter, context.Context) {
	t.Helper()
	db := dbtest.New(t)
	return service.NewLoginRateLimiter(db.Queries()), db.Ctx
}

func TestRateLimiterLocksAfterMaxFailures(t *testing.T) {
	limiter, ctx := newRateLimiter(t)
	key := "user:attacks@example.com|1.2.3.4"
	for range 4 {
		locked, err := limiter.RecordFailure(ctx, key)
		if err != nil {
			t.Fatalf("record failure: %v", err)
		}
		if locked {
			t.Fatalf("locked after %d failures, want locked at 5", 4)
		}
	}
	locked, err := limiter.RecordFailure(ctx, key)
	if err != nil {
		t.Fatalf("record failure: %v", err)
	}
	if !locked {
		t.Fatalf("not locked after 5 failures")
	}
	isLocked, until, err := limiter.Locked(ctx, key)
	if err != nil || !isLocked {
		t.Fatalf("Locked = %v, %v; want locked", isLocked, err)
	}
	if time.Until(until) <= 0 {
		t.Fatalf("lock expiry %v is not in the future", until)
	}
}

func TestRateLimiterLockHoldsUnderFurtherFailures(t *testing.T) {
	limiter, ctx := newRateLimiter(t)
	key := "user:bruteforce@example.com|1.2.3.4"
	for range 5 {
		_, _ = limiter.RecordFailure(ctx, key)
	}
	_, until, err := limiter.Locked(ctx, key)
	if err != nil {
		t.Fatalf("locked: %v", err)
	}
	// More failures during the lock must not unlock or shorten it.
	for range 3 {
		locked, err := limiter.RecordFailure(ctx, key)
		if err != nil {
			t.Fatalf("record failure: %v", err)
		}
		if !locked {
			t.Fatalf("lock dropped during lock window")
		}
	}
	_, untilAfter, err := limiter.Locked(ctx, key)
	if err != nil {
		t.Fatalf("locked: %v", err)
	}
	if untilAfter.Before(until) {
		t.Fatalf("lock shortened: %v < %v", untilAfter, until)
	}
}

func TestRateLimiterClearResets(t *testing.T) {
	limiter, ctx := newRateLimiter(t)
	key := "user:clear@example.com|1.2.3.4"
	for range 5 {
		_, _ = limiter.RecordFailure(ctx, key)
	}
	limiter.Clear(ctx, key)
	isLocked, _, err := limiter.Locked(ctx, key)
	if err != nil {
		t.Fatalf("locked: %v", err)
	}
	if isLocked {
		t.Fatalf("still locked after Clear")
	}
	// Counter restarted: one failure must not lock again.
	locked, err := limiter.RecordFailure(ctx, key)
	if err != nil {
		t.Fatalf("record failure: %v", err)
	}
	if locked {
		t.Fatalf("locked after clear + 1 failure")
	}
}

func TestRateLimiterDelayGrowsInsteadOfLocking(t *testing.T) {
	db := dbtest.New(t)
	limiter, ctx := service.NewLoginRateLimiter(db.Queries()), db.Ctx
	key := "user:delay@example.com|1.2.3.4"
	// Below the threshold there is no delay.
	for range 4 {
		if _, err := limiter.RecordFailure(ctx, key); err != nil {
			t.Fatalf("record failure: %v", err)
		}
	}
	delay, err := limiter.DelayFor(ctx, key)
	if err != nil || delay != 0 {
		t.Fatalf("delay after 4 failures = %v, %v; want 0", delay, err)
	}
	if _, err := limiter.RecordFailure(ctx, key); err != nil {
		t.Fatalf("record failure 5: %v", err)
	}
	delay, err = limiter.DelayFor(ctx, key)
	if err != nil || delay != time.Second {
		t.Fatalf("delay after 5 failures = %v, %v; want 1s", delay, err)
	}
	// The stored lock expiry freezes the counter for 5 minutes in
	// SQL; expire it directly (as time passing would) so the next
	// failure counts and the delay doubles. Crucially the delay is
	// never a refusal: the attempt proceeds after waiting.
	if _, err := db.Pool.Exec(ctx, "UPDATE login_attempts SET locked_until = now() - interval '1 second' WHERE key = $1", key); err != nil {
		t.Fatalf("expire lock: %v", err)
	}
	if _, err := limiter.RecordFailure(ctx, key); err != nil {
		t.Fatalf("record failure 6: %v", err)
	}
	delay, err = limiter.DelayFor(ctx, key)
	if err != nil || delay != 2*time.Second {
		t.Fatalf("delay after 6 failures = %v, %v; want 2s", delay, err)
	}
}

func TestRateLimiterKeysAreIndependent(t *testing.T) {
	limiter, ctx := newRateLimiter(t)
	keyA := "user:a@example.com|1.2.3.4"
	keyB := "user:b@example.com|1.2.3.4"
	for range 5 {
		_, _ = limiter.RecordFailure(ctx, keyA)
	}
	locked, err := limiter.RecordFailure(ctx, keyB)
	if err != nil {
		t.Fatalf("record failure: %v", err)
	}
	if locked {
		t.Fatalf("key B locked although only key A failed")
	}
}
