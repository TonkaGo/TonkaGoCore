package service

// Login rate limiter (editor-style security): failed attempts count
// per key (username and remote address); after MaxFailures the key is
// locked for LockSeconds. Successful logins clear the counters. The
// limiter never reveals whether a username exists (generic errors
// stay generic).

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/tonkago/tonkago/internal/store/sqlc"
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

// Locked reports whether the key is currently locked and until when.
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

// Clear resets the counters after a successful login.
func (l *LoginRateLimiter) Clear(ctx context.Context, key string) {
	_, _ = l.queries.ClearLoginAttempts(ctx, key)
}
