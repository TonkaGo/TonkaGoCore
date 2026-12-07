package admin

// Delete guard (editor-style): refuses deletion when other elements
// reference the element (hard dependencies); ?force=true bypasses the
// warning (the recycle bin keeps the element restorable).

import (
	"net/http"

	"github.com/tonkago/tonkago/internal/core"
	"github.com/tonkago/tonkago/internal/service"
)

// guardDependencies answers 409 with the required-by edges when the
// element is referenced and force was not given. Returns ok=false
// after writing the response.
func guardDependencies(state *service.AppState, w http.ResponseWriter, r *http.Request, kind string, id int64, path string) bool {
	if r.URL.Query().Get("force") == "true" || state.Dependencies == nil {
		return true
	}
	edges, err := state.Dependencies.RequiredBy(r.Context(), core.UserAccess{IsAdmin: true}, kind, id, path)
	if err != nil {
		respondError(w, r, err)
		return false
	}
	if len(edges) == 0 {
		return true
	}
	writeJSON(w, http.StatusConflict, map[string]any{
		"error": map[string]any{
			"code":    "dependencies",
			"message": "Das Element wird von anderen Elementen verwendet — force=true zum Erzwingen.",
		},
		"required_by": edges,
	})
	return false
}
