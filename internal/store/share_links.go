package store

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/TonkaGo/TonkaGoCore/internal/core"
	"github.com/TonkaGo/TonkaGoCore/internal/store/sqlc"
)

// ShareLinks stores the time-limited links to previews and files.
type ShareLinks struct{ queries *sqlc.Queries }

// NewShareLinks wires the repository.
func NewShareLinks(queries *sqlc.Queries) *ShareLinks { return &ShareLinks{queries: queries} }

// Create stores a link and returns it with id and creation time. The
// row is written only while the element has fewer than maxActive active
// links; a reached cap yields core.ErrConflict (enforced atomically in
// the insert, so parallel creates cannot exceed it).
func (r *ShareLinks) Create(ctx context.Context, link core.ShareLink, maxActive int) (core.ShareLink, error) {
	row, err := r.queries.CreateShareLink(ctx, sqlc.CreateShareLinkParams{
		TokenHash: link.TokenHash, DocumentID: link.DocumentID, AssetID: link.AssetID, Label: link.Label,
		PasswordHash: link.PasswordHash, CreatedBy: link.CreatedBy, ExpiresAt: pgtype.Timestamptz{Time: link.ExpiresAt, Valid: true},
		MaxActive: int32(maxActive),
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return core.ShareLink{}, core.ErrConflict
	}
	if err != nil {
		return core.ShareLink{}, mapError(err)
	}
	link.ID, link.CreatedAt, link.CreatedByName = row.ID, row.CreatedAt.Time, row.CreatedByName
	return link, nil
}

// List returns the active links of one element.
func (r *ShareLinks) List(ctx context.Context, documentID, assetID *int64) ([]core.ShareLink, error) {
	rows, err := r.queries.ListShareLinks(ctx, sqlc.ListShareLinksParams{DocumentID: documentID, AssetID: assetID})
	if err != nil {
		return nil, mapError(err)
	}
	links := make([]core.ShareLink, 0, len(rows))
	for _, row := range rows {
		link := shareLink(sqlc.ShareLink{
			ID: row.ID, TokenHash: row.TokenHash, DocumentID: row.DocumentID, AssetID: row.AssetID, Label: row.Label, PasswordHash: row.PasswordHash,
			CreatedBy: row.CreatedBy, CreatedAt: row.CreatedAt, ExpiresAt: row.ExpiresAt, Uses: row.Uses, LastUsedAt: row.LastUsedAt,
		})
		link.CreatedByName = row.CreatedByName
		links = append(links, link)
	}
	return links, nil
}

// Get returns an active link (nil when unknown or expired).
func (r *ShareLinks) Get(ctx context.Context, id int64) (*core.ShareLink, error) {
	return optionalShareLink(r.queries.GetShareLink(ctx, id))
}

// ByToken returns the active link with this token hash (nil when unknown
// or expired).
func (r *ShareLinks) ByToken(ctx context.Context, tokenHash string) (*core.ShareLink, error) {
	return optionalShareLink(r.queries.GetShareLinkByToken(ctx, tokenHash))
}

// Touch counts one use.
func (r *ShareLinks) Touch(ctx context.Context, id int64) error {
	return mapError(r.queries.TouchShareLink(ctx, id))
}

// Delete ends a link and reports whether it existed.
func (r *ShareLinks) Delete(ctx context.Context, id int64) (bool, error) {
	rows, err := r.queries.DeleteShareLink(ctx, id)
	return rows > 0, mapError(err)
}

// DeleteExpired removes expired links.
func (r *ShareLinks) DeleteExpired(ctx context.Context) (int64, error) {
	rows, err := r.queries.DeleteExpiredShareLinks(ctx)
	return rows, mapError(err)
}

func optionalShareLink(row sqlc.ShareLink, err error) (*core.ShareLink, error) {
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, mapError(err)
	}
	link := shareLink(row)
	return &link, nil
}

func shareLink(row sqlc.ShareLink) core.ShareLink {
	link := core.ShareLink{
		ID: row.ID, TokenHash: row.TokenHash, DocumentID: row.DocumentID, AssetID: row.AssetID, Label: row.Label, PasswordHash: row.PasswordHash,
		CreatedBy: row.CreatedBy, CreatedAt: row.CreatedAt.Time, ExpiresAt: row.ExpiresAt.Time, Uses: row.Uses,
	}
	if row.LastUsedAt.Valid {
		used := row.LastUsedAt.Time
		link.LastUsedAt = &used
	}
	return link
}
