package admin

import (
	"context"
	"log/slog"
	"net/http"
	"time"

	"github.com/tonkago/tonkago/internal/core"
	"github.com/tonkago/tonkago/internal/service"
)

// followVideoThumbnails queues the video renditions of the given assets for
// every video thumbnail config (after a save, a publish or a replaced file).
// Renditions that already exist for the current file and config are skipped
// by the queue itself.
func followVideoThumbnails(ctx context.Context, state *service.AppState, userID int64, assetIDs ...int64) {
	if len(assetIDs) == 0 || state.VideoThumbnails == nil {
		return
	}
	job := context.WithoutCancel(ctx)
	go runVideoThumbnailJob(job, state, userID, assetIDs)
}

// followAllVideoThumbnails refreshes the renditions of every video after a
// video thumbnail config changed.
func followAllVideoThumbnails(ctx context.Context, state *service.AppState, userID int64) {
	if state.VideoThumbnails == nil {
		return
	}
	job := context.WithoutCancel(ctx)
	go func() {
		ids, err := state.Assets.AllAssetIDs(job)
		if err != nil {
			slog.ErrorContext(job, "list assets for video thumbnail refresh failed", "error", err)
			return
		}
		runVideoThumbnailJob(job, state, userID, ids)
	}()
}

func runVideoThumbnailJob(ctx context.Context, state *service.AppState, userID int64, assetIDs []int64) {
	jobCtx, cancel := context.WithTimeout(ctx, 30*time.Minute)
	defer cancel()
	access := core.UserAccess{IsAdmin: true}
	configs, err := state.VideoThumbnails.List(jobCtx)
	if err != nil {
		slog.ErrorContext(jobCtx, "list video thumbnail configs failed", "error", err)
		return
	}
	for _, id := range assetIDs {
		asset, err := state.Assets.Get(jobCtx, access, id)
		if err != nil || asset == nil || asset.Type != core.AssetTypeVideo {
			continue
		}
		for _, config := range configs {
			if _, err := state.VideoThumbnails.EnqueueRendered(jobCtx, access, userID, id, config.Name); err != nil {
				slog.ErrorContext(jobCtx, "queue video renditions failed", "asset_id", id, "config", config.Name, "error", err)
			}
		}
	}
}

// apiRebuildThumbnails regenerates every image thumbnail and queues every
// video rendition from the current files (settings.manage). Stale files of
// an older state are removed per asset, as after a file change.
func apiRebuildThumbnails(state *service.AppState) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		userID, access, ok := apiUser(state, w, r)
		if !ok {
			return
		}
		if !access.HasPermission(service.PermissionSettingsManage) {
			writeAPIError(w, http.StatusForbidden, "forbidden", "Keine Berechtigung.", nil)
			return
		}
		followAllThumbnails(r.Context(), state)
		followAllVideoThumbnails(r.Context(), state, userID)
		writeJSON(w, http.StatusAccepted, map[string]any{"status": "queued"})
	}
}
