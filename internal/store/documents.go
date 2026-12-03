package store

import (
	"context"

	"github.com/patina-cms/patina/internal/core"
	"github.com/patina-cms/patina/internal/store/sqlc"
)

// Documents provides document tree and editable persistence.
type Documents struct {
	queries *sqlc.Queries
}

func NewDocuments(queries *sqlc.Queries) *Documents {
	return &Documents{queries: queries}
}

// Create inserts a document row.
func (r *Documents) Create(ctx context.Context, document core.NewDocument) (core.Document, error) {
	template := optionalPtr(document.Template)
	language := optionalPtr(document.Language)
	row, err := r.queries.InsertDocument(ctx, sqlc.InsertDocumentParams{
		SiteID:    document.SiteID,
		ParentID:  document.ParentID,
		Key:       document.Key,
		Path:      document.Path,
		Type:      document.Type,
		Template:  template,
		Language:  language,
		SortIndex: int32(document.SortIndex),
		CreatedBy: document.CreatedBy,
	})
	if err != nil {
		return core.Document{}, mapError(err)
	}
	return mapDocument(row), nil
}

// Get returns nil when the document does not exist.
func (r *Documents) Get(ctx context.Context, id int64) (*core.Document, error) {
	row, err := r.queries.GetDocumentByID(ctx, id)
	if err != nil {
		if mapError(err) == core.ErrNotFound {
			return nil, nil
		}
		return nil, mapError(err)
	}
	mapped := mapDocument(row)
	return &mapped, nil
}

// GetByPath returns nil when no document sits at that path.
func (r *Documents) GetByPath(ctx context.Context, path string) (*core.Document, error) {
	row, err := r.queries.GetDocumentByPath(ctx, path)
	if err != nil {
		if mapError(err) == core.ErrNotFound {
			return nil, nil
		}
		return nil, mapError(err)
	}
	mapped := mapDocument(row)
	return &mapped, nil
}

// ListChildren returns the children of a node.
func (r *Documents) ListChildren(ctx context.Context, parentID int64) ([]core.Document, error) {
	rows, err := r.queries.ListDocumentChildren(ctx, &parentID)
	if err != nil {
		return nil, mapError(err)
	}
	return mapDocuments(rows), nil
}

// ListRoots returns the root nodes.
func (r *Documents) ListRoots(ctx context.Context) ([]core.Document, error) {
	rows, err := r.queries.ListRootDocuments(ctx)
	if err != nil {
		return nil, mapError(err)
	}
	return mapDocuments(rows), nil
}

// CountChildren reports how many children a document has.
func (r *Documents) CountChildren(ctx context.Context, id int64) (int, error) {
	count, err := r.queries.CountDocumentChildren(ctx, &id)
	if err != nil {
		return 0, mapError(err)
	}
	return int(count), nil
}

// UpdateSettings replaces the SEO/navigation/template fields.
func (r *Documents) UpdateSettings(ctx context.Context, id int64, settings core.Document) (core.Document, error) {
	row, err := r.queries.UpdateDocumentSettings(ctx, sqlc.UpdateDocumentSettingsParams{
		ID:             id,
		Template:       optionalPtr(settings.Template),
		Language:       optionalPtr(settings.Language),
		SeoTitle:       optionalPtr(settings.SeoTitle),
		SeoDescription: optionalPtr(settings.SeoDescription),
		SeoCanonical:   optionalPtr(settings.SeoCanonical),
		SeoRobots:      optionalPtr(settings.SeoRobots),
		NavName:        optionalPtr(settings.NavName),
		NavTitle:       optionalPtr(settings.NavTitle),
		NavHidden:      settings.NavHidden,
		LinkTarget:     optionalPtr(settings.LinkTarget),
	})
	if err != nil {
		return core.Document{}, mapError(err)
	}
	return mapDocument(row), nil
}

// Rename changes the key and path of a document.
func (r *Documents) Rename(ctx context.Context, id int64, key, path string) (core.Document, error) {
	row, err := r.queries.RenameDocument(ctx, sqlc.RenameDocumentParams{ID: id, Key: key, Path: path})
	if err != nil {
		return core.Document{}, mapError(err)
	}
	return mapDocument(row), nil
}

// SetLocked toggles the write protection of a document.
func (r *Documents) SetLocked(ctx context.Context, id int64, locked bool) (core.Document, error) {
	row, err := r.queries.SetDocumentLocked(ctx, sqlc.SetDocumentLockedParams{ID: id, Locked: locked})
	if err != nil {
		return core.Document{}, mapError(err)
	}
	return mapDocument(row), nil
}

// SetPublished flips the published flag of a document.
func (r *Documents) SetPublished(ctx context.Context, id int64, published bool) (core.Document, error) {
	row, err := r.queries.SetDocumentPublished(ctx, sqlc.SetDocumentPublishedParams{
		ID:        id,
		Published: published,
	})
	if err != nil {
		return core.Document{}, mapError(err)
	}
	return mapDocument(row), nil
}

// Delete removes a document row.
func (r *Documents) Delete(ctx context.Context, id int64) error {
	affected, err := r.queries.DeleteDocument(ctx, id)
	if err != nil {
		return mapError(err)
	}
	if affected == 0 {
		return core.ErrNotFound
	}
	return nil
}

// ReplaceEditablesLive writes the published editable set in one clear +
// batch of upserts.
func (r *Documents) ReplaceEditablesLive(ctx context.Context, documentID int64, editables []core.DocumentEditable) error {
	if err := r.queries.ReplaceDocumentEditablesLive(ctx, documentID); err != nil {
		return mapError(err)
	}
	for _, editable := range editables {
		if err := r.queries.UpsertDocumentEditableLive(ctx, sqlc.UpsertDocumentEditableLiveParams{
			DocumentID: documentID,
			Name:       editable.Name,
			Type:       editable.Type,
			Data:       editable.Data,
		}); err != nil {
			return mapError(err)
		}
	}
	return nil
}

// ListEditablesLive returns the published editables of a document.
func (r *Documents) ListEditablesLive(ctx context.Context, documentID int64) ([]core.DocumentEditable, error) {
	rows, err := r.queries.ListDocumentEditablesLive(ctx, documentID)
	if err != nil {
		return nil, mapError(err)
	}
	editables := make([]core.DocumentEditable, 0, len(rows))
	for _, row := range rows {
		editables = append(editables, core.DocumentEditable{
			Name: row.Name,
			Type: row.Type,
			Data: row.Data,
		})
	}
	return editables, nil
}

// SaveEditablesDraft replaces the working draft of a document in one
// clear + batch of upserts (rule 3, §5.7: exactly one draft per user
// dimension is per document in v1).
func (r *Documents) SaveEditablesDraft(ctx context.Context, documentID int64, editables []core.DocumentEditable) error {
	if err := r.queries.ReplaceDocumentEditablesDraft(ctx, documentID); err != nil {
		return mapError(err)
	}
	for _, editable := range editables {
		if err := r.queries.UpsertDocumentEditableDraft(ctx, sqlc.UpsertDocumentEditableDraftParams{
			DocumentID: documentID,
			Name:       editable.Name,
			Type:       editable.Type,
			Data:       editable.Data,
		}); err != nil {
			return mapError(err)
		}
	}
	return nil
}

// ListEditablesDraft returns the working draft; empty when none exists.
func (r *Documents) ListEditablesDraft(ctx context.Context, documentID int64) ([]core.DocumentEditable, error) {
	rows, err := r.queries.ListDocumentEditablesDraft(ctx, documentID)
	if err != nil {
		return nil, mapError(err)
	}
	editables := make([]core.DocumentEditable, 0, len(rows))
	for _, row := range rows {
		editables = append(editables, core.DocumentEditable{
			Name: row.Name,
			Type: row.Type,
			Data: row.Data,
		})
	}
	return editables, nil
}

// ClearEditablesDraft discards the working draft (after publish).
func (r *Documents) ClearEditablesDraft(ctx context.Context, documentID int64) error {
	return mapError(r.queries.ClearDocumentEditablesDraft(ctx, documentID))
}

// ListSites returns the configured sites.
func (r *Documents) ListSites(ctx context.Context) ([]core.Site, error) {
	rows, err := r.queries.ListSites(ctx)
	if err != nil {
		return nil, mapError(err)
	}
	sites := make([]core.Site, 0, len(rows))
	for _, row := range rows {
		sites = append(sites, core.Site{
			ID:              row.ID,
			Key:             row.Key,
			Name:            row.Name,
			DefaultLanguage: derefString(row.DefaultLanguage),
		})
	}
	return sites, nil
}

func mapDocument(row sqlc.Document) core.Document {
	return core.Document{
		ID:                 row.ID,
		SiteID:             row.SiteID,
		ParentID:           row.ParentID,
		Key:                row.Key,
		Path:               row.Path,
		Type:               row.Type,
		Template:           derefString(row.Template),
		Language:           derefString(row.Language),
		TranslationGroupID: row.TranslationGroupID,
		Published:          row.Published,
		Locked:             row.Locked,
		SortIndex:          int(row.SortIndex),
		SeoTitle:           derefString(row.SeoTitle),
		SeoDescription:     derefString(row.SeoDescription),
		SeoCanonical:       derefString(row.SeoCanonical),
		SeoRobots:          derefString(row.SeoRobots),
		OgImageAssetID:     row.OgImageAssetID,
		NavName:            derefString(row.NavName),
		NavTitle:           derefString(row.NavTitle),
		NavHidden:          row.NavHidden,
		NavTarget:          derefString(row.NavTarget),
		LinkTarget:         derefString(row.LinkTarget),
		CreatedBy:          row.CreatedBy,
		CreatedAt:          row.CreatedAt.Time,
		UpdatedAt:          row.UpdatedAt.Time,
	}
}

func mapDocuments(rows []sqlc.Document) []core.Document {
	documents := make([]core.Document, 0, len(rows))
	for _, row := range rows {
		documents = append(documents, mapDocument(row))
	}
	return documents
}

// optionalPtr converts an empty string to nil for nullable columns.
func optionalPtr(value string) *string {
	if value == "" {
		return nil
	}
	return &value
}

// trimPathPrefix is used by services to normalize document paths.
