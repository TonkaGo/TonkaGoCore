package tonkago

// Core periodic jobs, registered centrally on the cron scheduler
// (see registerCoreJobs). Bundle and project jobs register through
// their own providers/options; this file owns only the core set so
// serve() stays wiring-only.

import (
	"context"
	"fmt"
	"log/slog"
	"strconv"
	"time"

	"github.com/tonkago/tonkago/internal/jobs"
	"github.com/tonkago/tonkago/internal/service"
	"github.com/tonkago/tonkago/internal/store/sqlc"
)

func registerCoreJobs(scheduler *jobs.Scheduler, state *service.AppState, queries *sqlc.Queries) error {
	if scheduler == nil || state == nil {
		return nil
	}
	coreJobs := []jobs.CronJob{}
	if state.Settings != nil && state.Config.DataDir != "" {
		coreJobs = append(coreJobs, jobs.CronJob{Name: "core:storage-cleanup", Bundle: "core", Every: time.Hour, Run: func(ctx context.Context) error {
			if !state.Settings.BoolWithDefault(ctx, "storage.cleanup_enabled", true) {
				return nil
			}
			report, err := state.SweepTemps(ctx, "")
			if err == nil && report.Expired > 0 {
				slog.InfoContext(ctx, "expired temporary files removed", "bytes", report.Expired)
			}
			return err
		}})
	}
	if state.Schedules != nil {
		schedules := state.Schedules
		coreJobs = append(coreJobs, jobs.CronJob{
			Name: "core:schedule-dispatch", Bundle: "core", Every: 30 * time.Second,
			Run: func(ctx context.Context) error {
				runCtx, cancel := context.WithTimeout(ctx, 30*time.Second)
				defer cancel()
				executed, err := schedules.ExecuteDue(runCtx, 100)
				if err != nil {
					slog.Warn("schedule dispatcher failed", "error", err)
					return err
				}
				if executed > 0 {
					slog.Info("schedules executed", "count", executed)
				}
				return nil
			},
		})
	}
	if state.EditLocks != nil {
		locks := state.EditLocks
		coreJobs = append(coreJobs, jobs.CronJob{
			Name: "core:editlock-janitor", Bundle: "core", Every: time.Minute,
			Run: func(ctx context.Context) error {
				if _, err := locks.CleanupExpired(ctx); err != nil {
					slog.Warn("edit lock janitor failed", "error", err)
					return err
				}
				return nil
			},
		})
	}
	if state.Versions != nil {
		coreJobs = append(coreJobs, jobs.CronJob{
			Name: "core:version-cleanup", Bundle: "core", Every: time.Hour,
			Run: func(ctx context.Context) error {
				runVersionCleanupOnce(ctx, state, queries)
				return nil
			},
		})
	}
	if state.Mails != nil {
		mails := state.Mails
		coreJobs = append(coreJobs, jobs.CronJob{
			Name: "core:emaillog-cleanup", Bundle: "core", Every: time.Hour,
			Run: func(ctx context.Context) error {
				if !state.Settings.BoolWithDefault(ctx, "versions.cleanup_enabled", true) {
					return nil
				}
				cleanupCtx, cancel := context.WithTimeout(ctx, time.Minute)
				defer cancel()
				deleted, err := mails.CleanupLog(cleanupCtx)
				if err != nil {
					slog.ErrorContext(ctx, "mail log cleanup failed", "error", err)
					return err
				}
				if deleted > 0 {
					slog.Info("mail log cleanup executed", "deleted", deleted)
				}
				return nil
			},
		})
	}
	if state.FormLimits != nil {
		limits := state.FormLimits
		coreJobs = append(coreJobs, jobs.CronJob{
			Name: "core:formlimit-cleanup", Bundle: "core", Every: time.Hour,
			Run: func(ctx context.Context) error {
				cleanupCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
				defer cancel()
				if _, err := limits.DeleteExpired(cleanupCtx); err != nil {
					slog.ErrorContext(ctx, "form rate limit cleanup failed", "error", err)
					return err
				}
				return nil
			},
		})
	}
	if state.Auth != nil {
		auth := state.Auth
		coreJobs = append(coreJobs, jobs.CronJob{
			Name: "core:loginattempt-cleanup", Bundle: "core", Every: time.Hour,
			Run: func(ctx context.Context) error {
				cleanupCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
				defer cancel()
				if _, err := auth.DeleteExpiredLoginAttempts(cleanupCtx); err != nil {
					slog.ErrorContext(ctx, "login attempt cleanup failed", "error", err)
					return err
				}
				return nil
			},
		})
	}
	if state.RecycleBin != nil {
		recycleBin := state.RecycleBin
		coreJobs = append(coreJobs, jobs.CronJob{
			Name: "core:recyclebin-cleanup", Bundle: "core", Every: time.Hour,
			Run: func(ctx context.Context) error {
				runRecycleBinCleanupOnce(ctx, state, queries, recycleBin)
				return nil
			},
		})
	}
	for _, job := range coreJobs {
		if err := scheduler.Register(job); err != nil {
			return fmt.Errorf("register cron job %s: %w", job.Name, err)
		}
	}
	return nil
}

// runVersionCleanupOnce runs one advisory-locked cleanup pass; the
// core:version-cleanup cron job calls it hourly (first pass reports
// only, decided by the versions.cleanup_state marker).
func runVersionCleanupOnce(ctx context.Context, state *service.AppState, queries *sqlc.Queries) {
	if !state.Settings.BoolWithDefault(ctx, "versions.cleanup_enabled", true) {
		return
	}
	conn, err := state.Pool.Acquire(ctx)
	if err != nil {
		slog.Warn("version cleanup lock failed", "error", err)
		return
	}
	defer conn.Release()
	var locked bool
	if err := conn.QueryRow(ctx, "SELECT pg_try_advisory_lock($1)", versionCleanupLockID).Scan(&locked); err != nil {
		slog.Warn("version cleanup lock failed", "error", err)
		return
	}
	if !locked {
		slog.Info("version cleanup skipped: another instance holds the lock")
		return
	}
	defer func() {
		if _, err := conn.Exec(ctx, "SELECT pg_advisory_unlock($1)", versionCleanupLockID); err != nil {
			slog.Warn("version cleanup unlock failed", "error", err)
		}
	}()

	// The first run reports the candidates without deleting anything.
	var firstRun bool
	if _, markerErr := queries.GetSetting(ctx, "versions.cleanup_state"); markerErr != nil {
		firstRun = true
	}
	if firstRun {
		report, cleanupErr := state.Versions.Cleanup(ctx, time.Now(), true)
		if cleanupErr != nil {
			slog.Warn("version cleanup report failed", "error", cleanupErr)
			return
		}
		slog.Info("version cleanup report (first run, nothing deleted)", "elements", report.ElementsScanned,
			"candidates", len(report.Deleted), "drafts", report.DraftsDeleted)
		if err := queries.UpsertSetting(ctx, sqlc.UpsertSettingParams{
			Key: "versions.cleanup_state", Value: []byte(`"reported"`),
		}); err != nil {
			slog.Warn("version cleanup marker failed", "error", err)
		}
		return
	}
	report, err := state.Versions.Cleanup(ctx, time.Now(), false)
	if err != nil {
		slog.Warn("version cleanup failed", "error", err)
		return
	}
	if report.VersionsDeleted > 0 || report.DraftsDeleted > 0 {
		slog.Info("version cleanup executed", "versions_deleted", report.VersionsDeleted,
			"drafts_deleted", report.DraftsDeleted, "elements", report.ElementsScanned)
	}
}

// runRecycleBinCleanupOnce purges recycle-bin entries older
// than recyclebin.keep_days (settings, default 30). The first
// run only reports (marker recyclebin.cleanup_state), mirroring
// the version cleanup safety pattern.
func runRecycleBinCleanupOnce(ctx context.Context, state *service.AppState, queries *sqlc.Queries, recycleBin *service.RecycleBinService) {
	if !state.Settings.BoolWithDefault(ctx, "recyclebin.cleanup_enabled", true) {
		return
	}
	keepDays := 30
	if raw := state.Settings.ValueOf(ctx, "recyclebin.keep_days"); raw != "" {
		if parsed, err := strconv.Atoi(raw); err == nil {
			keepDays = parsed
		}
	}
	if keepDays < 0 {
		keepDays = 0
	}
	if keepDays > 3650 {
		keepDays = 3650
	}
	cutoff := time.Now().AddDate(0, 0, -keepDays)
	if _, markerErr := queries.GetSetting(ctx, "recyclebin.cleanup_state"); markerErr != nil {
		count, err := recycleBin.CleanupExpired(ctx, cutoff, true)
		if err != nil {
			slog.Warn("recycle bin cleanup report failed", "error", err)
			return
		}
		slog.Info("recycle bin cleanup report (first run, nothing deleted)", "candidates", count, "keep_days", keepDays)
		if err := queries.UpsertSetting(ctx, sqlc.UpsertSettingParams{
			Key: "recyclebin.cleanup_state", Value: []byte(`"reported"`),
		}); err != nil {
			slog.Warn("recycle bin cleanup marker failed", "error", err)
		}
		return
	}
	count, err := recycleBin.CleanupExpired(ctx, cutoff, false)
	if err != nil {
		slog.Warn("recycle bin cleanup failed", "error", err)
		return
	}
	if count > 0 {
		slog.Info("recycle bin cleanup executed", "purged", count, "keep_days", keepDays)
	}
}
