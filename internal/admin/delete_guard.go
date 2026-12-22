package admin

// Delete guard (editor-style): refuses deletion when other elements
// reference the element (hard dependencies); ?force=true bypasses the
// warning (the recycle bin keeps the element restorable).

import (
	"net/http"

	"github.com/TonkaGo/TonkaGoCore/internal/core"
	"github.com/TonkaGo/TonkaGoCore/internal/service"
)

func deleteWithDependencies(state *service.AppState, w http.ResponseWriter, r *http.Request, kind string, id int64, path string, access core.UserAccess, action func() error) {
	var err error
	var edges []core.DependencyEdge
	if state.Dependencies == nil || r.URL.Query().Get("force") == "true" {
		err = action()
	} else {
		// The guard discloses dependency edges in its 409 response:
		// only callers holding the delete right on the root may see
		// them (the services re-check inside the action regardless).
		elementType, parseErr := core.ParseElementType(kind)
		if parseErr != nil || !access.Allows(elementType, path, core.RightDelete) {
			writeAPIError(w, http.StatusForbidden, "forbidden", "Keine Berechtigung.", nil)
			return
		}
		err = state.Dependencies.WithTargetLock(r.Context(), kind, id, func() error {
			// The guard covers the whole subtree: references from
			// outside to any descendant block the deletion, while
			// references from inside the subtree die with it.
			edges, err = state.Dependencies.RequiredBySubtree(r.Context(), core.UserAccess{IsAdmin: true}, kind, id, path)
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
	// Decided before filtering: a deletion blocked only by references
	// the caller cannot see is still blocked, never reported as done.
	blocked := len(edges) > 0
	if !access.IsAdmin {
		filtered := make([]core.DependencyEdge, 0, len(edges))
		for _, edge := range edges {
			elementType, parseErr := core.ParseElementType(edge.TargetKind)
			if parseErr == nil && edge.TargetPath != "" && access.Allows(elementType, edge.TargetPath, core.RightView) {
				filtered = append(filtered, edge)
			}
		}
		edges = filtered
	}
	if blocked {
		message := "Das Element wird von anderen Elementen verwendet — force=true zum Erzwingen."
		if len(edges) == 1 && (edges[0].TargetKind != kind || edges[0].TargetID != id) {
			message = "Ein Element im zu löschenden Teilbaum wird von anderen Elementen verwendet — force=true zum Erzwingen."
		}
		writeJSON(w, http.StatusConflict, map[string]any{
			"error": map[string]any{
				"code":    "dependencies",
				"message": message,
			},
			"required_by": edges,
		})
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
