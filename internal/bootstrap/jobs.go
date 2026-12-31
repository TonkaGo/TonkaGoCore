package bootstrap

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/TonkaGo/TonkaGoCore/internal/jobs"
	"github.com/TonkaGo/TonkaGoCore/internal/service"
	"github.com/TonkaGo/TonkaGoCore/internal/store"
	"github.com/TonkaGo/TonkaGoCore/internal/store/sqlc"
)

// RegisterCoreJobs adds the built-in periodic tasks to the project scheduler.
func RegisterCoreJobs(scheduler *jobs.Scheduler, state *service.AppState, queries *sqlc.Queries, installed map[string]string) error {
	if scheduler == nil || state == nil {
		return nil
	}
	coreJobs := []jobs.CronJob{}
	if state.Settings != nil && state.Config.DataDir != "" {
		coreJobs = append(coreJobs, jobs.CronJob{Name: "core:storage-cleanup", Bundle: "core", Every: time.Hour, Run: func(ctx context.Context) error {
			if !state.Settings.BoolWithDefault(ctx, "storage.cleanup_enabled", true) {
				return nil
			}
			cleanupCtx, cancel := context.WithTimeout(ctx, 10*time.Minute)
			defer cancel()
			report, err := state.SweepTemps(cleanupCtx, "")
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
	if state.Pool != nil {
		links := store.NewShareLinks(queries)
		coreJobs = append(coreJobs, jobs.CronJob{
			Name: "core:sharelink-cleanup", Bundle: "core", Every: time.Hour,
			Run: func(ctx context.Context) error {
				cleanupCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
				defer cancel()
				_, err := links.DeleteExpired(cleanupCtx)
				return err
			},
		})
	}
	if state.Notifications != nil && state.Auth != nil && state.Pool != nil {
		notices := service.LicenseNotices{
			Store: store.NewAssets(state.Pool, queries), Users: store.NewUsers(queries),
			Access: state.Auth.Access, Notify: state.Notifications.Notify,
		}
		coreJobs = append(coreJobs, jobs.CronJob{
			Name: "core:license-notices", Bundle: "core", Every: time.Hour,
			Run: func(ctx context.Context) error {
				runCtx, cancel := context.WithTimeout(ctx, time.Minute)
				defer cancel()
				count, err := notices.Run(runCtx, time.Now())
				if err == nil && count > 0 {
					slog.InfoContext(ctx, "licence ends announced", "assets", count)
				}
				return err
			},
		})
	}
	if state.Config.SecurityNotices && state.Notifications != nil && state.Pool != nil {
		notices := service.SecurityNotices{
			URL: service.SecurityNoticesURL, Installed: installed, Client: service.NewVersionListClient(),
			Users: store.NewUsers(queries), Notify: state.Notifications.Notify,
			Announced: announcedUpdates(queries),
			Remember: func(ctx context.Context, list []string) error {
				return saveSetting(ctx, queries, announcedSecurity, list)
			},
		}
		coreJobs = append(coreJobs, jobs.CronJob{
			Name: "core:security-notices", Bundle: "core", Every: 24 * time.Hour,
			Run: func(ctx context.Context) error {
				runCtx, cancel := context.WithTimeout(ctx, time.Minute)
				defer cancel()
				count, err := notices.Run(runCtx)
				if err == nil && count > 0 {
					slog.WarnContext(ctx, "security updates available", "count", count)
				}
				return err
			},
		})
	}
	if state.Updates != nil {
		coreJobs = append(coreJobs, jobs.CronJob{
			Name: "core:update-check", Bundle: "core", Every: 24 * time.Hour,
			Run: func(ctx context.Context) error {
				runCtx, cancel := context.WithTimeout(ctx, time.Minute)
				defer cancel()
				return state.Updates.Refresh(runCtx)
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

// announcedSecurity is the setting that remembers which security updates the
// administrators know already.
const announcedSecurity = "security.announced"

// releasedVersions is the setting with the newest versions of the installed parts.
const releasedVersions = "updates.released"

// NewUpdates returns the lookup of newer versions, nil when it is turned off.
func NewUpdates(state *service.AppState, queries *sqlc.Queries, installed []service.InstalledPart) *service.Updates {
	if !state.Config.SecurityNotices || state.Pool == nil {
		return nil
	}
	return &service.Updates{
		URL: service.ReleasedVersionsURL, Client: service.NewVersionListClient(), Installed: installed,
		Released: func(ctx context.Context) (map[string]string, error) {
			var released map[string]string
			err := loadSetting(ctx, queries, releasedVersions, &released)
			return released, err
		},
		Remember: func(ctx context.Context, released map[string]string) error {
			return saveSetting(ctx, queries, releasedVersions, released)
		},
		Announced: announcedUpdates(queries),
	}
}

func announcedUpdates(queries *sqlc.Queries) func(context.Context) ([]string, error) {
	return func(ctx context.Context) ([]string, error) {
		var list []string
		err := loadSetting(ctx, queries, announcedSecurity, &list)
		return list, err
	}
}

// loadSetting leaves the target unchanged when the setting does not exist.
func loadSetting(ctx context.Context, queries *sqlc.Queries, key string, target any) error {
	row, err := queries.GetSetting(ctx, key)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	return json.Unmarshal(row.Value, target)
}

func saveSetting(ctx context.Context, queries *sqlc.Queries, key string, value any) error {
	content, err := json.Marshal(value)
	if err != nil {
		return err
	}
	return queries.UpsertSetting(ctx, sqlc.UpsertSettingParams{Key: key, Value: content})
}

// runVersionCleanupOnce runs one advisory-locked cleanup pass; the
// core:version-cleanup cron job calls it hourly (first pass reports
// only, decided by the versions.cleanup_state marker).
func runVersionCleanupOnce(ctx context.Context, state *service.AppState, queries *sqlc.Queries) {
	if !state.Settings.BoolWithDefault(ctx, "versions.cleanup_enabled", true) {
		return
	}
	unlock, err := store.TryVersionCleanupLock(ctx, state.Pool)
	if err != nil {
		slog.Warn("version cleanup lock failed", "error", err)
		return
	}
	if unlock == nil {
		slog.Info("version cleanup skipped: another instance holds the lock")
		return
	}
	defer unlock()
	cleanupAssetVersions(ctx, state, queries)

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

// cleanupAssetVersions removes old versions of files. Its first run only
// reports: before 2026.12.6 the settings for files had no effect, so a server
// may have many of them.
func cleanupAssetVersions(ctx context.Context, state *service.AppState, queries *sqlc.Queries) {
	const marker = "versions.cleanup_assets_state"
	_, err := queries.GetSetting(ctx, marker)
	firstRun := errors.Is(err, pgx.ErrNoRows)
	if err != nil && !firstRun {
		slog.Warn("asset version cleanup marker not readable", "error", err)
		return
	}
	retention, err := state.Versions.Retention(ctx)
	if err != nil {
		slog.Warn("asset version cleanup settings not readable", "error", err)
		return
	}
	report, err := state.Assets.CleanupVersions(ctx, retention, time.Now(), firstRun)
	if err != nil {
		slog.Warn("asset version cleanup failed", "error", err)
		return
	}
	if firstRun {
		slog.Info("asset version cleanup report (first run, nothing deleted)", "assets", report.ElementsScanned, "candidates", len(report.Deleted))
		if err := queries.UpsertSetting(ctx, sqlc.UpsertSettingParams{Key: marker, Value: []byte(`"reported"`)}); err != nil {
			slog.Warn("asset version cleanup marker failed", "error", err)
		}
		return
	}
	if report.VersionsDeleted > 0 {
		slog.Info("asset version cleanup executed", "versions_deleted", report.VersionsDeleted, "assets", report.ElementsScanned)
	}
}

// recycleBinDays reads recyclebin.keep_days, 30 without a valid value.
func recycleBinDays(ctx context.Context, settings *service.SettingsService) int {
	if days, ok := settings.IntOf(ctx, "recyclebin.keep_days"); ok && days >= 0 {
		return min(days, 3650)
	}
	return 30
}

// runRecycleBinCleanupOnce purges recycle-bin entries older
// than recyclebin.keep_days (settings, default 30). The first
// run only reports (marker recyclebin.cleanup_state), mirroring
// the version cleanup safety pattern.
func runRecycleBinCleanupOnce(ctx context.Context, state *service.AppState, queries *sqlc.Queries, recycleBin *service.RecycleBinService) {
	if !state.Settings.BoolWithDefault(ctx, "recyclebin.cleanup_enabled", true) {
		return
	}
	keepDays := recycleBinDays(ctx, state.Settings)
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
