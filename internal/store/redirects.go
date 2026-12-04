package store

// Redirects persistence (host-scoped source → target, ReferenceCMS-style).

import (
	"context"

	"github.com/tonkago/tonkago/internal/core"
	"github.com/tonkago/tonkago/internal/store/sqlc"
)

// Redirect is one public route alias.
type Redirect = sqlc.Redirect

// Redirects provides the redirects persistence.
type Redirects struct {
	queries *sqlc.Queries
}

func NewRedirects(queries *sqlc.Queries) *Redirects {
	return &Redirects{queries: queries}
}

// Create adds a redirect; siteID nil means every site.
func (r *Redirects) Create(ctx context.Context, siteID *int64, source, target string, statusCode int) (*Redirect, error) {
	created, err := r.queries.CreateRedirect(ctx, sqlc.CreateRedirectParams{
		SiteID:     siteID,
		Source:     source,
		Target:     target,
		StatusCode: int16(statusCode),
	})
	if mapError(err) == core.ErrNotFound {
		return nil, core.ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return &created, nil
}

// Update changes source/target/status; ErrNotFound when missing.
func (r *Redirects) Update(ctx context.Context, id int64, source, target string, statusCode int) (*Redirect, error) {
	updated, err := r.queries.UpdateRedirect(ctx, sqlc.UpdateRedirectParams{
		ID:         id,
		Source:     source,
		Target:     target,
		StatusCode: int16(statusCode),
	})
	if mapError(err) == core.ErrNotFound {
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

// List returns every redirect ordered by source.
func (r *Redirects) List(ctx context.Context) ([]Redirect, error) {
	return r.queries.ListRedirects(ctx)
}

// Find resolves a redirect for a site (site-specific first, then
// global); returns nil, nil when none matches.
func (r *Redirects) Find(ctx context.Context, siteID *int64, source string) (*Redirect, error) {
	found, err := r.queries.FindRedirect(ctx, sqlc.FindRedirectParams{
		SiteID: siteID,
		Source: source,
	})
	if mapError(err) == core.ErrNotFound {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &found, nil
}
