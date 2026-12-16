package admin

import (
	"context"
	"log/slog"
	"time"

	"github.com/tonkago/tonkago/internal/service"
)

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
