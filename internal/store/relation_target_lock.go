package store

import (
	"context"
	"fmt"
	"slices"
	"time"

	"github.com/TonkaGo/TonkaGoCore/internal/core"
	"github.com/jackc/pgx/v5"
)

// TargetRef names one relation target for WithTargetLocks.
type TargetRef struct {
	Kind string
	ID   int64
}

// WithTargetLock serializes a dependency check and deletion with object
// relation writes to the same target.
func (r *Dependencies) WithTargetLock(ctx context.Context, kind string, id int64, action func() error) error {
	return r.WithTargetLocks(ctx, []TargetRef{{Kind: kind, ID: id}}, action)
}

// WithTargetLocks takes the relation-target locks of all targets in
// lock-key order inside one transaction on one dedicated connection, so
// a subtree deletion holds one extra connection however large the
// subtree is (not one per member).
func (r *Dependencies) WithTargetLocks(ctx context.Context, targets []TargetRef, action func() error) error {
	if r.documents == nil || r.documents.pool == nil {
		return fmt.Errorf("relation target lock requires a database pool")
	}
	conn, err := pgx.ConnectConfig(ctx, r.documents.pool.Config().ConnConfig.Copy())
	if err != nil {
		return fmt.Errorf("connect for relation target lock: %w", mapError(err))
	}
	defer func() {
		cleanup, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = conn.Close(cleanup)
	}()
	tx, err := conn.Begin(ctx)
	if err != nil {
		return fmt.Errorf("begin relation target lock: %w", mapError(err))
	}
	defer func() { _ = tx.Rollback(ctx) }()
	keys := make([]int64, 0, len(targets))
	for _, target := range targets {
		keys = append(keys, core.RelationTargetLockKey(target.Kind, target.ID))
	}
	slices.Sort(keys)
	keys = slices.Compact(keys)
	locked := r.queries.WithTx(tx)
	for _, key := range keys {
		if err := locked.LockRelationTarget(ctx, key); err != nil {
			return fmt.Errorf("lock relation target: %w", mapError(err))
		}
	}
	if err := action(); err != nil {
		return err
	}
	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("release relation target lock: %w", mapError(err))
	}
	return nil
}
