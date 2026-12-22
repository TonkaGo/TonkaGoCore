package admin

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/alexedwards/scs/v2"

	"github.com/TonkaGo/TonkaGoCore/internal/core"
	"github.com/TonkaGo/TonkaGoCore/internal/service"
	"github.com/TonkaGo/TonkaGoCore/internal/store"
	"github.com/TonkaGo/TonkaGoCore/internal/store/dbtest"
)

// SSO replaces the password, not the second factor: an account whose
// only second factor is a passkey must not get a session directly.
func TestOIDCLoginAsksForPasskey(t *testing.T) {
	db := dbtest.New(t)
	auth := service.NewAuthService(store.NewUsers(db.Queries()), store.NewAccess(db.Queries()))
	user, err := auth.CreateUser(db.Ctx, "sso", "sso@example.com", "Korrekt-Pferd-42-Batterie!", "SSO", false)
	if err != nil {
		t.Fatal(err)
	}
	security := store.NewSecurity(db.Queries())
	state := &service.AppState{Sessions: scs.New(), Security: service.NewSecurityService(security, store.NewUsers(db.Queries()))}

	login := func() (location string, sessionUser, pendingUser int64) {
		recorder := httptest.NewRecorder()
		state.Sessions.LoadAndSave(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			completeOIDCLogin(state, w, r, user)
			sessionUser = state.Sessions.GetInt64(r.Context(), sessionUserID)
			pendingUser = state.Sessions.GetInt64(r.Context(), sessionPendingUserID)
		})).ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "/", nil))
		return recorder.Header().Get("Location"), sessionUser, pendingUser
	}

	if location, session, _ := login(); location != "/admin" || session != user.ID {
		t.Fatalf("without second factor: %q, session %d", location, session)
	}
	if _, err := security.CreatePasskey(db.Ctx, core.Passkey{ID: []byte{1}, UserID: user.ID, PublicKey: []byte{2}, Name: "key", Transports: []string{}}); err != nil {
		t.Fatal(err)
	}
	if location, session, pending := login(); location != "/admin/login?two_factor=1" || session != 0 || pending != user.ID {
		t.Fatalf("with passkey: %q, session %d, pending %d", location, session, pending)
	}
}

// Over HTTPS the state cookie is bound to the host.
func TestOIDCStateCookieName(t *testing.T) {
	state := &service.AppState{}
	if name, path := oidcStateCookie(state); name != "tonkago_oidc_state" || path != "/admin/api/v1/auth/oidc" {
		t.Fatalf("http cookie = %q %q", name, path)
	}
	state.Config.CookieSecure = true
	if name, path := oidcStateCookie(state); name != "__Host-tonkago_oidc_state" || path != "/" {
		t.Fatalf("https cookie = %q %q", name, path)
	}
}
