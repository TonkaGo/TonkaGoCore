package admin

import (
	"bytes"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/TonkaGo/TonkaGoCore/internal/core"
	"github.com/TonkaGo/TonkaGoCore/internal/messages"
	"github.com/TonkaGo/TonkaGoCore/internal/service"
)

// Session keys for the security flows (the login session itself uses
// sessionUserID/sessionCSRF/sessionPasswordStamp from api.go).
const (
	sessionPendingUserID = "pending_user_id"
	sessionPendingStamp  = "pending_stamp" // password hash verified with the first factor
	sessionPasskeyReg    = "passkey_registration"
	sessionPasskeyLogin  = "passkey_login"
	sessionAuthTime      = "auth_time" // unix seconds of the completed login
)

// recentAuthWindow bounds how long a completed login counts as
// step-up authentication for sensitive self-service changes
// (email change, disabling email 2FA, passkey enrol/delete): a
// hijacked long-lived session must not be able to perform them
// hours later without a fresh login.
const recentAuthWindow = 10 * time.Minute

// requireRecentAuth answers false (after writing a 403
// reauth_required) when the session's completed login is older
// than recentAuthWindow or unknown (sessions issued before this
// stamp existed likewise require one fresh login).
func requireRecentAuth(state *service.AppState, w http.ResponseWriter, r *http.Request) bool {
	authTime := state.Sessions.GetInt64(r.Context(), sessionAuthTime)
	if authTime <= 0 || time.Since(time.Unix(authTime, 0)) > recentAuthWindow {
		writeAPIError(w, r, http.StatusForbidden, "reauth_required", "Please sign in again to confirm this change.", nil)
		return false
	}
	return true
}

// registerSecurityRoutes wires the authentication hardening endpoints:
// login options, second-factor verification, passkey management and
// the OIDC flow. Everything except the login options and the OIDC
// start/callback requires either a pending factor or a full session.
func registerSecurityRoutes(api chi.Router, state *service.AppState) {
	api.Get("/auth/login-options", apiLoginOptions(state))
	api.Get("/auth/login-translations", apiLoginTranslations(state))
	api.Post("/auth/verify-email-code", apiVerifyEmailCode(state))
	api.Post("/auth/passkey/login/begin", apiPasskeyLoginBegin(state))
	api.Post("/auth/passkey/login/finish", apiPasskeyLoginFinish(state))
	api.Get("/auth/oidc/login", apiOIDCLogin(state))
	api.Get("/auth/oidc/callback", apiOIDCCallback(state))
	api.Post("/auth/me/passkeys/register/begin", apiWithCSRF(state, apiPasskeyRegisterBegin(state)))
	api.Post("/auth/me/passkeys/register/finish", apiWithCSRF(state, apiPasskeyRegisterFinish(state)))
	api.Get("/auth/me/passkeys", apiMePasskeys(state))
	api.Delete("/auth/me/passkeys/{id}", apiWithCSRF(state, apiDeletePasskey(state)))
	api.Post("/auth/me/twofa-email", apiWithCSRF(state, apiSetEmailTwoFA(state)))
	api.Post("/auth/me/reauth", apiWithCSRF(state, apiReauth(state)))
}

// apiReauth is the step-up confirmation behind reauth_required: the
// signed-in user re-enters the password and the session's auth time
// is renewed, so security changes (disable the email code, change the
// email, manage passkeys) work again for recentAuthWindow.
func apiReauth(state *service.AppState) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		userID, _, ok := apiUser(state, w, r)
		if !ok {
			return
		}
		var request struct {
			Password string `json:"password"`
		}
		if err := decodeJSON(r, &request); err != nil {
			writeAPIError(w, r, http.StatusBadRequest, "bad_request", "Invalid JSON.", nil)
			return
		}
		if err := state.Auth.ConfirmOwnPassword(r.Context(), userID, request.Password); err != nil {
			if errors.Is(err, service.ErrInvalidCredentials) || errors.As(err, new(*service.RateLockedError)) {
				writeAPIError(w, r, http.StatusBadRequest, "invalid_credentials", "Invalid credentials.", nil)
				return
			}
			respondError(w, r, err)
			return
		}
		state.Sessions.Put(r.Context(), sessionAuthTime, time.Now().Unix())
		w.WriteHeader(http.StatusNoContent)
	}
}

// completeLogin issues the session for a fully verified user (shared
// by password + 2FA, passkey and OIDC paths) and answers with the
// login payload.
func completeLogin(state *service.AppState, w http.ResponseWriter, r *http.Request, user core.User) {
	token, ok := issueSession(state, w, r, user)
	if !ok {
		return
	}
	emitSecurityEvent(state, r, "security.login", user.ID, map[string]any{"username": user.Username})
	access, accessErr := state.Auth.Access(r.Context(), user.ID)
	if accessErr != nil {
		respondError(w, r, accessErr)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"user":        userJSON(user),
		"permissions": grantedPermissions(access),
		"csrf_token":  token,
	})
}

// issueSession renews the token (session-fixation guard), stamps the
// password hash and a fresh CSRF token, and clears pending state.
func issueSession(state *service.AppState, w http.ResponseWriter, r *http.Request, user core.User) (string, bool) {
	if err := state.Sessions.RenewToken(r.Context()); err != nil {
		internalError(w, r, err)
		return "", false
	}
	token, err := randomToken()
	if err != nil {
		internalError(w, r, err)
		return "", false
	}
	state.Sessions.Put(r.Context(), sessionUserID, user.ID)
	state.Sessions.Put(r.Context(), sessionAuthTime, time.Now().Unix())
	state.Sessions.Put(r.Context(), sessionPasswordStamp, user.PasswordHash)
	state.Sessions.Put(r.Context(), sessionCSRF, token)
	state.Sessions.Remove(r.Context(), sessionPendingUserID)
	state.Sessions.Remove(r.Context(), sessionPendingStamp)
	state.Sessions.Remove(r.Context(), sessionPasskeyLogin)
	return token, true
}

// pendingLogin parks a verified first factor until the second factor
// succeeds. The pending user id lives only in the (not yet
// authenticated) session; apiUser refuses it because sessionUserID
// stays empty, so no protected route is reachable mid-login.
func pendingLogin(state *service.AppState, w http.ResponseWriter, r *http.Request, user core.User, methods []string) {
	if err := state.Sessions.RenewToken(r.Context()); err != nil {
		internalError(w, r, err)
		return
	}
	state.Sessions.Put(r.Context(), sessionPendingUserID, user.ID)
	// The verified password state: a password change (or reset) while
	// the second factor is pending invalidates the parked first factor.
	state.Sessions.Put(r.Context(), sessionPendingStamp, user.PasswordHash)
	if len(methods) == 1 && methods[0] == core.ChallengeEmailOTP && state.Mails != nil && state.Mails.Enabled() {
		code, err := state.Security.BeginEmailOTP(r.Context(), user.ID)
		if errors.Is(err, service.ErrEmailOTPThrottled) {
			// A code was mailed moments ago; do not mail another. The
			// pending state is set, so the user can enter that code.
			writeJSON(w, http.StatusOK, map[string]any{
				"status":     "two_factor_required",
				"methods":    methods,
				"email_hint": maskEmail(user.Email),
			})
			return
		}
		if err != nil {
			internalError(w, r, err)
			return
		}
		mailErr := state.Mails.SendPlain(r.Context(), user.Email,
			messages.Localize(user.Language, "Your TonkaGo sign-in code"),
			fmt.Sprintf(messages.Localize(user.Language, "Your two-step sign-in code (valid for 10 minutes):\n\n%s\n\nIf you did not request this sign-in, ignore this email."), code))
		if mailErr != nil {
			// The challenge exists and stays valid; the user can
			// request a fresh code from the login view.
			slog.Warn("email code send failed", "err", mailErr)
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"status":     "two_factor_required",
		"methods":    methods,
		"email_hint": maskEmail(user.Email),
	})
}

func maskEmail(email string) string {
	local, domain, found := strings.Cut(email, "@")
	if !found || local == "" {
		return ""
	}
	if len(local) <= 2 {
		return local[:1] + "***@" + domain
	}
	return local[:2] + "***@" + domain
}

// apiLoginOptions tells the login view which methods exist (OIDC
// button, passkey button, password enabled) without leaking whether
// an account exists — the payload is configuration, not account data.
func apiLoginOptions(state *service.AppState) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, map[string]any{
			"oidc_enabled":         state.OIDC != nil,
			"oidc_provider":        oidcProviderLabel(state),
			"password_enabled":     !state.Config.PasswordLoginDisabled,
			"passkeys_enabled":     state.Passkeys != nil && state.Passkeys.Enabled(),
			"passkey_passwordless": true,
			"studio_styles":        state.StudioStyles(r.Context()),
			// The shipped password policy, mirrored so the studio
			// strength meter always matches the server rules.
			"password_policy": map[string]any{
				"min_length":     service.DefaultPasswordPolicy.MinLength,
				"require_symbol": service.DefaultPasswordPolicy.RequireSymbol,
				"min_strength":   service.MinAcceptableStrength,
				"max_score":      4,
			},
		})
	}
}

func oidcProviderLabel(state *service.AppState) string {
	if state.OIDC == nil {
		return ""
	}
	return state.OIDC.ProviderKey()
}

func apiVerifyEmailCode(state *service.AppState) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		r.Body = http.MaxBytesReader(w, r.Body, 64<<10)
		var request struct {
			Code string `json:"code"`
		}
		if err := decodeJSON(r, &request); err != nil {
			writeAPIError(w, r, http.StatusBadRequest, "bad_request", "Invalid JSON.", nil)
			return
		}
		userID := state.Sessions.GetInt64(r.Context(), sessionPendingUserID)
		if userID <= 0 {
			writeAPIError(w, r, http.StatusUnauthorized, "unauthorized", "No pending sign-in.", nil)
			return
		}
		if err := state.Security.VerifyEmailOTP(r.Context(), userID, request.Code); err != nil {
			respondError(w, r, err)
			return
		}
		user, err := state.Auth.FindUser(r.Context(), userID)
		if err != nil {
			respondError(w, r, err)
			return
		}
		if user == nil || !user.Active || state.Sessions.GetString(r.Context(), sessionPendingStamp) != user.PasswordHash {
			writeAPIError(w, r, http.StatusUnauthorized, "unauthorized", "Not signed in.", nil)
			return
		}
		// Either-factor policy: with both factors configured, one
		// verified second factor completes the login.
		completeLogin(state, w, r, *user)
	}
}

// --- passkeys ---

func apiPasskeyLoginBegin(state *service.AppState) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		r.Body = http.MaxBytesReader(w, r.Body, 64<<10)
		var request struct {
			Username string `json:"username"`
		}
		// Body optional (username-less flow): ignore decode errors.
		_ = decodeJSON(r, &request)
		// The username (and any pending first factor) deliberately
		// do not scope the ceremony: BeginLogin always starts the
		// same discoverable ceremony, so unknown users, users
		// without passkeys and users with passkeys are
		// indistinguishable from the response. Finish binds a
		// pending first factor to its account (checked there).
		_ = request.Username
		if state.Passkeys == nil || !state.Passkeys.Enabled() {
			writeAPIError(w, r, http.StatusBadRequest, "passkeys_disabled", "Passkeys are not configured.", nil)
			return
		}
		options, sessionData, err := state.Passkeys.BeginLogin(r.Context(), 0)
		if err != nil {
			respondError(w, r, err)
			return
		}
		encoded, err := service.SerializeSessionData(sessionData)
		if err != nil {
			internalError(w, r, err)
			return
		}
		if err := state.Sessions.RenewToken(r.Context()); err != nil {
			internalError(w, r, err)
			return
		}
		state.Sessions.Put(r.Context(), sessionPasskeyLogin, encoded)
		writeJSON(w, http.StatusOK, map[string]any{"options": jsonRaw(options)})
	}
}

// unwrapCredentialBody reads the (already MaxBytes-bounded) request
// body, extracts the studio's {"credential": {...}} envelope (and
// the registration label "name") when present, and resets r.Body to
// the bare credential JSON the WebAuthn library parses. Reading the
// name via a JSON decoder first — as this handler used to — drained
// the body so registration could never succeed; wrapping also
// failed because the library expects the credential at top level.
// Bare credential bodies pass through unchanged.
func unwrapCredentialBody(r *http.Request) (name string, ok bool) {
	raw, err := io.ReadAll(r.Body)
	if err != nil {
		return "", false
	}
	body := raw
	var envelope struct {
		Name       string          `json:"name"`
		Credential json.RawMessage `json:"credential"`
	}
	if json.Unmarshal(raw, &envelope) == nil && len(envelope.Credential) > 0 && string(envelope.Credential) != "null" {
		body = envelope.Credential
		name = envelope.Name
	}
	r.Body = io.NopCloser(bytes.NewReader(body))
	r.ContentLength = int64(len(body))
	return name, true
}

func apiPasskeyLoginFinish(state *service.AppState) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		r.Body = http.MaxBytesReader(w, r.Body, 64<<10)
		if state.Passkeys == nil || !state.Passkeys.Enabled() {
			writeAPIError(w, r, http.StatusBadRequest, "passkeys_disabled", "Passkeys are not configured.", nil)
			return
		}
		encoded := state.Sessions.GetString(r.Context(), sessionPasskeyLogin)
		if encoded == "" {
			writeAPIError(w, r, http.StatusBadRequest, "bad_request", "No pending passkey sign-in.", nil)
			return
		}
		sessionData, err := service.DeserializeSessionData(encoded)
		if err != nil {
			internalError(w, r, err)
			return
		}
		if _, ok := unwrapCredentialBody(r); !ok {
			writeAPIError(w, r, http.StatusBadRequest, "bad_request", "Invalid JSON.", nil)
			return
		}
		user, _, err := state.Passkeys.FinishLogin(r.Context(), sessionData, r)
		if err != nil {
			respondError(w, r, err)
			return
		}
		// Discoverable ceremonies resolve the account from the
		// assertion; a pending first factor stays bound to its
		// account — a different account's passkey must not
		// complete another account's pending login.
		if pending := state.Sessions.GetInt64(r.Context(), sessionPendingUserID); pending > 0 && pending != user.ID {
			writeAPIError(w, r, http.StatusUnauthorized, "unauthorized", "Passkey sign-in failed.", nil)
			return
		}
		state.Sessions.Remove(r.Context(), sessionPasskeyLogin)
		// Passwordless + 2FA: a passkey IS the strong factor; when the
		// account also enabled the email code, the passkey completes
		// the login on its own (either-factor policy).
		completeLogin(state, w, r, user)
	}
}

func apiPasskeyRegisterBegin(state *service.AppState) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		userID, _, ok := apiUser(state, w, r)
		if !ok {
			return
		}
		if !requireRecentAuth(state, w, r) {
			return
		}
		if state.Passkeys == nil || !state.Passkeys.Enabled() {
			writeAPIError(w, r, http.StatusBadRequest, "passkeys_disabled", "Passkeys are not configured.", nil)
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
		options, sessionData, err := state.Passkeys.BeginRegistration(r.Context(), *user)
		if err != nil {
			respondError(w, r, err)
			return
		}
		encoded, err := service.SerializeSessionData(sessionData)
		if err != nil {
			internalError(w, r, err)
			return
		}
		state.Sessions.Put(r.Context(), sessionPasskeyReg, encoded)
		writeJSON(w, http.StatusOK, map[string]any{"options": jsonRaw(options)})
	}
}

func apiPasskeyRegisterFinish(state *service.AppState) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		userID, _, ok := apiUser(state, w, r)
		if !ok {
			return
		}
		if state.Passkeys == nil || !state.Passkeys.Enabled() {
			writeAPIError(w, r, http.StatusBadRequest, "passkeys_disabled", "Passkeys are not configured.", nil)
			return
		}
		name, ok := unwrapCredentialBody(r)
		if !ok {
			writeAPIError(w, r, http.StatusBadRequest, "bad_request", "Invalid JSON.", nil)
			return
		}
		encoded := state.Sessions.GetString(r.Context(), sessionPasskeyReg)
		if encoded == "" {
			writeAPIError(w, r, http.StatusBadRequest, "bad_request", "No pending registration.", nil)
			return
		}
		sessionData, err := service.DeserializeSessionData(encoded)
		if err != nil {
			internalError(w, r, err)
			return
		}
		stored, err := state.Passkeys.FinishRegistration(r.Context(), userID, sessionData, r, strings.TrimSpace(name))
		if err != nil {
			respondError(w, r, err)
			return
		}
		state.Sessions.Remove(r.Context(), sessionPasskeyReg)
		emitSecurityEvent(state, r, "security.passkey_add", userID, map[string]any{"name": clipText(stored.Name, 100)})
		writeJSON(w, http.StatusOK, map[string]any{"passkey": passkeyJSON(stored)})
	}
}

func apiMePasskeys(state *service.AppState) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		userID, _, ok := apiUser(state, w, r)
		if !ok {
			return
		}
		keys, err := state.Security.ListPasskeys(r.Context(), userID)
		if err != nil {
			respondError(w, r, err)
			return
		}
		payload := make([]map[string]any, 0, len(keys))
		for _, key := range keys {
			payload = append(payload, passkeyJSON(key))
		}
		user, _ := state.Auth.FindUser(r.Context(), userID)
		twofa := false
		if user != nil {
			twofa = user.TwoFAEmailEnabled
		}
		writeJSON(w, http.StatusOK, map[string]any{
			"passkeys":        payload,
			"twofa_email":     twofa,
			"passkey_enabled": state.Passkeys != nil && state.Passkeys.Enabled(),
		})
	}
}

func apiDeletePasskey(state *service.AppState) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		userID, _, ok := apiUser(state, w, r)
		if !ok {
			return
		}
		if !requireRecentAuth(state, w, r) {
			return
		}
		encoded := chi.URLParam(r, "id")
		id, err := service.DecodePasskeyID(encoded)
		if err != nil {
			respondError(w, r, err)
			return
		}
		if err := state.Security.DeletePasskey(r.Context(), userID, id); err != nil {
			respondError(w, r, err)
			return
		}
		emitSecurityEvent(state, r, "security.passkey_delete", userID, nil)
		w.WriteHeader(http.StatusNoContent)
	}
}

func apiSetEmailTwoFA(state *service.AppState) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		userID, _, ok := apiUser(state, w, r)
		if !ok {
			return
		}
		var request struct {
			Enabled bool `json:"enabled"`
		}
		if err := decodeJSON(r, &request); err != nil {
			writeAPIError(w, r, http.StatusBadRequest, "bad_request", "Invalid JSON.", nil)
			return
		}
		// Disabling the second factor needs recent step-up auth;
		// enabling it does not.
		if !request.Enabled && !requireRecentAuth(state, w, r) {
			return
		}
		if err := state.Security.SetEmailTwoFA(r.Context(), userID, request.Enabled); err != nil {
			respondError(w, r, err)
			return
		}
		emitSecurityEvent(state, r, "security.twofa_email", userID, map[string]any{"enabled": request.Enabled})
		w.WriteHeader(http.StatusNoContent)
	}
}

func passkeyJSON(key core.Passkey) map[string]any {
	entry := map[string]any{
		"id":         service.EncodePasskeyID(key.ID),
		"name":       key.Name,
		"transports": key.Transports,
		"created_at": key.CreatedAt,
	}
	if key.LastUsedAt != nil {
		entry["last_used_at"] = *key.LastUsedAt
	}
	return entry
}

// --- OIDC ---

const oidcStateTTL = 10 * time.Minute

// oidcStateCookie names the state cookie and its path. Over HTTPS the
// __Host- prefix makes the browser refuse a cookie set by a sibling
// subdomain, so nobody can plant their own login round trip; plain
// HTTP (local installations) cannot use the prefix.
func oidcStateCookie(state *service.AppState) (name, path string) {
	if state.Config.CookieSecure {
		return "__Host-tonkago_oidc_state", "/"
	}
	return "tonkago_oidc_state", "/admin/api/v1/auth/oidc"
}

// oidcStateSignature integrity-protects the state payload so a
// party that can merely set cookies (e.g. a sibling subdomain)
// cannot forge state/verifier/nonce/expiry values.
func oidcStateSignature(secret, payload string) string {
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte(payload))
	return base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
}

func apiOIDCLogin(state *service.AppState) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if state.OIDC == nil || !state.OIDC.Enabled() {
			writeAPIError(w, r, http.StatusBadRequest, "oidc_disabled", "SSO is not configured.", nil)
			return
		}
		rawState := make([]byte, 32)
		if _, err := rand.Read(rawState); err != nil {
			internalError(w, r, err)
			return
		}
		stateValue := hex.EncodeToString(rawState)
		nonceRaw := make([]byte, 32)
		if _, err := rand.Read(nonceRaw); err != nil {
			internalError(w, r, err)
			return
		}
		nonce := hex.EncodeToString(nonceRaw)
		authURL, verifier, err := state.OIDC.AuthCodeURL(stateValue, nonce)
		if err != nil {
			internalError(w, r, err)
			return
		}
		// State + verifier + nonce travel in one short-lived,
		// HttpOnly, SameSite=Lax cookie (Lax survives the top-level
		// cross-site GET back from the provider).
		payload := stateValue + "." + verifier + "." + nonce + "." + fmt.Sprint(time.Now().Add(oidcStateTTL).Unix())
		signedPayload := payload + "." + oidcStateSignature(state.Config.SessionSecret, payload)
		cookieName, cookiePath := oidcStateCookie(state)
		http.SetCookie(w, &http.Cookie{
			Name: cookieName, Value: base64.RawURLEncoding.EncodeToString([]byte(signedPayload)),
			Path: cookiePath, MaxAge: int(oidcStateTTL.Seconds()),
			HttpOnly: true, Secure: state.Config.CookieSecure, SameSite: http.SameSiteLaxMode,
		})
		http.Redirect(w, r, authURL, http.StatusFound)
	}
}

func apiOIDCCallback(state *service.AppState) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		fail := func(err error) {
			reason := "oidc_failed"
			if err != nil {
				reason = "oidc_failed"
			}
			http.Redirect(w, r, "/admin/login?error="+reason, http.StatusFound)
		}
		if state.OIDC == nil || !state.OIDC.Enabled() {
			fail(errors.New("oidc disabled"))
			return
		}
		if providerErr := r.URL.Query().Get("error"); providerErr != "" {
			fail(fmt.Errorf("provider error: %s", providerErr))
			return
		}
		cookieName, cookiePath := oidcStateCookie(state)
		cookie, err := r.Cookie(cookieName)
		if err != nil {
			fail(err)
			return
		}
		http.SetCookie(w, &http.Cookie{
			Name: cookieName, Value: "", Path: cookiePath,
			MaxAge: -1, HttpOnly: true, Secure: state.Config.CookieSecure, SameSite: http.SameSiteLaxMode,
		})
		decoded, err := base64.RawURLEncoding.DecodeString(cookie.Value)
		if err != nil {
			fail(err)
			return
		}
		parts := strings.Split(string(decoded), ".")
		if len(parts) != 5 {
			fail(errors.New("malformed oidc state"))
			return
		}
		signed := strings.Join(parts[:4], ".")
		if subtle.ConstantTimeCompare([]byte(parts[4]), []byte(oidcStateSignature(state.Config.SessionSecret, signed))) != 1 {
			fail(errors.New("oidc state signature mismatch"))
			return
		}
		if parts[0] != r.URL.Query().Get("state") {
			fail(errors.New("state mismatch"))
			return
		}
		var expiry int64
		if _, err := fmt.Sscanf(parts[3], "%d", &expiry); err != nil || time.Unix(expiry, 0).Before(time.Now()) {
			fail(errors.New("oidc state expired"))
			return
		}
		code := r.URL.Query().Get("code")
		if code == "" {
			fail(errors.New("missing code"))
			return
		}
		user, err := state.OIDC.Exchange(r.Context(), code, parts[1], parts[2])
		if err != nil {
			fail(err)
			return
		}
		completeOIDCLogin(state, w, r, user)
	}
}

// completeOIDCLogin finishes a verified SSO login. SSO replaces the
// password, not the second factor: an account with an email code or a
// passkey continues with it, exactly like after a password login.
func completeOIDCLogin(state *service.AppState, w http.ResponseWriter, r *http.Request, user core.User) {
	fail := func(err error) {
		slog.ErrorContext(r.Context(), "oidc login failed", "error", err)
		http.Redirect(w, r, "/admin/login?error=oidc_failed", http.StatusFound)
	}
	if state.Security != nil {
		methods, err := state.Security.SecondFactorMethods(r.Context(), user)
		if err != nil {
			fail(err)
			return
		}
		if len(methods) > 0 {
			// Park the pending login and bounce to the studio login,
			// which continues with the second factor.
			if err := state.Sessions.RenewToken(r.Context()); err != nil {
				fail(err)
				return
			}
			state.Sessions.Put(r.Context(), sessionPendingUserID, user.ID)
			state.Sessions.Put(r.Context(), sessionPendingStamp, user.PasswordHash)
			if slices.Contains(methods, core.ChallengeEmailOTP) && state.Mails != nil && state.Mails.Enabled() {
				if mailCode, mailErr := state.Security.BeginEmailOTP(r.Context(), user.ID); mailErr == nil {
					_ = state.Mails.SendPlain(r.Context(), user.Email,
						messages.Localize(user.Language, "Your TonkaGo sign-in code"),
						fmt.Sprintf(messages.Localize(user.Language, "Your two-step sign-in code (valid for 10 minutes):\n\n%s\n"), mailCode))
				}
			}
			http.Redirect(w, r, "/admin/login?two_factor=1", http.StatusFound)
			return
		}
	}
	// Browser redirect flow: issue the session, then bounce to the
	// studio (which reads it via /auth/me).
	issueSession(state, w, r, user)
	http.Redirect(w, r, "/admin", http.StatusFound)
}

// jsonRaw wraps raw JSON so writeJSON embeds it instead of quoting.
func jsonRaw(raw []byte) any {
	return rawMessage(raw)
}

type rawMessage []byte

func (m rawMessage) MarshalJSON() ([]byte, error) { return m, nil }
