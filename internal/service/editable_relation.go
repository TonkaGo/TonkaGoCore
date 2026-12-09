package service

import (
	"context"
	"fmt"

	"github.com/tonkago/tonkago/internal/core"
)

type relationObjectLookup interface {
	Get(context.Context, core.UserAccess, int64) (*core.Object, error)
}

func (s *DocumentService) SetRelationObjects(objects relationObjectLookup) {
	s.relationObjects = objects
}

func (s *DocumentService) validateRelationEditables(ctx context.Context, access core.UserAccess, editables []core.DocumentEditable) error {
	for _, editable := range editables {
		if editable.Type != core.EditableTypeRelation && editable.Type != core.EditableTypeRelations {
			continue
		}
		targets, err := core.EditableRelations(editable.Type, editable.Data)
		if err != nil {
			return fmt.Errorf("%w: Relation %q: %v", core.ErrInvalid, editable.Name, err)
		}
		for _, target := range targets {
			switch target.Type {
			case core.ElementKindDocument:
				document, err := s.documents.Get(ctx, target.ID)
				if err != nil {
					return fmt.Errorf("load relation document: %w", err)
				}
				if document == nil || document.Type == core.DocumentTypeFolder {
					return fmt.Errorf("%w: Relation %q: Dokument existiert nicht", core.ErrInvalid, editable.Name)
				}
				if err := requireRight(access, core.ElementDocument, document.Path, core.RightView); err != nil {
					return err
				}
			case core.ElementKindAsset:
				if s.brickAssets == nil {
					return fmt.Errorf("relation asset lookup unavailable")
				}
				asset, err := s.brickAssets.Get(ctx, access, target.ID)
				if err != nil {
					return fmt.Errorf("load relation asset: %w", err)
				}
				if asset == nil || asset.Type == core.AssetTypeFolder {
					return fmt.Errorf("%w: Relation %q: Asset existiert nicht", core.ErrInvalid, editable.Name)
				}
			case core.ElementKindObject:
				if s.relationObjects == nil {
					return fmt.Errorf("relation object lookup unavailable")
				}
				object, err := s.relationObjects.Get(ctx, access, target.ID)
				if err != nil {
					return fmt.Errorf("load relation object: %w", err)
				}
				if object == nil || object.Type != core.ObjectTypeObject || object.ClassID == nil {
					return fmt.Errorf("%w: Relation %q: Objekt existiert nicht", core.ErrInvalid, editable.Name)
				}
			}
		}
	}
	return nil
}
