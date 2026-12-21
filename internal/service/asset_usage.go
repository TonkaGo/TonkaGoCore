package service

// Storage usage for the studio asset grid: per file the current size,
// the number of versions and everything kept for it (all versions,
// video renditions, cached thumbnails); a folder sums what is below
// it that the caller may view.

import (
	"context"
	"path"
	"sort"
	"strconv"
	"sync"
	"time"

	"github.com/tonkago/tonkago/internal/core"
)

// assetStatsStore is the optional per-asset figure source of the grid.
type assetStatsStore interface {
	Stats(ctx context.Context) ([]core.AssetStat, error)
}

// thumbSizer is the optional thumbnail-cache measurement of the storage
// (per asset directory below "thumbs/").
type thumbSizer interface {
	DirSizes(ctx context.Context, prefix string) (map[string]int64, error)
}

// thumbSizeTTL bounds how often the thumbnail cache directory is walked.
const thumbSizeTTL = 30 * time.Second

var thumbCache struct {
	sync.Mutex
	at    time.Time
	sizes map[int64]int64
}

// thumbnailSizes returns the cached thumbnail bytes per asset id; empty
// when the storage cannot measure.
func (s *AssetService) thumbnailSizes(ctx context.Context) map[int64]int64 {
	sizer, ok := s.binary.(thumbSizer)
	if !ok {
		return nil
	}
	thumbCache.Lock()
	defer thumbCache.Unlock()
	if thumbCache.sizes != nil && time.Since(thumbCache.at) < thumbSizeTTL {
		return thumbCache.sizes
	}
	raw, err := sizer.DirSizes(ctx, "thumbs/")
	if err != nil {
		return nil
	}
	sizes := make(map[int64]int64, len(raw))
	for name, bytes := range raw {
		if id, err := strconv.ParseInt(name, 10, 64); err == nil {
			sizes[id] = bytes
		}
	}
	thumbCache.sizes, thumbCache.at = sizes, time.Now()
	return sizes
}

// computeAssetUsage builds the usage per asset id. Only files for which
// visible returns true count, so folder totals never leak hidden content.
func computeAssetUsage(stats []core.AssetStat, thumbs map[int64]int64, visible func(path string) bool) map[int64]core.AssetUsage {
	usage := make(map[int64]core.AssetUsage, len(stats))
	folderByPath := map[string]int64{}
	for _, stat := range stats {
		if stat.Type == core.AssetTypeFolder {
			folderByPath[stat.Path] = stat.ID
			usage[stat.ID] = core.AssetUsage{}
		}
	}
	for _, stat := range stats {
		if stat.Type == core.AssetTypeFolder || (visible != nil && !visible(stat.Path)) {
			continue
		}
		versions := stat.VersionCount
		if versions < 1 {
			versions = 1
		}
		file := core.AssetUsage{
			SizeBytes:    stat.SizeBytes,
			VersionCount: versions,
			StorageBytes: stat.VersionsSize + stat.RenditionsSize + thumbs[stat.ID],
		}
		usage[stat.ID] = file
		for dir := path.Dir(stat.Path); dir != "/" && dir != "."; dir = path.Dir(dir) {
			id, ok := folderByPath[dir]
			if !ok {
				continue
			}
			total := usage[id]
			total.SizeBytes += file.SizeBytes
			total.VersionCount += file.VersionCount
			total.StorageBytes += file.StorageBytes
			usage[id] = total
		}
	}
	return usage
}

// assetUsageValue is the sort value of a grid column key.
func assetUsageValue(usage core.AssetUsage, column string) int64 {
	switch column {
	case "linked":
		if usage.Linked != nil && *usage.Linked {
			return 1
		}
		return 0
	case "versions":
		return int64(usage.VersionCount)
	case "storage":
		return usage.StorageBytes
	}
	return usage.SizeBytes
}

// isAssetUsageSort reports sort columns that are computed, not stored.
func isAssetUsageSort(column string) bool {
	return column == "linked" || column == "size" || column == "versions" || column == "storage"
}

// sortAssetsByUsage orders items by a usage column (ties by path).
func sortAssetsByUsage(items []core.Asset, usage map[int64]core.AssetUsage, column, direction string) {
	sort.SliceStable(items, func(i, j int) bool {
		if column == "linked" && (items[i].Type == core.AssetTypeFolder) != (items[j].Type == core.AssetTypeFolder) {
			return items[j].Type == core.AssetTypeFolder
		}
		a, b := assetUsageValue(usage[items[i].ID], column), assetUsageValue(usage[items[j].ID], column)
		if a == b {
			return items[i].Path < items[j].Path
		}
		if direction == "desc" {
			return a > b
		}
		return a < b
	})
}
