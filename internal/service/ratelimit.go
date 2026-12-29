package service

// Login rate limiter (editor-style security): failed attempts count
// per key (username and remote address). After MaxFailures the key
// is not hard-locked (an attacker who only knows a username — or a
// shared proxy IP — could otherwise lock legitimate users out for
// everyone); instead each further attempt first waits a growing
// delay (DelayFor: doubling from 1s, capped). A correct password
// still succeeds after the wait and clears the counters, while
// brute force is throttled exponentially. The limiter never reveals
// whether a username exists (generic errors stay generic for the
// first failures; delay applies uniformly).

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/TonkaGo/TonkaGoCore/internal/store/sqlc"
	"github.com/jackc/pgx/v5"
)

// Rate limit defaults (ENV-overridable via the service constructor).
const (
	rateMaxFailures = 5
	rateLockSeconds = 300 // 5 minutes
	rateWindowHours = 1   // failures older than this window expire
)

// LoginRateLimiter persists failed login attempts.
type LoginRateLimiter struct {
	queries     *sqlc.Queries
	maxFailures int
	lockSeconds int
}

// NewLoginRateLimiter wires the limiter (defaults: 5 failures → 5
// minutes lock).
func NewLoginRateLimiter(queries *sqlc.Queries) *LoginRateLimiter {
	return &LoginRateLimiter{queries: queries, maxFailures: rateMaxFailures, lockSeconds: rateLockSeconds}
}

// DelayFor returns the growing pre-attempt delay for a key: zero
// below the failure threshold, then 1s doubling per additional
// failure up to a 60s cap. Failures older than the window decay to
// zero. Storage errors fail closed (returned to the caller).
func (l *LoginRateLimiter) DelayFor(ctx context.Context, key string) (time.Duration, error) {
	attempt, err := l.queries.GetLoginAttempt(ctx, key)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return 0, nil
		}
		return 0, err
	}
	if time.Since(attempt.LastFailure.Time) > rateWindowHours*time.Hour {
		return 0, nil
	}
	if attempt.Failures < int32(l.maxFailures) {
		return 0, nil
	}
	shift := attempt.Failures - int32(l.maxFailures)
	if shift >= 6 {
		return rateMaxDelay, nil
	}
	delay := time.Second << uint(shift)
	if delay > rateMaxDelay || delay <= 0 {
		return rateMaxDelay, nil
	}
	return delay, nil
}

// rateMaxDelay caps the growing login delay.
const rateMaxDelay = 60 * time.Second

// Locked reports whether the key is currently locked and until when.
// Retained for reporting/back-compat; the login paths use DelayFor
// (a delay, not a refusal) so nobody can be locked out outright.
func (l *LoginRateLimiter) Locked(ctx context.Context, key string) (bool, time.Time, error) {
	attempt, err := l.queries.GetLoginAttempt(ctx, key)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return false, time.Time{}, nil
		}
		// Fail closed on storage errors (a transient read error must
		// not bypass the lock check).
		return false, time.Time{}, err
	}
	if attempt.LockedUntil.Valid && attempt.LockedUntil.Time.After(time.Now()) {
		return true, attempt.LockedUntil.Time, nil
	}
	// Failures outside the window decay (row is reset on the next
	// failure upsert); a stale window without lock is not blocking.
	if time.Since(attempt.LastFailure.Time) > rateWindowHours*time.Hour {
		return false, time.Time{}, nil
	}
	return false, time.Time{}, nil
}

// DeleteExpired removes rows whose failure window passed and whose
// lock expired (the hourly cleanup job).
func (l *LoginRateLimiter) DeleteExpired(ctx context.Context) (int64, error) {
	rows, err := l.queries.DeleteExpiredLoginAttempts(ctx)
	if err != nil {
		return 0, fmt.Errorf("delete expired login attempts: %w", err)
	}
	return rows, nil
}

// RecordFailure counts one failed attempt and returns whether the key
// is now locked.
func (l *LoginRateLimiter) RecordFailure(ctx context.Context, key string) (bool, error) {
	result, err := l.queries.UpsertLoginFailure(ctx, sqlc.UpsertLoginFailureParams{
		Key:         key,
		MaxFailures: int32(l.maxFailures),
		LockSeconds: int32(l.lockSeconds),
	})
	if err != nil {
		return false, fmt.Errorf("rate limit: %w", err)
	}
	return result.LockedUntil.Valid && result.LockedUntil.Time.After(time.Now()), nil
}

// RecordShareFailure counts one failed share-link password attempt and
// returns whether the key is now locked. Unlike RecordFailure it starts
// a fresh window once a previous lock has expired, so a share link's
// password form cannot be kept locked forever by one attempt per window.
func (l *LoginRateLimiter) RecordShareFailure(ctx context.Context, key string) (bool, error) {
	result, err := l.queries.UpsertShareFailure(ctx, sqlc.UpsertShareFailureParams{
		Key:         key,
		MaxFailures: int32(l.maxFailures),
		LockSeconds: int32(l.lockSeconds),
	})
	if err != nil {
		return false, fmt.Errorf("rate limit: %w", err)
	}
	return result.LockedUntil.Valid && result.LockedUntil.Time.After(time.Now()), nil
}

// Clear resets the counters after a successful login.
func (l *LoginRateLimiter) Clear(ctx context.Context, key string) {
	_, _ = l.queries.ClearLoginAttempts(ctx, key)
}
