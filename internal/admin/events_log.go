package admin

// Event bus log for the studio: GET /admin/api/v1/event-log lists the
// outbox (newest first, filters name/kind/element/before), GET
// /admin/api/v1/event-log/subscribers the delivery state. Viewing needs
// events.view (or admin); security.* events and the subscriber state
// are admin only.

import (
	"net/http"
	"strconv"
	"strings"

	"github.com/tonkago/tonkago/internal/core"
	"github.com/tonkago/tonkago/internal/eventbus"
	"github.com/tonkago/tonkago/internal/service"
)

// PermissionEventsView grants the event log (without security events).
const PermissionEventsView = service.PermissionEventsView

func emitSecurityEvent(state *service.AppState, r *http.Request, name string, userID int64, data map[string]any) {
	if state == nil || state.EventBus == nil {
		return
	}
	_ = state.EventBus.Emit(r.Context(), eventbus.Event{Name: name, UserID: userID, Data: data})
}

func clipText(value string, max int) string {
	if runes := []rune(value); len(runes) > max {
		return string(runes[:max])
	}
	return strings.ToValidUTF8(value, "")
}

func canViewEvents(access core.UserAccess) bool {
	return access.IsAdmin || access.HasPermission(PermissionEventsView)
}

func apiEventLog(state *service.AppState) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		_, access, ok := apiUser(state, w, r)
		if !ok {
			return
		}
		if !canViewEvents(access) {
			respondError(w, r, core.ErrForbidden)
			return
		}
		query := r.URL.Query()
		element, _ := strconv.ParseInt(query.Get("element"), 10, 64)
		before, _ := strconv.ParseInt(query.Get("before"), 10, 64)
		limit, _ := strconv.Atoi(query.Get("limit"))
		filter := eventbus.Filter{
			Name: clipText(strings.TrimSpace(query.Get("name")), 120), Kind: clipText(query.Get("kind"), 20),
			ElementID: element, BeforeID: before, Limit: limit, Security: access.IsAdmin,
		}
		list, err := state.EventBus.List(r.Context(), filter)
		if err != nil {
			respondError(w, r, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"events": list, "security": access.IsAdmin})
	}
}

func apiEventSubscribers(state *service.AppState) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		_, access, ok := apiUser(state, w, r)
		if !ok {
			return
		}
		if !access.IsAdmin {
			respondError(w, r, core.ErrForbidden)
			return
		}
		status, err := state.EventBus.Status(r.Context())
		if err != nil {
			respondError(w, r, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"subscribers": status})
	}
}
