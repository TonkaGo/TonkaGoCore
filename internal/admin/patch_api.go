package admin

// PATCH /objects/{id} (ReferenceCMS patcher model): partial updates of
// single fields — the body carries {field: value, ...}, the service
// merges into the working state and writes a version.

import (
	"net/http"
	"strconv"

	"github.com/tonkago/tonkago/internal/service"
)

// apiPatchObject applies field patches to an object.
func apiPatchObject(state *service.AppState) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		userID, access, ok := apiUser(state, w, r)
		if !ok {
			return
		}
		id, ok := apiID(w, r)
		if !ok {
			return
		}
		var patches map[string]any
		if err := decodeJSON(r, &patches); err != nil {
			writeAPIError(w, http.StatusBadRequest, "bad_request", "Ungültige Patch-Daten.", nil)
			return
		}
		baseVersion := 0
		if raw := r.URL.Query().Get("base_version"); raw != "" {
			if parsed, err := strconv.Atoi(raw); err == nil {
				baseVersion = parsed
			}
		}
		result, err := state.Objects.Patch(r.Context(), access, userID, id, patches, baseVersion)
		if err != nil {
			respondError(w, r, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{
			"version":           result.Version,
			"skipped_duplicate": result.SkippedDuplicate,
		})
	}
}
