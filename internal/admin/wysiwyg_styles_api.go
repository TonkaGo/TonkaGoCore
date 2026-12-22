package admin

import (
	"net/http"

	"github.com/TonkaGo/TonkaGoCore/internal/service"
)

func apiWysiwygStyles(state *service.AppState) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if _, _, ok := apiUser(state, w, r); !ok {
			return
		}
		writeJSON(w, http.StatusOK, state.WysiwygStyles)
	}
}
