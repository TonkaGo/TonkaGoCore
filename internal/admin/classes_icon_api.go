package admin

// PUT /classes/{id}/icon: set (or clear) the display icon of a
// class (material symbol name), used by the class editor's icon
// picker and shown in lists, trees and tabs.

import (
	"net/http"

	"github.com/TonkaGo/TonkaGoCore/internal/service"
)

func apiSetClassIcon(state *service.AppState) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		_, access, ok := apiUser(state, w, r)
		if !ok {
			return
		}
		if state.Classes == nil {
			writeAPIError(w, r, http.StatusServiceUnavailable, "unavailable", "Not available.", nil)
			return
		}
		id, ok := apiID(w, r)
		if !ok {
			return
		}
		var request struct {
			Icon *string `json:"icon"`
		}
		if err := decodeJSON(r, &request); err != nil || request.Icon == nil {
			writeAPIError(w, r, http.StatusBadRequest, "bad_request", "Invalid JSON.", nil)
			return
		}
		class, err := state.Classes.SetIcon(r.Context(), access, id, *request.Icon)
		if err != nil {
			respondError(w, r, err)
			return
		}
		classResponse(w, r, state, class, http.StatusOK)
	}
}
