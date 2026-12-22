package store

import (
	"context"

	"github.com/TonkaGo/TonkaGoCore/internal/core"
	"github.com/TonkaGo/TonkaGoCore/internal/store/sqlc"
)

// TranslationStatus reads the state of pages and snippets for the
// translation overview.
type TranslationStatus struct{ queries *sqlc.Queries }

// NewTranslationStatus wires the repository.
func NewTranslationStatus(queries *sqlc.Queries) *TranslationStatus {
	return &TranslationStatus{queries: queries}
}

// Documents lists all pages and snippets by path. The caller checks rights.
func (r *TranslationStatus) Documents(ctx context.Context) ([]core.TranslationDocument, error) {
	rows, err := r.queries.ListTranslationDocuments(ctx)
	if err != nil {
		return nil, mapError(err)
	}
	documents := make([]core.TranslationDocument, 0, len(rows))
	for _, row := range rows {
		document := core.TranslationDocument{
			ID: row.ID, SiteID: row.SiteID, GroupID: row.TranslationGroupID, Path: row.Path, Type: row.Type, Language: row.Language,
			Published: row.Published, Hash: row.ContentHash, ChangedAt: row.ChangedAt.Time,
			CheckedSourceID: row.CheckedSourceID, CheckedHash: row.CheckedHash, CheckedBy: row.CheckedBy,
		}
		if row.CheckedAt.Valid {
			document.CheckedAt = &row.CheckedAt.Time
		}
		documents = append(documents, document)
	}
	return documents, nil
}

// Confirm records the source state that a translation was checked against.
func (r *TranslationStatus) Confirm(ctx context.Context, documentID, sourceID, userID int64, sourceHash string) error {
	return mapError(r.queries.ConfirmTranslation(ctx, sqlc.ConfirmTranslationParams{
		DocumentID: documentID, SourceID: sourceID, SourceHash: sourceHash, CheckedBy: &userID,
	}))
}
