package service

import (
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"slices"

	"github.com/TonkaGo/TonkaGoCore/internal/core"
	"github.com/TonkaGo/TonkaGoCore/internal/core/fields"
	"github.com/TonkaGo/TonkaGoCore/internal/core/versioning"
)

// ObjectRow is one object of an import: ID updates an existing object,
// otherwise Key is created below ParentPath ("" or "/" is the root).
type ObjectRow struct {
	ID         int64
	ParentPath string
	Key        string
	Data       map[string]any
	Publish    bool
}

// ObjectRowResult tells what a row did or, in a dry run, would do.
type ObjectRowResult struct {
	ID      int64
	Path    string
	Action  string // "create", "update" or "unchanged"
	Changed []string
}

// ImportObjectRow creates or updates one object with the rights of the
// user. Only the given fields change and, in localized fields, only the
// given languages. The row is checked completely before anything is
// written, including the publish rules when Publish is set; a dry run
// stops after that check. Locked fields stay protected.
func (s *ObjectService) ImportObjectRow(ctx context.Context, access core.UserAccess, userID int64, classKey string, row ObjectRow, dryRun bool) (ObjectRowResult, error) {
	ctx = WithStudioWrite(ctx, false)
	class, err := s.classes.GetByKey(ctx, classKey)
	if err != nil {
		return ObjectRowResult{}, err
	}
	if class == nil {
		return ObjectRowResult{}, fmt.Errorf("%w: Class %s not found", core.ErrNotFound, classKey)
	}
	definition, err := ParsedDefinition(*class)
	if err != nil {
		return ObjectRowResult{}, err
	}
	values, err := s.normalizeImportValues(ctx, definition, row.Data)
	if err != nil {
		return ObjectRowResult{}, err
	}
	if row.ID > 0 {
		return s.importUpdate(ctx, access, userID, class, definition, row, values, dryRun)
	}
	return s.importCreate(ctx, access, userID, class, row, values, dryRun)
}

// normalizeImportValues brings the values into their stored form, so that
// they compare with the stored data.
func (s *ObjectService) normalizeImportValues(ctx context.Context, definition fields.ClassDefinition, data map[string]any) (map[string]any, error) {
	normalized, err := fields.ValidateDraftObjectData(s.resolveOptionsProviders(ctx, definition), data, nil)
	if err != nil {
		return nil, err
	}
	// Through JSON, because the write path validates decoded values again.
	encoded, err := json.Marshal(normalized)
	if err != nil {
		return nil, fmt.Errorf("encode import values: %w", err)
	}
	all, _ := decodeWithNumbers(encoded).(map[string]any)
	values := make(map[string]any, len(data))
	for name := range data {
		if value, ok := all[name]; ok {
			values[name] = value
		}
	}
	return values, nil
}

func (s *ObjectService) importUpdate(ctx context.Context, access core.UserAccess, userID int64, class *core.ObjectClass, definition fields.ClassDefinition, row ObjectRow, values map[string]any, dryRun bool) (ObjectRowResult, error) {
	object, err := s.objects.Get(ctx, row.ID)
	if err != nil {
		return ObjectRowResult{}, err
	}
	// Outside the view rights an object looks like a missing one.
	if object == nil || !access.Allows(core.ElementObject, object.Path, core.RightView) {
		return ObjectRowResult{}, fmt.Errorf("%w: Object not found", core.ErrNotFound)
	}
	if object.ClassID == nil || *object.ClassID != class.ID {
		return ObjectRowResult{}, fmt.Errorf("%w: Object does not belong to class %s", core.ErrInvalid, class.Key)
	}
	// own is what the object stores itself, visible what it shows.
	stored, err := s.workingState(ctx, object)
	if err != nil {
		return ObjectRowResult{}, err
	}
	own, _ := decodeWithNumbers(stored).(map[string]any)
	dropRemovedFields(definition, own)
	visible := own
	var inherited *InheritedWorkingState
	if object.InheritParent {
		working, err := s.InheritedWorkingState(ctx, access, object.ID)
		if err != nil {
			return ObjectRowResult{}, err
		}
		inherited = &working
		own, visible = working.Overrides, working.EffectiveData
	}
	result := ObjectRowResult{ID: object.ID, Path: object.Path, Action: "unchanged"}
	patches := map[string]any{}
	for i := range definition.Fields {
		field := &definition.Fields[i]
		value, given := values[field.Name]
		if !given {
			continue
		}
		merged, shown := value, value
		if languages, ok := value.(map[string]any); ok && field.Localized {
			merged = mergedLanguages(own[field.Name], languages)
			shown = mergedLanguages(visible[field.Name], languages)
		}
		if sameJSON(visible[field.Name], shown) {
			continue
		}
		if field.StudioLocked() {
			return result, fmt.Errorf("%w: Field %s is locked and can only be changed in admin mode", core.ErrInvalid, field.Name)
		}
		patches[field.Name] = merged
		result.Changed = append(result.Changed, field.Name)
	}
	publish := row.Publish && (len(patches) > 0 || !object.Published)
	if len(patches) == 0 && !publish {
		return result, nil
	}
	result.Action = "update"
	data := map[string]any{}
	maps.Copy(data, own)
	maps.Copy(data, patches)
	if err := s.checkImportWrite(ctx, access, userID, object, definition, data, inherited, publish); err != nil || dryRun {
		return result, err
	}
	if len(patches) > 0 {
		if _, err := s.Patch(ctx, access, userID, object.ID, patches, -1); err != nil {
			return result, err
		}
	}
	if publish {
		_, err = s.Publish(ctx, access, userID, object.ID, -1)
	}
	return result, err
}

// checkImportWrite runs the checks of Patch and Publish without writing.
func (s *ObjectService) checkImportWrite(ctx context.Context, access core.UserAccess, userID int64, object *core.Object, definition fields.ClassDefinition, data map[string]any, inherited *InheritedWorkingState, publish bool) error {
	if err := requireRight(access, core.ElementObject, object.Path, core.RightSave); err != nil {
		return err
	}
	if object.Locked {
		return fmt.Errorf("%w: The object is write-protected", core.ErrConflict)
	}
	kinds := []string{versioning.KindSave}
	if publish {
		if err := requireRight(access, core.ElementObject, object.Path, core.RightPublish); err != nil {
			return err
		}
		kinds = append(kinds, versioning.KindPublish)
	}
	if inherited == nil {
		if err := requireSupportedObjectWrite(object); err != nil {
			return err
		}
	}
	return s.checkImportData(ctx, access, userID, object.ID, definition, data, inherited, kinds)
}

// checkImportData validates the data as a draft and, when asked for, with
// the publish rules. It works on copies and writes nothing.
func (s *ObjectService) checkImportData(ctx context.Context, access core.UserAccess, userID, objectID int64, definition fields.ClassDefinition, data map[string]any, inherited *InheritedWorkingState, kinds []string) error {
	for _, kind := range kinds {
		command := core.ObjectVersionCommand{UserID: userID, ObjectID: objectID, Kind: kind, BaseVersion: -1}
		var err error
		if inherited != nil {
			parentData := inherited.parentData
			if kind == versioning.KindPublish {
				// Publishing works with the published values of the parents.
				if parentData, err = publishedInheritance(ctx, inherited.chain[1:], definition); err != nil {
					return err
				}
			}
			_, err = s.prepareInheritedCommand(ctx, access, definition, parentData, maps.Clone(data), command)
		} else {
			_, err = s.prepareCommand(ctx, access, definition, maps.Clone(data), command)
		}
		if err != nil {
			return err
		}
	}
	return nil
}

func (s *ObjectService) importCreate(ctx context.Context, access core.UserAccess, userID int64, class *core.ObjectClass, row ObjectRow, values map[string]any, dryRun bool) (ObjectRowResult, error) {
	result := ObjectRowResult{Action: "create", Changed: slices.Sorted(maps.Keys(values))}
	var parentID *int64
	if row.ParentPath != "" && row.ParentPath != "/" {
		parent, err := s.objects.GetByPath(ctx, row.ParentPath)
		if err != nil {
			return result, err
		}
		if parent == nil || !access.Allows(core.ElementObject, parent.Path, core.RightView) {
			return result, fmt.Errorf("%w: Parent path %s not found", core.ErrNotFound, row.ParentPath)
		}
		parentID = &parent.ID
	}
	creation, err := s.prepareCreate(ctx, access, parentID, row.Key, class.Key, values)
	if err != nil {
		return result, err
	}
	result.Path = creation.path
	existing, err := s.objects.GetByPath(ctx, creation.path)
	if err != nil {
		return result, err
	}
	if existing != nil {
		return result, fmt.Errorf("%w: %s already exists", core.ErrConflict, creation.path)
	}
	// The new object as the write checks see it.
	object := &core.Object{Path: creation.path, Type: core.ObjectTypeObject, ClassID: &class.ID}
	var inherited *InheritedWorkingState
	if creation.inherits {
		working, err := s.InheritedWorkingState(ctx, access, *parentID)
		if err != nil {
			return result, err
		}
		// The chain starts with the new object, which has no snapshot yet.
		chain := append([]core.ObjectInheritanceSnapshot{{Object: *object}}, working.chain...)
		inherited = &InheritedWorkingState{parentData: working.EffectiveData, chain: chain}
	}
	if err := s.checkImportCreate(ctx, access, userID, object, creation.definition, values, inherited, row.Publish); err != nil || dryRun {
		return result, err
	}
	created, err := s.createObject(ctx, access, &userID, parentID, row.Key, class.Key, values, 0)
	if err != nil {
		return result, err
	}
	result.ID, result.Path = created.ID, created.Path
	if row.Publish {
		_, err = s.Publish(ctx, access, userID, created.ID, -1)
	}
	return result, err
}

// checkImportCreate checks a new object; creating needs the create right
// (checked by prepareCreate), not the save right.
func (s *ObjectService) checkImportCreate(ctx context.Context, access core.UserAccess, userID int64, object *core.Object, definition fields.ClassDefinition, values map[string]any, inherited *InheritedWorkingState, publish bool) error {
	kinds := []string{versioning.KindSave}
	if publish {
		if err := requireRight(access, core.ElementObject, object.Path, core.RightPublish); err != nil {
			return err
		}
		kinds = append(kinds, versioning.KindPublish)
	}
	return s.checkImportData(ctx, access, userID, 0, definition, values, inherited, kinds)
}

func mergedLanguages(stored any, languages map[string]any) map[string]any {
	merged := map[string]any{}
	if existing, ok := stored.(map[string]any); ok {
		maps.Copy(merged, existing)
	}
	maps.Copy(merged, languages)
	return merged
}
