package service

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"

	"github.com/TonkaGo/TonkaGoCore/internal/core"
)

func (s *DocumentService) validateBrickElementSetting(ctx context.Context, access core.UserAccess, field core.BrickField, raw json.RawMessage) error {
	var ref struct {
		Type string `json:"type"`
		ID   int64  `json:"id"`
	}
	if err := json.Unmarshal(raw, &ref); err != nil || ref.ID < 1 {
		return fmt.Errorf("%w: ungültiges Element für %s", core.ErrInvalid, field.Name)
	}
	if len(field.Allowed) > 0 && !slices.Contains(field.Allowed, ref.Type) {
		return fmt.Errorf("%w: Elementart für %s nicht erlaubt", core.ErrInvalid, field.Name)
	}
	var subtype string
	switch ref.Type {
	case "asset":
		if s.brickAssets == nil {
			return fmt.Errorf("brick asset lookup unavailable")
		}
		asset, err := s.brickAssets.Get(ctx, access, ref.ID)
		if err != nil {
			return fmt.Errorf("load brick element asset: %w", err)
		}
		if asset == nil {
			return fmt.Errorf("%w: Asset für %s nicht gefunden", core.ErrInvalid, field.Name)
		}
		subtype = asset.Type
		if len(field.AllowedAssetTypes) > 0 && !slices.Contains(field.AllowedAssetTypes, subtype) {
			return fmt.Errorf("%w: Asset-Typ für %s nicht erlaubt", core.ErrInvalid, field.Name)
		}
	case "document":
		document, err := s.Get(ctx, access, ref.ID)
		if err != nil {
			return fmt.Errorf("load brick element document: %w", err)
		}
		if document == nil {
			return fmt.Errorf("%w: Dokument für %s nicht gefunden", core.ErrInvalid, field.Name)
		}
		subtype = document.Type
		if len(field.AllowedDocumentTypes) > 0 && !slices.Contains(field.AllowedDocumentTypes, subtype) {
			return fmt.Errorf("%w: Dokumenttyp für %s nicht erlaubt", core.ErrInvalid, field.Name)
		}
	case "object":
		if s.brickObjects == nil {
			return fmt.Errorf("brick object lookup unavailable")
		}
		object, err := s.brickObjects.Get(ctx, access, ref.ID)
		if err != nil {
			return fmt.Errorf("load brick element object: %w", err)
		}
		if object == nil {
			return fmt.Errorf("%w: Objekt für %s nicht gefunden", core.ErrInvalid, field.Name)
		}
		subtype = object.Type
		if len(field.AllowedObjectTypes) > 0 && !slices.Contains(field.AllowedObjectTypes, subtype) {
			return fmt.Errorf("%w: Objekttyp für %s nicht erlaubt", core.ErrInvalid, field.Name)
		}
		if subtype == core.ObjectTypeObject && len(field.AllowedClasses) > 0 {
			if object.ClassID == nil {
				return fmt.Errorf("%w: Objektklasse für %s fehlt", core.ErrInvalid, field.Name)
			}
			if s.brickClasses == nil {
				return fmt.Errorf("brick class lookup unavailable")
			}
			class, err := s.brickClasses.Get(ctx, *object.ClassID)
			if err != nil {
				return fmt.Errorf("load brick element class: %w", err)
			}
			if class == nil || (!slices.Contains(field.AllowedClasses, class.Key) && !slices.Contains(field.AllowedClasses, class.Name)) {
				return fmt.Errorf("%w: Objektklasse für %s nicht erlaubt", core.ErrInvalid, field.Name)
			}
		}
	default:
		return fmt.Errorf("%w: ungültige Elementart für %s", core.ErrInvalid, field.Name)
	}
	return nil
}
