package service

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"fmt"
	"strings"

	"github.com/tonkago/tonkago/internal/core"
	"github.com/tonkago/tonkago/internal/store"
)

const newsletterConfirmationSeconds int32 = 48 * 60 * 60

type NewsletterConsentStore interface {
	Request(context.Context, int64, string, string, []byte, int32) (bool, error)
	Confirm(context.Context, []byte) (bool, error)
	Get(context.Context, int64, string) (*store.NewsletterConsent, error)
	CreateUnsubscribeToken(context.Context, int64, []byte) (bool, error)
	Unsubscribe(context.Context, []byte) (bool, error)
}

type NewsletterConsentService struct {
	store NewsletterConsentStore
}

func NewNewsletterConsentService(store NewsletterConsentStore) *NewsletterConsentService {
	return &NewsletterConsentService{store: store}
}

func newsletterAddress(email string) (string, error) {
	email = strings.TrimSpace(email)
	if !validMailbox(email) {
		return "", fmt.Errorf("%w: invalid newsletter email", core.ErrInvalid)
	}
	at := strings.LastIndexByte(email, '@')
	return email[:at+1] + strings.ToLower(email[at+1:]), nil
}

func newNewsletterToken() (string, []byte, error) {
	token := make([]byte, 32)
	if _, err := rand.Read(token); err != nil {
		return "", nil, fmt.Errorf("create newsletter token: %w", err)
	}
	digest := sha256.Sum256(token)
	return base64.RawURLEncoding.EncodeToString(token), digest[:], nil
}

func newsletterTokenDigest(token string) ([]byte, error) {
	raw, err := base64.RawURLEncoding.DecodeString(token)
	if err != nil || len(raw) != 32 || base64.RawURLEncoding.EncodeToString(raw) != token {
		return nil, fmt.Errorf("%w: invalid newsletter token", core.ErrInvalid)
	}
	digest := sha256.Sum256(raw)
	return digest[:], nil
}

// Request issues a new confirmation token only when no confirmed consent exists.
func (s *NewsletterConsentService) Request(ctx context.Context, siteID int64, email, consentText string) (string, bool, error) {
	email, err := newsletterAddress(email)
	if err != nil {
		return "", false, err
	}
	if siteID < 1 || strings.TrimSpace(consentText) == "" || len(consentText) > 4096 {
		return "", false, fmt.Errorf("%w: invalid newsletter consent", core.ErrInvalid)
	}
	token, digest, err := newNewsletterToken()
	if err != nil {
		return "", false, err
	}
	created, err := s.store.Request(ctx, siteID, email, consentText, digest, newsletterConfirmationSeconds)
	if err != nil {
		return "", false, err
	}
	if !created {
		return "", false, nil
	}
	return token, true, nil
}

func (s *NewsletterConsentService) Confirm(ctx context.Context, token string) (bool, error) {
	digest, err := newsletterTokenDigest(token)
	if err != nil {
		return false, err
	}
	return s.store.Confirm(ctx, digest)
}

func (s *NewsletterConsentService) Confirmed(ctx context.Context, siteID int64, email string) (bool, error) {
	email, err := newsletterAddress(email)
	if err != nil {
		return false, err
	}
	if siteID < 1 {
		return false, fmt.Errorf("%w: invalid newsletter site", core.ErrInvalid)
	}
	consent, err := s.store.Get(ctx, siteID, email)
	if err != nil {
		return false, err
	}
	return consent != nil && consent.Status == "confirmed", nil
}

func (s *NewsletterConsentService) NewUnsubscribeToken(ctx context.Context, siteID int64, email string) (string, error) {
	email, err := newsletterAddress(email)
	if err != nil {
		return "", err
	}
	if siteID < 1 {
		return "", fmt.Errorf("%w: invalid newsletter site", core.ErrInvalid)
	}
	consent, err := s.store.Get(ctx, siteID, email)
	if err != nil {
		return "", err
	}
	if consent == nil || consent.Status != "confirmed" {
		return "", fmt.Errorf("%w: newsletter consent is not confirmed", core.ErrInvalid)
	}
	token, digest, err := newNewsletterToken()
	if err != nil {
		return "", err
	}
	created, err := s.store.CreateUnsubscribeToken(ctx, consent.ID, digest)
	if err != nil {
		return "", err
	}
	if !created {
		return "", fmt.Errorf("%w: newsletter consent is no longer confirmed", core.ErrInvalid)
	}
	return token, nil
}

func (s *NewsletterConsentService) Unsubscribe(ctx context.Context, token string) (bool, error) {
	digest, err := newsletterTokenDigest(token)
	if err != nil {
		return false, err
	}
	return s.store.Unsubscribe(ctx, digest)
}
