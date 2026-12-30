package store

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/TonkaGo/TonkaGoCore/internal/core"
	"github.com/TonkaGo/TonkaGoCore/internal/store/sqlc"
)

// Documents provides document tree and editable persistence.
type Documents struct {
	pool    *pgxpool.Pool
	queries *sqlc.Queries
}

func NewDocuments(pool *pgxpool.Pool, queries *sqlc.Queries) *Documents {
	return &Documents{pool: pool, queries: queries}
}

// Create inserts a document row.
func (r *Documents) Create(ctx context.Context, document core.NewDocument) (core.Document, error) {
	template := optionalPtr(document.Template)
	language := optionalPtr(document.Language)
	row, err := insertDocument(ctx, r.queries, sqlc.InsertDocumentParams{
		SiteID:     document.SiteID,
		ParentID:   document.ParentID,
		Key:        document.Key,
		Path:       document.Path,
		Type:       document.Type,
		Template:   template,
		Controller: document.Controller,
		Language:   language,
		SortIndex:  int32(document.SortIndex),
		CreatedBy:  document.CreatedBy,
		SeoTitle:   optionalPtr(document.SeoTitle),
		NavName:    optionalPtr(document.NavName),
	})
	if err != nil {
		return core.Document{}, mapError(err)
	}
	return mapDocument(row), nil
}

// Get returns nil when the document does not exist.
func (r *Documents) Get(ctx context.Context, id int64) (*core.Document, error) {
	PageDependsOn(ctx, "doc", id)
	row, err := r.queries.GetDocumentByID(ctx, id)
	if err != nil {
		if errors.Is(mapError(err), core.ErrNotFound) {
			return nil, nil
		}
		return nil, mapError(err)
	}
	mapped := mapDocument(row)
	return &mapped, nil
}

// SiteRoot returns the home document (site root) of the site the
// given document belongs to, or nil when the document is missing or
// its site has no root. Used as the final inheritance anchor for
// top-level pages of a site.
func (r *Documents) SiteRoot(ctx context.Context, documentID int64) (*core.Document, error) {
	document, err := r.Get(ctx, documentID)
	if err != nil || document == nil {
		return nil, err
	}
	site, err := r.GetSite(ctx, document.SiteID)
	if err != nil || site == nil || site.RootDocumentID == nil {
		return nil, err
	}
	return r.Get(ctx, *site.RootDocumentID)
}

// GetByPath returns nil when no document sits at that path.
func (r *Documents) GetByPath(ctx context.Context, path string) (*core.Document, error) {
	PageDependsOn(ctx, "documents")
	row, err := r.queries.GetDocumentByPath(ctx, path)
	if err != nil {
		if errors.Is(mapError(err), core.ErrNotFound) {
			return nil, nil
		}
		return nil, mapError(err)
	}
	mapped := mapDocument(row)
	return &mapped, nil
}

// ChildIDsByTag returns the ids of the children that carry a tag.
func (r *Documents) ChildIDsByTag(ctx context.Context, parentID, tagID int64) ([]int64, error) {
	ids, err := r.queries.ListDocumentChildIDsByTag(ctx, sqlc.ListDocumentChildIDsByTagParams{ParentID: parentID, TagID: tagID})
	if err != nil {
		return nil, mapError(err)
	}
	return ids, nil
}

// ListChildren returns the children of a node with their child counts.
func (r *Documents) ListChildren(ctx context.Context, parentID int64) ([]core.Document, error) {
	rows, err := r.queries.ListDocumentChildren(ctx, &parentID)
	if err != nil {
		return nil, mapError(err)
	}
	documents := make([]core.Document, len(rows))
	for i := range rows {
		documents[i] = mapDocument(rows[i].Document)
		documents[i].ChildCount = int(rows[i].ChildCount)
	}
	return documents, nil
}

// ListRoots returns the root nodes with their child counts.
func (r *Documents) ListRoots(ctx context.Context) ([]core.Document, error) {
	rows, err := r.queries.ListRootDocuments(ctx)
	if err != nil {
		return nil, mapError(err)
	}
	documents := make([]core.Document, len(rows))
	for i := range rows {
		documents[i] = mapDocument(rows[i].Document)
		documents[i].ChildCount = int(rows[i].ChildCount)
	}
	return documents, nil
}

// CountChildren reports how many children a document has.
func (r *Documents) CountChildren(ctx context.Context, id int64) (int, error) {
	count, err := r.queries.CountDocumentChildren(ctx, &id)
	if err != nil {
		return 0, mapError(err)
	}
	return int(count), nil
}

// SearchGrid runs the studio document grid: all documents with an
// optional search term (key/path/nav name) and type filter, ordered
// by path and paginated.
func (r *Documents) SearchGrid(ctx context.Context, term, typeFilter string, limit, offset int32) ([]core.Document, error) {
	rows, err := r.queries.SearchDocumentGrid(ctx, sqlc.SearchDocumentGridParams{
		Column1: termPattern(term),
		Column2: typeFilter,
		Limit:   limit,
		Offset:  offset,
	})
	if err != nil {
		return nil, mapError(err)
	}
	return mapDocuments(rows), nil
}

// CountGrid counts the documents matching the grid filters.
func (r *Documents) CountGrid(ctx context.Context, term, typeFilter string) (int64, error) {
	count, err := r.queries.CountDocumentGrid(ctx, sqlc.CountDocumentGridParams{
		Column1: termPattern(term),
		Column2: typeFilter,
	})
	if err != nil {
		return 0, mapError(err)
	}
	return count, nil
}

// UpdateSettings replaces the SEO/navigation/template fields.
func (r *Documents) UpdateSettings(ctx context.Context, id int64, settings core.Document) (core.Document, error) {
	row, err := r.queries.UpdateDocumentSettings(ctx, sqlc.UpdateDocumentSettingsParams{
		ID:                    id,
		Template:              optionalPtr(settings.Template),
		Language:              optionalPtr(settings.Language),
		SeoTitle:              optionalPtr(settings.SeoTitle),
		SeoDescription:        optionalPtr(settings.SeoDescription),
		SeoCanonical:          optionalPtr(settings.SeoCanonical),
		SeoRobots:             optionalPtr(settings.SeoRobots),
		NavName:               optionalPtr(settings.NavName),
		NavTitle:              optionalPtr(settings.NavTitle),
		NavHidden:             settings.NavHidden,
		LinkTarget:            optionalPtr(settings.LinkTarget),
		LinkDocumentID:        settings.LinkDocumentID,
		LinkAssetID:           settings.LinkAssetID,
		TranslationGroupID:    settings.TranslationGroupID,
		EmailSubject:          settings.EmailSubject,
		EmailFrom:             settings.EmailFrom,
		EmailTo:               settings.EmailTo,
		EmailReplyTo:          settings.EmailReplyTo,
		EmailCc:               settings.EmailCc,
		EmailBcc:              settings.EmailBcc,
		Controller:            settings.Controller,
		StaticEnabled:         settings.StaticEnabled,
		StaticLifetimeMinutes: int32(settings.StaticLifetimeMinutes),
	})
	if err != nil {
		return core.Document{}, mapError(err)
	}
	return mapDocument(row), nil
}

// MarkStaticGenerated stamps the generation time of a static page.
func (r *Documents) MarkStaticGenerated(ctx context.Context, id int64, at time.Time) error {
	_, err := r.queries.MarkStaticGenerated(ctx, sqlc.MarkStaticGeneratedParams{ID: id, StaticGeneratedAt: pgtype.Timestamptz{Time: at, Valid: true}})
	return mapError(err)
}

// ClearStaticGenerated drops the generation stamp so the next
// public request regenerates the static rendering.
func (r *Documents) ClearStaticGenerated(ctx context.Context, id int64) error {
	_, err := r.queries.ClearStaticGenerated(ctx, id)
	return mapError(err)
}

// Rename changes the key and path of a document and rewrites the
// descendants' paths in the same transaction (path-based rights and
// later subtree rewrites must see the current paths).
func (r *Documents) Rename(ctx context.Context, id int64, key, path, oldPath string) (core.Document, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return core.Document{}, mapError(err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	queries := r.queries.WithTx(tx)
	if _, err := tx.Exec(ctx, "SELECT 1 FROM documents WHERE id = $1 FOR UPDATE", id); err != nil {
		return core.Document{}, mapError(err)
	}
	current, err := queries.GetDocumentByID(ctx, id)
	if err != nil {
		return core.Document{}, mapError(err)
	}
	// Under the row lock, confirm the path is still the one the service
	// authorised: a concurrent move in between would otherwise re-path
	// the element from a stale state, leaving it under the old path
	// rights while parent_id points to the move target.
	if current.Path != oldPath {
		return core.Document{}, fmt.Errorf("%w: The element has been moved in the meantime, please try again", core.ErrConflict)
	}
	row, err := queries.RenameDocument(ctx, sqlc.RenameDocumentParams{ID: id, Key: key, Path: path})
	if err != nil {
		return core.Document{}, mapError(err)
	}
	if current.Path != row.Path && current.Path != "/" {
		if _, err := queries.MoveDocumentSubtree(ctx, sqlc.MoveDocumentSubtreeParams{
			ID: id, OldPath: current.Path, OldPattern: likeEscape(current.Path), NewPath: row.Path,
		}); err != nil {
			return core.Document{}, mapError(err)
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return core.Document{}, mapError(err)
	}
	return mapDocument(row), nil
}

// MoveDocument moves a document below a new parent and updates the
// subtree paths in the same transaction.
func (r *Documents) MoveDocument(ctx context.Context, id int64, parentID *int64, newPath, oldPath string) error {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return mapError(err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	queries := r.queries.WithTx(tx)
	if err := lockMove(ctx, tx, "documents", id, parentID, newPath, oldPath); err != nil {
		return err
	}

	if _, err := queries.MoveDocument(ctx, sqlc.MoveDocumentParams{
		ID:       id,
		ParentID: parentID,
		NewPath:  newPath,
	}); err != nil {
		return mapError(err)
	}
	if _, err := queries.MoveDocumentSubtree(ctx, sqlc.MoveDocumentSubtreeParams{
		ID:         id,
		OldPath:    oldPath,
		OldPattern: likeEscape(oldPath),
		NewPath:    newPath,
	}); err != nil {
		return mapError(err)
	}
	return tx.Commit(ctx)
}

// Reorder writes the sibling order in one transaction: ids in their
// new order become sort_index 0..n; every id must stay a child of
// parentID (nil = root level).
func (r *Documents) Reorder(ctx context.Context, parentID *int64, ids []int64) error {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return mapError(err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	queries := r.queries.WithTx(tx)
	for index, id := range ids {
		affected, err := queries.ReorderDocument(ctx, sqlc.ReorderDocumentParams{
			ID:        id,
			SortIndex: int32(index),
			ParentID:  parentID,
		})
		if err != nil {
			return mapError(err)
		}
		if affected == 0 {
			return fmt.Errorf("%w: Document %d does not belong under this parent", core.ErrConflict, id)
		}
	}
	return tx.Commit(ctx)
}

// SetLocked toggles the write protection of a document.
// Subtree returns the document and all its descendants (preorder).
func (r *Documents) Subtree(ctx context.Context, id int64) ([]core.Document, error) {
	root, err := r.Get(ctx, id)
	if err != nil || root == nil {
		return nil, err
	}
	result := []core.Document{*root}
	queue := []int64{id}
	// A parent cycle (corrupt data) must end the walk, not loop.
	visited := map[int64]bool{id: true}
	for len(queue) > 0 {
		parentID := queue[0]
		queue = queue[1:]
		children, err := r.ListChildren(ctx, parentID)
		if err != nil {
			return nil, err
		}
		for _, child := range children {
			if visited[child.ID] {
				return nil, fmt.Errorf("%w: Cycle in the document tree at %d", core.ErrConflict, child.ID)
			}
			visited[child.ID] = true
			result = append(result, child)
			queue = append(queue, child.ID)
		}
	}
	return result, nil
}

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

// UpdateType changes the document type (convert flow).
func (r *Documents) UpdateType(ctx context.Context, id int64, newType string) (core.Document, error) {
	row, err := r.queries.UpdateDocumentType(ctx, sqlc.UpdateDocumentTypeParams{
		ID: id, Type: newType,
	})
	if err != nil {
		return core.Document{}, mapError(err)
	}
	return mapDocument(row), nil
}

// LinkTranslation assigns (or clears, group nil) the translation group
// of a document.
func (r *Documents) LinkTranslation(ctx context.Context, id int64, groupID *int64) error {
	return mapError(r.queries.LinkDocumentTranslation(ctx, sqlc.LinkDocumentTranslationParams{
		ID: id, TranslationGroupID: groupID,
	}))
}

// ListByTranslationGroup returns the members of a translation group.
func (r *Documents) ListByTranslationGroup(ctx context.Context, groupID int64) ([]core.Document, error) {
	rows, err := r.queries.ListDocumentsByTranslationGroup(ctx, &groupID)
	if err != nil {
		return nil, mapError(err)
	}
	documents := make([]core.Document, 0, len(rows))
	for _, row := range rows {
		documents = append(documents, mapDocument(row))
	}
	return documents, nil
}

// NextTranslationGroup returns the next free translation group id.
func (r *Documents) NextTranslationGroup(ctx context.Context) (int64, error) {
	next, err := r.queries.NextTranslationGroup(ctx)
	if err != nil {
		return 0, mapError(err)
	}
	return next, nil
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

// DeleteSubtree removes documents in one transaction: the relations
// mirror rows sourced by them, then the rows themselves. FK
// SET NULL / CASCADE dependents (sites, editables, email log) follow
// their constraints; referenced assets and objects are never touched.
func (r *Documents) DeleteSubtree(ctx context.Context, ids []int64, snapshots []core.DocumentSnapshot, userID int64) error {
	if len(ids) == 0 {
		return nil
	}
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return mapError(err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	queries := r.queries.WithTx(tx)
	if len(snapshots) > 0 {
		if err := NewDocuments(r.pool, queries).archiveDocuments(ctx, ids, snapshots, userID); err != nil {
			return err
		}
	}
	for _, id := range ids {
		if _, err := queries.DeleteRelationsForSource(ctx, sqlc.DeleteRelationsForSourceParams{
			SourceType: core.RelationTargetDocument, SourceID: id,
		}); err != nil {
			return mapError(err)
		}
	}
	if _, err := queries.DeleteDocumentsByIDs(ctx, ids); err != nil {
		return mapError(err)
	}
	return mapError(tx.Commit(ctx))
}

// ReplaceEditablesLive writes the published editable set in one clear +
// batch of upserts.
func (r *Documents) ReplaceEditablesLive(ctx context.Context, documentID int64, editables []core.DocumentEditable) error {
	return r.withEditablesLock(ctx, documentID, editables, func(queries *sqlc.Queries) error {
		if err := queries.ReplaceDocumentEditablesLive(ctx, documentID); err != nil {
			return mapError(err)
		}
		for _, editable := range editables {
			if err := queries.UpsertDocumentEditableLive(ctx, sqlc.UpsertDocumentEditableLiveParams{
				DocumentID: documentID,
				Name:       editable.Name,
				Type:       editable.Type,
				Data:       editable.Data,
			}); err != nil {
				return mapError(err)
			}
		}
		return replaceContentReferences(ctx, queries, documentID, contentScopeLive, editables)
	})
}

const (
	contentScopeLive  = "live"
	contentScopeDraft = "draft"
)

// ContentReferenceSources lists the documents (per scope) whose stored
// content links to the target.
func (r *Documents) ContentReferenceSources(ctx context.Context, targetType string, targetID int64) ([]core.ContentReferenceSource, error) {
	rows, err := r.queries.ListContentReferenceSources(ctx, sqlc.ListContentReferenceSourcesParams{
		TargetType: targetType,
		TargetID:   targetID,
	})
	if err != nil {
		return nil, mapError(err)
	}
	out := make([]core.ContentReferenceSource, 0, len(rows))
	for _, row := range rows {
		out = append(out, core.ContentReferenceSource{DocumentID: row.DocumentID, Scope: row.Scope})
	}
	return out, nil
}

// ListAllDocumentIDs returns the id of every document.
func (r *Documents) ListAllDocumentIDs(ctx context.Context) ([]int64, error) {
	ids, err := r.queries.ListAllDocumentIDs(ctx)
	return ids, mapError(err)
}

// replaceContentReferences re-indexes the internal links of one scope
// of a document (see core.ExtractContentReferences).
func replaceContentReferences(ctx context.Context, queries *sqlc.Queries, documentID int64, scope string, editables []core.DocumentEditable) error {
	if err := queries.DeleteContentReferences(ctx, sqlc.DeleteContentReferencesParams{DocumentID: documentID, Scope: scope}); err != nil {
		return mapError(err)
	}
	for _, ref := range core.ExtractContentReferences(editables) {
		if err := queries.InsertContentReference(ctx, sqlc.InsertContentReferenceParams{
			DocumentID: documentID,
			Scope:      scope,
			FieldName:  ref.FieldName,
			TargetType: ref.TargetType,
			TargetID:   ref.TargetID,
		}); err != nil {
			return mapError(err)
		}
	}
	return nil
}

// ListEditablesLive returns the published editables of a document.
func (r *Documents) ListEditablesLive(ctx context.Context, documentID int64) ([]core.DocumentEditable, error) {
	PageDependsOn(ctx, "doc", documentID)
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

type emptyTranslationKey struct{}

// RequireEmptyTranslation prevents a slow translator from replacing a
// concurrent manual edit. Check again inside the editable write lock.
func RequireEmptyTranslation(ctx context.Context) context.Context {
	return context.WithValue(ctx, emptyTranslationKey{}, true)
}

func (r *Documents) EmptyTranslation(ctx context.Context, id int64) (bool, error) {
	row, err := r.queries.GetDocumentByID(ctx, id)
	if err != nil {
		return false, mapError(err)
	}
	if row.Published {
		return false, nil
	}
	number, err := r.queries.GetLatestVersionNumber(ctx, sqlc.GetLatestVersionNumberParams{ElementType: "document", ElementID: id})
	if err != nil || number != 0 {
		return false, err
	}
	live, err := r.ListEditablesLive(ctx, id)
	if err != nil || len(live) != 0 {
		return false, err
	}
	draft, err := r.ListEditablesDraft(ctx, id)
	return len(draft) == 0, err
}

// SaveEditablesDraft replaces the working draft of a document in one
// clear + batch of upserts (rule 3, §5.7: exactly one draft per user
// dimension is per document in v1).
func (r *Documents) SaveEditablesDraft(ctx context.Context, documentID int64, editables []core.DocumentEditable) error {
	return r.withEditablesLock(ctx, documentID, editables, func(queries *sqlc.Queries) error {
		if ctx.Value(emptyTranslationKey{}) == true {
			empty, err := NewDocuments(r.pool, queries).EmptyTranslation(ctx, documentID)
			if err != nil {
				return err
			}
			if !empty {
				return core.ErrConflict
			}
		}
		if err := queries.ReplaceDocumentEditablesDraft(ctx, documentID); err != nil {
			return mapError(err)
		}
		for _, editable := range editables {
			if err := queries.UpsertDocumentEditableDraft(ctx, sqlc.UpsertDocumentEditableDraftParams{
				DocumentID: documentID,
				Name:       editable.Name,
				Type:       editable.Type,
				Data:       editable.Data,
			}); err != nil {
				return mapError(err)
			}
		}
		return replaceContentReferences(ctx, queries, documentID, contentScopeDraft, editables)
	})
}

type documentWriterKey struct{}

// WithDocumentWriter carries the authenticated writer into the content transaction.
func WithDocumentWriter(ctx context.Context, userID int64) context.Context {
	return context.WithValue(ctx, documentWriterKey{}, userID)
}

func (r *Documents) withEditablesLock(ctx context.Context, documentID int64, editables []core.DocumentEditable, action func(*sqlc.Queries) error) error {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return mapError(err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	queries := r.queries.WithTx(tx)
	if err := queries.LockRelationTarget(ctx, core.RelationTargetLockKey("document-editables", documentID)); err != nil {
		return mapError(err)
	}
	if writer, ok := ctx.Value(documentWriterKey{}).(int64); ok {
		owner, err := queries.DocumentEditorForUpdate(ctx, documentID)
		if err != nil && !errors.Is(mapError(err), core.ErrNotFound) {
			return mapError(err)
		}
		if err == nil && owner != writer {
			return &ConflictError{Message: "The element is currently being edited by another user."}
		}
	}
	if err := lockEditableRelationTargets(ctx, queries, editables); err != nil {
		return err
	}
	if err := action(queries); err != nil {
		return err
	}
	return mapError(tx.Commit(ctx))
}

type editableRelationTarget struct {
	kind string
	id   int64
	key  int64
}

func lockEditableRelationTargets(ctx context.Context, queries *sqlc.Queries, editables []core.DocumentEditable) error {
	targets := make(map[editableRelationTarget]struct{})
	add := func(kind string, value any) {
		var id int64
		switch typed := value.(type) {
		case json.Number:
			id, _ = typed.Int64()
		case string:
			id, _ = strconv.ParseInt(strings.TrimSpace(typed), 10, 64)
		}
		if id <= 0 {
			return
		}
		targets[editableRelationTarget{kind: kind, id: id, key: core.RelationTargetLockKey(kind, id)}] = struct{}{}
	}
	var visit func(any)
	visit = func(value any) {
		switch typed := value.(type) {
		case map[string]any:
			if kind, ok := typed["type"].(string); ok {
				if id, exists := typed["id"]; exists {
					switch kind {
					case core.RelationTargetAsset, core.RelationTargetDocument, core.RelationTargetObject:
						add(kind, id)
					}
				}
			}
			for key, child := range typed {
				switch key {
				case "asset_id":
					add(core.RelationTargetAsset, child)
				case "asset_ids":
					switch ids := child.(type) {
					case []any:
						for _, id := range ids {
							add(core.RelationTargetAsset, id)
						}
					case string:
						for _, id := range strings.Split(ids, ",") {
							add(core.RelationTargetAsset, id)
						}
					}
				}
				visit(child)
			}
		case []any:
			for _, child := range typed {
				visit(child)
			}
		}
	}
	for _, editable := range editables {
		decoder := json.NewDecoder(strings.NewReader(string(editable.Data)))
		decoder.UseNumber()
		var value any
		if err := decoder.Decode(&value); err != nil {
			return fmt.Errorf("decode editable %q references: %w", editable.Name, err)
		}
		visit(value)
	}
	ordered := make([]editableRelationTarget, 0, len(targets))
	for target := range targets {
		ordered = append(ordered, target)
	}
	sort.Slice(ordered, func(i, j int) bool { return ordered[i].key < ordered[j].key })
	for _, target := range ordered {
		locked, err := queries.TryLockRelationTarget(ctx, target.key)
		if err != nil {
			return fmt.Errorf("lock editable relation target: %w", mapError(err))
		}
		if !locked {
			return fmt.Errorf("%w: editable relation target %s %d is being changed", core.ErrConflict, target.kind, target.id)
		}
		var targetErr error
		switch target.kind {
		case core.RelationTargetAsset:
			_, targetErr = queries.GetAssetByID(ctx, target.id)
		case core.RelationTargetDocument:
			_, targetErr = queries.GetDocumentByID(ctx, target.id)
		case core.RelationTargetObject:
			_, targetErr = queries.GetObjectByID(ctx, target.id)
		}
		if errors.Is(targetErr, pgx.ErrNoRows) {
			return fmt.Errorf("%w: editable relation target %s %d no longer exists", core.ErrConflict, target.kind, target.id)
		}
		if targetErr != nil {
			return fmt.Errorf("check editable relation target: %w", mapError(targetErr))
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
	return r.withEditablesLock(ctx, documentID, nil, func(queries *sqlc.Queries) error {
		if err := queries.ClearDocumentEditablesDraft(ctx, documentID); err != nil {
			return mapError(err)
		}
		return replaceContentReferences(ctx, queries, documentID, contentScopeDraft, nil)
	})
}

// ListSites returns the configured sites.
func (r *Documents) ListSites(ctx context.Context) ([]core.Site, error) {
	rows, err := r.queries.ListSites(ctx)
	if err != nil {
		return nil, mapError(err)
	}
	sites := make([]core.Site, 0, len(rows))
	for _, row := range rows {
		sites = append(sites, mapSite(row))
	}
	return sites, nil
}

// GetSite returns nil when the site does not exist.
func (r *Documents) GetSite(ctx context.Context, id int64) (*core.Site, error) {
	row, err := r.queries.GetSiteByID(ctx, id)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, nil
		}
		if errors.Is(mapError(err), core.ErrNotFound) {
			return nil, nil
		}
		return nil, mapError(err)
	}
	site := mapSite(row)
	return &site, nil
}

// FindSiteByDomain resolves a host name against the configured site
// domains; nil when no site claims that host.
func (r *Documents) FindSiteByDomain(ctx context.Context, host string) (*core.Site, error) {
	row, err := r.queries.FindSiteByDomain(ctx, host)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) || errors.Is(mapError(err), core.ErrNotFound) {
			return nil, nil
		}
		return nil, mapError(err)
	}
	site := mapSite(row)
	return &site, nil
}

// UpdateSite stores the site root configuration (editor-style site
// definition: root document, domains, error page, redirect + localized
// error pages).
func (r *Documents) UpdateSite(ctx context.Context, site core.Site) (core.Site, error) {
	return r.saveSite(ctx, site, false)
}

func (r *Documents) CreateSite(ctx context.Context, site core.Site) (core.Site, error) {
	return r.saveSite(ctx, site, true)
}

func (r *Documents) saveSite(ctx context.Context, site core.Site, create bool) (core.Site, error) {
	language := optionalPtr(site.DefaultLanguage)
	errorDocuments, err := json.Marshal(site.ErrorDocuments)
	if err != nil {
		return core.Site{}, fmt.Errorf("encode error documents: %w", err)
	}
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return core.Site{}, mapError(err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	queries := r.queries.WithTx(tx)
	if err := queries.LockSiteSettings(ctx); err != nil {
		return core.Site{}, mapError(err)
	}
	if site.IsDefault {
		if err := queries.ClearDefaultSite(ctx, site.ID); err != nil {
			return core.Site{}, mapError(err)
		}
	}
	var row sqlc.Site
	if create {
		row, err = queries.InsertSite(ctx, sqlc.InsertSiteParams{
			Key: site.Key, Name: site.Name, DefaultLanguage: language,
			RootDocumentID: site.RootDocumentID, Domains: site.Domains,
			ErrorDocumentID: site.ErrorDocumentID, RedirectToMainDomain: site.RedirectToMainDomain,
			ErrorDocuments: errorDocuments, IsDefault: site.IsDefault,
			RedirectUnknownDomains: site.RedirectUnknownDomains, MailFrom: site.MailFrom, MailProfile: site.MailProfile,
		})
	} else {
		row, err = queries.UpdateSite(ctx, sqlc.UpdateSiteParams{
			ID: site.ID, Name: site.Name, DefaultLanguage: language,
			RootDocumentID: site.RootDocumentID, Domains: site.Domains,
			ErrorDocumentID: site.ErrorDocumentID, RedirectToMainDomain: site.RedirectToMainDomain,
			ErrorDocuments: errorDocuments, IsDefault: site.IsDefault, Revision: site.Revision,
			RedirectUnknownDomains: site.RedirectUnknownDomains, MailFrom: site.MailFrom, MailProfile: site.MailProfile,
		})
	}
	if err != nil {
		if !create && errors.Is(err, pgx.ErrNoRows) {
			return core.Site{}, fmt.Errorf("%w: Site has been changed in the meantime", core.ErrConflict)
		}
		return core.Site{}, mapError(err)
	}
	if err := queries.DeleteSiteDomains(ctx, row.ID); err != nil {
		return core.Site{}, mapError(err)
	}
	for _, domain := range site.Domains {
		if err := queries.InsertSiteDomain(ctx, sqlc.InsertSiteDomainParams{SiteID: row.ID, Domain: core.DomainHost(domain)}); err != nil {
			return core.Site{}, mapError(err)
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return core.Site{}, mapError(err)
	}
	return mapSite(row), nil
}

func mapSite(row sqlc.Site) core.Site {
	errorDocuments := map[string]int64{}
	if len(row.ErrorDocuments) > 0 {
		_ = json.Unmarshal(row.ErrorDocuments, &errorDocuments)
	}
	return core.Site{
		ID:                     row.ID,
		Key:                    row.Key,
		Name:                   row.Name,
		DefaultLanguage:        derefString(row.DefaultLanguage),
		RootDocumentID:         row.RootDocumentID,
		IsDefault:              row.IsDefault,
		Revision:               row.Revision,
		Domains:                row.Domains,
		ErrorDocumentID:        row.ErrorDocumentID,
		RedirectToMainDomain:   row.RedirectToMainDomain,
		ErrorDocuments:         errorDocuments,
		RedirectUnknownDomains: row.RedirectUnknownDomains,
		MailFrom:               row.MailFrom, MailProfile: row.MailProfile,
	}
}

func mapDocument(row sqlc.Document) core.Document {
	return core.Document{
		ID:                    row.ID,
		SiteID:                row.SiteID,
		ParentID:              row.ParentID,
		Key:                   row.Key,
		Path:                  row.Path,
		Type:                  row.Type,
		Template:              derefString(row.Template),
		Controller:            row.Controller,
		StaticEnabled:         row.StaticEnabled,
		StaticLifetimeMinutes: int(row.StaticLifetimeMinutes),
		StaticGeneratedAt:     timestamptzPtr(row.StaticGeneratedAt),
		Language:              derefString(row.Language),
		TranslationGroupID:    row.TranslationGroupID,
		Published:             row.Published,
		Locked:                row.Locked,
		SortIndex:             int(row.SortIndex),
		SeoTitle:              derefString(row.SeoTitle),
		SeoDescription:        derefString(row.SeoDescription),
		SeoCanonical:          derefString(row.SeoCanonical),
		SeoRobots:             derefString(row.SeoRobots),
		OgImageAssetID:        row.OgImageAssetID,
		NavName:               derefString(row.NavName),
		NavTitle:              derefString(row.NavTitle),
		NavHidden:             row.NavHidden,
		NavTarget:             derefString(row.NavTarget),
		LinkTarget:            derefString(row.LinkTarget),
		LinkDocumentID:        row.LinkDocumentID,
		LinkAssetID:           row.LinkAssetID,
		EmailSubject:          row.EmailSubject,
		EmailFrom:             row.EmailFrom,
		EmailTo:               row.EmailTo,
		EmailReplyTo:          row.EmailReplyTo,
		EmailCc:               row.EmailCc,
		EmailBcc:              row.EmailBcc,
		CreatedBy:             row.CreatedBy,
		CreatedAt:             row.CreatedAt.Time,
		UpdatedAt:             row.UpdatedAt.Time,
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

func timestamptzPtr(value pgtype.Timestamptz) *time.Time {
	if !value.Valid {
		return nil
	}
	return &value.Time
}

// trimPathPrefix is used by services to normalize document paths.

// DocumentBatch reads only listing fields. The query releases its connection
// before any bundle callback runs, including callbacks doing further reads.
func (r *Documents) DocumentBatch(ctx context.Context, filter core.DocumentScan, after string, size int32) ([]core.Document, error) {
	excluded := filter.ExcludeTypes
	if excluded == nil {
		excluded = []string{}
	}
	rows, err := r.queries.ScanBundleDocuments(ctx, sqlc.ScanBundleDocumentsParams{
		AfterPath: after, Term: termPattern(filter.Query), Kind: filter.Type, Excluded: excluded,
		Lang: filter.Language, Live: filter.Published, Prefix: filter.PathPrefix, BatchSize: size,
	})
	if err != nil {
		return nil, mapError(err)
	}
	batch := make([]core.Document, len(rows))
	for i, row := range rows {
		batch[i] = core.Document{ID: row.ID, SiteID: row.SiteID, ParentID: row.ParentID, Key: row.Key, Path: row.Path, Type: row.Type,
			Template: derefString(row.Template), Language: derefString(row.Language), Published: row.Published,
			SeoTitle: derefString(row.SeoTitle), SeoDescription: derefString(row.SeoDescription), NavName: derefString(row.NavName),
			LinkTarget: derefString(row.LinkTarget), TranslationGroupID: row.TranslationGroupID, UpdatedAt: row.UpdatedAt.Time}
	}
	return batch, nil
}

// DocumentSitePaths retains sites without a root for ID-based fallback.
func (r *Documents) DocumentSitePaths(ctx context.Context) ([]core.SiteBoundary, error) {
	rows, err := r.queries.ListDocumentSitePaths(ctx)
	if err != nil {
		return nil, mapError(err)
	}
	roots := make([]core.SiteBoundary, len(rows))
	for i, row := range rows {
		roots[i] = core.SiteBoundary{ID: row.ID, Key: row.Key, Path: row.RootPath}
	}
	return roots, nil
}

// WorkingEditableBatch loads payloads only for paths accepted by the service.
// The second statement matches IDs to those exact paths again.
func (r *Documents) WorkingEditableBatch(ctx context.Context, ids []int64, visible func(string) bool) (map[int64][]core.DocumentEditable, error) {
	result := make(map[int64][]core.DocumentEditable)
	if len(ids) == 0 {
		return result, nil
	}
	candidates, err := r.queries.EditableDocumentPaths(ctx, ids)
	if err != nil {
		return nil, mapError(err)
	}
	var params sqlc.WorkingEditableBatchParams
	for _, candidate := range candidates {
		if visible(candidate.Path) {
			params.Ids = append(params.Ids, candidate.ID)
			params.Paths = append(params.Paths, candidate.Path)
		}
	}
	if len(params.Ids) == 0 {
		return result, nil
	}
	rows, err := r.queries.WorkingEditableBatch(ctx, params)
	if err != nil {
		return nil, mapError(err)
	}
	for _, row := range rows {
		result[row.DocumentID] = append(result[row.DocumentID], core.DocumentEditable{Name: row.Name, Type: row.Type, Data: row.Data})
	}
	return result, nil
}

// WithTranslationLock serializes group allocation (MAX+1) and membership changes.
func (r *Documents) WithTranslationLock(ctx context.Context, fn func(*Documents) error) error {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return mapError(err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	q := r.queries.WithTx(tx)
	if err := q.LockRelationTarget(ctx, core.RelationTargetLockKey("translation-groups", 0)); err != nil {
		return mapError(err)
	}
	if err := fn(NewDocuments(r.pool, q)); err != nil {
		return err
	}
	return mapError(tx.Commit(ctx))
}

// FreePathNumber returns the lowest free number of a document path (1: the
// path itself, 2: path-2 ...).
func (r *Documents) FreePathNumber(ctx context.Context, path string) (int64, error) {
	number, err := r.queries.FreeDocumentPathNumber(ctx, path)
	if err != nil {
		return 0, mapError(err)
	}
	return number, nil
}
