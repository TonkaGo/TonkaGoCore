package admin

// Dependencies + recycle bin endpoints (editor-style):
// GET /dependencies/{kind}/{id} (requires + required-by),
// GET /recyclebin, POST /recyclebin/{id}/restore,
// DELETE /recyclebin/{id} (purge). The delete guard in the three
// delete endpoints refuses removals with hard dependencies unless
// ?force=true.

import (
	"net/http"

	"github.com/go-chi/chi/v5"

	"github.com/TonkaGo/TonkaGoCore/internal/service"
)

// apiElementDependencies lists requires + required-by of one element.
func apiElementDependencies(state *service.AppState) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if state.Dependencies == nil {
			writeAPIError(w, r, http.StatusNotImplemented, "unavailable", "Dependencies are not enabled.", nil)
			return
		}
		_, access, ok := apiUser(state, w, r)
		if !ok {
			return
		}
		kind, ok := resolveElementKind(w, r)
		if !ok {
			return
		}
		id, ok := resolveElementIDNamed(w, r, "id")
		if !ok {
			return
		}
		path, ok := resolveElementPath(state, w, r, kind, id)
		if !ok {
			return
		}
		requires, err := state.Dependencies.Requires(r.Context(), access, kind, id, path)
		if err != nil {
			respondError(w, r, err)
			return
		}
		requiredBy, err := state.Dependencies.RequiredBy(r.Context(), access, kind, id, path)
		if err != nil {
			respondError(w, r, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{
			"requires":    requires,
			"required_by": requiredBy,
		})
	}
}

// apiListRecycleBin returns the recycle bin entries.
func apiListRecycleBin(state *service.AppState) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		_, access, ok := apiUser(state, w, r)
		if !ok {
			return
		}
		entries, err := state.RecycleBin.List(r.Context(), access)
		if err != nil {
			respondError(w, r, err)
			return
		}
		writeJSON(w, http.StatusOK, entries)
	}
}

// apiRestoreRecycleBinEntry restores a deleted element.
func apiRestoreRecycleBinEntry(state *service.AppState) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		_, access, ok := apiUser(state, w, r)
		if !ok {
			return
		}
		binID, ok := resolveElementIDNamed(w, r, "id")
		if !ok {
			return
		}
		entry, err := state.RecycleBin.Restore(r.Context(), access, binID)
		if err != nil {
			emitSecurityEvent(state, r, "security.recycle_restore_failed", access.UserID, map[string]any{"bin_id": binID})
			respondError(w, r, err)
			return
		}
		emitSecurityEvent(state, r, "security.recycle_restore", access.UserID, map[string]any{"bin_id": binID, "kind": entry.ElementKind, "path": entry.Path, "original_id": entry.ElementID})
		writeJSON(w, http.StatusOK, entry)
	}
}

// apiPurgeRecycleBinEntry removes a bin entry for good.
func apiPurgeRecycleBinEntry(state *service.AppState) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		_, access, ok := apiUser(state, w, r)
		if !ok {
			return
		}
		binID, ok := resolveElementIDNamed(w, r, "id")
		if !ok {
			return
		}
		if err := state.RecycleBin.Purge(r.Context(), access, binID); err != nil {
			emitSecurityEvent(state, r, "security.recycle_purge_failed", access.UserID, map[string]any{"bin_id": binID})
			respondError(w, r, err)
			return
		}
		emitSecurityEvent(state, r, "security.recycle_purge", access.UserID, map[string]any{"bin_id": binID})
		writeJSON(w, http.StatusOK, map[string]any{"purged": true})
	}
}

// registerRecycleRoutes adds the recycle bin + dependencies endpoints.
func registerRecycleRoutes(api chi.Router, state *service.AppState) {
	api.Get("/dependencies/{kind}/{id}", apiElementDependencies(state))
	api.Get("/recyclebin", apiListRecycleBin(state))
	api.Post("/recyclebin/{id}/restore", apiWithCSRF(state, apiRestoreRecycleBinEntry(state)))
	api.Delete("/recyclebin/{id}", apiWithCSRF(state, apiPurgeRecycleBinEntry(state)))
}
