package store

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"

	"github.com/tonkago/tonkago/internal/store/sqlc"
)

type NewsletterConsent struct {
	ID     int64
	SiteID int64
	Email  string
	Status string
}

type NewsletterConsents struct {
	queries *sqlc.Queries
}

func NewNewsletterConsents(queries *sqlc.Queries) *NewsletterConsents {
	return &NewsletterConsents{queries: queries}
}

func (s *NewsletterConsents) Request(ctx context.Context, siteID int64, email, consentText string, digest []byte, lifetimeSeconds int32) (bool, error) {
	_, err := s.queries.RequestNewsletterConsent(ctx, sqlc.RequestNewsletterConsentParams{
		SiteID: siteID, Email: email, ConsentText: consentText, Digest: digest, LifetimeSeconds: lifetimeSeconds,
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("request newsletter consent: %w", err)
	}
	return true, nil
}

func (s *NewsletterConsents) Confirm(ctx context.Context, digest []byte) (bool, error) {
	_, err := s.queries.ConfirmNewsletterConsent(ctx, digest)
	if errors.Is(err, pgx.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("confirm newsletter consent: %w", err)
	}
	return true, nil
}

func (s *NewsletterConsents) Get(ctx context.Context, siteID int64, email string) (*NewsletterConsent, error) {
	row, err := s.queries.GetNewsletterConsent(ctx, sqlc.GetNewsletterConsentParams{SiteID: siteID, Email: email})
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("get newsletter consent: %w", err)
	}
	return &NewsletterConsent{ID: row.ID, SiteID: row.SiteID, Email: row.Email, Status: row.Status}, nil
}

func (s *NewsletterConsents) CreateUnsubscribeToken(ctx context.Context, consentID int64, digest []byte) (bool, error) {
	count, err := s.queries.CreateNewsletterUnsubscribeToken(ctx, sqlc.CreateNewsletterUnsubscribeTokenParams{ConsentID: consentID, Digest: digest})
	if err != nil {
		return false, fmt.Errorf("create newsletter unsubscribe token: %w", err)
	}
	return count == 1, nil
}

func (s *NewsletterConsents) Unsubscribe(ctx context.Context, digest []byte) (bool, error) {
	_, err := s.queries.UnsubscribeNewsletter(ctx, digest)
	if errors.Is(err, pgx.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("unsubscribe newsletter: %w", err)
	}
	return true, nil
}
