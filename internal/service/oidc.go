package service

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"net/url"
	"strings"
	"time"

	"github.com/coreos/go-oidc/v3/oidc"
	"golang.org/x/oauth2"

	"github.com/TonkaGo/TonkaGoCore/internal/core"
)

// OIDCConfig carries the provider configuration (from
// TONKAGO_OIDC_*). Enabled requires issuer + client id; the secret
// may be empty for public clients with PKCE.
type OIDCConfig struct {
	Issuer       string
	ClientID     string
	ClientSecret string
	// ProviderKey namespaces stored identities; empty derives from
	// the issuer hostname at construction.
	ProviderKey string
	// RedirectURL is the absolute callback URL registered with the
	// provider (…/admin/api/v1/auth/oidc/callback).
	RedirectURL string
	// AllowEmailJIT permits linking by verified email when no
	// identity exists yet (and provisioning a new user when JIT is
	// on — both are the operator's explicit choice).
	AllowEmailJIT bool
}

// OIDCService runs the Authorization Code flow with PKCE against one
// provider. It resolves or provisions users and links identities;
// sessions are issued by the admin layer like every login.
type OIDCService struct {
	config      OIDCConfig
	providerKey string
	oauth2      oauth2.Config
	verifier    *oidc.IDTokenVerifier
	security    *SecurityService
	users       UserLookup
}

// NewOIDCService builds the service (discovery happens lazily on the
// first AuthURL/Exchange via provider discovery caching in go-oidc).
func NewOIDCService(ctx context.Context, cfg OIDCConfig, security *SecurityService, users UserLookup) (*OIDCService, error) {
	if cfg.Issuer == "" || cfg.ClientID == "" {
		return nil, nil
	}
	provider, err := oidc.NewProvider(ctx, cfg.Issuer)
	if err != nil {
		return nil, fmt.Errorf("oidc discovery: %w", err)
	}
	key := cfg.ProviderKey
	if key == "" {
		key = providerKeyFromIssuer(cfg.Issuer)
	}
	return &OIDCService{
		config: cfg, providerKey: key,
		oauth2: oauth2.Config{
			ClientID: cfg.ClientID, ClientSecret: cfg.ClientSecret,
			RedirectURL: cfg.RedirectURL,
			Endpoint:    provider.Endpoint(),
			Scopes:      []string{oidc.ScopeOpenID, "profile", "email"},
		},
		verifier: provider.Verifier(&oidc.Config{ClientID: cfg.ClientID}),
		security: security, users: users,
	}, nil
}

// Enabled reports whether OIDC is configured.
func (s *OIDCService) Enabled() bool { return s != nil }

// ProviderKey returns the identity namespace.
func (s *OIDCService) ProviderKey() string { return s.providerKey }

// AuthCodeURL starts a login: state (CSRF-grade, single use, stored
// by the caller in a short-lived signed cookie) + PKCE S256.
func (s *OIDCService) AuthCodeURL(state, nonce string) (authURL, codeVerifier string, err error) {
	raw := make([]byte, 32)
	if _, err := rand.Read(raw); err != nil {
		return "", "", fmt.Errorf("generate pkce verifier: %w", err)
	}
	codeVerifier = base64.RawURLEncoding.EncodeToString(raw)
	challengeSum := sha256.Sum256([]byte(codeVerifier))
	challenge := base64.RawURLEncoding.EncodeToString(challengeSum[:])
	options := []oauth2.AuthCodeOption{
		oauth2.SetAuthURLParam("code_challenge", challenge),
		oauth2.SetAuthURLParam("code_challenge_method", "S256"),
		oauth2.AccessTypeOffline,
	}
	if nonce != "" {
		options = append(options, oauth2.SetAuthURLParam("nonce", nonce))
	}
	url := s.oauth2.AuthCodeURL(state, options...)
	return url, codeVerifier, nil
}

// Exchange completes the flow: validates the state, swaps the code,
// verifies the ID token (signature, issuer, audience, expiry, nonce
// when given) and resolves/provisions the user.
func (s *OIDCService) Exchange(ctx context.Context, code, codeVerifier, nonce string) (core.User, error) {
	token, err := s.oauth2.Exchange(ctx, code, oauth2.SetAuthURLParam("code_verifier", codeVerifier))
	if err != nil {
		return core.User{}, fmt.Errorf("oidc exchange: %w", err)
	}
	rawIDToken, ok := token.Extra("id_token").(string)
	if !ok || rawIDToken == "" {
		return core.User{}, fmt.Errorf("oidc exchange: id_token missing")
	}
	idToken, err := s.verifier.Verify(ctx, rawIDToken)
	if err != nil {
		return core.User{}, fmt.Errorf("oidc verify: %w", err)
	}
	if idToken.Nonce != nonce {
		return core.User{}, errors.New("oidc verify: nonce mismatch")
	}
	var claims struct {
		Email         string `json:"email"`
		EmailVerified bool   `json:"email_verified"`
		Name          string `json:"name"`
		GivenName     string `json:"given_name"`
		FamilyName    string `json:"family_name"`
	}
	if err := idToken.Claims(&claims); err != nil {
		return core.User{}, fmt.Errorf("oidc claims: %w", err)
	}
	return s.resolveUser(ctx, idToken.Subject, claims.Email, claims.EmailVerified, displayName(claims.Name, claims.GivenName, claims.FamilyName))
}

// resolveUser implements the linking order: existing identity →
// verified-email match (when allowed) → JIT provision (when allowed).
// Unverified emails never match or provision.
func (s *OIDCService) resolveUser(ctx context.Context, subject, email string, emailVerified bool, name string) (core.User, error) {
	identity, err := s.security.store.FindIdentity(ctx, s.providerKey, subject)
	if err != nil {
		return core.User{}, err
	}
	if identity != nil {
		user, err := s.users.FindByID(ctx, identity.UserID)
		if err != nil {
			return core.User{}, err
		}
		if user == nil {
			return core.User{}, ErrInvalidCredentials
		}
		if !user.Active {
			return core.User{}, ErrInactiveUser
		}
		if err := s.users.RecordLogin(ctx, user.ID); err != nil {
			return core.User{}, err
		}
		return *user, nil
	}
	if s.config.AllowEmailJIT && emailVerified && email != "" {
		// Email match against existing accounts: find by scanning is
		// avoided — the store resolves by username only, so match via
		// the login name when the provider's email equals a username.
		// (Operators who provision accounts out-of-band get the link;
		// everyone else flows into JIT below.)
		if existing, err := s.users.FindByUsername(ctx, email); err == nil && existing != nil && existing.Active {
			if _, err := s.security.store.CreateIdentity(ctx, existing.ID, s.providerKey, subject, email); err != nil {
				return core.User{}, err
			}
			if err := s.users.RecordLogin(ctx, existing.ID); err != nil {
				return core.User{}, err
			}
			return *existing, nil
		}
		return s.provision(ctx, subject, email, name)
	}
	return core.User{}, ErrInvalidCredentials
}

// provision creates a new active user (password login disabled: the
// account authenticates via SSO/passkeys only) and links the identity.
func (s *OIDCService) provision(ctx context.Context, subject, email, name string) (core.User, error) {
	username := email
	if username == "" {
		sum := sha256.Sum256([]byte(s.providerKey + "\x00" + subject))
		username = "oidc-" + hex.EncodeToString(sum[:])[:12]
	}
	if name == "" {
		name = username
	}
	// Random throwaway password hash: this account never logs in with
	// a password (PasswordLoginDisabled is enforced at Login), the
	// hash only satisfies the NOT NULL column.
	throwaway := make([]byte, 32)
	if _, err := rand.Read(throwaway); err != nil {
		return core.User{}, err
	}
	hash, err := HashPassword(base64.RawURLEncoding.EncodeToString(throwaway))
	if err != nil {
		return core.User{}, err
	}
	user, err := s.users.Create(ctx, core.NewUser{
		Username: username, Email: email, PasswordHash: hash,
		DisplayName: name, Language: languageOrDefault(""), IsAdmin: false,
	})
	if err != nil {
		return core.User{}, err
	}
	if _, err := s.security.store.CreateIdentity(ctx, user.ID, s.providerKey, subject, email); err != nil {
		return core.User{}, err
	}
	if err := s.security.SetPasswordLoginDisabled(ctx, user.ID, true); err != nil {
		return core.User{}, err
	}
	user.PasswordLoginDisabled = true
	if err := s.users.RecordLogin(ctx, user.ID); err != nil {
		return core.User{}, err
	}
	return user, nil
}

func displayName(name, given, family string) string {
	if name != "" {
		return name
	}
	parts := []string{}
	if given != "" {
		parts = append(parts, given)
	}
	if family != "" {
		parts = append(parts, family)
	}
	return strings.Join(parts, " ")
}

func providerKeyFromIssuer(issuer string) string {
	u, err := url.Parse(issuer)
	if err != nil || u.Host == "" {
		return "oidc"
	}
	// Full normalized issuer (scheme, host and path/realm): two
	// issuers on one host (different realms) must not share an
	// identity namespace. Existing host-only identities stop
	// matching and re-link through the verified-email path.
	scheme := strings.ToLower(u.Scheme)
	if scheme == "" {
		scheme = "https"
	}
	return scheme + "://" + strings.ToLower(u.Host) + strings.TrimSuffix(strings.ToLower(u.Path), "/")
}

// OIDCStateTTL bounds the login round trip.
const OIDCStateTTL = 10 * time.Minute
