package admin

import (
	"context"
	"log/slog"
	"time"

	"github.com/TonkaGo/TonkaGoCore/internal/core"
	"github.com/TonkaGo/TonkaGoCore/internal/service"
)

// followThumbnails pre-renders the thumbnails of the given assets in the
// background (after a save, an image edit or a replaced file). The
// request does not wait; pages keep working from on-demand renders until
// the files exist.
func followThumbnails(ctx context.Context, state *service.AppState, assetIDs ...int64) {
	if len(assetIDs) == 0 {
		return
	}
	job := context.WithoutCancel(ctx)
	state.ThumbnailJobs.Go(func() { runThumbnailJob(job, state, assetIDs) })
}

// followAllThumbnails refreshes every image's thumbnails after a thumbnail
// config changed: the config set is part of each rendition's state.
func followAllThumbnails(ctx context.Context, state *service.AppState) {
	job := context.WithoutCancel(ctx)
	state.ThumbnailJobs.Go(func() {
		ids, err := state.Assets.AssetIDsByType(job, core.AssetTypeImage)
		if err != nil {
			slog.ErrorContext(job, "list assets for thumbnail refresh failed", "error", err)
			return
		}
		runThumbnailJob(job, state, ids)
	})
}

func runThumbnailJob(ctx context.Context, state *service.AppState, assetIDs []int64) {
	jobCtx, cancel := context.WithTimeout(ctx, 30*time.Minute)
	defer cancel()
	configs, err := state.Thumbnails.List(jobCtx)
	if err != nil {
		slog.ErrorContext(jobCtx, "list thumbnail configs failed", "error", err)
		return
	}
	for _, id := range assetIDs {
		if jobCtx.Err() != nil {
			return
		}
		if err := state.Assets.PregenerateAssetThumbnails(jobCtx, id, configs); err != nil {
			slog.ErrorContext(jobCtx, "pregenerate thumbnails failed", "asset_id", id, "error", err)
		}
	}
}

// followReferences re-resolves the internal links that point at a changed
// document (or, with subtree, at it and everything below it) in the
// background, then drops the cached pages that carry the old URLs. The
// request does not wait for it.
func followReferences(ctx context.Context, state *service.AppState, id int64, subtree bool) {
	job := context.WithoutCancel(ctx)
	go func() {
		jobCtx, cancel := context.WithTimeout(job, 2*time.Minute)
		defer cancel()
		var err error
		if subtree {
			_, err = state.Documents.RefreshReferencesSubtree(jobCtx, id)
		} else {
			_, err = state.Documents.RefreshReferences(jobCtx, id)
		}
		if err != nil {
			slog.ErrorContext(jobCtx, "refresh content references failed", "document_id", id, "error", err)
		}
		if state.Cache == nil {
			return
		}
		if err := state.Cache.InvalidateTags(jobCtx, "ssr"); err != nil {
			slog.ErrorContext(jobCtx, "cache invalidation after reference refresh failed", "error", err)
		}
	}()
}
