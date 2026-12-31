package service

import (
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"sort"

	"github.com/TonkaGo/TonkaGoCore/internal/core"
	"github.com/TonkaGo/TonkaGoCore/internal/core/fields"
)

// checkRelations enforces allowed_classes (ARCHITECTURE.md §7) and
// returns the relations to mirror.
func (s *ObjectService) checkRelations(ctx context.Context, access core.UserAccess, class fields.ClassDefinition, data map[string]any) ([]core.Relation, error) {
	var relations []core.Relation
	for i := range class.Fields {
		field := &class.Fields[i]
		value, present := data[field.Name]
		if !present {
			continue
		}
		var found []core.Relation
		var err error
		switch field.FieldType {
		case fields.FieldRelation, fields.FieldRelations, fields.FieldAsset, fields.FieldAssets:
			found, err = s.relationFieldChecks(ctx, access, field, value)
		case fields.FieldCollection:
			values := []any{value}
			if field.Localized {
				values = values[:0]
				localized := value.(map[string]any)
				languages := make([]string, 0, len(localized))
				for language := range localized {
					languages = append(languages, language)
				}
				sort.Strings(languages)
				for _, language := range languages {
					values = append(values, localized[language])
				}
			}
			for _, entry := range values {
				var collectionFound []core.Relation
				collectionFound, err = s.collectionRelations(ctx, access, field, entry)
				if err != nil {
					break
				}
				found = append(found, collectionFound...)
			}
		}
		if err != nil {
			return nil, err
		}
		relations = append(relations, found...)
	}
	seen := make(map[core.Relation]bool)
	unique := relations[:0]
	for _, relation := range relations {
		key := relation
		key.Position = 0
		if !seen[key] {
			seen[key] = true
			unique = append(unique, relation)
		}
	}
	return unique, nil
}

// collectionRelations mirrors the relations inside field collection
// entries; the field name carries the path
// "<collectionField>.<entryField>".
func (s *ObjectService) collectionRelations(ctx context.Context, access core.UserAccess, field *fields.FieldDefinition, value any) ([]core.Relation, error) {
	if s.collections == nil {
		return nil, nil
	}
	entries, ok := value.([]any)
	if !ok {
		return nil, fmt.Errorf("%w: invalid field collection %q", core.ErrInvalid, field.Name)
	}
	var relations []core.Relation
	for _, entryAny := range entries {
		entry, ok := entryAny.(map[string]any)
		if !ok {
			continue
		}
		entryType, _ := entry["type"].(string)
		collection, err := s.collections.Get(ctx, entryType)
		if err != nil {
			return nil, fmt.Errorf("load field collection %q: %w", entryType, err)
		}
		if collection == nil {
			return nil, fmt.Errorf("%w: Field collection %q is not defined", core.ErrInvalid, entryType)
		}
		definition, err := fields.ParseClassDefinition(decodeWithNumbers(collection.Fields))
		if err != nil {
			return nil, fmt.Errorf("parse field collection %q: %w", entryType, err)
		}
		entryData, _ := entry["data"].(map[string]any)
		for j := range definition.Fields {
			entryField := &definition.Fields[j]
			entryValue, present := entryData[entryField.Name]
			if !present {
				continue
			}
			nested := *entryField
			nested.Name = field.Name + "." + entryField.Name
			var found []core.Relation
			switch entryField.FieldType {
			case fields.FieldRelation, fields.FieldRelations, fields.FieldAsset, fields.FieldAssets:
				found, err = s.relationFieldChecks(ctx, access, &nested, entryValue)
			}
			if err != nil {
				return nil, err
			}
			relations = append(relations, found...)
		}
	}
	return relations, nil
}

func (s *ObjectService) relationFieldChecks(ctx context.Context, access core.UserAccess, field *fields.FieldDefinition, value any) ([]core.Relation, error) {
	values := []any{value}
	if field.Localized {
		localized, ok := value.(map[string]any)
		if !ok {
			return nil, fmt.Errorf("%w: invalid relation in field %q", core.ErrInvalid, field.Name)
		}
		languages := make([]string, 0, len(localized))
		for language := range localized {
			languages = append(languages, language)
		}
		sort.Strings(languages)
		values = values[:0]
		for _, language := range languages {
			values = append(values, localized[language])
		}
	}
	var result []core.Relation
	for _, entry := range values {
		ids := []any{entry}
		if field.FieldType == fields.FieldRelations || field.FieldType == fields.FieldAssets {
			var ok bool
			ids, ok = entry.([]any)
			if !ok {
				return nil, fmt.Errorf("%w: invalid relation in field %q", core.ErrInvalid, field.Name)
			}
		}
		found, err := s.relationChecks(ctx, access, field, ids)
		if err != nil {
			return nil, err
		}
		result = append(result, found...)
	}
	return result, nil
}

func (s *ObjectService) relationChecks(ctx context.Context, access core.UserAccess, field *fields.FieldDefinition, ids []any) ([]core.Relation, error) {
	var relations []core.Relation
	// Each distinct target is loaded/checked once, however often it
	// appears in the list (positions stay intact for the mirror).
	checked := map[string]bool{}
	for position, id := range ids {
		targetType := core.RelationTargetObject
		if field.FieldType == fields.FieldAsset || field.FieldType == fields.FieldAssets {
			targetType = core.RelationTargetAsset
		}
		if typed, ok := id.(map[string]any); ok {
			targetType, _ = typed["type"].(string)
			id = typed["id"]
		}
		targetID, ok := id.(int64)
		if !ok {
			return nil, fmt.Errorf("%w: invalid relation in field %q", core.ErrInvalid, field.Name)
		}
		dedupeKey := targetType + "/" + fmt.Sprintf("%d", targetID)
		alreadyChecked := checked[dedupeKey]
		checked[dedupeKey] = true
		relation := core.Relation{
			FieldName:  field.Name,
			TargetType: targetType,
			TargetID:   targetID,
			Position:   position,
		}
		if field.FieldType != fields.FieldAsset && field.FieldType != fields.FieldAssets && len(field.Allowed) > 0 && !containsString(field.Allowed, targetType) {
			return nil, fmt.Errorf("%w: Element type %q is not allowed in field %q", core.ErrInvalid, targetType, field.Name)
		}
		if targetType == core.RelationTargetAsset {
			if !alreadyChecked {
				if err := s.checkAssetRelation(ctx, access, field, targetID); err != nil {
					return nil, err
				}
			}
			relations = append(relations, relation)
			continue
		}
		if targetType == core.RelationTargetDocument {
			if !alreadyChecked {
				if err := s.checkDocumentRelation(ctx, access, field, targetID); err != nil {
					return nil, err
				}
			}
			relations = append(relations, relation)
			continue
		}
		if targetType != core.RelationTargetObject {
			return nil, fmt.Errorf("%w: invalid relation type %q", core.ErrInvalid, targetType)
		}
		if !alreadyChecked {
			target, err := s.objects.Get(ctx, targetID)
			if err != nil {
				return nil, fmt.Errorf("load relation target %d in field %q: %w", targetID, field.Name, err)
			}
			if target == nil || target.Type != core.ObjectTypeObject || target.ClassID == nil {
				return nil, fmt.Errorf("%w: Object %d in field %q does not exist", core.ErrInvalid, targetID, field.Name)
			}
			if err := requireRight(access, core.ElementObject, target.Path, core.RightView); err != nil {
				return nil, err
			}
			if len(field.AllowedClasses) > 0 {
				class, err := s.classes.Get(ctx, *target.ClassID)
				if err != nil {
					return nil, fmt.Errorf("load class of relation target %d: %w", targetID, err)
				}

				if class == nil || (!containsString(field.AllowedClasses, class.Name) && !containsString(field.AllowedClasses, class.Key)) {
					return nil, fmt.Errorf("%w: Object %d in field %q does not have an allowed class", core.ErrInvalid, targetID, field.Name)
				}
			}
		}
		relations = append(relations, relation)
	}
	return relations, nil
}

func isTypedRelation(field fields.FieldDefinition, value map[string]any) bool {
	if field.FieldType != fields.FieldRelation {
		return false
	}
	kind, ok := value["type"].(string)
	return ok && (kind == core.RelationTargetObject || kind == core.RelationTargetAsset || kind == core.RelationTargetDocument)
}

func (s *ObjectService) checkAssetRelation(ctx context.Context, access core.UserAccess, field *fields.FieldDefinition, id int64) error {
	if s.assets == nil {
		return fmt.Errorf("asset relation lookup not configured")
	}
	target, err := s.assets.Get(ctx, id)
	if err != nil {
		return fmt.Errorf("load asset relation target %d: %w", id, err)
	}
	if target == nil || target.Type == core.AssetTypeFolder {
		return fmt.Errorf("%w: Asset %d in field %q does not exist", core.ErrInvalid, id, field.Name)
	}
	if err := requireRight(access, core.ElementAsset, target.Path, core.RightView); err != nil {
		return err
	}
	allowedTypes := field.AllowedAssetTypes
	if field.FieldType == fields.FieldAsset || field.FieldType == fields.FieldAssets {
		allowedTypes = field.Allowed
	}
	if len(allowedTypes) > 0 && !containsString(allowedTypes, target.Type) {
		return fmt.Errorf("%w: Asset %d in field %q does not have an allowed type", core.ErrInvalid, id, field.Name)
	}
	return nil
}

func (s *ObjectService) checkDocumentRelation(ctx context.Context, access core.UserAccess, field *fields.FieldDefinition, id int64) error {
	if s.documents == nil {
		return fmt.Errorf("document relation lookup not configured")
	}
	target, err := s.documents.Get(ctx, id)
	if err != nil {
		return fmt.Errorf("load document relation target %d: %w", id, err)
	}
	if target == nil || target.Type == core.DocumentTypeFolder {
		return fmt.Errorf("%w: Document %d in field %q does not exist", core.ErrInvalid, id, field.Name)
	}
	if err := requireRight(access, core.ElementDocument, target.Path, core.RightView); err != nil {
		return err
	}
	if len(field.AllowedDocumentTypes) > 0 && !containsString(field.AllowedDocumentTypes, target.Type) {
		return fmt.Errorf("%w: Document %d in field %q does not have an allowed type", core.ErrInvalid, id, field.Name)
	}
	return nil
}

func (s *ObjectService) mustClass(ctx context.Context, name string) (*core.ObjectClass, error) {
	class, err := s.classes.GetByName(ctx, name)
	if err != nil {
		return nil, err
	}
	// Fall back to the class key (unique identifier) when no class has
	// that name.
	if class == nil {
		class, err = s.classes.GetByKey(ctx, name)
		if err != nil {
			return nil, err
		}
	}
	if class == nil {
		return nil, fmt.Errorf("%w: unknown class %s", core.ErrNotFound, name)
	}
	return class, nil
}

func (s *ObjectService) mustObjectWithClass(ctx context.Context, objectID int64) (*core.Object, *fields.ClassDefinition, error) {
	object, err := s.objects.Get(ctx, objectID)
	if err != nil {
		return nil, nil, err
	}
	if object == nil {
		return nil, nil, core.ErrNotFound
	}
	if object.Type != core.ObjectTypeObject {
		return nil, nil, fmt.Errorf("%w: folders carry no content", core.ErrConflict)
	}
	if object.ClassID == nil {
		return nil, nil, fmt.Errorf("%w: object without class", core.ErrConflict)
	}
	class, err := s.classes.Get(ctx, *object.ClassID)
	if err != nil {
		return nil, nil, err
	}
	if class == nil {
		return nil, nil, fmt.Errorf("%w: class of object is gone", core.ErrNotFound)
	}
	definition, err := ParsedDefinition(*class)
	if err != nil {
		return nil, nil, err
	}
	return object, &definition, nil
}

// workingState returns the snapshot the editor would publish: the newest
// version if one exists, otherwise the live data.
func (s *ObjectService) workingState(ctx context.Context, object *core.Object) (json.RawMessage, error) {
	history, err := s.versions.List(ctx, core.ElementObject, object.ID)
	if err != nil {
		return nil, err
	}
	if len(history) > 0 {
		return history[0].Snapshot, nil
	}
	return object.Data, nil
}

// dropRemovedFields removes the values of fields that the class no longer has.
// Removing a field cleans the objects, but their versions still have the value
// and every write would refuse it as an unknown field.
func dropRemovedFields(definition fields.ClassDefinition, data map[string]any) {
	maps.DeleteFunc(data, func(name string, _ any) bool { return definition.Field(name) == nil })
}
