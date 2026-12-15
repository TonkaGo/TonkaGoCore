package tonkago

// Multi-instance cron leader election: periodic jobs run on exactly
// one instance of a deployment. The leader holds a session advisory
// lock on a dedicated pooled connection; followers retry the
// acquisition inside the scheduler probe and take over when the
// leader releases (shutdown or crash ends the session). Without a
// database pool the instance leads by default (single-instance and
// dev setups).

import (
	"context"
	"log/slog"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

// cronLeaderLockID keys the scheduler leader advisory lock
// (190305602 is the version-cleanup lock).
const cronLeaderLockID = 190305603

type cronLeaderLock struct {
	conn *pgxpool.Conn
	held bool
}

func acquireCronLeader(ctx context.Context, pool *pgxpool.Pool) *cronLeaderLock {
	if pool == nil {
		return &cronLeaderLock{held: true}
	}
	conn, err := pool.Acquire(ctx)
	if err != nil {
		slog.Warn("cron leader lock acquire failed; leading by default", "error", err)
		return &cronLeaderLock{held: true}
	}
	lock := &cronLeaderLock{conn: conn}
	lock.tryAcquire(ctx)
	if lock.held {
		slog.Info("cron leader acquired")
	}
	return lock
}

func (l *cronLeaderLock) tryAcquire(ctx context.Context) {
	if l.conn == nil || l.held {
		return
	}
	var acquired bool
	if err := l.conn.QueryRow(ctx, "SELECT pg_try_advisory_lock($1)", cronLeaderLockID).Scan(&acquired); err != nil {
		slog.Warn("cron leader probe failed", "error", err)
		return
	}
	l.held = acquired
}

// probe reports whether this instance currently leads the cron jobs.
func (l *cronLeaderLock) probe(ctx context.Context) bool {
	if l == nil || l.conn == nil {
		return true
	}
	l.tryAcquire(ctx)
	return l.held
}

// release drops the lock and returns the connection (shutdown).
func (l *cronLeaderLock) release() {
	if l == nil || l.conn == nil {
		return
	}
	if l.held {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		if _, err := l.conn.Exec(ctx, "SELECT pg_advisory_unlock($1)", cronLeaderLockID); err != nil {
			slog.Warn("cron leader unlock failed", "error", err)
		}
		cancel()
	}
	l.conn.Release()
	l.conn = nil
}
