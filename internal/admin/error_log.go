package admin

import (
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/TonkaGo/TonkaGoCore/internal/core"
	"github.com/TonkaGo/TonkaGoCore/internal/errorlog"
	"github.com/TonkaGo/TonkaGoCore/internal/service"
)

// apiErrorLog lists warnings and errors of the server. They concern the
// whole installation, so only administrators read them.
func apiErrorLog(state *service.AppState) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		_, access, ok := apiUser(state, w, r)
		if !ok {
			return
		}
		if !access.IsAdmin {
			respondError(w, r, core.ErrForbidden)
			return
		}
		query := r.URL.Query()
		limit, _ := strconv.Atoi(query.Get("limit"))
		beforeID, _ := strconv.ParseInt(query.Get("before_id"), 10, 64)
		filter := errorlog.Filter{
			Origin: query.Get("origin"), Level: query.Get("level"), Search: clipText(strings.TrimSpace(query.Get("search")), 120),
			BeforeID: beforeID, Limit: limit,
		}
		if filter.Origin != "" && filter.Origin != "system" && (!strings.HasPrefix(filter.Origin, "bundle:") || len(filter.Origin) <= 7 || len(filter.Origin) > 87) {
			respondError(w, r, core.ErrInvalid)
			return
		}
		if filter.Level != "" && filter.Level != "error" && filter.Level != "warning" {
			respondError(w, r, core.ErrInvalid)
			return
		}
		for key, target := range map[string]*time.Time{"from": &filter.Since, "until": &filter.Until, "before": &filter.BeforeTime} {
			raw := query.Get(key)
			if raw == "" {
				continue
			}
			parsed, err := time.Parse(time.RFC3339, raw)
			if err != nil || parsed.IsZero() {
				respondError(w, r, core.ErrInvalid)
				return
			}
			*target = parsed
		}
		if !filter.Until.IsZero() && !filter.Since.Before(filter.Until) {
			respondError(w, r, core.ErrInvalid)
			return
		}
		entries, err := state.ErrorLog.List(r.Context(), filter)
		if err != nil {
			respondError(w, r, err)
			return
		}
		result := map[string]any{"errors": entries}
		if filter.BeforeTime.IsZero() {
			keys, e := state.ErrorLog.Bundles(r.Context())
			if e != nil {
				respondError(w, r, e)
				return
			}
			result["bundles"] = keys
		}
		writeJSON(w, http.StatusOK, result)
	}
}
