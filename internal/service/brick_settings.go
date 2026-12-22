package service

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"

	"github.com/TonkaGo/TonkaGoCore/internal/core"
)

// validateFlatReferences authorizes flat (non-area) references in
// snippet/renderlet/relation/image/video/pdf editables under the
// caller's access, like brick element settings do. Deleted targets
// degrade silently (the editor shows its placeholder/hint); existing
// targets outside the caller's view rights or of a wrong type are
// rejected so published pages cannot embed restricted content.
func (s *DocumentService) validateFlatReferences(ctx context.Context, access core.UserAccess, editables []core.DocumentEditable) error {
	for _, editable := range editables {
		// The client names the type, and version snapshots carry none:
		// a row of any other type is checked by the shape of its data,
		// so {object_id} saved as "input" cannot slip past.
		switch editable.Type {
		case "core/snippet", "core/renderlet", "core/relation", "core/relations", "core/image", "image", "core/video", "core/pdf":
		default:
			editable.Type = referenceShapeType(editable.Data)
		}
		switch editable.Type {
		case "core/snippet":
			id := editableReferenceID(editable.Data, "document_id")
			if id < 1 {
				continue
			}
			document, err := s.documents.Get(ctx, id)
			if err != nil {
				return err
			}
			if document == nil {
				continue
			}
			if document.Type != core.DocumentTypeSnippet {
				return fmt.Errorf("%w: Snippet-Ziel ist kein Snippet", core.ErrInvalid)
			}
			if err := requireRight(access, core.ElementDocument, document.Path, core.RightView); err != nil {
				return err
			}
		case "core/renderlet":
			if id := editableReferenceID(editable.Data, "document_id"); id >= 1 {
				document, err := s.documents.Get(ctx, id)
				if err != nil {
					return err
				}
				if document != nil {
					if document.Type == core.DocumentTypeFolder || document.Type == core.DocumentTypeEmail {
						return fmt.Errorf("%w: Renderlet-Zieltyp ist nicht erlaubt", core.ErrInvalid)
					}
					if err := requireRight(access, core.ElementDocument, document.Path, core.RightView); err != nil {
						return err
					}
				}
			} else if id := editableReferenceID(editable.Data, "object_id"); id >= 1 && s.brickObjects != nil {
				object, err := s.brickObjects.Get(ctx, access, id)
				if err != nil {
					return err
				}
				if object != nil && object.Type == core.ObjectTypeFolder {
					return fmt.Errorf("%w: Renderlet-Zieltyp ist nicht erlaubt", core.ErrInvalid)
				}
			}
		case "core/relation", "core/relations":
			if err := s.validateRelationTargets(ctx, access, editable); err != nil {
				return err
			}
		case "core/image", "image", "core/video", "core/pdf":
			id := editableReferenceID(editable.Data, "asset_id")
			if id < 1 || s.brickAssets == nil {
				continue
			}
			asset, err := s.brickAssets.Get(ctx, access, id)
			if err != nil {
				return err
			}
			if asset != nil && asset.Type == core.AssetTypeFolder {
				return fmt.Errorf("%w: Asset %d ist ein Ordner", core.ErrInvalid, id)
			}
		}
	}
	return nil
}

// referenceShapeType derives the reference check for an editable whose
// type carries none: document/object ids like a renderlet, an asset id
// like an image, value/values targets like relations.
func referenceShapeType(raw json.RawMessage) string {
	decoded := decodeEditableData(raw)
	switch {
	case decoded["document_id"] != nil || decoded["object_id"] != nil:
		return "core/renderlet"
	case decoded["asset_id"] != nil:
		return "core/image"
	case decoded["values"] != nil:
		return "core/relations"
	}
	if _, ok := decoded["value"].(map[string]any); ok {
		return "core/relation"
	}
	return ""
}

func (s *DocumentService) validateRelationTargets(ctx context.Context, access core.UserAccess, editable core.DocumentEditable) error {
	decoded := decodeEditableData(editable.Data)
	var raws []any
	if editable.Type == "core/relation" {
		if value, ok := decoded["value"]; ok && value != nil {
			raws = []any{value}
		}
	} else {
		raws, _ = decoded["values"].([]any)
	}
	for _, raw := range raws {
		target, ok := raw.(map[string]any)
		if !ok {
			continue
		}
		targetType, _ := target["type"].(string)
		id := referenceIDValue(target["id"])
		if id < 1 {
			continue
		}
		switch targetType {
		case core.RelationTargetDocument:
			document, err := s.documents.Get(ctx, id)
			if err != nil {
				return err
			}
			if document != nil {
				if document.Type == core.DocumentTypeFolder {
					return fmt.Errorf("%w: Relation-Ziel ist ein Ordner", core.ErrInvalid)
				}
				if err := requireRight(access, core.ElementDocument, document.Path, core.RightView); err != nil {
					return err
				}
			}
		case core.RelationTargetAsset:
			if s.brickAssets == nil {
				continue
			}
			asset, err := s.brickAssets.Get(ctx, access, id)
			if err != nil {
				return err
			}
			if asset != nil && asset.Type == core.AssetTypeFolder {
				return fmt.Errorf("%w: Relation-Ziel ist ein Ordner", core.ErrInvalid)
			}
		case core.RelationTargetObject:
			if s.brickObjects == nil {
				continue
			}
			object, err := s.brickObjects.Get(ctx, access, id)
			if err != nil {
				return err
			}
			if object != nil && object.Type == core.ObjectTypeFolder {
				return fmt.Errorf("%w: Relation-Ziel ist ein Ordner", core.ErrInvalid)
			}
		case "":
			continue
		default:
			return fmt.Errorf("%w: unbekannter Relationstyp %q", core.ErrInvalid, targetType)
		}
	}
	return nil
}

func decodeEditableData(data json.RawMessage) map[string]any {
	decoded := map[string]any{}
	decoder := json.NewDecoder(bytes.NewReader(normalizeEditableData(data)))
	decoder.UseNumber()
	if err := decoder.Decode(&decoded); err != nil {
		return decoded
	}
	return decoded
}

func editableReferenceID(data json.RawMessage, key string) int64 {
	return referenceIDValue(decodeEditableData(data)[key])
}

func referenceIDValue(raw any) int64 {
	switch typed := raw.(type) {
	case json.Number:
		id, err := typed.Int64()
		if err == nil {
			return id
		}
	case float64:
		return int64(typed)
	case int64:
		return typed
	case string:
		id, _ := strconv.ParseInt(strings.TrimSpace(typed), 10, 64)
		return id
	}
	return 0
}

func (s *DocumentService) validateBrickSettings(ctx context.Context, access core.UserAccess, editables []core.DocumentEditable) error {
	// Flat references are checked even without a brick registry.
	if err := s.validateFlatReferences(ctx, access, editables); err != nil {
		return err
	}
	if s.bricks == nil {
		return nil
	}
	for _, editable := range editables {
		if !strings.HasPrefix(editable.Name, "areas:") {
			continue
		}
		var area struct {
			Bricks []struct {
				Type string                     `json:"type"`
				Data map[string]json.RawMessage `json:"data"`
			} `json:"bricks"`
		}
		if err := json.Unmarshal(normalizeEditableData(editable.Data), &area); err != nil {
			return fmt.Errorf("%w: ungültiger Blockbereich %s", core.ErrInvalid, editable.Name)
		}
		for _, brick := range area.Bricks {
			definition, ok := s.bricks.Type(brick.Type)
			if !ok {
				continue
			}
			for _, field := range definition.Fields {
				if field.Type != "asset" && field.Type != "assetlist" {
					continue
				}
				raw, exists := brick.Data[field.Name]
				if !exists || string(raw) == "null" {
					continue
				}
				if err := s.validateBrickAssetField(ctx, access, field, raw); err != nil {
					return err
				}
			}
			for _, setting := range definition.Settings {
				raw, exists := brick.Data[setting.Name]
				if !exists || string(raw) == "null" {
					continue
				}
				if setting.Type == "assetlist" {
					if err := s.validateBrickAssetField(ctx, access, core.BrickField{Name: setting.Name, Type: "assetlist", AllowedAssetTypes: setting.AllowedAssetTypes}, raw); err != nil {
						return err
					}
					continue
				}
				if setting.Type == "element" {
					if err := s.validateBrickElementSetting(ctx, access, setting, raw); err != nil {
						return err
					}
					continue
				}

				var value string
				if err := json.Unmarshal(raw, &value); err != nil {
					return fmt.Errorf("%w: ungültige Block-Einstellung %s", core.ErrInvalid, setting.Name)
				}
				if value == "" {
					continue
				}
				switch setting.Type {
				case "select":
					valid := false
					for _, option := range setting.Options {
						if option.Value == value {
							valid = true
							break
						}
					}
					if !valid {
						return fmt.Errorf("%w: ungültige Auswahl für %s", core.ErrInvalid, setting.Name)
					}
				case "asset_folder":
					id, err := strconv.ParseInt(value, 10, 64)
					if err != nil || id < 1 {
						return fmt.Errorf("%w: ungültiger Asset-Ordner für %s", core.ErrInvalid, setting.Name)
					}
					if s.brickAssets == nil {
						return fmt.Errorf("brick asset lookup unavailable")
					}
					asset, err := s.brickAssets.Get(ctx, access, id)
					if err != nil {
						return fmt.Errorf("load brick asset folder: %w", err)
					}
					if asset == nil || asset.Type != core.AssetTypeFolder {
						return fmt.Errorf("%w: Asset-Ordner für %s nicht gefunden", core.ErrInvalid, setting.Name)
					}
					if err := requireRight(access, core.ElementAsset, asset.Path, core.RightList); err != nil {
						return err
					}
					if err := s.validateBrickFolderContents(ctx, access, id, setting.Recursive); err != nil {
						return err
					}
				case "thumbnail":
					if s.brickThumbnails == nil {
						return fmt.Errorf("brick thumbnail lookup unavailable")
					}

					config, err := s.brickThumbnails.GetByName(ctx, value)
					if err != nil {
						return fmt.Errorf("load brick thumbnail: %w", err)
					}
					if config == nil {
						return fmt.Errorf("%w: Thumbnail-Konfiguration für %s nicht gefunden", core.ErrInvalid, setting.Name)
					}
				}
			}
		}
	}
	return nil
}

func (s *DocumentService) validateBrickFolderContents(ctx context.Context, access core.UserAccess, folderID int64, recursive bool) error {
	pending := []int64{folderID}
	seen := map[int64]bool{folderID: true}
	for len(pending) > 0 {
		id := pending[0]
		pending = pending[1:]
		// Unfiltered listing: the check must see the children the
		// caller may not view (the public gallery renders them all).
		// The list right on each folder is checked by the caller and
		// below for subfolders.
		children, err := s.brickAssets.ListChildren(ctx, core.UserAccess{IsAdmin: true}, id)
		if err != nil {
			return fmt.Errorf("list brick asset folder: %w", err)
		}
		for _, child := range children {
			if child.Type == core.AssetTypeImage && !access.Allows(core.ElementAsset, child.Path, core.RightView) {
				return core.ErrForbidden
			}
			if recursive && child.Type == core.AssetTypeFolder {
				if !access.Allows(core.ElementAsset, child.Path, core.RightView) || !access.Allows(core.ElementAsset, child.Path, core.RightList) {
					return core.ErrForbidden
				}
				if seen[child.ID] {
					return fmt.Errorf("cycle in brick asset folders at %d", child.ID)
				}
				seen[child.ID] = true
				pending = append(pending, child.ID)
			}
		}
	}
	return nil
}
