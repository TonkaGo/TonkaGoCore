package store

// Redirects persistence (source types, cross-site
// targets, priority, regex, passthrough, active flag, expiry).

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/TonkaGo/TonkaGoCore/internal/core"
	"github.com/TonkaGo/TonkaGoCore/internal/store/sqlc"
)

// Redirect is one public route alias.
type Redirect = sqlc.Redirect

// RedirectInput carries the editable fields of a redirect.
type RedirectInput struct {
	SiteID       *int64
	Source       string
	Target       string
	StatusCode   int
	SourceType   string
	TargetSiteID *int64
	Priority     int
	IsRegex      bool
	Passthrough  bool
	Active       bool
	ExpiresAt    *time.Time
}

// Redirects provides the redirects persistence.
type Redirects struct {
	queries *sqlc.Queries
}

func NewRedirects(queries *sqlc.Queries) *Redirects {
	return &Redirects{queries: queries}
}

// Create adds a redirect; SiteID nil means every site.
func (r *Redirects) Create(ctx context.Context, input RedirectInput) (*Redirect, error) {
	created, err := r.queries.CreateRedirect(ctx, sqlc.CreateRedirectParams{
		SiteID:       input.SiteID,
		Source:       input.Source,
		Target:       input.Target,
		StatusCode:   int16(input.StatusCode),
		SourceType:   input.SourceType,
		TargetSiteID: input.TargetSiteID,
		Priority:     int32(input.Priority),
		IsRegex:      input.IsRegex,
		Passthrough:  input.Passthrough,
		Active:       input.Active,
		ExpiresAt:    pgTimestamptz(input.ExpiresAt),
	})
	if errors.Is(mapError(err), core.ErrNotFound) {
		return nil, core.ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return &created, nil
}

// Update changes the editable fields; ErrNotFound when missing.
func (r *Redirects) Update(ctx context.Context, id int64, input RedirectInput) (*Redirect, error) {
	updated, err := r.queries.UpdateRedirect(ctx, sqlc.UpdateRedirectParams{
		ID:           id,
		SiteID:       input.SiteID,
		Source:       input.Source,
		Target:       input.Target,
		StatusCode:   int16(input.StatusCode),
		SourceType:   input.SourceType,
		TargetSiteID: input.TargetSiteID,
		Priority:     int32(input.Priority),
		IsRegex:      input.IsRegex,
		Passthrough:  input.Passthrough,
		Active:       input.Active,
		ExpiresAt:    pgTimestamptz(input.ExpiresAt),
	})
	if errors.Is(mapError(err), core.ErrNotFound) {
		return nil, core.ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return &updated, nil
}

// Delete removes a redirect; unknown IDs stay silent.
func (r *Redirects) Delete(ctx context.Context, id int64) error {
	return r.queries.DeleteRedirect(ctx, id)
}

// List returns every redirect, highest priority first.
func (r *Redirects) List(ctx context.Context) ([]Redirect, error) {
	return r.queries.ListRedirects(ctx)
}

// Candidates returns the active, unexpired redirects of a site (and
// the global ones), highest priority first — the input of the
// resolver in the web package.
func (r *Redirects) Candidates(ctx context.Context, siteID *int64) ([]Redirect, error) {
	return r.queries.FindRedirectCandidates(ctx, siteID)
}

// DeleteExpired removes active redirects past their expiry and
// returns how many rows were removed.
func (r *Redirects) DeleteExpired(ctx context.Context) (int, error) {
	removed, err := r.queries.DeleteExpiredRedirects(ctx)
	if err != nil {
		return 0, err
	}
	return len(removed), nil
}

// Import replaces the row with the given ID or creates it (CSV
// import); created reports whether a new row was inserted.
func (r *Redirects) Import(ctx context.Context, input RedirectInput, id int64) (*Redirect, bool, error) {
	// The upsert keys on the explicit id: the CSV import keeps
	// the ids of exported rows when they are still free.
	existsRow, err := r.queries.RedirectExists(ctx, id)
	if err != nil {
		return nil, false, err
	}
	created, err := r.queries.UpsertRedirectImport(ctx, sqlc.UpsertRedirectImportParams{
		ID:           id,
		SiteID:       input.SiteID,
		Source:       input.Source,
		Target:       input.Target,
		StatusCode:   int16(input.StatusCode),
		SourceType:   input.SourceType,
		TargetSiteID: input.TargetSiteID,
		Priority:     int32(input.Priority),
		IsRegex:      input.IsRegex,
		Passthrough:  input.Passthrough,
		Active:       input.Active,
		ExpiresAt:    pgTimestamptz(input.ExpiresAt),
	})
	if err != nil {
		return nil, false, err
	}
	return &created, !existsRow, nil
}

// pgTimestamptz converts an optional time to the pgx type.
func pgTimestamptz(value *time.Time) pgtype.Timestamptz {
	if value == nil {
		return pgtype.Timestamptz{Valid: false}
	}
	return pgtype.Timestamptz{Time: *value, Valid: true}
}
