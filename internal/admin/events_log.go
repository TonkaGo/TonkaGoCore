package admin

// Event bus log for the studio: GET /admin/api/v1/event-log lists the
// outbox (newest first, filters name/kind/element/before), GET
// /admin/api/v1/event-log/subscribers the delivery state. Viewing needs
// events.view (or admin); security.* events and the subscriber state
// are admin only.

import (
	"context"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/TonkaGo/TonkaGoCore/internal/core"
	"github.com/TonkaGo/TonkaGoCore/internal/eventbus"
	"github.com/TonkaGo/TonkaGoCore/internal/service"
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
			Actor: strings.TrimSpace(query.Get("user")), BundleKey: strings.TrimSpace(query.Get("bundle")), SiteKey: strings.TrimSpace(query.Get("site")),
			Name: clipText(strings.TrimSpace(query.Get("name")), 120), Kind: clipText(query.Get("kind"), 20),
			ElementID: element, BeforeID: before, Limit: limit, Security: access.IsAdmin,
		}
		for key, target := range map[string]*time.Time{"from": &filter.Since, "until": &filter.Until} {
			if raw := query.Get(key); raw != "" {
				parsed, err := time.Parse(time.RFC3339, raw)
				if err != nil || parsed.IsZero() {
					respondError(w, r, core.ErrInvalid)
					return
				}
				*target = parsed
			}
		}
		if !filter.Until.IsZero() && !filter.Since.Before(filter.Until) {
			respondError(w, r, core.ErrInvalid)
			return
		}
		list, err := visibleLogPage(r.Context(), state.EventBus, access, filter)
		if err != nil {
			respondError(w, r, err)
			return
		}
		result := map[string]any{"events": list, "security": access.IsAdmin}
		if before == 0 && query.Get("include_bundles") == "1" {
			scoped := access.ForSitePermission(PermissionEventsView)
			keys, err := state.EventBus.BundleKeys(r.Context(), access.IsAdmin, func(e eventbus.Event) bool { return logEntryVisible(scoped, e) })
			if err != nil {
				respondError(w, r, err)
				return
			}
			result["bundles"] = keys
		}
		writeJSON(w, http.StatusOK, result)
	}
}

// Check the recorded paths rather than looking up each element again.
// A move is visible only when both paths are visible to the reader.
func logEntryVisible(access core.UserAccess, event eventbus.Event) bool {
	if access.IsAdmin {
		return true
	}
	if event.Security {
		return false
	}
	kind, err := core.ParseElementType(event.Kind)
	if err != nil {
		return access.AllowsSite(PermissionEventsView, 0)
	}
	if event.Path == "" || !access.Allows(kind, event.Path, core.RightView) {
		return false
	}
	if old, _ := event.Data["old_path"].(string); old != "" && !access.Allows(kind, old, core.RightView) {
		return false
	}
	if kind == core.ElementDocument {
		if id, ok := event.Data["site_id"].(float64); ok && !access.SiteMatches(int64(id)) {
			return false
		}
	}
	return true
}

// Keep the existing before-ID cursor usable even when a full batch is hidden.
func visibleLogPage(ctx context.Context, bus *eventbus.Bus, access core.UserAccess, filter eventbus.Filter) ([]eventbus.Event, error) {
	filter.Security = access.IsAdmin
	if access.IsAdmin {
		return bus.List(ctx, filter)
	}
	access = access.ForSitePermission(PermissionEventsView)
	limit := filter.Limit
	if limit < 1 || limit > 500 {
		limit = 100
	}
	filter.Limit = max(limit, 100)
	result := make([]eventbus.Event, 0, limit)
	for {
		batch, err := bus.List(ctx, filter)
		if err != nil {
			return nil, err
		}
		for _, event := range batch {
			if logEntryVisible(access, event) {
				result = append(result, event)
				if len(result) == limit {
					return result, nil
				}
			}
		}
		if len(batch) < filter.Limit {
			return result, nil
		}
		filter.BeforeID = batch[len(batch)-1].ID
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
