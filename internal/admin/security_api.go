package admin

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/tonkago/tonkago/internal/core"
	"github.com/tonkago/tonkago/internal/service"
)

// Session keys for the security flows (the login session itself uses
// sessionUserID/sessionCSRF/sessionPasswordStamp from api.go).
const (
	sessionPendingUserID = "pending_user_id"
	sessionPendingStamp  = "pending_stamp" // opaque marker, no user data
	sessionPasskeyReg    = "passkey_registration"
	sessionPasskeyLogin  = "passkey_login"
)

// registerSecurityRoutes wires the authentication hardening endpoints:
// login options, second-factor verification, passkey management and
// the OIDC flow. Everything except the login options and the OIDC
// start/callback requires either a pending factor or a full session.
func registerSecurityRoutes(api chi.Router, state *service.AppState) {
	api.Get("/auth/login-options", apiLoginOptions(state))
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
}

// completeLogin issues the session for a fully verified user (shared
// by password + 2FA, passkey and OIDC paths) and answers with the
// login payload.
func completeLogin(state *service.AppState, w http.ResponseWriter, r *http.Request, user core.User) {
	token, ok := issueSession(state, w, r, user)
	if !ok {
		return
	}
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
	state.Sessions.Put(r.Context(), sessionPendingStamp, "1")
	if len(methods) == 1 && methods[0] == core.ChallengeEmailOTP && state.Mails != nil && state.Mails.Enabled() {
		code, err := state.Security.BeginEmailOTP(r.Context(), user.ID)
		if err != nil {
			internalError(w, r, err)
			return
		}
		mailErr := state.Mails.SendPlain(r.Context(), user.Email,
			"Ihr TonkaGo-Anmeldecode",
			fmt.Sprintf("Ihr Code für die zweistufige Anmeldung (10 Minuten gültig):\n\n%s\n\nWenn Sie diese Anmeldung nicht angefordert haben, ignorieren Sie diese E-Mail.", code))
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
			writeAPIError(w, http.StatusBadRequest, "bad_request", "Ungültiges JSON.", nil)
			return
		}
		userID := state.Sessions.GetInt64(r.Context(), sessionPendingUserID)
		if userID <= 0 {
			writeAPIError(w, http.StatusUnauthorized, "unauthorized", "Keine ausstehende Anmeldung.", nil)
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
		if user == nil || !user.Active {
			writeAPIError(w, http.StatusUnauthorized, "unauthorized", "Nicht eingeloggt.", nil)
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
		// Unknown or inactive usernames fall through to userID 0,
		// which BeginLogin answers with a synthetic discoverable
		// ceremony: the response never reveals whether the account
		// exists. A verified first factor (pending session) still
		// binds the ceremony to that user.
		var userID int64
		if pending := state.Sessions.GetInt64(r.Context(), sessionPendingUserID); pending > 0 {
			userID = pending
		} else if request.Username != "" {
			if user, err := state.Auth.FindUserByUsername(r.Context(), request.Username); err == nil && user != nil && user.Active {
				userID = user.ID
			}
		}
		if state.Passkeys == nil || !state.Passkeys.Enabled() {
			writeAPIError(w, http.StatusBadRequest, "passkeys_disabled", "Passkeys sind nicht konfiguriert.", nil)
			return
		}
		options, sessionData, err := state.Passkeys.BeginLogin(r.Context(), userID)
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

func apiPasskeyLoginFinish(state *service.AppState) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		r.Body = http.MaxBytesReader(w, r.Body, 64<<10)
		if state.Passkeys == nil || !state.Passkeys.Enabled() {
			writeAPIError(w, http.StatusBadRequest, "passkeys_disabled", "Passkeys sind nicht konfiguriert.", nil)
			return
		}
		encoded := state.Sessions.GetString(r.Context(), sessionPasskeyLogin)
		if encoded == "" {
			writeAPIError(w, http.StatusBadRequest, "bad_request", "Keine ausstehende Passkey-Anmeldung.", nil)
			return
		}
		sessionData, err := service.DeserializeSessionData(encoded)
		if err != nil {
			internalError(w, r, err)
			return
		}
		user, _, err := state.Passkeys.FinishLogin(r.Context(), sessionData, r)
		if err != nil {
			respondError(w, r, err)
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
		if state.Passkeys == nil || !state.Passkeys.Enabled() {
			writeAPIError(w, http.StatusBadRequest, "passkeys_disabled", "Passkeys sind nicht konfiguriert.", nil)
			return
		}
		user, err := state.Auth.FindUser(r.Context(), userID)
		if err != nil {
			respondError(w, r, err)
			return
		}
		if user == nil {
			writeAPIError(w, http.StatusUnauthorized, "unauthorized", "Nicht eingeloggt.", nil)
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
			writeAPIError(w, http.StatusBadRequest, "passkeys_disabled", "Passkeys sind nicht konfiguriert.", nil)
			return
		}
		var request struct {
			Name string `json:"name"`
		}
		_ = decodeJSON(r, &request)
		encoded := state.Sessions.GetString(r.Context(), sessionPasskeyReg)
		if encoded == "" {
			writeAPIError(w, http.StatusBadRequest, "bad_request", "Keine ausstehende Registrierung.", nil)
			return
		}
		sessionData, err := service.DeserializeSessionData(encoded)
		if err != nil {
			internalError(w, r, err)
			return
		}
		stored, err := state.Passkeys.FinishRegistration(r.Context(), userID, sessionData, r, strings.TrimSpace(request.Name))
		if err != nil {
			respondError(w, r, err)
			return
		}
		state.Sessions.Remove(r.Context(), sessionPasskeyReg)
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
			writeAPIError(w, http.StatusBadRequest, "bad_request", "Ungültiges JSON.", nil)
			return
		}
		if err := state.Security.SetEmailTwoFA(r.Context(), userID, request.Enabled); err != nil {
			respondError(w, r, err)
			return
		}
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

const (
	oidcStateCookie = "tonkago_oidc_state"
	oidcStateTTL    = 10 * time.Minute
)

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
			writeAPIError(w, http.StatusBadRequest, "oidc_disabled", "SSO ist nicht konfiguriert.", nil)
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
		http.SetCookie(w, &http.Cookie{
			Name: oidcStateCookie, Value: base64.RawURLEncoding.EncodeToString([]byte(signedPayload)),
			Path: "/admin/api/v1/auth/oidc", MaxAge: int(oidcStateTTL.Seconds()),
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
		cookie, err := r.Cookie(oidcStateCookie)
		if err != nil {
			fail(err)
			return
		}
		http.SetCookie(w, &http.Cookie{
			Name: oidcStateCookie, Value: "", Path: "/admin/api/v1/auth/oidc",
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
		// OIDC is a strong first factor; a configured email code
		// still applies when the user enabled it.
		if user.TwoFAEmailEnabled {
			methods, err := state.Security.SecondFactorMethods(r.Context(), user)
			if err != nil {
				fail(err)
				return
			}
			if len(methods) > 0 {
				// Park the pending login and bounce to the studio
				// login, which continues with the second factor.
				if err := state.Sessions.RenewToken(r.Context()); err != nil {
					fail(err)
					return
				}
				state.Sessions.Put(r.Context(), sessionPendingUserID, user.ID)
				state.Sessions.Put(r.Context(), sessionPendingStamp, "1")
				if state.Mails != nil && state.Mails.Enabled() {
					if mailCode, mailErr := state.Security.BeginEmailOTP(r.Context(), user.ID); mailErr == nil {
						_ = state.Mails.SendPlain(r.Context(), user.Email,
							"Ihr TonkaGo-Anmeldecode",
							fmt.Sprintf("Ihr Code für die zweistufige Anmeldung (10 Minuten gültig):\n\n%s\n", mailCode))
					}
				}
				http.Redirect(w, r, "/admin/login?two_factor=1", http.StatusFound)
				return
			}
		}
		// Browser redirect flow: issue the session, then bounce to
		// the studio (which reads it via /auth/me).
		issueSession(state, w, r, user)
		http.Redirect(w, r, "/admin", http.StatusFound)
	}
}

// jsonRaw wraps raw JSON so writeJSON embeds it instead of quoting.
func jsonRaw(raw []byte) any {
	return rawMessage(raw)
}

type rawMessage []byte

func (m rawMessage) MarshalJSON() ([]byte, error) { return m, nil }
