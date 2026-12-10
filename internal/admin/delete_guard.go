package admin

// Delete guard (editor-style): refuses deletion when other elements
// reference the element (hard dependencies); ?force=true bypasses the
// warning (the recycle bin keeps the element restorable).

import (
	"net/http"

	"github.com/tonkago/tonkago/internal/core"
	"github.com/tonkago/tonkago/internal/service"
)

func deleteWithDependencies(state *service.AppState, w http.ResponseWriter, r *http.Request, kind string, id int64, path string, action func() error) {
	var err error
	var edges []core.DependencyEdge
	if state.Dependencies == nil || r.URL.Query().Get("force") == "true" {
		err = action()
	} else {
		err = state.Dependencies.WithTargetLock(r.Context(), kind, id, func() error {
			edges, err = state.Dependencies.RequiredBy(r.Context(), core.UserAccess{IsAdmin: true}, kind, id, path)
			if err != nil {
				return err
			}
			if len(edges) > 0 {
				return nil
			}
			return action()
		})
	}
	if err != nil {
		respondError(w, r, err)
		return
	}
	if len(edges) > 0 {
		writeJSON(w, http.StatusConflict, map[string]any{
			"error": map[string]any{
				"code":    "dependencies",
				"message": "Das Element wird von anderen Elementen verwendet — force=true zum Erzwingen.",
			},
			"required_by": edges,
		})
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
