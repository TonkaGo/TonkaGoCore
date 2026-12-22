package admin

import (
	"context"
	"log/slog"
	"net/http"
	"time"

	"github.com/TonkaGo/TonkaGoCore/internal/core"
	"github.com/TonkaGo/TonkaGoCore/internal/service"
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
		ids, err := state.Assets.AssetIDsByType(job, core.AssetTypeVideo)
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
		followAllVideoProbe(r.Context(), state)
		writeJSON(w, http.StatusAccepted, map[string]any{"status": "queued"})
	}
}

// followVideoProbe reads dimensions and duration of the given videos in the
// background. force re-reads values that are already stored (replaced or
// restored files).
func followVideoProbe(ctx context.Context, state *service.AppState, force bool, assetIDs ...int64) {
	if len(assetIDs) == 0 {
		return
	}
	job := context.WithoutCancel(ctx)
	go func() {
		jobCtx, cancel := context.WithTimeout(job, 30*time.Minute)
		defer cancel()
		for _, id := range assetIDs {
			if err := state.Assets.ProbeVideoMetadata(jobCtx, id, force); err != nil {
				slog.ErrorContext(jobCtx, "probe video metadata failed", "asset_id", id, "error", err)
			}
		}
	}()
}

// followAllVideoProbe fills in missing dimensions and durations of every video.
func followAllVideoProbe(ctx context.Context, state *service.AppState) {
	job := context.WithoutCancel(ctx)
	go func() {
		ids, err := state.Assets.AssetIDsByType(job, core.AssetTypeVideo)
		if err != nil {
			slog.ErrorContext(job, "list assets for video probe failed", "error", err)
			return
		}
		jobCtx, cancel := context.WithTimeout(job, 30*time.Minute)
		defer cancel()
		for _, id := range ids {
			if err := state.Assets.ProbeVideoMetadata(jobCtx, id, false); err != nil {
				slog.ErrorContext(jobCtx, "probe video metadata failed", "asset_id", id, "error", err)
			}
		}
	}()
}
