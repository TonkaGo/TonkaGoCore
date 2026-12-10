package store

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/tonkago/tonkago/internal/core"
)

// WithTargetLock serializes a dependency check and deletion with object
// relation writes to the same target.
func (r *Dependencies) WithTargetLock(ctx context.Context, kind string, id int64, action func() error) error {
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
	if err := r.queries.WithTx(tx).LockRelationTarget(ctx, core.RelationTargetLockKey(kind, id)); err != nil {
		return fmt.Errorf("lock relation target: %w", mapError(err))
	}
	if err := action(); err != nil {
		return err
	}
	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("release relation target lock: %w", mapError(err))
	}
	return nil
}
