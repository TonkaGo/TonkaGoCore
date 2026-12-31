package service

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"unicode"

	"github.com/TonkaGo/TonkaGoCore/internal/core"
	"github.com/TonkaGo/TonkaGoCore/internal/core/versioning"
	"github.com/TonkaGo/TonkaGoCore/internal/events"
	"github.com/TonkaGo/TonkaGoCore/internal/hooks"
)

// CreateSystemObject creates an unpublished, validated object attributed to
// the system. Callers must authorize and protect the operation themselves.
func (s *ObjectService) CreateSystemObject(ctx context.Context, parentID *int64, key, className string, data map[string]any, sortIndex int) (core.Object, error) {
	return s.createObject(ctx, core.UserAccess{IsAdmin: true}, nil, parentID, key, className, data, sortIndex)
}

// CreateSystemFolder creates a folder with the system identity. Callers
// must authorize and protect the operation themselves.
func (s *ObjectService) CreateSystemFolder(ctx context.Context, parentID *int64, key string) (core.Object, error) {
	if err := validateKey(key); err != nil {
		return core.Object{}, err
	}
	path, _, err := s.buildPath(ctx, parentID, key)
	if err != nil {
		return core.Object{}, err
	}
	return s.objects.Create(ctx, core.Object{
		ParentID: parentID,
		Key:      key,
		Path:     path,
		Type:     core.ObjectTypeFolder,
		Data:     json.RawMessage("{}"),
	}, core.ObjectVersionCommand{})
}

// EnsureSystemFolderByPath resolves an absolute object path to a folder,
// creating missing folder levels with the system identity (the form
// equivalent of createFolderByPath). Existing segments must
// be folders.
func (s *ObjectService) EnsureSystemFolderByPath(ctx context.Context, path string) (core.Object, error) {
	trimmed := strings.TrimSpace(path)
	if !strings.HasPrefix(trimmed, "/") {
		return core.Object{}, fmt.Errorf("%w: folder path must be absolute", core.ErrInvalid)
	}
	segments := make([]string, 0, 4)
	for _, segment := range strings.Split(strings.Trim(trimmed, "/"), "/") {
		segment = strings.TrimSpace(segment)
		if segment == "" {
			continue
		}
		if err := validateKey(segment); err != nil {
			return core.Object{}, err
		}
		segments = append(segments, segment)
	}
	if len(segments) == 0 {
		return core.Object{}, fmt.Errorf("%w: folder path requires at least one segment", core.ErrInvalid)
	}
	var parentID *int64
	for i, segment := range segments {
		candidate := "/" + strings.Join(segments[:i+1], "/")
		existing, err := s.objects.GetByPath(ctx, candidate)
		if err != nil {
			return core.Object{}, err
		}
		if existing != nil {
			if existing.Type != core.ObjectTypeFolder {
				return core.Object{}, fmt.Errorf("%w: %q exists and is not a folder", core.ErrConflict, candidate)
			}
			id := existing.ID
			parentID = &id
			continue
		}
		created, err := s.CreateSystemFolder(ctx, parentID, segment)
		if err != nil {
			return core.Object{}, err
		}
		id := created.ID
		parentID = &id
	}
	if parentID == nil {
		return core.Object{}, core.ErrNotFound
	}
	folder, err := s.objects.Get(ctx, *parentID)
	if err != nil || folder == nil {
		return core.Object{}, core.ErrNotFound
	}
	return *folder, nil
}

// sanitizeObjectKey normalizes a base key for UniqueSystemKey: '/' and
// whitespace collapse into '-', other characters pass through.
func sanitizeObjectKey(base string) string {
	base = strings.TrimSpace(base)
	var builder strings.Builder
	for _, r := range base {
		if r == '/' || r == '\\' || r == 0x7f || (r < 0x20) || unicode.IsSpace(r) {
			builder.WriteByte('-')
			continue
		}
		builder.WriteRune(r)
	}
	key := builder.String()
	for len(key) > 255 {
		runes := []rune(key)
		key = string(runes[:len(runes)-1])
	}
	return strings.Trim(key, "-")
}

// UniqueSystemKey sanitizes a base key and appends -2, -3 ... while the
// key is taken among the parent's children (all states, unlike the
// published-only template reads). editor-style getValidKey.
func (s *ObjectService) UniqueSystemKey(ctx context.Context, parentID *int64, base string) (string, error) {
	base = sanitizeObjectKey(base)
	if base == "" {
		return "", fmt.Errorf("%w: empty key base", core.ErrInvalid)
	}
	for i := 1; i <= 100; i++ {
		candidate := base
		if i > 1 {
			candidate = fmt.Sprintf("%s-%d", base, i)
		}
		if err := validateKey(candidate); err != nil {
			return "", err
		}
		count, err := s.objects.CountObjectKey(ctx, parentID, candidate)
		if err != nil {
			return "", err
		}
		if count == 0 {
			return candidate, nil
		}
	}
	return "", fmt.Errorf("%w: no unique key for base %q", core.ErrConflict, base)
}

// PublishSystemObject publishes an object with the system identity
// (working state snapshot, validated against the current class).
func (s *ObjectService) PublishSystemObject(ctx context.Context, objectID int64) (core.ObjectVersionResult, error) {
	object, class, err := s.mustObjectWithClass(ctx, objectID)
	if err != nil {
		return core.ObjectVersionResult{}, err
	}
	if object.InheritParent {
		if !s.inheritanceWritesEnabled {
			return core.ObjectVersionResult{}, fmt.Errorf("%w: Object inheritance is not available yet", core.ErrConflict)
		}
		return s.publishInheritedObjectActor(ctx, core.UserAccess{IsAdmin: true}, 0, objectID, -1, true)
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
	published := true
	data, ok := decodeWithNumbers(snapshot).(map[string]any)
	if !ok {
		return core.ObjectVersionResult{}, fmt.Errorf("publish: snapshot is not an object")
	}
	dropRemovedFields(*class, data)
	command, err := s.prepareCommand(ctx, core.UserAccess{IsAdmin: true}, *class, data, core.ObjectVersionCommand{
		ObjectID:    object.ID,
		SystemActor: true,
		Kind:        versioning.KindPublish,
		Published:   &published,
		BaseVersion: -1,
	})
	if err != nil {
		return core.ObjectVersionResult{}, err
	}
	if err := runHookBefore(s.hooks, ctx, core.ElementKindObject, hooks.ActionPublish, object.ID, object.Path, 0); err != nil {
		return core.ObjectVersionResult{}, err
	}
	result, err := s.objects.SaveVersion(ctx, command)
	if err != nil {
		return core.ObjectVersionResult{}, err
	}
	s.emitEvent(events.Event{Type: events.TypeObjectSaved, Kind: events.KindObject, ID: object.ID})
	runHookAfter(s.hooks, ctx, core.ElementKindObject, hooks.ActionPublish, object.ID, object.Path, 0)
	return result, nil
}

// UnpublishSystemObject takes an object offline with the system identity.
func (s *ObjectService) UnpublishSystemObject(ctx context.Context, objectID int64) (core.ObjectVersionResult, error) {
	object, _, err := s.mustObjectWithClass(ctx, objectID)
	if err != nil {
		return core.ObjectVersionResult{}, err
	}
	if object.InheritParent {
		if !s.inheritanceWritesEnabled {
			return core.ObjectVersionResult{}, fmt.Errorf("%w: Object inheritance is not available yet", core.ErrConflict)
		}
		return s.unpublishInheritedObjectActor(ctx, core.UserAccess{IsAdmin: true}, 0, objectID, -1, true)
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
	if err := runHookBefore(s.hooks, ctx, core.ElementKindObject, hooks.ActionUnpublish, object.ID, object.Path, 0); err != nil {
		return core.ObjectVersionResult{}, err
	}
	result, err := s.objects.SaveVersion(ctx, core.ObjectVersionCommand{
		ObjectID:    object.ID,
		SystemActor: true,
		Kind:        versioning.KindUnpublish,
		Data:        object.Data,
		Published:   &unpublished,
		ContentHash: hash,
		BaseVersion: -1,
	})
	if err != nil {
		return core.ObjectVersionResult{}, err
	}
	s.emitEvent(events.Event{Type: events.TypeObjectSaved, Kind: events.KindObject, ID: object.ID})
	runHookAfter(s.hooks, ctx, core.ElementKindObject, hooks.ActionUnpublish, object.ID, object.Path, 0)
	return result, nil
}

// UpdateSystemObject writes a validated working-state change with the
// system identity. A published object keeps its live content untouched
// until the next publish (rule 2); concurrent form posts use
// last-write-wins (no optimistic base version).
func (s *ObjectService) UpdateSystemObject(ctx context.Context, objectID int64, data map[string]any) (core.ObjectVersionResult, error) {
	object, class, err := s.mustObjectWithClass(ctx, objectID)
	if err != nil {
		return core.ObjectVersionResult{}, err
	}
	if object.InheritParent {
		if !s.inheritanceWritesEnabled {
			return core.ObjectVersionResult{}, fmt.Errorf("%w: Object inheritance is not available yet", core.ErrConflict)
		}
		note := "form update"
		return s.saveInheritedObjectActor(ctx, core.UserAccess{IsAdmin: true}, 0, objectID, data, -1, &note, true)
	}
	if err := requireSupportedObjectWrite(object); err != nil {
		return core.ObjectVersionResult{}, err
	}
	if object.Locked {
		return core.ObjectVersionResult{}, fmt.Errorf("%w: The object is write-protected", core.ErrConflict)
	}
	note := "form update"
	command, err := s.prepareCommand(ctx, core.UserAccess{IsAdmin: true}, *class, data, core.ObjectVersionCommand{
		ObjectID:    object.ID,
		SystemActor: true,
		Kind:        versioning.KindSave,
		Note:        &note,
		BaseVersion: -1,
	})
	if err != nil {
		return core.ObjectVersionResult{}, err
	}
	if err := runHookBefore(s.hooks, ctx, core.ElementKindObject, hooks.ActionSave, object.ID, object.Path, 0); err != nil {
		return core.ObjectVersionResult{}, err
	}
	previous := s.dataBeforeSave(ctx, object)
	result, err := s.objects.SaveVersion(ctx, command)
	if err != nil {
		return core.ObjectVersionResult{}, err
	}
	runHookAfterData(s.hooks, ctx, core.ElementKindObject, hooks.ActionSave, object.ID, object.Path, 0, changedSince(previous, data))
	s.emitEvent(events.Event{Type: events.TypeObjectSaved, Kind: events.KindObject, ID: object.ID})
	return result, nil
}

// DeleteSystemObject removes an object with the system identity. The
// entry moves to the recycle bin (DeletedBy 0 marks the system); the
// caller must authorize the operation.
func (s *ObjectService) DeleteSystemObject(ctx context.Context, objectID int64) error {
	object, err := s.objects.Get(ctx, objectID)
	if err != nil {
		return err
	}
	if object == nil {
		return core.ErrNotFound
	}
	return s.deleteObjectGuarded(ctx, object, core.UserAccess{IsAdmin: true}, 0, false)
}
