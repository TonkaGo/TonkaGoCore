package service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/TonkaGo/TonkaGoCore/internal/core"
	"github.com/TonkaGo/TonkaGoCore/internal/core/fields"
	"github.com/TonkaGo/TonkaGoCore/internal/core/versioning"
	"github.com/TonkaGo/TonkaGoCore/internal/events"
	"github.com/TonkaGo/TonkaGoCore/internal/hooks"
)

type InheritedWorkingState struct {
	Object        core.Object
	Definition    fields.ClassDefinition
	Overrides     map[string]any
	EffectiveData map[string]any
	Origins       map[string]InheritedFieldOrigin
	ParentData    map[string]any
	BaseVersion   int
	chain         []core.ObjectInheritanceSnapshot
	parentData    map[string]any
}

// InheritedFieldOrigin identifies the source object for a scalar field or
// for each language of a localized field.
type InheritedFieldOrigin struct {
	ObjectID  int64            `json:"object_id,omitempty"`
	Languages map[string]int64 `json:"languages,omitempty"`
}

// InheritedWorkingState resolves saved working data using one database
// snapshot. View permission is required for every ancestor.
func (s *ObjectService) InheritedWorkingState(ctx context.Context, access core.UserAccess, id int64) (InheritedWorkingState, error) {
	chain, err := s.objects.InheritanceChain(ctx, id)
	if err != nil {
		return InheritedWorkingState{}, err
	}
	if len(chain) == 0 {
		return InheritedWorkingState{}, core.ErrNotFound
	}
	nodes := make(map[int64]core.ObjectInheritanceSnapshot, len(chain))
	for _, node := range chain {
		if err := requireRight(access, core.ElementObject, node.Object.Path, core.RightView); err != nil {
			return InheritedWorkingState{}, err
		}
		nodes[node.Object.ID] = node
	}
	if chain[0].Object.Type != core.ObjectTypeObject || chain[0].Object.ClassID == nil {
		return InheritedWorkingState{}, fmt.Errorf("%w: object has no class content", core.ErrConflict)
	}
	if chain[0].ClassDefinition == nil {
		return InheritedWorkingState{}, fmt.Errorf("%w: class of object is gone", core.ErrNotFound)
	}
	definition, err := fields.ParseClassDefinition(decodeWithNumbers(chain[0].ClassDefinition))
	if err != nil {
		return InheritedWorkingState{}, fmt.Errorf("parse inheritance class definition: %w", err)
	}
	own, ok := decodeWithNumbers(chain[0].WorkingSnapshot).(map[string]any)
	if !ok {
		return InheritedWorkingState{}, fmt.Errorf("object %d inheritance snapshot is not an object", id)
	}
	load := func(_ context.Context, id int64) (*core.Object, error) {
		node, ok := nodes[id]
		if !ok {
			return nil, core.ErrNotFound
		}
		return &node.Object, nil
	}
	snapshot := func(_ context.Context, object *core.Object) (json.RawMessage, error) {
		node, ok := nodes[object.ID]
		if !ok {
			return nil, core.ErrNotFound
		}
		return node.WorkingSnapshot, nil
	}
	effective, err := resolveObjectInheritance(ctx, &chain[0].Object, definition, false, load, snapshot)
	if err != nil {
		return InheritedWorkingState{}, err
	}
	var parentData map[string]any
	if chain[0].Object.InheritParent {
		if len(chain) < 2 {
			return InheritedWorkingState{}, fmt.Errorf("%w: inheritance parent missing", core.ErrConflict)
		}
		parentData, err = resolveObjectInheritance(ctx, &chain[1].Object, definition, false, load, snapshot)
		if err != nil {
			return InheritedWorkingState{}, err
		}
	}
	origins := make(map[string]InheritedFieldOrigin)
	for i := len(chain) - 1; i >= 0; i-- {
		values, ok := decodeWithNumbers(chain[i].WorkingSnapshot).(map[string]any)
		if !ok {
			return InheritedWorkingState{}, fmt.Errorf("object %d inheritance snapshot is not an object", chain[i].Object.ID)
		}
		for name, value := range values {
			field := definition.Field(name)
			localized, isMap := value.(map[string]any)
			if field == nil || !field.Localized || value == nil || !isMap {
				origins[name] = InheritedFieldOrigin{ObjectID: chain[i].Object.ID}
				continue
			}
			origin := origins[name]
			if origin.ObjectID != 0 || origin.Languages == nil {
				origin = InheritedFieldOrigin{Languages: make(map[string]int64)}
			}
			for language := range localized {
				origin.Languages[language] = chain[i].Object.ID
			}
			origins[name] = origin
		}
	}
	return InheritedWorkingState{
		Object: chain[0].Object, Definition: definition, Overrides: own,
		EffectiveData: effective, Origins: origins, ParentData: parentData, BaseVersion: chain[0].WorkingVersion, chain: chain, parentData: parentData,
	}, nil
}

func (s *ObjectService) SaveInheritedObject(ctx context.Context, access core.UserAccess, userID, objectID int64, overrides map[string]any, baseVersion int, note *string) (core.ObjectVersionResult, error) {
	if !s.inheritanceWritesEnabled {
		return core.ObjectVersionResult{}, fmt.Errorf("%w: Object inheritance is not available yet", core.ErrConflict)
	}
	return s.saveInheritedObject(ctx, access, userID, objectID, overrides, baseVersion, note)
}

func (s *ObjectService) saveInheritedObject(ctx context.Context, access core.UserAccess, userID, objectID int64, overrides map[string]any, baseVersion int, note *string) (core.ObjectVersionResult, error) {
	return s.saveInheritedObjectActor(ctx, access, userID, objectID, overrides, baseVersion, note, false)
}

func (s *ObjectService) saveInheritedObjectActor(ctx context.Context, access core.UserAccess, userID, objectID int64, overrides map[string]any, baseVersion int, note *string, systemActor bool) (core.ObjectVersionResult, error) {
	working, err := s.InheritedWorkingState(ctx, access, objectID)
	if err != nil {
		return core.ObjectVersionResult{}, err
	}
	object := &working.Object
	if err := requireRight(access, core.ElementObject, object.Path, core.RightSave); err != nil {
		return core.ObjectVersionResult{}, err
	}
	if !object.InheritParent || !working.Definition.AllowInheritance {
		return core.ObjectVersionResult{}, fmt.Errorf("%w: Object inheritance is not enabled", core.ErrConflict)
	}
	if object.Locked {
		return core.ObjectVersionResult{}, fmt.Errorf("%w: The object is write-protected", core.ErrConflict)
	}
	command, err := s.prepareInheritedCommand(ctx, access, working.Definition, working.parentData, overrides, core.ObjectVersionCommand{
		UserID: userID, SystemActor: systemActor, ObjectID: objectID, Kind: versioning.KindSave, Note: note,
		BaseVersion: baseVersion, InheritanceExpected: working.chain,
	})
	if err != nil {
		return core.ObjectVersionResult{}, err
	}
	if err := runHookBefore(s.hooks, ctx, core.ElementKindObject, hooks.ActionSave, objectID, object.Path, userID); err != nil {
		return core.ObjectVersionResult{}, err
	}
	result, err := s.objects.SaveVersion(ctx, command)
	if err != nil {
		return core.ObjectVersionResult{}, err
	}
	if _, err := s.versions.DeleteDraft(ctx, core.ElementObject, objectID, userID); err != nil {
		return core.ObjectVersionResult{}, err
	}
	s.emitEvent(events.Event{Type: events.TypeObjectSaved, Kind: events.KindObject, ID: objectID})
	runHookAfter(s.hooks, ctx, core.ElementKindObject, hooks.ActionSave, objectID, object.Path, userID)
	return result, nil
}

func (s *ObjectService) patchInheritedObject(ctx context.Context, access core.UserAccess, userID, objectID int64, patches map[string]any, baseVersion int) (core.ObjectVersionResult, error) {
	if len(patches) == 0 {
		return core.ObjectVersionResult{}, fmt.Errorf("%w: Patch is empty", core.ErrInvalid)
	}
	working, err := s.InheritedWorkingState(ctx, access, objectID)
	if err != nil {
		return core.ObjectVersionResult{}, err
	}
	if err := requireRight(access, core.ElementObject, working.Object.Path, core.RightSave); err != nil {
		return core.ObjectVersionResult{}, err
	}
	overrides := make(map[string]any, len(working.Overrides)+len(patches))
	for field, value := range working.Overrides {
		overrides[field] = value
	}
	for field, value := range patches {
		overrides[field] = value
	}
	if baseVersion <= 0 {
		baseVersion = working.BaseVersion
	}
	return s.saveInheritedObject(ctx, access, userID, objectID, overrides, baseVersion, nil)
}

func (s *ObjectService) publishInheritedObject(ctx context.Context, access core.UserAccess, userID, objectID int64, baseVersion int) (core.ObjectVersionResult, error) {
	return s.publishInheritedObjectActor(ctx, access, userID, objectID, baseVersion, false)
}

// publishedInheritance resolves the published values that the first object
// of the chain passes on to its children.
func publishedInheritance(ctx context.Context, chain []core.ObjectInheritanceSnapshot, definition fields.ClassDefinition) (map[string]any, error) {
	nodes := make(map[int64]*core.Object, len(chain))
	for i := range chain {
		nodes[chain[i].Object.ID] = &chain[i].Object
	}
	load := func(_ context.Context, id int64) (*core.Object, error) {
		if node := nodes[id]; node != nil {
			return node, nil
		}
		return nil, core.ErrNotFound
	}
	values, err := resolveObjectInheritance(ctx, &chain[0].Object, definition, true, load, nil)
	if errors.Is(err, core.ErrNotFound) {
		return nil, fmt.Errorf("%w: Inheritance parents are not published", core.ErrConflict)
	}
	return values, err
}

// PublishedInheritedData returns the published values of an object with
// the inherited ones. View permission is required for every ancestor.
func (s *ObjectService) PublishedInheritedData(ctx context.Context, access core.UserAccess, id int64) (map[string]any, error) {
	chain, err := s.objects.InheritanceChain(ctx, id)
	if err != nil {
		return nil, err
	}
	if len(chain) == 0 || chain[0].ClassDefinition == nil {
		return nil, core.ErrNotFound
	}
	for _, node := range chain {
		if err := requireRight(access, core.ElementObject, node.Object.Path, core.RightView); err != nil {
			return nil, err
		}
	}
	definition, err := fields.ParseClassDefinition(decodeWithNumbers(chain[0].ClassDefinition))
	if err != nil {
		return nil, fmt.Errorf("parse inheritance class definition: %w", err)
	}
	return publishedInheritance(ctx, chain, definition)
}

func (s *ObjectService) publishInheritedObjectActor(ctx context.Context, access core.UserAccess, userID, objectID int64, baseVersion int, systemActor bool) (core.ObjectVersionResult, error) {
	working, err := s.InheritedWorkingState(ctx, access, objectID)
	if err != nil {
		return core.ObjectVersionResult{}, err
	}
	object := &working.Object
	if err := requireRight(access, core.ElementObject, object.Path, core.RightPublish); err != nil {
		return core.ObjectVersionResult{}, err
	}
	if object.Locked {
		return core.ObjectVersionResult{}, fmt.Errorf("%w: The object is write-protected", core.ErrConflict)
	}
	if !object.InheritParent || !working.Definition.AllowInheritance || len(working.chain) < 2 {
		return core.ObjectVersionResult{}, fmt.Errorf("%w: Object inheritance is not enabled", core.ErrConflict)
	}
	parent, err := publishedInheritance(ctx, working.chain[1:], working.Definition)
	if err != nil {
		return core.ObjectVersionResult{}, err
	}
	published := true
	command, err := s.prepareInheritedCommand(ctx, access, working.Definition, parent, working.Overrides, core.ObjectVersionCommand{
		UserID: userID, SystemActor: systemActor, ObjectID: objectID, Kind: versioning.KindPublish, Published: &published,
		BaseVersion: baseVersion, InheritanceExpected: working.chain,
	})
	if err != nil {
		return core.ObjectVersionResult{}, err
	}
	if err := runHookBefore(s.hooks, ctx, core.ElementKindObject, hooks.ActionPublish, objectID, object.Path, userID); err != nil {
		return core.ObjectVersionResult{}, err
	}
	result, err := s.objects.SaveVersion(ctx, command)
	if err != nil {
		return core.ObjectVersionResult{}, err
	}
	if _, err := s.versions.DeleteDraft(ctx, core.ElementObject, objectID, userID); err != nil {
		return core.ObjectVersionResult{}, err
	}
	s.emitEvent(events.Event{Type: events.TypeObjectSaved, Kind: events.KindObject, ID: objectID})
	runHookAfter(s.hooks, ctx, core.ElementKindObject, hooks.ActionPublish, objectID, object.Path, userID)
	return result, nil
}

func (s *ObjectService) unpublishInheritedObject(ctx context.Context, access core.UserAccess, userID, objectID int64, baseVersion int) (core.ObjectVersionResult, error) {
	return s.unpublishInheritedObjectActor(ctx, access, userID, objectID, baseVersion, false)
}

func (s *ObjectService) unpublishInheritedObjectActor(ctx context.Context, access core.UserAccess, userID, objectID int64, baseVersion int, systemActor bool) (core.ObjectVersionResult, error) {
	working, err := s.InheritedWorkingState(ctx, access, objectID)
	if err != nil {
		return core.ObjectVersionResult{}, err
	}
	object := &working.Object
	if err := requireRight(access, core.ElementObject, object.Path, core.RightPublish); err != nil {
		return core.ObjectVersionResult{}, err
	}
	if object.Locked {
		return core.ObjectVersionResult{}, fmt.Errorf("%w: The object is write-protected", core.ErrConflict)
	}
	if !object.InheritParent || !working.Definition.AllowInheritance || !object.Published {
		return core.ObjectVersionResult{}, core.ErrConflict
	}
	hash, err := versioning.ContentHash(decodeWithNumbers(object.Data))
	if err != nil {
		return core.ObjectVersionResult{}, err
	}
	unpublished := false
	if err := runHookBefore(s.hooks, ctx, core.ElementKindObject, hooks.ActionUnpublish, objectID, object.Path, userID); err != nil {
		return core.ObjectVersionResult{}, err
	}
	result, err := s.objects.SaveVersion(ctx, core.ObjectVersionCommand{
		UserID: userID, SystemActor: systemActor, ObjectID: objectID, Kind: versioning.KindUnpublish,
		Data: object.Data, Published: &unpublished, ContentHash: hash,
		BaseVersion: baseVersion, InheritanceExpected: working.chain,
	})
	if err != nil {
		return core.ObjectVersionResult{}, err
	}
	runHookAfter(s.hooks, ctx, core.ElementKindObject, hooks.ActionUnpublish, objectID, object.Path, userID)
	return result, nil
}

func (s *ObjectService) restoreInheritedObject(ctx context.Context, access core.UserAccess, userID, objectID int64, number int) (core.ObjectVersionResult, error) {
	working, err := s.InheritedWorkingState(ctx, access, objectID)
	if err != nil {
		return core.ObjectVersionResult{}, err
	}
	object := &working.Object
	if err := requireRight(access, core.ElementObject, object.Path, core.RightSave); err != nil {
		return core.ObjectVersionResult{}, err
	}
	if object.Locked {
		return core.ObjectVersionResult{}, fmt.Errorf("%w: The object is write-protected", core.ErrConflict)
	}
	if !object.InheritParent || !working.Definition.AllowInheritance {
		return core.ObjectVersionResult{}, fmt.Errorf("%w: Object inheritance is not enabled", core.ErrConflict)
	}
	version, err := s.versions.Get(ctx, core.ElementObject, objectID, number)
	if err != nil {
		return core.ObjectVersionResult{}, err
	}
	if version == nil {
		return core.ObjectVersionResult{}, core.ErrNotFound
	}
	source, ok := decodeWithNumbers(version.Snapshot).(map[string]any)
	if !ok {
		return core.ObjectVersionResult{}, fmt.Errorf("restore: snapshot is not an object")
	}
	overrides, err := s.restoreObjectData(ctx, working.Definition, source, true)
	if err != nil {
		return core.ObjectVersionResult{}, err
	}
	command, err := s.prepareInheritedCommand(ctx, access, working.Definition, working.parentData, overrides, core.ObjectVersionCommand{
		UserID: userID, ObjectID: objectID, Kind: versioning.KindSave, RestoredFrom: &number,
		BaseVersion: -1, InheritanceExpected: working.chain,
	})
	if err != nil {
		return core.ObjectVersionResult{}, err
	}
	if err := runHookBefore(s.hooks, ctx, core.ElementKindObject, hooks.ActionSave, objectID, object.Path, userID); err != nil {
		return core.ObjectVersionResult{}, err
	}
	result, err := s.objects.SaveVersion(ctx, command)
	if err != nil {
		return core.ObjectVersionResult{}, err
	}
	runHookAfter(s.hooks, ctx, core.ElementKindObject, hooks.ActionSave, objectID, object.Path, userID)
	return result, nil
}

func (s *ObjectService) CreateInheritedObject(ctx context.Context, access core.UserAccess, userID, parentID int64, key string, overrides map[string]any, sortIndex int) (core.Object, error) {
	if !s.inheritanceWritesEnabled {
		return core.Object{}, fmt.Errorf("%w: Object inheritance is not available yet", core.ErrConflict)
	}
	return s.createInheritedObject(ctx, access, &userID, parentID, key, overrides, sortIndex)
}

func (s *ObjectService) createInheritedObject(ctx context.Context, access core.UserAccess, userID *int64, parentID int64, key string, overrides map[string]any, sortIndex int) (core.Object, error) {
	if err := validateKey(key); err != nil {
		return core.Object{}, err
	}
	parent, err := s.InheritedWorkingState(ctx, access, parentID)
	if err != nil {
		return core.Object{}, err
	}
	if err := requireRight(access, core.ElementObject, parent.Object.Path, core.RightCreate); err != nil {
		return core.Object{}, err
	}
	if !parent.Definition.AllowInheritance {
		return core.Object{}, fmt.Errorf("%w: Inheritance is not enabled for this class", core.ErrConflict)
	}
	class := parent.chain[0]
	if !access.IsAdmin && len(access.AllowedClasses) > 0 && !containsString(access.AllowedClasses, class.ClassKey) && !containsString(access.AllowedClasses, class.ClassName) {
		return core.Object{}, fmt.Errorf("%w: Class %q is not enabled for this user", core.ErrForbidden, class.ClassName)
	}
	command := core.ObjectVersionCommand{
		Kind: versioning.KindSave, BaseVersion: -1, Version: 1,
		InheritanceExpected: parent.chain,
	}
	if userID != nil {
		command.UserID = *userID
	}
	command, err = s.prepareInheritedCommand(ctx, access, parent.Definition, parent.EffectiveData, overrides, command)
	if err != nil {
		return core.Object{}, err
	}
	for _, ancestor := range parent.chain {
		working, ok := decodeWithNumbers(ancestor.WorkingSnapshot).(map[string]any)
		if !ok {
			return core.Object{}, fmt.Errorf("object %d working data is not an object", ancestor.Object.ID)
		}
		workingRelations, err := s.inheritanceOwnRelations(ctx, access, parent.Definition, working)
		if err != nil {
			return core.Object{}, fmt.Errorf("validate working relations of object %d: %w", ancestor.Object.ID, err)
		}
		command.InheritanceWorking = append(command.InheritanceWorking, core.ObjectRelationSnapshot{
			ObjectID: ancestor.Object.ID, Relations: workingRelations,
		})
		if !ancestor.Object.Published {
			continue
		}
		own, ok := decodeWithNumbers(ancestor.Object.Data).(map[string]any)
		if !ok {
			return core.Object{}, fmt.Errorf("object %d live data is not an object", ancestor.Object.ID)
		}
		relations, err := s.inheritanceOwnRelations(ctx, access, parent.Definition, own)
		if err != nil {
			return core.Object{}, fmt.Errorf("validate live relations of object %d: %w", ancestor.Object.ID, err)
		}
		command.InheritanceLive = append(command.InheritanceLive, core.ObjectRelationSnapshot{
			ObjectID: ancestor.Object.ID, Relations: relations,
		})
	}
	hookUserID := int64(0)
	if userID != nil {
		hookUserID = *userID
	}
	path := parent.Object.Path + "/" + key
	if err := runHookBefore(s.hooks, ctx, core.ElementKindObject, hooks.ActionCreate, 0, path, hookUserID); err != nil {
		return core.Object{}, err
	}
	created, err := s.objects.Create(ctx, core.Object{
		ParentID: &parentID, Key: key, Path: path, Type: core.ObjectTypeObject,
		ClassID: parent.Object.ClassID, InheritParent: true, Data: command.Data,
		SortIndex: sortIndex, CreatedBy: userID,
	}, command)
	if err != nil {
		return core.Object{}, err
	}
	runHookAfter(s.hooks, ctx, core.ElementKindObject, hooks.ActionCreate, created.ID, created.Path, hookUserID)
	return created, nil
}

// resolveObjectInheritance uses the supplied loader for access checks. Public
// reads use live data exclusively; editor reads use working snapshots.
func resolveObjectInheritance(
	ctx context.Context,
	object *core.Object,
	definition fields.ClassDefinition,
	public bool,
	load func(context.Context, int64) (*core.Object, error),
	snapshot func(context.Context, *core.Object) (json.RawMessage, error),
) (map[string]any, error) {
	if object == nil {
		return nil, fmt.Errorf("resolve object inheritance: %w", core.ErrNotFound)
	}
	if public && !object.Published {
		return nil, fmt.Errorf("object is not published: %w", core.ErrNotFound)
	}
	chain := []*core.Object{object}
	seen := map[int64]bool{object.ID: true}
	for current := object; current.InheritParent; {
		if current.Type != core.ObjectTypeObject || current.ClassID == nil || current.ParentID == nil {
			return nil, fmt.Errorf("%w: invalid inheritance parent for object %d", core.ErrConflict, current.ID)
		}
		parent, err := load(ctx, *current.ParentID)
		if err != nil {
			return nil, fmt.Errorf("load inheritance parent: %w", err)
		}
		if parent == nil {
			return nil, fmt.Errorf("inheritance parent: %w", core.ErrNotFound)
		}
		if seen[parent.ID] {
			return nil, fmt.Errorf("%w: object inheritance cycle", core.ErrConflict)
		}
		if parent.Type != core.ObjectTypeObject || parent.ClassID == nil || *parent.ClassID != *current.ClassID {
			return nil, fmt.Errorf("%w: inheritance parent must have the same class", core.ErrConflict)
		}
		if public && !parent.Published {
			return nil, fmt.Errorf("%w: inheritance parent is not published", core.ErrConflict)
		}
		seen[parent.ID] = true
		chain = append(chain, parent)
		current = parent
	}

	effective := map[string]any{}
	for i := len(chain) - 1; i >= 0; i-- {
		raw := chain[i].Data
		if !public {
			var err error
			raw, err = snapshot(ctx, chain[i])
			if err != nil {
				return nil, fmt.Errorf("load object %d inheritance snapshot: %w", chain[i].ID, err)
			}
		}
		data, ok := decodeWithNumbers(raw).(map[string]any)
		if !ok {
			return nil, fmt.Errorf("object %d inheritance snapshot is not an object", chain[i].ID)
		}
		var err error
		effective, err = fields.ResolveInheritedData(definition, effective, data)
		if err != nil {
			return nil, fmt.Errorf("resolve object %d inheritance: %w", chain[i].ID, err)
		}
	}
	return effective, nil
}
