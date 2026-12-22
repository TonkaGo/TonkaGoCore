package admin

// Global element search and reindex endpoints (OpenSearch when
// configured): GET /admin/api/v1/search/index (authed) and
// POST /admin/api/v1/search/reindex (settings.manage, background job).

import (
	"context"
	"fmt"
	"net/http"
	"strconv"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/TonkaGo/TonkaGoCore/internal/core"
	"github.com/TonkaGo/TonkaGoCore/internal/jobs"
	"github.com/TonkaGo/TonkaGoCore/internal/messages"
	"github.com/TonkaGo/TonkaGoCore/internal/search"
	"github.com/TonkaGo/TonkaGoCore/internal/service"
)

// apiGlobalSearch queries the element index (unpublished included).
func apiGlobalSearch(state *service.AppState) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		_, access, ok := apiUser(state, w, r)
		if !ok {
			return
		}
		if state.Search == nil || !state.Search.Enabled() {
			writeAPIError(w, r, http.StatusServiceUnavailable, "unavailable", "Search backend not configured (TONKAGO_SEARCH_URL).", nil)
			return
		}
		page, _ := strconv.Atoi(r.URL.Query().Get("page"))
		perPage, _ := strconv.Atoi(r.URL.Query().Get("per_page"))
		query := search.Query{
			Term:   r.URL.Query().Get("q"),
			Kinds:  search.KindsFromParam(r.URL.Query().Get("kinds")),
			Limit:  perPage,
			Offset: (page - 1) * perPage,
		}
		if !access.IsAdmin {
			result, err := visibleSearch(r.Context(), state, access, query)
			if err != nil {
				respondError(w, r, err)
				return
			}
			writeJSON(w, http.StatusOK, result)
			return
		}
		result, err := state.Search.Search(r.Context(), query)
		if err != nil {
			respondError(w, r, err)
			return
		}
		writeJSON(w, http.StatusOK, result)
	}
}

// maxScannedHits bounds the index hits one restricted search reads.
const maxScannedHits = 1000

// visibleSearch answers a search of a non-admin. The index spans all
// workspaces, so the hits are filtered by the caller's view rights
// before paging: page and total come from visible hits alone and never
// tell that a term matches something the caller may not see.
func visibleSearch(ctx context.Context, state *service.AppState, access core.UserAccess, query search.Query) (search.Result, error) {
	const batch = 100
	if query.Limit <= 0 || query.Limit > batch {
		query.Limit = 25
	}
	offset, limit := max(query.Offset, 0), query.Limit
	result := search.Result{Hits: []search.Hit{}, Limit: limit, Offset: offset}
	for scanned := 0; scanned < maxScannedHits; scanned += batch {
		raw, err := state.Search.Search(ctx, search.Query{Term: query.Term, Kinds: query.Kinds, Limit: batch, Offset: scanned})
		if err != nil {
			return search.Result{}, err
		}
		for _, hit := range raw.Hits {
			// The rights check uses the element's current path, not
			// the indexed one (a move may not be reindexed yet).
			current, found := currentElementPath(ctx, state, hit.Kind, hit.ID)
			if !found {
				continue
			}
			hit.Path = current
			elementType, err := core.ParseElementType(hit.Kind)
			if err != nil || !access.Allows(elementType, current, core.RightView) {
				continue
			}
			result.Total++
			if result.Total > offset && len(result.Hits) < limit {
				result.Hits = append(result.Hits, hit)
			}
			if result.Total > offset+limit {
				return result, nil // a next page exists
			}
		}
		if len(raw.Hits) < batch {
			break
		}
	}
	return result, nil
}

// currentElementPath reads the stored path of an indexed element.
func currentElementPath(ctx context.Context, state *service.AppState, kind string, id int64) (string, bool) {
	adminAccess := core.UserAccess{IsAdmin: true}
	switch kind {
	case search.KindDocument:
		if document, err := state.Documents.Get(ctx, adminAccess, id); err == nil && document != nil {
			return document.Path, true
		}
	case search.KindObject:
		if object, err := state.Objects.Get(ctx, adminAccess, id); err == nil && object != nil {
			return object.Path, true
		}
	case search.KindAsset:
		if asset, err := state.Assets.Get(ctx, adminAccess, id); err == nil && asset != nil {
			return asset.Path, true
		}
	}
	return "", false
}

// apiReindexSearch starts a full reindex as a background job.
func apiReindexSearch(state *service.AppState) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		userID, access, ok := apiUser(state, w, r)
		if !ok {
			return
		}
		if !access.HasPermission(service.PermissionSettingsManage) {
			writeAPIError(w, r, http.StatusForbidden, "forbidden", "No permission to rebuild the index.", nil)
			return
		}
		if state.Search == nil || !state.Search.Enabled() {
			writeAPIError(w, r, http.StatusServiceUnavailable, "unavailable", "Search backend not configured (TONKAGO_SEARCH_URL).", nil)
			return
		}
		if state.Jobs == nil {
			writeAPIError(w, r, http.StatusServiceUnavailable, "unavailable", "The job engine is not enabled.", nil)
			return
		}
		language := messageLanguage(r)
		jobID, err := state.Jobs.StartOwned(userID, "Rebuild search index", func(ctx context.Context, report jobs.Reporter) error {
			report(10, "Clear index")
			runCtx, cancel := context.WithTimeout(ctx, 10*time.Minute)
			indexed, indexErr := state.Search.ReindexAll(runCtx)
			cancel()
			if state.Notifications != nil {
				title := "Search index rebuilt"
				message := fmt.Sprintf("%d elements indexed", indexed)
				if indexErr != nil {
					title = "Rebuilding the search index failed"
					message = indexErr.Error()
				}
				_, _ = state.Notifications.Notify(context.Background(), userID, messages.Localize(language, title), messages.Localize(language, message), "job")
			}
			if indexErr != nil {
				return indexErr
			}
			report(100, fmt.Sprintf("%d elements indexed", indexed))
			return nil
		})
		if err != nil {
			respondError(w, r, err)
			return
		}
		writeJSON(w, http.StatusAccepted, map[string]any{"job_id": jobID})
	}
}

// apiSearchStatus pings the backend (for the studio settings view).
func apiSearchStatus(state *service.AppState) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if _, _, ok := apiUser(state, w, r); !ok {
			return
		}
		status := map[string]any{"enabled": false}
		if state.Search != nil && state.Search.Enabled() {
			status["enabled"] = true
			if err := state.Search.Ping(r.Context()); err != nil {
				status["reachable"] = false
			} else {
				status["reachable"] = true
			}
		}
		writeJSON(w, http.StatusOK, status)
	}
}

// apiQuickSearch answers the studio quick-search modal: index when
// configured, SQL fallback otherwise (login required, list right on /).
func apiQuickSearch(state *service.AppState) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		_, access, ok := apiUser(state, w, r)
		if !ok {
			return
		}
		if state.QuickSearch == nil {
			writeAPIError(w, r, http.StatusServiceUnavailable, "unavailable", "The search is not enabled.", nil)
			return
		}
		limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
		hits, err := state.QuickSearch.Search(r.Context(), access, r.URL.Query().Get("q"), limit)
		if err != nil {
			respondError(w, r, err)
			return
		}
		writeJSON(w, http.StatusOK, hits)
	}
}

func apiSelectorSearch(state *service.AppState) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		_, access, ok := apiUser(state, w, r)
		if !ok {
			return
		}
		if state.QuickSearch == nil || !state.QuickSearch.Enabled() {
			writeAPIError(w, r, http.StatusServiceUnavailable, "unavailable", "The search is not enabled.", nil)
			return
		}
		query := r.URL.Query()
		limit, _ := strconv.Atoi(query.Get("limit"))
		hits, err := state.QuickSearch.SearchSelector(r.Context(), access, query.Get("kind"), query.Get("q"), query["type"], query["class"], limit)
		if err != nil {
			respondError(w, r, err)
			return
		}
		writeJSON(w, http.StatusOK, hits)
	}
}

// registerSearchRoutes adds the search endpoints to the API router.
func registerSearchRoutes(api chi.Router, state *service.AppState) {
	api.Get("/search/index", apiGlobalSearch(state))
	api.Get("/search/quick", apiQuickSearch(state))
	api.Get("/search/selector", apiSelectorSearch(state))
	api.Post("/search/reindex", apiWithCSRF(state, apiReindexSearch(state)))
	api.Get("/search/status", apiSearchStatus(state))
}
