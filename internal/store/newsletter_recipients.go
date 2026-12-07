package store

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/tonkago/tonkago/internal/core"
	"github.com/tonkago/tonkago/internal/store/sqlc"
)

type NewsletterCandidateObject struct {
	ID        int64
	Path      string
	Data      json.RawMessage
	Published bool
}

type NewsletterConfirmedConsent struct {
	ID    int64
	Email string
}

type NewsletterRecipientSource struct {
	pool    *pgxpool.Pool
	queries *sqlc.Queries
}

func NewNewsletterRecipientSource(pool *pgxpool.Pool, queries *sqlc.Queries) *NewsletterRecipientSource {
	return &NewsletterRecipientSource{pool: pool, queries: queries}
}

// Candidates reads objects and site-specific consents from one database snapshot.
// The caller must enforce object, class, document and site authorization.
func (s *NewsletterRecipientSource) Candidates(ctx context.Context, siteID, classID int64, published *bool, filter json.RawMessage) ([]NewsletterCandidateObject, []NewsletterConfirmedConsent, error) {
	var objectFilter map[string]json.RawMessage
	if siteID < 1 || classID < 1 || json.Unmarshal(filter, &objectFilter) != nil || objectFilter == nil {
		return nil, nil, fmt.Errorf("%w: invalid newsletter recipient filter", core.ErrInvalid)
	}
	tx, err := s.pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly})
	if err != nil {
		return nil, nil, fmt.Errorf("begin newsletter recipient selection: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	queries := s.queries.WithTx(tx)
	objects, err := queries.ListNewsletterCandidateObjects(ctx, sqlc.ListNewsletterCandidateObjectsParams{
		ClassID: &classID, Published: published, DataFilter: filter,
	})
	if err != nil {
		return nil, nil, fmt.Errorf("select newsletter objects: %w", err)
	}
	consents, err := queries.ListConfirmedNewsletterConsents(ctx, siteID)
	if err != nil {
		return nil, nil, fmt.Errorf("select newsletter consents: %w", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, nil, fmt.Errorf("finish newsletter recipient selection: %w", err)
	}
	candidates := make([]NewsletterCandidateObject, 0, len(objects))
	for _, row := range objects {
		candidates = append(candidates, NewsletterCandidateObject{
			ID: row.ID, Path: row.Path, Data: row.Data, Published: row.Published,
		})
	}
	confirmed := make([]NewsletterConfirmedConsent, 0, len(consents))
	for _, row := range consents {
		confirmed = append(confirmed, NewsletterConfirmedConsent{ID: row.ID, Email: row.Email})
	}
	return candidates, confirmed, nil
}
