package service

import (
	"context"
	"errors"
	"log/slog"
	"maps"
	"slices"
	"time"

	"github.com/TonkaGo/TonkaGoCore/internal/core"
	"github.com/TonkaGo/TonkaGoCore/internal/core/versioning"
)

// CleanupVersions removes the old versions of files and their content. Uploaded
// originals are never candidates, however many versions follow them.
func (s *AssetService) CleanupVersions(ctx context.Context, retention VersionRetention, now time.Time, dryRun bool) (CleanupReport, error) {
	report := CleanupReport{DryRun: dryRun}
	keep := max(retention.KeepStepsAssets, 1)
	versions, metas, err := s.versions.AssetVersionsForCleanup(ctx, keep)
	if err != nil {
		return report, err
	}
	var removed []string
	for _, id := range slices.Sorted(maps.Keys(metas)) {
		report.ElementsScanned++
		for i, version := range versions[id] {
			metas[id][i].Pinned = version.Original()
		}
		numbers := versioning.SelectCleanupCandidates(metas[id], keep, retention.KeepDaysAssets, now)
		for _, number := range numbers {
			report.Deleted = append(report.Deleted, DeletedVersion{ElementType: core.ElementAsset, ElementID: id, Number: number})
		}
		if dryRun || len(numbers) == 0 {
			continue
		}
		deleted, deleteErr := s.versions.DeleteAssetVersions(ctx, id, numbers)
		if deleteErr != nil {
			err = deleteErr
			break
		}
		report.VersionsDeleted += int(deleted)
		for _, version := range versions[id] {
			if slices.Contains(numbers, version.Version) {
				removed = append(removed, version.StorageKey)
			}
		}
	}
	// The versions that are gone free their space even after an error.
	return report, errors.Join(err, s.releaseContent(ctx, removed))
}

// releaseContent removes the content of deleted versions unless an asset, a
// version, a video or the trash still needs it: equal files share one content.
func (s *AssetService) releaseContent(ctx context.Context, keys []string) error {
	if len(keys) == 0 {
		return nil
	}
	used, err := s.versions.ReferencedStorageKeys(ctx)
	if err != nil {
		return err
	}
	slices.Sort(keys)
	keys = slices.Compact(keys)
	live := make(map[string]bool, len(used))
	for _, key := range used {
		live[key] = true
	}
	var freed int64
	for _, key := range keys {
		if key == "" || live[key] {
			continue
		}
		size, err := s.binary.RemoveUnused(ctx, key)
		if err != nil {
			return err
		}
		freed += size
	}
	if freed > 0 {
		slog.InfoContext(ctx, "content of deleted versions removed", "bytes", freed)
	}
	return nil
}
