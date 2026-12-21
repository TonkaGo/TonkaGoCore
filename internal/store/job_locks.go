package store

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

const (
	versionCleanupLockID = 190305602
	cronLeaderLockID     = 190305603
)

// CronLeaderLock holds the scheduler advisory lock on a dedicated connection.
type CronLeaderLock struct {
	conn *pgxpool.Conn
	held bool
}

// AcquireCronLeader starts a leadership probe for the running scheduler.
func AcquireCronLeader(ctx context.Context, pool *pgxpool.Pool) *CronLeaderLock {
	if pool == nil {
		return &CronLeaderLock{held: true}
	}
	conn, err := pool.Acquire(ctx)
	if err != nil {
		slog.Warn("cron leader lock acquire failed; leading by default", "error", err)
		return &CronLeaderLock{held: true}
	}
	lock := &CronLeaderLock{conn: conn}
	lock.tryAcquire(ctx)
	if lock.held {
		slog.Info("cron leader acquired")
	}
	return lock
}

func (l *CronLeaderLock) tryAcquire(ctx context.Context) {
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

// Probe reports whether this instance currently leads the cron jobs.
func (l *CronLeaderLock) Probe(ctx context.Context) bool {
	if l == nil || l.conn == nil {
		return true
	}
	l.tryAcquire(ctx)
	return l.held
}

// Release drops the lock and returns the connection (shutdown).
func (l *CronLeaderLock) Release() {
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

// TryVersionCleanupLock returns a release function, or nil if another
// instance already owns the cleanup window.
func TryVersionCleanupLock(ctx context.Context, pool *pgxpool.Pool) (func(), error) {
	conn, err := pool.Acquire(ctx)
	if err != nil {
		return nil, err
	}
	var locked bool
	err = conn.QueryRow(ctx, "SELECT pg_try_advisory_lock($1)", versionCleanupLockID).Scan(&locked)
	if err != nil || !locked {
		conn.Release()
		return nil, err
	}
	return func() {
		defer conn.Release()
		if _, err := conn.Exec(ctx, "SELECT pg_advisory_unlock($1)", versionCleanupLockID); err != nil {
			slog.Warn("version cleanup unlock failed", "error", err)
		}
	}, nil
}
