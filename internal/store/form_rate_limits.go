package store

import (
	"context"
	"fmt"
	"math"
	"time"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/TonkaGo/TonkaGoCore/internal/store/sqlc"
)

// FormRateLimits stores fixed-window counters shared by all application instances.
type FormRateLimits struct {
	queries *sqlc.Queries
}

func NewFormRateLimits(queries *sqlc.Queries) *FormRateLimits {
	return &FormRateLimits{queries: queries}
}

// Consume atomically records an attempt and returns whether it is within the limit.
// The caller must pass a non-reversible, scoped key rather than personal data.
func (r *FormRateLimits) Consume(ctx context.Context, key string, limit, windowSeconds int32) (bool, time.Time, error) {
	if key == "" || limit < 1 || limit == math.MaxInt32 || windowSeconds < 1 {
		return false, time.Time{}, fmt.Errorf("invalid form rate limit parameters")
	}
	row, err := r.queries.ConsumeFormRateLimit(ctx, sqlc.ConsumeFormRateLimitParams{
		Key: key, MaxAttempts: limit, WindowSeconds: windowSeconds,
	})
	if err != nil {
		return false, time.Time{}, fmt.Errorf("consume form rate limit: %w", err)
	}
	return row.Attempts <= limit, row.ExpiresAt.Time, nil
}

// DeleteExpired removes expired counters; the application must schedule cleanup.
func (r *FormRateLimits) DeleteExpired(ctx context.Context) (int64, error) {
	count, err := r.queries.DeleteExpiredFormRateLimits(ctx)
	if err != nil {
		return 0, fmt.Errorf("delete expired form rate limits: %w", err)
	}
	return count, nil
}

// Block marks a key until the given time (the end of a form flow).
func (r *FormRateLimits) Block(ctx context.Context, key string, until time.Time) error {
	if err := r.queries.BlockFormKey(ctx, sqlc.BlockFormKeyParams{
		Key: key, ExpiresAt: pgtype.Timestamptz{Time: until, Valid: true},
	}); err != nil {
		return fmt.Errorf("block form key: %w", err)
	}
	return nil
}

// Release removes a key before it expires.
func (r *FormRateLimits) Release(ctx context.Context, key string) error {
	if err := r.queries.ReleaseFormKey(ctx, key); err != nil {
		return fmt.Errorf("release form key: %w", err)
	}
	return nil
}

// Blocked returns the end of the mark for those keys that have one.
func (r *FormRateLimits) Blocked(ctx context.Context, keys []string) (map[string]time.Time, error) {
	rows, err := r.queries.BlockedFormKeys(ctx, keys)
	if err != nil {
		return nil, fmt.Errorf("read blocked form keys: %w", err)
	}
	blocked := make(map[string]time.Time, len(rows))
	for _, row := range rows {
		blocked[row.Key] = row.ExpiresAt.Time
	}
	return blocked, nil
}
