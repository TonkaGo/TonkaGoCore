package store

// Dependencies persistence: requires/required-by edges computed from
// the relations mirror and the document link targets.

import (
	"context"
	"encoding/json"
	"fmt"
	"strconv"

	"github.com/tonkago/tonkago/internal/core"
	"github.com/tonkago/tonkago/internal/store/sqlc"
)

// Dependencies computes the dependency graph of an element.
type Dependencies struct {
	queries   *sqlc.Queries
	documents *Documents
	assets    *Assets
	objects   *Objects
	bricks    interface{ Types() []core.BrickType }
}

// SetBrickTypes configures manifest-defined folder references.
func (r *Dependencies) SetBrickTypes(bricks interface{ Types() []core.BrickType }) {
	r.bricks = bricks
}

func (r *Dependencies) brickFolderSettings() ([]byte, error) {
	type folderSetting struct {
		Type  string `json:"type"`
		Field string `json:"field"`
	}
	settings := []folderSetting{}
	if r.bricks != nil {
		for _, brick := range r.bricks.Types() {
			for _, setting := range brick.Settings {
				if setting.Type == "asset_folder" {
					settings = append(settings, folderSetting{Type: brick.Key, Field: setting.Name})
				}
			}
		}
	}
	return json.Marshal(settings)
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
		// Link targets: the element itself points to them.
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
		relations, err := r.queries.DependencyEditableRelationsRequires(ctx, id)
		if err != nil {
			return nil, fmt.Errorf("list editable relations: %w", mapError(err))
		}
		for _, relation := range relations {
			targetID, err := strconv.ParseInt(relation.TargetID, 10, 64)
			if err != nil || targetID < 1 {
				return nil, fmt.Errorf("invalid editable relation ID %q", relation.TargetID)
			}
			edges = append(edges, core.DependencyEdge{
				Kind: "requires", TargetKind: relation.TargetType, TargetID: targetID, FieldName: relation.Name,
			})
		}
		snippets, err := r.queries.DependencyEditableSnippetsRequires(ctx, id)
		if err != nil {
			return nil, fmt.Errorf("list snippet dependencies: %w", mapError(err))
		}
		for _, targetID := range snippets {
			edges = append(edges, core.DependencyEdge{
				Kind: "requires", TargetKind: core.ElementKindDocument, TargetID: targetID,
			})
		}
		// Editables reference assets (image editable, gallery brick —
		// flat rows and nested brick payloads alike).
		refs, err := r.queries.DependencyDocumentEditableAssetRefs(ctx, id)
		if err != nil {
			return nil, mapError(err)
		}
		for _, ref := range refs {
			if assetID, ok := ref.(string); ok && assetID != "" {
				var parsed int64
				if _, scanErr := fmt.Sscanf(assetID, "%d", &parsed); scanErr == nil && parsed > 0 {
					edges = append(edges, core.DependencyEdge{Kind: "requires", TargetKind: core.ElementKindAsset, TargetID: parsed})
				}
			}
		}
		settings, err := r.brickFolderSettings()
		if err != nil {
			return nil, fmt.Errorf("encode brick folder settings: %w", err)
		}
		folders, err := r.queries.DependencyBrickFolderRequires(ctx, sqlc.DependencyBrickFolderRequiresParams{
			Settings: settings, SourceDocumentID: id,
		})
		if err != nil {
			return nil, fmt.Errorf("list brick folder dependencies: %w", mapError(err))
		}
		for _, folder := range folders {
			raw := string(folder.AssetID)
			assetID, err := strconv.ParseInt(raw, 10, 64)
			if err != nil || assetID < 1 {
				return nil, fmt.Errorf("invalid brick folder dependency %q", raw)
			}
			edges = append(edges, core.DependencyEdge{
				Kind: "requires", TargetKind: core.ElementKindAsset, TargetID: assetID, FieldName: folder.Name,
			})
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
	relations, err := r.queries.DependencyEditableRelationsRequiredBy(ctx, sqlc.DependencyEditableRelationsRequiredByParams{
		TargetType: kind, TargetID: strconv.FormatInt(id, 10),
	})
	if err != nil {
		return nil, fmt.Errorf("list editable dependents: %w", mapError(err))
	}
	for _, relation := range relations {
		edges = append(edges, core.DependencyEdge{
			Kind: "required_by", TargetKind: core.ElementKindDocument,
			TargetID: relation.ID, TargetPath: relation.Path, FieldName: relation.Name,
		})
	}
	if kind == core.ElementKindDocument {
		snippets, err := r.queries.DependencyEditableSnippetsRequiredBy(ctx, strconv.FormatInt(id, 10))
		if err != nil {
			return nil, fmt.Errorf("list snippet dependents: %w", mapError(err))
		}
		for _, snippet := range snippets {
			edges = append(edges, core.DependencyEdge{
				Kind: "required_by", TargetKind: core.ElementKindDocument,
				TargetID: snippet.ID, TargetPath: snippet.Path, FieldName: snippet.Name,
			})
		}
	}
	// Document editables referencing this asset (image editable and
	// gallery brick payloads, live and working draft).
	if kind == core.ElementKindAsset {
		editableRows, err := r.queries.DependencyRequiredByEditables(ctx, strconv.FormatInt(id, 10))
		if err != nil {
			return nil, mapError(err)
		}
		for _, row := range editableRows {
			edges = append(edges, core.DependencyEdge{
				Kind: "required_by", TargetKind: core.ElementKindDocument,
				TargetID: row.ID, TargetPath: row.Path, FieldName: row.Name,
			})
		}
		settings, err := r.brickFolderSettings()
		if err != nil {
			return nil, fmt.Errorf("encode brick folder settings: %w", err)
		}
		folders, err := r.queries.DependencyBrickFolderRequiredBy(ctx, sqlc.DependencyBrickFolderRequiredByParams{
			Settings: settings, AssetID: strconv.FormatInt(id, 10),
		})
		if err != nil {
			return nil, fmt.Errorf("list brick folder dependents: %w", mapError(err))
		}
		for _, row := range folders {
			edges = append(edges, core.DependencyEdge{
				Kind: "required_by", TargetKind: core.ElementKindDocument,
				TargetID: row.ID, TargetPath: row.Path, FieldName: row.Name,
			})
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
