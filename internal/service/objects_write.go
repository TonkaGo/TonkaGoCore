package service

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/TonkaGo/TonkaGoCore/internal/core"
	"github.com/TonkaGo/TonkaGoCore/internal/core/fields"
	"github.com/TonkaGo/TonkaGoCore/internal/core/versioning"
	"github.com/TonkaGo/TonkaGoCore/internal/events"
	"github.com/TonkaGo/TonkaGoCore/internal/hooks"
)

// CreateFolder adds a folder node; folders carry no version history. It
// requires can_create on the parent path (or the root for top-level
// folders).
func (s *ObjectService) CreateFolder(ctx context.Context, access core.UserAccess, userID int64, parentID *int64, key string, sortIndex int) (core.Object, error) {
	if err := validateKey(key); err != nil {
		return core.Object{}, err
	}
	path, parent, err := s.buildPath(ctx, parentID, key)
	if err != nil {
		return core.Object{}, err
	}
	if err := requireRight(access, core.ElementObject, parentPathOf(parent), core.RightCreate); err != nil {
		return core.Object{}, err
	}
	if err := runHookBefore(s.hooks, ctx, core.ElementKindObject, hooks.ActionCreate, 0, path, userID); err != nil {
		return core.Object{}, err
	}
	created, err := s.objects.Create(ctx, core.Object{
		ParentID:  parentID,
		Key:       key,
		Path:      path,
		Type:      core.ObjectTypeFolder,
		SortIndex: sortIndex,
		CreatedBy: &userID,
		Data:      json.RawMessage("{}"),
	}, core.ObjectVersionCommand{})
	if err != nil {
		return core.Object{}, err
	}
	runHookAfter(s.hooks, ctx, core.ElementKindObject, hooks.ActionCreate, created.ID, created.Path, userID)
	return created, nil
}

// CreateObject validates the data against the class definition and stores
// the object with its first version (number 1, kind save). It requires
// can_create on the parent path (or the root for top-level objects).
func (s *ObjectService) CreateObject(ctx context.Context, access core.UserAccess, userID int64, parentID *int64, key, className string, data map[string]any, sortIndex int) (core.Object, error) {
	return s.createObject(ctx, access, &userID, parentID, key, className, data, sortIndex)
}

// objectCreation is a checked request for a new object.
type objectCreation struct {
	class      *core.ObjectClass
	definition fields.ClassDefinition
	path       string
	inherits   bool
}

// prepareCreate checks key, class, rights and locked fields of a new object.
func (s *ObjectService) prepareCreate(ctx context.Context, access core.UserAccess, parentID *int64, key, className string, data map[string]any) (objectCreation, error) {
	if err := validateKey(key); err != nil {
		return objectCreation{}, err
	}
	class, err := s.mustClass(ctx, className)
	if err != nil {
		return objectCreation{}, err
	}
	definition, err := ParsedDefinition(*class)
	if err != nil {
		return objectCreation{}, err
	}
	if err := protectLockedFields(ctx, access, definition, nil, data); err != nil {
		return objectCreation{}, err
	}
	path, parent, err := s.buildPath(ctx, parentID, key)
	if err != nil {
		return objectCreation{}, err
	}
	if err := requireRight(access, core.ElementObject, parentPathOf(parent), core.RightCreate); err != nil {
		return objectCreation{}, err
	}
	// Class whitelist (users.classes parity): a non-empty
	// AllowedClasses list from the user's roles restricts creation to
	// those class keys (matched against the class key OR name).
	if !access.IsAdmin && len(access.AllowedClasses) > 0 && !containsString(access.AllowedClasses, class.Key) && !containsString(access.AllowedClasses, class.Name) {
		return objectCreation{}, fmt.Errorf("%w: Class %q is not enabled for this user", core.ErrForbidden, class.Name)
	}
	// editor-style tree inheritance: a new object of a class that allows
	// inheritance under an object parent of the same class is always an
	// inheriting child; its payload is stored as explicit overrides only.
	inherits := s.inheritanceWritesEnabled && parent != nil &&
		parent.Type == core.ObjectTypeObject && parent.ClassID != nil &&
		*parent.ClassID == class.ID && definition.AllowInheritance
	return objectCreation{class: class, definition: definition, path: path, inherits: inherits}, nil
}

func (s *ObjectService) createObject(ctx context.Context, access core.UserAccess, userID *int64, parentID *int64, key, className string, data map[string]any, sortIndex int) (core.Object, error) {
	creation, err := s.prepareCreate(ctx, access, parentID, key, className, data)
	if err != nil {
		return core.Object{}, err
	}
	class, definition, path := creation.class, creation.definition, creation.path
	if creation.inherits {
		return s.createInheritedObject(ctx, access, userID, *parentID, key, data, sortIndex)
	}

	command := core.ObjectVersionCommand{
		SystemActor: userID == nil,
		Kind:        versioning.KindSave,
		BaseVersion: -1,
		Version:     1,
	}
	if userID != nil {
		command.UserID = *userID
	}
	command, err = s.prepareCommand(ctx, access, definition, data, command)
	if err != nil {
		return core.Object{}, err
	}
	hookUserID := int64(0)
	if userID != nil {
		hookUserID = *userID
	}
	if err := runHookBefore(s.hooks, ctx, core.ElementKindObject, hooks.ActionCreate, 0, path, hookUserID); err != nil {
		return core.Object{}, err
	}
	created, err := s.objects.Create(ctx, core.Object{
		ParentID:  parentID,
		Key:       key,
		Path:      path,
		Type:      core.ObjectTypeObject,
		ClassID:   &class.ID,
		Published: false,
		Data:      command.Data,
		SortIndex: sortIndex,
		CreatedBy: userID,
	}, command)
	if err != nil {
		return core.Object{}, err
	}
	runHookAfter(s.hooks, ctx, core.ElementKindObject, hooks.ActionCreate, created.ID, created.Path, hookUserID)
	return created, nil
}

// Save records a working-state change. A published object keeps its live
// content untouched (only a version is written); an unpublished object
// updates the live row as well because nothing public is overwritten.
func (s *ObjectService) Save(ctx context.Context, access core.UserAccess, userID int64, objectID int64, data map[string]any, baseVersion int, note *string) (core.ObjectVersionResult, error) {
	object, class, err := s.mustObjectWithClass(ctx, objectID)
	if err != nil {
		return core.ObjectVersionResult{}, err
	}
	if err := requireRight(access, core.ElementObject, object.Path, core.RightSave); err != nil {
		return core.ObjectVersionResult{}, err
	}
	if err := requireSupportedObjectWrite(object); err != nil {
		return core.ObjectVersionResult{}, err
	}
	if object.Locked {
		return core.ObjectVersionResult{}, fmt.Errorf("%w: The object is write-protected", core.ErrConflict)
	}
	if lockedFieldsApply(ctx, access) {
		stored, err := s.storedObjectData(ctx, object)
		if err != nil {
			return core.ObjectVersionResult{}, err
		}
		if err := protectLockedFields(ctx, access, *class, stored, data); err != nil {
			return core.ObjectVersionResult{}, err
		}
	}
	command, err := s.prepareCommand(ctx, access, *class, data, core.ObjectVersionCommand{
		UserID:      userID,
		ObjectID:    object.ID,
		Kind:        versioning.KindSave,
		Note:        note,
		BaseVersion: baseVersion,
	})
	if err != nil {
		return core.ObjectVersionResult{}, err
	}
	if err := runHookBefore(s.hooks, ctx, core.ElementKindObject, hooks.ActionSave, object.ID, object.Path, userID); err != nil {
		return core.ObjectVersionResult{}, err
	}
	previous := s.dataBeforeSave(ctx, object)
	result, err := s.objects.SaveVersion(ctx, command)
	if err != nil {
		return core.ObjectVersionResult{}, err
	}
	// An explicit save discards the autosave draft (rule 3).
	if _, err := s.versions.DeleteDraft(ctx, core.ElementObject, object.ID, userID); err != nil {
		return core.ObjectVersionResult{}, err
	}
	s.emitEvent(events.Event{Type: events.TypeObjectSaved, Kind: events.KindObject, ID: object.ID})
	runHookAfterData(s.hooks, ctx, core.ElementKindObject, hooks.ActionSave, object.ID, object.Path, userID, changedSince(previous, data))
	return result, nil
}

// dataBeforeSave reads the field values for the change list of a save.
// It is best effort: without them the event carries no change list.
func (s *ObjectService) dataBeforeSave(ctx context.Context, object *core.Object) map[string]any {
	if s.hooks == nil {
		return nil
	}
	previous, _ := s.storedObjectData(ctx, object)
	return previous
}

func changedSince(previous, data map[string]any) map[string]any {
	if previous == nil {
		return nil
	}
	return changedData(previous, data)
}

// Publish writes the newest version's snapshot to the live columns and
// documents the status change with a publish version (always written,
// rule 4).
func (s *ObjectService) Publish(ctx context.Context, access core.UserAccess, userID int64, objectID int64, baseVersion int) (core.ObjectVersionResult, error) {
	object, class, err := s.mustObjectWithClass(ctx, objectID)
	if err != nil {
		return core.ObjectVersionResult{}, err
	}
	if err := requireRight(access, core.ElementObject, object.Path, core.RightPublish); err != nil {
		return core.ObjectVersionResult{}, err
	}
	if object.InheritParent {
		if !s.inheritanceWritesEnabled {
			return core.ObjectVersionResult{}, fmt.Errorf("%w: Object inheritance is not available yet", core.ErrConflict)
		}
		return s.publishInheritedObject(ctx, access, userID, objectID, baseVersion)
	}
	if err := requireSupportedObjectWrite(object); err != nil {
		return core.ObjectVersionResult{}, err
	}
	if object.Locked {
		return core.ObjectVersionResult{}, fmt.Errorf("%w: The object is write-protected", core.ErrConflict)
	}
	snapshot, err := s.workingState(ctx, object)
	if err != nil {
		return core.ObjectVersionResult{}, err
	}
	// The snapshot was validated when it was saved; a re-validation
	// against the current class protects against changes since then.
	published := true
	data, ok := decodeWithNumbers(snapshot).(map[string]any)
	if !ok {
		return core.ObjectVersionResult{}, fmt.Errorf("publish: snapshot is not an object")
	}
	dropRemovedFields(*class, data)
	command, err := s.prepareCommand(ctx, access, *class, data, core.ObjectVersionCommand{
		UserID:      userID,
		ObjectID:    object.ID,
		Kind:        versioning.KindPublish,
		Published:   &published,
		BaseVersion: baseVersion,
	})
	if err != nil {
		return core.ObjectVersionResult{}, err
	}
	if err := runHookBefore(s.hooks, ctx, core.ElementKindObject, hooks.ActionPublish, object.ID, object.Path, userID); err != nil {
		return core.ObjectVersionResult{}, err
	}
	result, err := s.objects.SaveVersion(ctx, command)
	if err != nil {
		return core.ObjectVersionResult{}, err
	}
	if _, err := s.versions.DeleteDraft(ctx, core.ElementObject, object.ID, userID); err != nil {
		return core.ObjectVersionResult{}, err
	}
	s.emitEvent(events.Event{Type: events.TypeObjectSaved, Kind: events.KindObject, ID: object.ID})
	runHookAfter(s.hooks, ctx, core.ElementKindObject, hooks.ActionPublish, object.ID, object.Path, userID)
	return result, nil
}

// Unpublish takes the element offline and snapshots the live state at the
// moment of unpublishing (rule 1).
func (s *ObjectService) Unpublish(ctx context.Context, access core.UserAccess, userID int64, objectID int64, baseVersion int) (core.ObjectVersionResult, error) {
	object, _, err := s.mustObjectWithClass(ctx, objectID)
	if err != nil {
		return core.ObjectVersionResult{}, err
	}
	if err := requireRight(access, core.ElementObject, object.Path, core.RightPublish); err != nil {
		return core.ObjectVersionResult{}, err
	}
	if object.InheritParent {
		if !s.inheritanceWritesEnabled {
			return core.ObjectVersionResult{}, fmt.Errorf("%w: Object inheritance is not available yet", core.ErrConflict)
		}
		return s.unpublishInheritedObject(ctx, access, userID, objectID, baseVersion)
	}
	if err := requireSupportedObjectWrite(object); err != nil {
		return core.ObjectVersionResult{}, err
	}
	if object.Locked {
		return core.ObjectVersionResult{}, fmt.Errorf("%w: The object is write-protected", core.ErrConflict)
	}
	if !object.Published {
		return core.ObjectVersionResult{}, core.ErrConflict
	}
	hash, err := versioning.ContentHash(decodeWithNumbers(object.Data))
	if err != nil {
		return core.ObjectVersionResult{}, err
	}
	unpublished := false
	if err := runHookBefore(s.hooks, ctx, core.ElementKindObject, hooks.ActionUnpublish, object.ID, object.Path, userID); err != nil {
		return core.ObjectVersionResult{}, err
	}
	result, err := s.objects.SaveVersion(ctx, core.ObjectVersionCommand{
		UserID:      userID,
		ObjectID:    object.ID,
		Kind:        versioning.KindUnpublish,
		Data:        object.Data,
		Published:   &unpublished,
		ContentHash: hash,
		BaseVersion: baseVersion,
	})
	if err != nil {
		return core.ObjectVersionResult{}, err
	}
	runHookAfter(s.hooks, ctx, core.ElementKindObject, hooks.ActionUnpublish, object.ID, object.Path, userID)
	return result, nil
}

// Restore loads an old version into the working state (rule 5): the
// snapshot is validated against the current class, unknown fields are
// dropped, and saving afterwards records a version with restored_from.
// Nothing goes live until the next publish.
func (s *ObjectService) Restore(ctx context.Context, access core.UserAccess, userID int64, objectID int64, number int) (core.ObjectVersionResult, error) {
	object, class, err := s.mustObjectWithClass(ctx, objectID)
	if err != nil {
		return core.ObjectVersionResult{}, err
	}
	if err := requireRight(access, core.ElementObject, object.Path, core.RightSave); err != nil {
		return core.ObjectVersionResult{}, err
	}
	if object.InheritParent {
		if !s.inheritanceWritesEnabled {
			return core.ObjectVersionResult{}, fmt.Errorf("%w: Object inheritance is not available yet", core.ErrConflict)
		}
		return s.restoreInheritedObject(ctx, access, userID, objectID, number)
	}
	if err := requireSupportedObjectWrite(object); err != nil {
		return core.ObjectVersionResult{}, err
	}
	if object.Locked {
		return core.ObjectVersionResult{}, fmt.Errorf("%w: The object is write-protected", core.ErrConflict)
	}
	version, err := s.versions.Get(ctx, core.ElementObject, object.ID, number)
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
	data, err := s.restoreObjectData(ctx, *class, source, false)
	if err != nil {
		return core.ObjectVersionResult{}, err
	}
	// Restoring must not roll back locked fields against the current
	// working state unless the caller is in admin mode, exactly as Save
	// enforces: otherwise a locked value could be reverted and published.
	if lockedFieldsApply(ctx, access) {
		stored, err := s.storedObjectData(ctx, object)
		if err != nil {
			return core.ObjectVersionResult{}, err
		}
		if err := protectLockedFields(ctx, access, *class, stored, data); err != nil {
			return core.ObjectVersionResult{}, err
		}
	}

	command, err := s.prepareCommand(ctx, access, *class, data, core.ObjectVersionCommand{
		UserID:       userID,
		ObjectID:     object.ID,
		Kind:         versioning.KindSave,
		RestoredFrom: &number,
		BaseVersion:  -1,
	})
	if err != nil {
		return core.ObjectVersionResult{}, err
	}
	if err := runHookBefore(s.hooks, ctx, core.ElementKindObject, hooks.ActionSave, object.ID, object.Path, userID); err != nil {
		return core.ObjectVersionResult{}, err
	}
	previous := s.dataBeforeSave(ctx, object)
	result, err := s.objects.SaveVersion(ctx, command)
	if err != nil {
		return core.ObjectVersionResult{}, err
	}
	runHookAfterData(s.hooks, ctx, core.ElementKindObject, hooks.ActionSave, object.ID, object.Path, userID, changedSince(previous, data))
	return result, nil
}

// restoreObjectData adapts old field shapes to the current class.
func (s *ObjectService) restoreObjectData(ctx context.Context, class fields.ClassDefinition, source map[string]any, preserveNull bool) (map[string]any, error) {
	data := make(map[string]any, len(source))
	defaultLanguage := ""
	for _, field := range class.Fields {
		value, present := source[field.Name]
		if !present {
			continue
		}
		if field.Localized {
			if _, localized := value.(map[string]any); !localized && (value != nil || !preserveNull) {
				if defaultLanguage == "" {
					var err error
					defaultLanguage, err = s.defaultLanguageCode(ctx)
					if err != nil {
						return nil, err
					}
				}
				value = map[string]any{defaultLanguage: value}
			}
		} else if localizedValues, localized := value.(map[string]any); localized && !isTypedRelation(field, localizedValues) {
			if defaultLanguage == "" {
				var err error
				defaultLanguage, err = s.defaultLanguageCode(ctx)
				if err != nil {
					return nil, err
				}
			}
			value, present = localizedValues[defaultLanguage]
			if !present {
				continue
			}
		}
		data[field.Name] = value
	}
	return data, nil
}

func requireSupportedObjectWrite(object *core.Object) error {
	if object.InheritParent {
		return fmt.Errorf("%w: inherited objects cannot be edited yet", core.ErrConflict)
	}
	return nil
}

// prepareCommand validates data against the class, enforces the allowed
// classes of relations, and fills the normalized data, content hash and
// relation mirror of the command. Draft writes (create, save, patch,
// restore) skip the required-field checks so incomplete objects can be
// stored as drafts; only a publish command enforces them. Mandatory
// languages likewise only gate publishing.
// hashPasswordFields hashes password-field values with Argon2id
// before storage (idempotent for already-hashed values) and, on
// updates, preserves the stored hash when the client sends an empty
// value (reads redact password fields, so editors re-save them empty).
// stripPasswordFields removes password-typed fields from a data map
// returned to readers (grid rows, version snapshots, inheritance
// detail): stored hashes must never reach viewers.
func stripPasswordFields(class fields.ClassDefinition, data map[string]any) {
	for _, field := range class.Fields {
		if field.FieldType == fields.FieldPassword {
			delete(data, field.Name)
		}
	}
}

func (s *ObjectService) hashPasswordFields(ctx context.Context, class fields.ClassDefinition, values map[string]any, objectID int64) error {
	var existing map[string]any
	loadExisting := func() error {
		if existing != nil || objectID <= 0 {
			return nil
		}
		object, err := s.objects.Get(ctx, objectID)
		if err != nil {
			return err
		}
		if object == nil {
			return nil
		}
		working, err := s.workingState(ctx, object)
		if err != nil {
			return err
		}
		decoded, ok := decodeWithNumbers(working).(map[string]any)
		if !ok {
			return nil
		}
		existing = decoded
		return nil
	}
	for _, field := range class.Fields {
		if field.FieldType != fields.FieldPassword {
			continue
		}
		value, present := values[field.Name]
		if !present {
			continue
		}
		var existingValue any
		if objectID > 0 {
			if err := loadExisting(); err != nil {
				return err
			}
			if existing != nil {
				existingValue = existing[field.Name]
			}
		}
		processed, err := hashPasswordValue(value, existingValue)
		if err != nil {
			return err
		}
		values[field.Name] = processed
	}
	return nil
}

func hashPasswordValue(value, existing any) (any, error) {
	switch typed := value.(type) {
	case string:
		if typed == "" {
			if old, ok := existing.(string); ok && old != "" {
				return old, nil
			}
			return typed, nil
		}
		if strings.HasPrefix(typed, "$argon2id$") {
			return typed, nil
		}
		return HashPassword(typed)
	case map[string]any:
		existingMap, _ := existing.(map[string]any)
		for language, entry := range typed {
			var old any
			if existingMap != nil {
				old = existingMap[language]
			}
			processed, err := hashPasswordValue(entry, old)
			if err != nil {
				return nil, err
			}
			typed[language] = processed
		}
		return typed, nil
	default:
		return value, nil
	}
}

func (s *ObjectService) prepareCommand(ctx context.Context, access core.UserAccess, class fields.ClassDefinition, data map[string]any, command core.ObjectVersionCommand) (core.ObjectVersionCommand, error) {
	if data == nil {
		data = map[string]any{}
	}
	resolved := s.resolveOptionsProviders(ctx, class)
	var normalized any
	var err error
	if command.Kind == versioning.KindPublish {
		normalized, err = fields.ValidateObjectData(resolved, data, nil)
	} else {
		normalized, err = fields.ValidateDraftObjectData(resolved, data, nil)
	}
	if err != nil {
		return core.ObjectVersionCommand{}, err
	}
	values := normalized.(map[string]any)
	if err := s.hashPasswordFields(ctx, resolved, values, command.ObjectID); err != nil {
		return core.ObjectVersionCommand{}, err
	}
	return s.prepareNormalizedCommand(ctx, access, resolved, values, values, command)
}

func (s *ObjectService) prepareInheritedCommand(ctx context.Context, access core.UserAccess, class fields.ClassDefinition, parent, overrides map[string]any, command core.ObjectVersionCommand) (core.ObjectVersionCommand, error) {
	resolved := s.resolveOptionsProviders(ctx, class)
	var effective, own map[string]any
	var err error
	if command.Kind == versioning.KindPublish {
		effective, own, err = fields.ValidateInheritedObjectData(resolved, parent, overrides, nil)
	} else {
		effective, own, err = fields.ValidateDraftInheritedObjectData(resolved, parent, overrides, nil)
	}
	if err != nil {
		return core.ObjectVersionCommand{}, err
	}
	if err := s.hashPasswordFields(ctx, resolved, own, 0); err != nil {
		return core.ObjectVersionCommand{}, err
	}
	command, err = s.prepareNormalizedCommand(ctx, access, class, effective, own, command)
	if err != nil {
		return core.ObjectVersionCommand{}, err
	}
	command.Relations, err = s.inheritanceOwnRelations(ctx, access, class, overrides)
	if err != nil {
		return core.ObjectVersionCommand{}, err
	}
	return command, nil
}

func (s *ObjectService) inheritanceOwnRelations(ctx context.Context, access core.UserAccess, class fields.ClassDefinition, own map[string]any) ([]core.Relation, error) {
	optional := class
	optional.Fields = append([]fields.FieldDefinition(nil), class.Fields...)
	for i := range optional.Fields {
		optional.Fields[i].Required = false
	}
	normalized, err := fields.ValidateDraftObjectData(s.resolveOptionsProviders(ctx, optional), own, nil)
	if err != nil {
		return nil, err
	}
	values := normalized.(map[string]any)
	if err := s.validateCollectionEntries(ctx, optional, values, false); err != nil {
		return nil, err
	}
	return s.checkRelations(ctx, access, optional, values)
}

func (s *ObjectService) prepareNormalizedCommand(ctx context.Context, access core.UserAccess, class fields.ClassDefinition, effective, stored map[string]any, command core.ObjectVersionCommand) (core.ObjectVersionCommand, error) {
	// Mandatory languages are a publish gate (§5.2), like required
	// fields: drafts stay saveable while incomplete.
	if command.Kind == versioning.KindPublish {
		if err := s.validateMandatoryLanguages(ctx, class, effective); err != nil {
			return core.ObjectVersionCommand{}, err
		}
	}
	// Collection entries follow the same split: shape is always
	// validated, required fields inside entries only on publish.
	if err := s.validateCollectionEntries(ctx, class, effective, command.Kind == versioning.KindPublish); err != nil {
		return core.ObjectVersionCommand{}, err
	}
	encoded, err := json.Marshal(stored)
	if err != nil {
		return core.ObjectVersionCommand{}, fmt.Errorf("encode object data: %w", err)
	}
	relations, err := s.checkRelations(ctx, access, class, effective)
	if err != nil {
		return core.ObjectVersionCommand{}, err
	}
	hash, err := versioning.ContentHash(stored)
	if err != nil {
		return core.ObjectVersionCommand{}, err
	}
	command.Data = encoded
	command.ContentHash = hash
	command.Relations = relations
	return command, nil
}

// validateMandatoryLanguages enforces the mandatory language rule
// (§5.2): a localized field marked required in its class must carry a
// non-empty value in every mandatory language. Like required fields
// it is a publish gate only (see prepareNormalizedCommand); drafts
// stay saveable while incomplete.
func (s *ObjectService) validateMandatoryLanguages(ctx context.Context, class fields.ClassDefinition, data map[string]any) error {
	if s.mandatory == nil {
		return nil
	}
	mandatory, err := s.mandatory.MandatoryLanguages(ctx)
	if err != nil {
		return fmt.Errorf("mandatory languages: %w", err)
	}
	if len(mandatory) == 0 {
		return nil
	}
	fields := map[string][]string{}
	missingMessage := ""
	for i := range class.Fields {
		field := &class.Fields[i]
		if !field.Required || !field.Localized {
			continue
		}
		raw, present := data[field.Name]
		if !present {
			fields[field.Name] = append(fields[field.Name], mandatory...)
			if missingMessage == "" {
				missingMessage = fmt.Sprintf("Required field %s is missing in: %s", field.Name, strings.Join(mandatory, ", "))
			}
			continue
		}
		values, ok := raw.(map[string]any)
		if !ok {
			continue // the shape validator reports this
		}
		for _, language := range mandatory {
			value, present := values[language]
			if !present || isEmptyValue(value) {
				fields[field.Name] = append(fields[field.Name], language)
				if missingMessage == "" {
					missingMessage = fmt.Sprintf("Required field %s is missing in: %s", field.Name, language)
				}
			}
		}
	}
	if len(fields) > 0 {
		return &ValidationError{Message: missingMessage, Fields: fields}
	}
	return nil
}

// isEmptyValue reports whether a localized entry counts as unfilled.
func isEmptyValue(value any) bool {
	switch typed := value.(type) {
	case nil:
		return true
	case string:
		return strings.TrimSpace(typed) == ""
	default:
		return false
	}
}

// validateCollectionEntries validates the entry data of fieldcollection
// fields against the referenced collection definitions (deep
// validation; unknown fields inside entries are rejected).
func (s *ObjectService) validateCollectionEntries(ctx context.Context, class fields.ClassDefinition, data map[string]any, enforceRequired bool) error {
	if s.collections == nil {
		return nil
	}
	for i := range class.Fields {
		field := &class.Fields[i]
		if field.FieldType != fields.FieldCollection {
			continue
		}
		value, present := data[field.Name]
		if !present {
			continue
		}
		values := []any{value}
		if field.Localized {
			values = values[:0]
			for _, localizedValue := range value.(map[string]any) {
				values = append(values, localizedValue)
			}
		}
		for _, collectionValue := range values {
			entries := collectionValue.([]any)
			if err := s.validateCollectionValues(ctx, entries, enforceRequired); err != nil {
				return err
			}
		}
	}
	return nil
}

func (s *ObjectService) validateCollectionValues(ctx context.Context, entries []any, enforceRequired bool) error {
	for _, entryAny := range entries {
		entry, ok := entryAny.(map[string]any)
		if !ok {
			continue // the shape validator reports this
		}
		entryType, _ := entry["type"].(string)
		collection, err := s.collections.Get(ctx, entryType)
		if err != nil {
			return err
		}
		if collection == nil {
			return fmt.Errorf("%w: Field collection %q is not defined", core.ErrInvalid, entryType)
		}
		definition, err := fields.ParseClassDefinition(decodeWithNumbers(collection.Fields))
		if err != nil {
			return err
		}
		entryData, ok := entry["data"].(map[string]any)
		if !ok {
			entryData = map[string]any{}
		}
		resolvedDefinition := s.resolveOptionsProviders(ctx, definition)
		var normalizedEntry any
		if enforceRequired {
			normalizedEntry, err = fields.ValidateObjectData(resolvedDefinition, entryData, nil)
		} else {
			normalizedEntry, err = fields.ValidateDraftObjectData(resolvedDefinition, entryData, nil)
		}
		if err != nil {
			return fmt.Errorf("%w: Field collection %q: %v", core.ErrInvalid, entryType, err)
		}
		entry["data"] = normalizedEntry
	}
	return nil
}
