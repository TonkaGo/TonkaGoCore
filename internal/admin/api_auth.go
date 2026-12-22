package admin

import (
	"errors"
	"mime"
	"net/http"
	"strings"

	"github.com/TonkaGo/TonkaGoCore/internal/core"
	"github.com/TonkaGo/TonkaGoCore/internal/service"
)

// --- auth ---

// grantedPermissions lists the caller's global permissions in
// catalog order (admins hold every catalog entry).
func grantedPermissions(access core.UserAccess) []string {
	granted := []string{}
	for _, entry := range service.RolePermissionCatalog() {
		if access.HasPermission(entry.Key) {
			granted = append(granted, entry.Key)
		}
	}
	return granted
}

// userJSON serializes the safe user fields (snake_case per API
// conventions); the password hash never leaves the backend.
func userJSON(user core.User) map[string]any {
	pinned := user.RailPinned
	if pinned == nil {
		pinned = []string{}
	}
	return map[string]any{
		"id":                      user.ID,
		"username":                user.Username,
		"email":                   user.Email,
		"display_name":            user.DisplayName,
		"language":                user.Language,
		"is_admin":                user.IsAdmin,
		"active":                  user.Active,
		"perspective":             user.Perspective,
		"rail_pinned":             pinned,
		"open_tabs":               user.OpenTabs,
		"active_tab":              user.ActiveTab,
		"persist_tabs":            user.PersistTabs,
		"avatar":                  user.AvatarHash,
		"twofa_email_enabled":     user.TwoFAEmailEnabled,
		"password_login_disabled": user.PasswordLoginDisabled,
	}
}

// apiSetUserPerspective stores the user's default studio area
// (self-service; admins for anyone).
func apiSetUserPerspective(state *service.AppState) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		_, access, ok := apiUser(state, w, r)
		if !ok {
			return
		}
		id, ok := apiID(w, r)
		if !ok {
			return
		}
		var request struct {
			Perspective string `json:"perspective"`
		}
		if err := decodeJSON(r, &request); err != nil {
			writeAPIError(w, r, http.StatusBadRequest, "bad_request", "Invalid JSON.", nil)
			return
		}
		if err := state.Users.SetPerspective(r.Context(), access, id, request.Perspective); err != nil {
			respondError(w, r, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"perspective": request.Perspective})
	}
}

func apiLogin(state *service.AppState) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		r.Body = http.MaxBytesReader(w, r.Body, 64<<10)
		// Only JSON: a cross-site form cannot send application/json
		// without a CORS preflight, so no foreign page can log the
		// browser into an attacker's account (login CSRF).
		if mediaType, _, err := mime.ParseMediaType(r.Header.Get("Content-Type")); err != nil || mediaType != "application/json" {
			writeAPIError(w, r, http.StatusUnsupportedMediaType, "bad_request", "JSON expected.", nil)
			return
		}
		var request struct {
			Username string `json:"username"`
			Password string `json:"password"`
		}
		if err := decodeJSON(r, &request); err != nil {
			writeAPIError(w, r, http.StatusBadRequest, "bad_request", "Invalid JSON.", nil)
			return
		}
		clientIP := ""
		if addr, ipErr := service.FormClientIP(r.RemoteAddr, r.Header.Values("X-Forwarded-For"), state.Config.TrustedProxies); ipErr == nil {
			clientIP = service.RateLimitAddress(addr)
		}
		user, err := state.Auth.LoginWithSource(r.Context(), clientIP, request.Username, request.Password)
		if err != nil {
			if errors.Is(err, service.ErrInvalidCredentials) || errors.Is(err, service.ErrInactiveUser) || errors.As(err, new(*service.RateLockedError)) {
				emitSecurityEvent(state, r, "security.login_failed", 0, map[string]any{
					"username": clipText(request.Username, 100), "ip": clientIP,
					"locked": errors.As(err, new(*service.RateLockedError)),
				})
			}
			respondError(w, r, err)
			return
		}
		// Second factor when configured: park the pending login and
		// let the studio continue with email code and/or passkey.
		// Without security wiring (tests) the login completes directly.
		if state.Security != nil {
			methods, methodsErr := state.Security.SecondFactorMethods(r.Context(), user)
			if methodsErr != nil {
				respondError(w, r, methodsErr)
				return
			}
			if len(methods) > 0 {
				pendingLogin(state, w, r, user, methods)
				return
			}
		}
		completeLogin(state, w, r, user)
	}
}

func apiLogout(state *service.AppState) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if err := state.Sessions.Destroy(r.Context()); err != nil {
			respondError(w, r, err)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}
}

func apiMe(state *service.AppState) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		userID, access, ok := apiUser(state, w, r)
		if !ok {
			return
		}
		user, err := state.Auth.FindUser(r.Context(), userID)
		if err != nil {
			respondError(w, r, err)
			return
		}
		if user == nil {
			writeAPIError(w, r, http.StatusUnauthorized, "unauthorized", "Not signed in.", nil)
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{
			"user":        userJSON(*user),
			"permissions": grantedPermissions(access),
			"csrf_token":  state.Sessions.GetString(r.Context(), sessionCSRF),
		})
	}
}

func apiUpdateOwnProfile(state *service.AppState) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		userID, _, ok := apiUser(state, w, r)
		if !ok {
			return
		}
		var request struct {
			Email       string `json:"email"`
			DisplayName string `json:"display_name"`
			Language    string `json:"language"`
		}
		if err := decodeJSON(r, &request); err != nil {
			writeAPIError(w, r, http.StatusBadRequest, "bad_request", "Invalid JSON.", nil)
			return
		}
		// Changing the e-mail address (the 2FA/reset destination)
		// needs recent step-up authentication; name/language
		// changes do not. When the current address cannot be
		// loaded, fail safe and require it as well.
		current, currentErr := state.Auth.FindUser(r.Context(), userID)
		if (currentErr != nil || current == nil || !strings.EqualFold(strings.TrimSpace(request.Email), current.Email)) && !requireRecentAuth(state, w, r) {
			return
		}
		user, err := state.Users.UpdateOwnProfile(r.Context(), userID, request.Email, request.DisplayName, request.Language)
		if err != nil {
			respondError(w, r, err)
			return
		}
		if current == nil || current.Email != user.Email {
			emitSecurityEvent(state, r, "security.email_change", userID, nil)
		}
		writeJSON(w, http.StatusOK, userJSON(user))
	}
}

// apiSetRailPinned stores the caller's pinned studio rail keys
// (admin functions and plugin/module entries, in display order).
func apiSetRailPinned(state *service.AppState) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		userID, access, ok := apiUser(state, w, r)
		if !ok {
			return
		}
		var request struct {
			Pinned []string `json:"pinned"`
		}
		if err := decodeJSON(r, &request); err != nil {
			writeAPIError(w, r, http.StatusBadRequest, "bad_request", "Invalid JSON.", nil)
			return
		}
		if err := state.Users.SetRailPinned(r.Context(), access, userID, request.Pinned); err != nil {
			respondError(w, r, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"pinned": request.Pinned})
	}
}

// apiSetOpenTabs stores the caller's persisted studio tabs (the
// workspace debounces writes; persist=false clears the stored list).
func apiSetOpenTabs(state *service.AppState) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		userID, access, ok := apiUser(state, w, r)
		if !ok {
			return
		}
		var request struct {
			Tabs        []core.StoredTab `json:"tabs"`
			Active      string           `json:"active"`
			PersistTabs *bool            `json:"persist_tabs"`
		}
		if err := decodeJSON(r, &request); err != nil {
			writeAPIError(w, r, http.StatusBadRequest, "bad_request", "Invalid JSON.", nil)
			return
		}
		persist := request.PersistTabs == nil || *request.PersistTabs
		if err := state.Users.SetOpenTabs(r.Context(), access, userID, request.Tabs, request.Active, persist); err != nil {
			respondError(w, r, err)
			return
		}
		tabs := request.Tabs
		if tabs == nil {
			tabs = []core.StoredTab{}
		}
		writeJSON(w, http.StatusOK, map[string]any{"open_tabs": tabs, "active_tab": request.Active, "persist_tabs": persist})
	}
}

func apiChangeOwnPassword(state *service.AppState) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		userID, _, ok := apiUser(state, w, r)
		if !ok {
			return
		}
		var request struct {
			CurrentPassword string `json:"current_password"`
			NewPassword     string `json:"new_password"`
		}
		if err := decodeJSON(r, &request); err != nil {
			writeAPIError(w, r, http.StatusBadRequest, "bad_request", "Invalid JSON.", nil)
			return
		}
		if err := state.Auth.ChangeOwnPassword(r.Context(), userID, request.CurrentPassword, request.NewPassword); err != nil {
			if errors.Is(err, service.ErrInvalidCredentials) || errors.As(err, new(*service.RateLockedError)) {
				emitSecurityEvent(state, r, "security.password_change_failed", userID, nil)
				writeAPIError(w, r, http.StatusBadRequest, "invalid_credentials", "Invalid credentials.", nil)
				return
			}
			respondError(w, r, err)
			return
		}
		emitSecurityEvent(state, r, "security.password_change", userID, nil)
		if err := state.Sessions.RenewToken(r.Context()); err != nil {
			internalError(w, r, err)
			return
		}
		token, err := randomToken()
		if err != nil {
			internalError(w, r, err)
			return
		}
		newHash, hashErr := state.Auth.PasswordHashOf(r.Context(), userID)
		if hashErr != nil {
			internalError(w, r, hashErr)
			return
		}
		state.Sessions.Put(r.Context(), sessionPasswordStamp, newHash)
		state.Sessions.Put(r.Context(), sessionCSRF, token)
		writeJSON(w, http.StatusOK, map[string]any{"csrf_token": token})
	}
}
