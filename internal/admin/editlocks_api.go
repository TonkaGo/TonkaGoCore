package admin

// Edit lock endpoints (editor-style): GET/POST/DELETE
// /elements/{kind}/{id}/editlock — the studio acquires on first edit,
// renews periodically and releases on unmount.

import (
	"net/http"

	"github.com/go-chi/chi/v5"

	"github.com/TonkaGo/TonkaGoCore/internal/service"
)

// apiGetEditLock reports the lock state (view right).
func apiGetEditLock(state *service.AppState) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		userID, access, ok := apiUser(state, w, r)
		if !ok {
			return
		}
		if state.EditLocks == nil {
			writeAPIError(w, r, http.StatusNotImplemented, "unavailable", "Edit lock is not enabled.", nil)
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
		view, err := state.EditLocks.Get(r.Context(), access, userID, kind, id)
		if err != nil {
			respondError(w, r, err)
			return
		}
		writeJSON(w, http.StatusOK, view)
	}
}

// apiAcquireEditLock takes or renews the lock (save right); a foreign
// lock answers 409 with the holder name in the message.
func apiAcquireEditLock(state *service.AppState) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		userID, access, ok := apiUser(state, w, r)
		if !ok {
			return
		}
		if state.EditLocks == nil {
			writeAPIError(w, r, http.StatusNotImplemented, "unavailable", "Edit lock is not enabled.", nil)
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
		lock, err := state.EditLocks.Acquire(r.Context(), access, userID, kind, id)
		if err != nil {
			respondError(w, r, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{
			"locked": true, "mine": true,
			"user_id": lock.UserID, "locked_at": lock.LockedAt,
		})
	}
}

// apiTakeoverEditLock releases a foreign lock and re-acquires it for
// the caller (save right; the UI confirms first).
func apiTakeoverEditLock(state *service.AppState) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		userID, access, ok := apiUser(state, w, r)
		if !ok {
			return
		}
		if state.EditLocks == nil {
			writeAPIError(w, r, http.StatusNotImplemented, "unavailable", "Edit lock is not enabled.", nil)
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
		lock, err := state.EditLocks.Takeover(r.Context(), access, userID, kind, id)
		if err != nil {
			respondError(w, r, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{
			"locked": true, "mine": true,
			"user_id": lock.UserID, "locked_at": lock.LockedAt,
		})
	}
}

// apiReleaseEditLock drops the caller's lock (idempotent).
func apiReleaseEditLock(state *service.AppState) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		userID, _, ok := apiUser(state, w, r)
		if !ok {
			return
		}
		if state.EditLocks == nil {
			writeAPIError(w, r, http.StatusNotImplemented, "unavailable", "Edit lock is not enabled.", nil)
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
		if err := state.EditLocks.Release(r.Context(), userID, kind, id); err != nil {
			respondError(w, r, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"ok": true})
	}
}

// registerEditLockRoutes adds the edit lock endpoints.
func registerEditLockRoutes(api chi.Router, state *service.AppState) {
	api.Get("/elements/{kind}/{id}/editlock", apiGetEditLock(state))
	api.Post("/elements/{kind}/{id}/editlock", apiWithCSRF(state, apiAcquireEditLock(state)))
	api.Post("/elements/{kind}/{id}/editlock/takeover", apiWithCSRF(state, apiTakeoverEditLock(state)))
	api.Delete("/elements/{kind}/{id}/editlock", apiWithCSRF(state, apiReleaseEditLock(state)))
}
