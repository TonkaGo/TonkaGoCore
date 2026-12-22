package web

import (
	"log/slog"
	"net/http"
	"time"

	"github.com/TonkaGo/TonkaGoCore/internal/service"
	controllersite "github.com/TonkaGo/TonkaGoCore/site"
)

// Form flows (form.Definition.Flow): the visitor's running flows
// (flow name → object id) travel in one signed, HttpOnly cookie. The
// object ids never appear in the page or a form field, so a visitor
// can only continue the flow they started themselves.

func (s *SiteRenderer) flowCookieName() string {
	if s.State.Config.CookieSecure {
		return "__Host-tonkago-flow"
	}
	return "tonkago-flow"
}

// readFlowIDs returns the verified flow entries of the request (nil
// without or with an invalid cookie).
func (s *SiteRenderer) readFlowIDs(r *http.Request) map[string]int64 {
	cookie, err := r.Cookie(s.flowCookieName())
	if err != nil || cookie.Value == "" {
		return nil
	}
	security, err := s.formSecurity()
	if err != nil {
		return nil
	}
	return security.VerifyFlows(cookie.Value, time.Now())
}

// loadFlows resolves the verified entries to their objects; entries
// whose object is gone are dropped.
func (s *SiteRenderer) loadFlows(r *http.Request, ids map[string]int64) map[string]controllersite.FlowObject {
	if len(ids) == 0 {
		return nil
	}
	flows := make(map[string]controllersite.FlowObject, len(ids))
	for name, id := range ids {
		object, err := service.LoadFlowObject(r.Context(), s.State.Objects, id)
		if err != nil {
			slog.WarnContext(r.Context(), "form flow object unreadable", "flow", name, "object", id, "error", err)
			continue
		}
		if object != nil {
			flows[name] = *object
		}
	}
	return flows
}

// writeFlows merges the controller's flow updates into the current
// entries and stores the cookie again (sliding lifetime), or clears
// it when no flow is left.
func (s *SiteRenderer) writeFlows(w http.ResponseWriter, current map[string]int64, updates map[string]int64) {
	if len(updates) == 0 {
		return
	}
	merged := make(map[string]int64, len(current)+len(updates))
	for name, id := range current {
		merged[name] = id
	}
	for name, id := range updates {
		if id > 0 {
			merged[name] = id
		} else {
			delete(merged, name)
		}
	}
	cookie := &http.Cookie{
		Name: s.flowCookieName(), Path: "/", HttpOnly: true,
		Secure: s.State.Config.CookieSecure, SameSite: http.SameSiteLaxMode,
	}
	if len(merged) == 0 {
		cookie.MaxAge = -1
		http.SetCookie(w, cookie)
		return
	}
	security, err := s.formSecurity()
	if err != nil {
		slog.Warn("form flow not stored", "error", err)
		return
	}
	value, err := security.SignFlows(merged, time.Now())
	if err != nil {
		slog.Warn("form flow not stored", "error", err)
		return
	}
	cookie.Value = value
	cookie.MaxAge = int(service.FlowLifetime().Seconds())
	http.SetCookie(w, cookie)
}
