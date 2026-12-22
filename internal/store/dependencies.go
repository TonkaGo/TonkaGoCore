package store

// Dependencies persistence: requires/required-by edges computed from
// the relations mirror and the document link targets.

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strconv"

	"github.com/TonkaGo/TonkaGoCore/internal/core"
	"github.com/TonkaGo/TonkaGoCore/internal/store/sqlc"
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

func (r *Dependencies) brickAssetFields() ([]byte, error) {
	type assetField struct {
		Type      string `json:"type"`
		Field     string `json:"field"`
		FieldType string `json:"field_type"`
	}
	fields := []assetField{}
	if r.bricks != nil {
		for _, brick := range r.bricks.Types() {
			for _, field := range slices.Concat(brick.Fields, brick.Settings) {
				if field.Type == "asset" || field.Type == "assetlist" {
					fields = append(fields, assetField{Type: brick.Key, Field: field.Name, FieldType: field.Type})
				}
			}
		}
	}
	return json.Marshal(fields)
}

func (r *Dependencies) brickElementSettings() ([]byte, error) {
	type setting struct {
		Type  string `json:"type"`
		Field string `json:"field"`
	}
	settings := []setting{}
	if r.bricks != nil {
		for _, brick := range r.bricks.Types() {
			for _, field := range brick.Settings {
				if field.Type == "element" {
					settings = append(settings, setting{Type: brick.Key, Field: field.Name})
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
		fields, err := r.brickAssetFields()
		if err != nil {
			return nil, fmt.Errorf("encode brick asset fields: %w", err)
		}
		assets, err := r.queries.DependencyBrickAssetRequires(ctx, sqlc.DependencyBrickAssetRequiresParams{
			Fields: fields, SourceDocumentID: id,
		})
		if err != nil {
			return nil, fmt.Errorf("list brick asset dependencies: %w", mapError(err))
		}
		for _, asset := range assets {
			raw := string(asset.AssetID)
			assetID, err := strconv.ParseInt(raw, 10, 64)
			if err != nil || assetID < 1 {
				return nil, fmt.Errorf("invalid brick asset dependency %q", raw)
			}
			edges = append(edges, core.DependencyEdge{
				Kind: "requires", TargetKind: core.ElementKindAsset, TargetID: assetID, FieldName: asset.Name,
			})
		}
		elementSettings, err := r.brickElementSettings()
		if err != nil {
			return nil, fmt.Errorf("encode brick element settings: %w", err)
		}
		elements, err := r.queries.DependencyBrickElementRequires(ctx, sqlc.DependencyBrickElementRequiresParams{
			Settings: elementSettings, SourceDocumentID: id,
		})
		if err != nil {
			return nil, fmt.Errorf("list brick element dependencies: %w", mapError(err))
		}
		for _, element := range elements {
			targetID, err := strconv.ParseInt(element.TargetID, 10, 64)
			if err != nil || targetID < 1 {
				return nil, fmt.Errorf("invalid brick element dependency %q", element.TargetID)
			}
			edges = append(edges, core.DependencyEdge{
				Kind: "requires", TargetKind: element.TargetType, TargetID: targetID, FieldName: element.Name,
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
	// Documents linking to this element by ID (filtered in SQL).
	var linkDocumentID, linkAssetID *int64
	if kind == core.ElementKindDocument {
		linkDocumentID = &id
	}
	if kind == core.ElementKindAsset {
		linkAssetID = &id
	}
	linkRows, err := r.queries.DependencyDocumentLinks(ctx, sqlc.DependencyDocumentLinksParams{
		DocumentID: linkDocumentID,
		AssetID:    linkAssetID,
	})
	if err != nil {
		return nil, mapError(err)
	}
	for _, row := range linkRows {
		edges = append(edges, core.DependencyEdge{Kind: "required_by", TargetKind: core.ElementKindDocument, TargetID: row.ID, TargetPath: row.Path})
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
		fields, err := r.brickAssetFields()
		if err != nil {
			return nil, fmt.Errorf("encode brick asset fields: %w", err)
		}
		assets, err := r.queries.DependencyBrickAssetRequiredBy(ctx, sqlc.DependencyBrickAssetRequiredByParams{
			Fields: fields, AssetID: strconv.FormatInt(id, 10),
		})
		if err != nil {
			return nil, fmt.Errorf("list brick asset dependents: %w", mapError(err))
		}
		for _, row := range assets {
			edges = append(edges, core.DependencyEdge{
				Kind: "required_by", TargetKind: core.ElementKindDocument,
				TargetID: row.ID, TargetPath: row.Path, FieldName: row.Name,
			})
		}
	}
	elementSettings, err := r.brickElementSettings()
	if err != nil {
		return nil, fmt.Errorf("encode brick element settings: %w", err)
	}
	elements, err := r.queries.DependencyBrickElementRequiredBy(ctx, sqlc.DependencyBrickElementRequiredByParams{
		Settings: elementSettings, TargetType: kind, TargetID: strconv.FormatInt(id, 10),
	})
	if err != nil {
		return nil, fmt.Errorf("list brick element dependents: %w", mapError(err))
	}
	for _, row := range elements {
		edges = append(edges, core.DependencyEdge{
			Kind: "required_by", TargetKind: core.ElementKindDocument,
			TargetID: row.ID, TargetPath: row.Path, FieldName: row.Name,
		})
	}
	return edges, nil
}

// SubtreeChild is one direct child as the dependencies store reports
// it for the delete guard's subtree walk.
type SubtreeChild struct {
	Kind string
	ID   int64
	Path string
}

// ListSubtreeChildren returns the direct children of an element for
// the delete guard's subtree walk.
func (r *Dependencies) ListSubtreeChildren(ctx context.Context, kind string, parentID int64) ([]SubtreeChild, error) {
	switch kind {
	case core.ElementKindDocument:
		if r.documents == nil {
			return nil, nil
		}
		children, err := r.documents.ListChildren(ctx, parentID)
		if err != nil {
			return nil, err
		}
		out := make([]SubtreeChild, 0, len(children))
		for _, child := range children {
			out = append(out, SubtreeChild{Kind: kind, ID: child.ID, Path: child.Path})
		}
		return out, nil
	case core.ElementKindAsset:
		if r.assets == nil {
			return nil, nil
		}
		children, err := r.assets.ListChildren(ctx, parentID)
		if err != nil {
			return nil, err
		}
		out := make([]SubtreeChild, 0, len(children))
		for _, child := range children {
			out = append(out, SubtreeChild{Kind: kind, ID: child.ID, Path: child.Path})
		}
		return out, nil
	case core.ElementKindObject:
		if r.objects == nil {
			return nil, nil
		}
		children, err := r.objects.ListChildren(ctx, parentID)
		if err != nil {
			return nil, err
		}
		out := make([]SubtreeChild, 0, len(children))
		for _, child := range children {
			out = append(out, SubtreeChild{Kind: kind, ID: child.ID, Path: child.Path})
		}
		return out, nil
	}
	return nil, nil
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

// GridTargets reads incoming links in bulk, including draft and live brick fields.
func (r *Dependencies) GridTargets(ctx context.Context, kind string) (map[int64]bool, error) {
	folders, err := r.brickFolderSettings()
	if err != nil {
		return nil, err
	}
	fields, err := r.brickAssetFields()
	if err != nil {
		return nil, err
	}
	elements, err := r.brickElementSettings()
	if err != nil {
		return nil, err
	}
	rows, err := r.queries.GridReferenceTargets(ctx, sqlc.GridReferenceTargetsParams{Kind: kind, Folders: folders, Fields: fields, Elements: elements})
	if err != nil {
		return nil, err
	}
	ids := make(map[int64]bool, len(rows))
	for _, raw := range rows {
		if id, e := strconv.ParseInt(raw, 10, 64); e == nil && id > 0 {
			ids[id] = true
		}
	}
	return ids, nil
}
