package store

// Dependencies persistence: requires/required-by edges computed from
// the relations mirror and the document link targets.

import (
	"context"

	"github.com/tonkago/tonkago/internal/core"
	"github.com/tonkago/tonkago/internal/store/sqlc"
)

// Dependencies computes the dependency graph of an element.
type Dependencies struct {
	queries   *sqlc.Queries
	documents *Documents
	assets    *Assets
	objects   *Objects
}

func NewDependencies(queries *sqlc.Queries, documents *Documents, assets *Assets, objects *Objects) *Dependencies {
	return &Dependencies{queries: queries, documents: documents, assets: assets, objects: objects}
}

// Requires lists the elements an element points to (relations for
// objects, link targets for documents). Assets currently hold no
// outgoing edges.
func (r *Dependencies) Requires(ctx context.Context, kind string, id int64) ([]core.DependencyEdge, error) {
	edges := []core.DependencyEdge{}
	if kind == core.ElementKindObject {
		rows, err := r.queries.DependencyRequiresFromRelations(ctx, sqlc.DependencyRequiresFromRelationsParams{
			SourceType: core.ElementKindObject,
			SourceID:   id,
		})
		if err != nil {
			return nil, mapError(err)
		}
		for _, row := range rows {
			edges = append(edges, core.DependencyEdge{
				Kind:       "requires",
				TargetKind: row.TargetType,
				TargetID:   row.TargetID,
				FieldName:  row.FieldName,
			})
		}
		return edges, nil
	}
	if kind == core.ElementKindDocument {
		rows, err := r.queries.DependencyDocumentLinks(ctx)
		if err != nil {
			return nil, mapError(err)
		}
		for _, row := range rows {
			if row.LinkDocumentID != nil && *row.LinkDocumentID == id {
				edges = append(edges, core.DependencyEdge{Kind: "requires", TargetKind: core.ElementKindDocument, TargetID: id})
			}
		}
		// Links: the element itself points to its targets.
		document, err := r.documents.Get(ctx, id)
		if err != nil {
			return nil, mapError(err)
		}
		if document != nil {
			if document.LinkDocumentID != nil {
				edges = append(edges, core.DependencyEdge{Kind: "requires", TargetKind: core.ElementKindDocument, TargetID: *document.LinkDocumentID})
			}
			if document.LinkAssetID != nil {
				edges = append(edges, core.DependencyEdge{Kind: "requires", TargetKind: core.ElementKindAsset, TargetID: *document.LinkAssetID})
			}
		}
	}
	return edges, nil
}

// RequiredBy lists the elements that reference this element (relation
// mirror, document links, objects' link edges).
func (r *Dependencies) RequiredBy(ctx context.Context, kind string, id int64) ([]core.DependencyEdge, error) {
	edges := []core.DependencyEdge{}
	rows, err := r.queries.DependencyRequiredByViaRelations(ctx, sqlc.DependencyRequiredByViaRelationsParams{
		TargetType: kind,
		TargetID:   id,
	})
	if err != nil {
		return nil, mapError(err)
	}
	for _, row := range rows {
		edges = append(edges, core.DependencyEdge{
			Kind:       "required_by",
			TargetKind: row.SourceType,
			TargetID:   row.SourceID,
			FieldName:  row.FieldName,
		})
	}
	// Documents linking to this element by ID.
	linkRows, err := r.queries.DependencyDocumentLinks(ctx)
	if err != nil {
		return nil, mapError(err)
	}
	for _, row := range linkRows {
		if kind == core.ElementKindDocument && row.LinkDocumentID != nil && *row.LinkDocumentID == id {
			edges = append(edges, core.DependencyEdge{Kind: "required_by", TargetKind: core.ElementKindDocument, TargetID: row.ID, TargetPath: row.Path})
		}
		if kind == core.ElementKindAsset && row.LinkAssetID != nil && *row.LinkAssetID == id {
			edges = append(edges, core.DependencyEdge{Kind: "required_by", TargetKind: core.ElementKindDocument, TargetID: row.ID, TargetPath: row.Path})
		}
	}
	return edges, nil
}

// pathOf resolves one element path for the edge listing.
func (r *Dependencies) pathOf(ctx context.Context, kind string, id int64) string {
	switch kind {
	case core.ElementKindDocument:
		if document, err := r.documents.Get(ctx, id); err == nil && document != nil {
			return document.Path
		}
	case core.ElementKindAsset:
		if asset, err := r.assets.Get(ctx, id); err == nil && asset != nil {
			return asset.Path
		}
	case core.ElementKindObject:
		if object, err := r.objects.Get(ctx, id); err == nil && object != nil {
			return object.Path
		}
	}
	return ""
}

// WithPaths resolves the target paths of edges that lack one.
func (r *Dependencies) WithPaths(ctx context.Context, edges []core.DependencyEdge) []core.DependencyEdge {
	for index := range edges {
		if edges[index].TargetPath == "" {
			edges[index].TargetPath = r.pathOf(ctx, edges[index].TargetKind, edges[index].TargetID)
		}
	}
	return edges
}
