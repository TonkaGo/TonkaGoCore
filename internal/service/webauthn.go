package service

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"

	"github.com/go-webauthn/webauthn/protocol"
	"github.com/go-webauthn/webauthn/webauthn"

	"github.com/TonkaGo/TonkaGoCore/internal/core"
)

// WebAuthnUser adapts a core.User to the library user interface.
type WebAuthnUser struct {
	User        core.User
	Credentials []webauthn.Credential
}

func (u *WebAuthnUser) WebAuthnID() []byte {
	return []byte(fmt.Sprintf("tonkago-user-%d", u.User.ID))
}

func (u *WebAuthnUser) WebAuthnName() string {
	if u.User.Username != "" {
		return u.User.Username
	}
	return u.User.Email
}

func (u *WebAuthnUser) WebAuthnDisplayName() string {
	if u.User.DisplayName != "" {
		return u.User.DisplayName
	}
	return u.WebAuthnName()
}

func (u *WebAuthnUser) WebAuthnCredentials() []webauthn.Credential {
	return u.Credentials
}

// PasskeyService runs WebAuthn registration and login ceremonies.
// Ceremony state (SessionData) is kept server-side in the scs session
// by the admin layer; this service only translates between core
// types and the library.
type PasskeyService struct {
	web      *webauthn.WebAuthn
	security *SecurityService
}

// PasskeyConfig carries the relying-party configuration.
type PasskeyConfig struct {
	RPID   string
	Origin string
	RPName string
	// Enabled mirrors "configure an RP at all"; an empty RP ID also
	// disables the service.
	Enabled bool
}

// NewPasskeyService builds the service; a disabled configuration
// (empty RP ID) yields a service whose ceremonies refuse to run.
func NewPasskeyService(cfg PasskeyConfig, security *SecurityService) (*PasskeyService, error) {
	svc := &PasskeyService{security: security}
	if !cfg.Enabled || cfg.RPID == "" {
		return svc, nil
	}
	web, err := webauthn.New(&webauthn.Config{
		RPDisplayName: cfg.RPName,
		RPID:          cfg.RPID,
		RPOrigins:     []string{cfg.Origin},
	})
	if err != nil {
		return nil, err
	}
	svc.web = web
	return svc, nil
}

// Enabled reports whether passkeys are configured.
func (s *PasskeyService) Enabled() bool { return s.web != nil }

// BeginRegistration starts a registration ceremony for the user and
// returns the creation options JSON plus the session data to persist.
func (s *PasskeyService) BeginRegistration(ctx context.Context, user core.User) (json.RawMessage, *webauthn.SessionData, error) {
	if !s.Enabled() {
		return nil, nil, ErrPasskeysDisabled
	}
	webUser, err := s.webUser(ctx, user, nil)
	if err != nil {
		return nil, nil, err
	}
	options, sessionData, err := s.web.BeginRegistration(webUser,
		webauthn.WithResidentKeyRequirement(protocol.ResidentKeyRequirementPreferred),
	)
	if err != nil {
		return nil, nil, err
	}
	return optionsToJSON(options), sessionData, nil
}

// FinishRegistration validates the authenticator response and stores
// the credential. name is the user-chosen label from the studio.
func (s *PasskeyService) FinishRegistration(ctx context.Context, userID int64, sessionData *webauthn.SessionData, response *http.Request, name string) (core.Passkey, error) {
	if !s.Enabled() {
		return core.Passkey{}, ErrPasskeysDisabled
	}
	user, err := s.security.users.FindByID(ctx, userID)
	if err != nil {
		return core.Passkey{}, err
	}
	if user == nil {
		return core.Passkey{}, ErrInvalidCredentials
	}
	webUser, err := s.webUser(ctx, *user, nil)
	if err != nil {
		return core.Passkey{}, err
	}
	credential, err := s.web.FinishRegistration(webUser, *sessionData, response)
	if err != nil {
		return core.Passkey{}, fmt.Errorf("%w: %v", ErrInvalidCredentials, err)
	}
	return s.security.store.CreatePasskey(ctx, core.Passkey{
		ID: credential.ID, UserID: userID, PublicKey: credential.PublicKey,
		SignCount: uint64(credential.Authenticator.SignCount), Name: name,
		Transports: transportNames(credential.Transport), BackupEligible: &credential.Flags.BackupEligible,
	})
}

// BeginLogin starts a discoverable assertion ceremony. The
// userID argument is deliberately ignored: every caller — known
// user with passkeys, known user without, unknown or inactive
// username — gets the identical options shape (no
// allowCredentials list), so the begin step reveals nothing about
// account existence or passkey enrolment. The authenticator picks
// the credential; FinishLogin resolves the owning account from
// the assertion.
func (s *PasskeyService) BeginLogin(_ context.Context, _ int64) (json.RawMessage, *webauthn.SessionData, error) {
	if !s.Enabled() {
		return nil, nil, ErrPasskeysDisabled
	}
	assertion, sessionData, err := s.web.BeginDiscoverableLogin(
		webauthn.WithUserVerification(protocol.VerificationRequired),
	)
	if err != nil {
		return nil, nil, err
	}
	return optionsToJSON(assertion), sessionData, nil
}

// FinishLogin validates an assertion and returns the owning user plus
// the credential that answered (counter bookkeeping included).
// Discoverable sessions (the current BeginLogin) resolve the user
// from the assertion's credential/user handle; legacy user-bound
// sessions keep the direct FinishLogin path.
func (s *PasskeyService) FinishLogin(ctx context.Context, sessionData *webauthn.SessionData, response *http.Request) (core.User, core.Passkey, error) {
	if !s.Enabled() {
		return core.User{}, core.Passkey{}, ErrPasskeysDisabled
	}
	if sessionData == nil {
		return core.User{}, core.Passkey{}, ErrInvalidCredentials
	}
	var user *core.User
	var credential *webauthn.Credential
	parsed, parseErr := protocol.ParseCredentialRequestResponse(response)
	if parseErr != nil {
		return core.User{}, core.Passkey{}, ErrInvalidCredentials
	}
	eligible := parsed.Response.AuthenticatorData.Flags.HasBackupEligible()
	if len(sessionData.UserID) > 0 {
		// Legacy user-bound ceremony.
		resolved, err := s.userByWebAuthnID(ctx, sessionData.UserID)
		if err != nil {
			return core.User{}, core.Passkey{}, err
		}
		if resolved == nil || !resolved.Active {
			return core.User{}, core.Passkey{}, ErrInvalidCredentials
		}
		user = resolved
		webUser, err := s.webUser(ctx, *user, &eligible)
		if err != nil {
			return core.User{}, core.Passkey{}, err
		}
		credential, err = s.web.ValidateLogin(webUser, *sessionData, parsed)
		if err != nil {
			return core.User{}, core.Passkey{}, fmt.Errorf("%w: %v", ErrInvalidCredentials, err)
		}
	} else {
		// Discoverable ceremony: the library asks us to resolve
		// the account from the answering credential (preferred —
		// also covers non-resident credentials without a user
		// handle in storage) or the assertion's user handle.
		handler := func(rawID, userHandle []byte) (webauthn.User, error) {
			var ownerID int64
			if stored, err := s.security.store.FindPasskey(ctx, rawID); err == nil && stored != nil {
				ownerID = stored.UserID
			} else if resolved, err := s.userByWebAuthnID(ctx, userHandle); err == nil && resolved != nil {
				ownerID = resolved.ID
			}
			if ownerID <= 0 {
				return nil, fmt.Errorf("unknown credential")
			}
			owner, err := s.security.users.FindByID(ctx, ownerID)
			if err != nil || owner == nil || !owner.Active {
				return nil, fmt.Errorf("unknown credential")
			}
			return s.webUser(ctx, *owner, &eligible)
		}
		libUser, cred, err := s.web.ValidatePasskeyLogin(handler, *sessionData, parsed)
		if err != nil {
			return core.User{}, core.Passkey{}, fmt.Errorf("%w: %v", ErrInvalidCredentials, err)
		}
		webUser, isWebUser := libUser.(*WebAuthnUser)
		if !isWebUser {
			return core.User{}, core.Passkey{}, ErrInvalidCredentials
		}
		user = &webUser.User
		credential = cred
	}
	stored, err := s.security.store.FindPasskey(ctx, credential.ID)
	if err != nil {
		return core.User{}, core.Passkey{}, err
	}
	if stored == nil || stored.UserID != user.ID {
		return core.User{}, core.Passkey{}, ErrInvalidCredentials
	}
	newCount := uint64(credential.Authenticator.SignCount)
	if stored.SignCount != 0 && newCount <= stored.SignCount {
		// Clone signal: counter regressed or repeated.
		return core.User{}, core.Passkey{}, ErrInvalidCredentials
	}
	if err := s.security.store.UpdatePasskeyUse(ctx, credential.ID, newCount, eligible); err != nil {
		return core.User{}, core.Passkey{}, err
	}
	stored.SignCount = newCount
	stored.BackupEligible = &eligible
	if err := s.security.users.RecordLogin(ctx, user.ID); err != nil {
		return core.User{}, core.Passkey{}, err
	}
	return *user, *stored, nil
}

// webUser builds the library user with its stored credentials.
func (s *PasskeyService) webUser(ctx context.Context, user core.User, legacyEligible *bool) (*WebAuthnUser, error) {
	keys, err := s.security.store.ListPasskeys(ctx, user.ID)
	if err != nil {
		return nil, err
	}
	credentials := make([]webauthn.Credential, 0, len(keys))
	for _, key := range keys {
		// A legacy credential has no stored flag. Its first signed assertion
		// establishes the value only after full WebAuthn validation succeeds.
		flag := key.BackupEligible
		if flag == nil {
			flag = legacyEligible
		}
		credentials = append(credentials, webauthn.Credential{
			Flags:         webauthn.CredentialFlags{BackupEligible: flag != nil && *flag},
			ID:            key.ID,
			PublicKey:     key.PublicKey,
			Transport:     transportEnums(key.Transports),
			Authenticator: webauthn.Authenticator{SignCount: uint32(key.SignCount)},
		})
	}
	return &WebAuthnUser{User: user, Credentials: credentials}, nil
}

// userByWebAuthnID resolves the synthetic WebAuthn user id back to a
// core user ("tonkago-user-<id>").
func (s *PasskeyService) userByWebAuthnID(ctx context.Context, webAuthnID []byte) (*core.User, error) {
	var id int64
	if _, err := fmt.Sscanf(string(webAuthnID), "tonkago-user-%d", &id); err != nil || id <= 0 {
		return nil, nil
	}
	return s.security.users.FindByID(ctx, id)
}

func transportNames(transports []protocol.AuthenticatorTransport) []string {
	names := make([]string, 0, len(transports))
	for _, transport := range transports {
		names = append(names, string(transport))
	}
	return names
}

func transportEnums(names []string) []protocol.AuthenticatorTransport {
	transports := make([]protocol.AuthenticatorTransport, 0, len(names))
	for _, name := range names {
		transports = append(transports, protocol.AuthenticatorTransport(name))
	}
	return transports
}

func optionsToJSON(options any) json.RawMessage {
	var buf bytes.Buffer
	_ = json.NewEncoder(&buf).Encode(options)
	return buf.Bytes()
}

// ErrPasskeysDisabled is returned when no relying party is configured.
var ErrPasskeysDisabled = fmt.Errorf("passkeys are not configured")

// SerializeSessionData persists ceremony state as JSON for the scs
// session (the admin layer stores it between begin/finish).
func SerializeSessionData(data *webauthn.SessionData) (string, error) {
	raw, err := json.Marshal(data)
	if err != nil {
		return "", err
	}
	return string(raw), nil
}

// DeserializeSessionData restores ceremony state.
func DeserializeSessionData(encoded string) (*webauthn.SessionData, error) {
	var data webauthn.SessionData
	if err := json.Unmarshal([]byte(encoded), &data); err != nil {
		return nil, err
	}
	return &data, nil
}
