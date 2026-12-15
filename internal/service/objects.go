package service

import (
	"context"
	"encoding/json"
	"fmt"
	"sort"
	"strconv"
	"strings"
	"unicode"

	"github.com/tonkago/tonkago/internal/core"
	"github.com/tonkago/tonkago/internal/core/fields"
	"github.com/tonkago/tonkago/internal/core/versioning"
	"github.com/tonkago/tonkago/internal/events"
	"github.com/tonkago/tonkago/internal/hooks"
	"github.com/tonkago/tonkago/internal/store"
)

// ObjectTreeStore is the object persistence the object service needs.
type ObjectTreeStore interface {
	Create(ctx context.Context, object core.Object, firstVersion core.ObjectVersionCommand) (core.Object, error)
	Get(ctx context.Context, id int64) (*core.Object, error)
	GetByPath(ctx context.Context, path string) (*core.Object, error)
	InheritanceChain(ctx context.Context, id int64) ([]core.ObjectInheritanceSnapshot, error)
	ListChildren(ctx context.Context, parentID int64) ([]core.Object, error)
	ListRoots(ctx context.Context) ([]core.Object, error)
	Search(ctx context.Context, term string) ([]core.Object, error)
	CountChildren(ctx context.Context, id int64) (int, error)
	// CountObjectKey reports siblings with a given key; parentID nil
	// counts root objects (used for system key uniqueness).
	CountObjectKey(ctx context.Context, parentID *int64, key string) (int, error)
	SaveVersion(ctx context.Context, command core.ObjectVersionCommand) (core.ObjectVersionResult, error)
	Rename(ctx context.Context, id int64, key, newPath, oldPath string) (core.Object, error)
	MoveObject(ctx context.Context, id int64, parentID *int64, newPath, oldPath string) error
	Reorder(ctx context.Context, parentID *int64, ids []int64) error
	SetLocked(ctx context.Context, id int64, locked bool) (core.Object, error)
	Delete(ctx context.Context, id int64) error
	// DeleteSubtree removes the whole subtree in one transaction
	// (relations mirror rows sourced by the deleted objects go
	// with them; referenced documents/assets are never touched).
	DeleteSubtree(ctx context.Context, ids []int64) error
	// Template listings (render-time reads, published-only).
	ListForTemplate(ctx context.Context, filter core.ObjectListFilter) (core.ObjectListPage, error)
	ObjectForTemplate(ctx context.Context, id *int64, path string) (*core.ObjectSummary, error)
	// Studio grid (also unpublished objects).
	ListForStudio(ctx context.Context, access core.UserAccess, filter core.ObjectGridFilter) (core.ObjectListPage, error)
}

// ObjectVersionStore is the version persistence the object service needs.
type ObjectVersionStore interface {
	List(ctx context.Context, elementType core.ElementType, elementID int64) ([]versioning.Version, error)
	Get(ctx context.Context, elementType core.ElementType, elementID int64, number int) (*versioning.Version, error)
	DeleteAll(ctx context.Context, elementType core.ElementType, elementID int64) (int64, error)
	DeleteDraftsForElement(ctx context.Context, elementType core.ElementType, elementID int64) (int64, error)
	DeleteDraft(ctx context.Context, elementType core.ElementType, elementID, userID int64) (bool, error)
}

// DefaultLanguageProvider resolves the configured language used when an
// older version crosses a localized/non-localized field boundary.
type DefaultLanguageProvider interface {
	DefaultLanguage(ctx context.Context) (string, error)
}

// ObjectService implements the object use cases: folder and object
// creation, validated saves with version history, publish and unpublish,
// restore and deletion. All content changes run through it, so nothing
// bypasses the versioning (ARCHITECTURE.md §5.7, §7).
type ObjectService struct {
	objects                  ObjectTreeStore
	versions                 ObjectVersionStore
	classes                  ObjectClassStore
	assets                   RelationAssetLookup
	documents                RelationDocumentLookup
	languages                DefaultLanguageProvider
	mandatory                MandatoryLanguagesProvider
	collections              CollectionDefinitionLookup
	selectOptions            SelectOptionsLookup
	emit                     func(events.Event)
	extras                   extrasCleaner
	workflows                extrasCleaner
	schedules                extrasCleaner
	recycle                  recycleBinWriter
	hooks                    hookRunner
	dependencies             *DependenciesService
	inheritanceWritesEnabled bool
}

// EnableInheritanceWrites enables the still-experimental inherited write paths.
// It must only be configured before the service starts handling requests.
func (s *ObjectService) EnableInheritanceWrites() {
	s.inheritanceWritesEnabled = true
}

// SetHooks wires the lifecycle hook registry (optional).
func (s *ObjectService) SetHooks(runner hookRunner) {
	s.hooks = runner
}

type RelationAssetLookup interface {
	Get(ctx context.Context, id int64) (*core.Asset, error)
}

type RelationDocumentLookup interface {
	Get(ctx context.Context, id int64) (*core.Document, error)
}

// SetRelationTargets wires the stores used to resolve mixed relations.
func (s *ObjectService) SetRelationTargets(assets RelationAssetLookup, documents RelationDocumentLookup) {
	s.assets = assets
	s.documents = documents
}

// CollectionDefinitionLookup resolves field collection definitions for
// the deep validation and relation mirroring of collection entries.
type CollectionDefinitionLookup interface {
	Get(ctx context.Context, key string) (*store.FieldCollection, error)
}

// SetCollectionStore wires the field collection lookup (optional; nil
// disables the deep collection validation).
func (s *ObjectService) SetCollectionStore(lookup CollectionDefinitionLookup) {
	s.collections = lookup
}

// SelectOptionsLookup resolves a named select option list to its
// values for validation (options_provider fields).
type SelectOptionsLookup interface {
	ValuesFor(ctx context.Context, key string) []string
}

// SetSelectOptions wires the select option list lookup (optional;
// without it provider fields validate against an empty list).
func (s *ObjectService) SetSelectOptions(lookup SelectOptionsLookup) {
	s.selectOptions = lookup
}

// resolveOptionsProviders fills Options from the named select
// option lists before validation (fail-closed: a missing list
// resolves to no values, so every submitted value is rejected).
// The resolved definition is a copy; stored class definitions keep
// the provider reference.
func (s *ObjectService) resolveOptionsProviders(ctx context.Context, definition fields.ClassDefinition) fields.ClassDefinition {
	needs := false
	for _, field := range definition.Fields {
		if field.OptionsProvider != "" {
			needs = true
			break
		}
	}
	if !needs {
		return definition
	}
	resolved := definition
	resolved.Fields = make([]fields.FieldDefinition, len(definition.Fields))
	copy(resolved.Fields, definition.Fields)
	for i := range resolved.Fields {
		field := &resolved.Fields[i]
		if field.OptionsProvider == "" {
			continue
		}
		if s.selectOptions != nil {
			field.Options = s.selectOptions.ValuesFor(ctx, field.OptionsProvider)
		} else {
			field.Options = nil
		}
	}
	return resolved
}

func NewObjectService(objects ObjectTreeStore, versions ObjectVersionStore, classes ObjectClassStore) *ObjectService {
	return &ObjectService{objects: objects, versions: versions, classes: classes}
}

func (s *ObjectService) SetDefaultLanguageProvider(provider DefaultLanguageProvider) {
	s.languages = provider
}

// MandatoryLanguagesProvider resolves the mandatory language codes
// (languages flagged in the language settings); wired after
// construction.
type MandatoryLanguagesProvider interface {
	MandatoryLanguages(ctx context.Context) ([]string, error)
}

// SetMandatoryLanguages wires the mandatory language check (optional;
// without it no mandatory validation runs).
func (s *ObjectService) SetMandatoryLanguages(provider MandatoryLanguagesProvider) {
	s.mandatory = provider
}

// SetRecycleBin wires the recycle bin snapshot writer (optional).
func (s *ObjectService) SetRecycleBin(write recycleBinWriter) {
	s.recycle = write
}

func (s *ObjectService) recycleSnapshot(ctx context.Context, object *core.Object, userID int64) {
	if s.recycle == nil {
		return
	}
	payload, err := json.Marshal(object)
	if err != nil {
		return
	}
	s.recycle(ctx, core.NewRecycleBinEntry{
		ElementKind: core.ElementKindObject,
		ElementID:   object.ID,
		Path:        object.Path,
		KeyName:     object.Key,
		ElementType: object.Type,
		Payload:     payload,
		DeletedBy:   userID,
	})
}

// SetExtrasCleanup wires the extras cleanup (optional).
func (s *ObjectService) SetExtrasCleanup(clean extrasCleaner) {
	s.extras = clean
}

// SetWorkflowCleanup wires the workflow-state cleanup (optional).
func (s *ObjectService) SetWorkflowCleanup(clean extrasCleaner) {
	s.workflows = clean
}

// SetSchedulesCleanup wires the schedule cleanup (optional).
func (s *ObjectService) SetSchedulesCleanup(clean extrasCleaner) {
	s.schedules = clean
}

func (s *ObjectService) cleanupExtras(ctx context.Context, id int64) {
	if s.extras != nil {
		_ = s.extras(ctx, core.ElementKindObject, id)
	}
	if s.workflows != nil {
		_ = s.workflows(ctx, core.ElementKindObject, id)
	}
	if s.schedules != nil {
		_ = s.schedules(ctx, core.ElementKindObject, id)
	}
}

// SetEmitter wires the studio event hub (optional).
func (s *ObjectService) SetEmitter(emit func(events.Event)) {
	s.emit = emit
}

// emitEvent publishes an event when an emitter is wired (nil-safe).
func (s *ObjectService) emitEvent(event events.Event) {
	if s.emit != nil {
		s.emit(event)
	}
}

// GridForStudio backs the studio object grid: objects of one class (or
// all), search, published filter, order and pagination — including
// unpublished objects. Requires can_list at the root.
func (s *ObjectService) GridForStudio(ctx context.Context, access core.UserAccess, filter core.ObjectGridFilter) (core.ObjectListPage, error) {
	if err := requireRight(access, core.ElementObject, "/", core.RightList); err != nil {
		return core.ObjectListPage{}, err
	}
	if filter.PerPage < 1 {
		filter.PerPage = 25
	}
	if filter.PerPage > 100 {
		filter.PerPage = 100
	}
	if filter.Page < 1 {
		filter.Page = 1
	}
	if filter.ParentID > 0 {
		parent, err := s.objects.Get(ctx, filter.ParentID)
		if err != nil {
			return core.ObjectListPage{}, fmt.Errorf("grid parent: %w", err)
		}
		if parent == nil {
			return core.ObjectListPage{}, fmt.Errorf("grid parent: %w", core.ErrNotFound)
		}
		filter.ParentPath = parent.Path
	}
	page, err := s.objects.ListForStudio(ctx, access, filter)
	if err != nil {
		return core.ObjectListPage{}, err
	}
	if classes, err := s.classes.List(ctx); err == nil {
		definitions := make(map[string]fields.ClassDefinition, len(classes))
		for _, class := range classes {
			if parsed, err := ParsedDefinition(class); err == nil {
				definitions[class.Key] = parsed
			}
		}
		for i := range page.Items {
			item := &page.Items[i]
			definition, ok := definitions[item.ClassKey]
			if !ok || len(item.Data) == 0 {
				continue
			}
			var data map[string]any
			if err := json.Unmarshal(item.Data, &data); err != nil {
				continue
			}
			stripPasswordFields(definition, data)
			if marshaled, err := json.Marshal(data); err == nil {
				item.Data = marshaled
			}
		}
	}
	return page, nil
}

// ListForTemplate backs the template object listing: published objects// of one class with conditions and pagination. Per page is clamped to
// 1..100, the page starts at 1.
func (s *ObjectService) ListForTemplate(ctx context.Context, filter core.ObjectListFilter) (core.ObjectListPage, error) {
	if filter.PerPage < 1 {
		filter.PerPage = 10
	}
	if filter.PerPage > 100 {
		filter.PerPage = 100
	}
	if filter.Page < 1 {
		filter.Page = 1
	}
	page, err := s.objects.ListForTemplate(ctx, filter)
	if err != nil {
		return core.ObjectListPage{}, fmt.Errorf("template listing: %w", err)
	}
	return page, nil
}

// ObjectForTemplate returns one published object by id or path for the
// template; nil when missing or unpublished.
func (s *ObjectService) ObjectForTemplate(ctx context.Context, id *int64, path string) (*core.ObjectSummary, error) {
	summary, err := s.objects.ObjectForTemplate(ctx, id, path)
	if err != nil {
		return nil, fmt.Errorf("template object: %w", err)
	}
	return summary, nil
}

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

// CreateSystemObject creates an unpublished, validated object attributed to
// the system. Callers must authorize and protect the operation themselves.
func (s *ObjectService) CreateSystemObject(ctx context.Context, parentID *int64, key, className string, data map[string]any, sortIndex int) (core.Object, error) {
	return s.createObject(ctx, core.UserAccess{IsAdmin: true}, nil, parentID, key, className, data, sortIndex)
}

func (s *ObjectService) createObject(ctx context.Context, access core.UserAccess, userID *int64, parentID *int64, key, className string, data map[string]any, sortIndex int) (core.Object, error) {
	if err := validateKey(key); err != nil {
		return core.Object{}, err
	}
	class, err := s.mustClass(ctx, className)
	if err != nil {
		return core.Object{}, err
	}
	definition, err := ParsedDefinition(*class)
	if err != nil {
		return core.Object{}, err
	}
	path, parent, err := s.buildPath(ctx, parentID, key)
	if err != nil {
		return core.Object{}, err
	}
	if err := requireRight(access, core.ElementObject, parentPathOf(parent), core.RightCreate); err != nil {
		return core.Object{}, err
	}
	// Class whitelist (users.classes parity): a non-empty
	// AllowedClasses list from the user's roles restricts creation to
	// those class keys (matched against the class key OR name).
	if !access.IsAdmin && len(access.AllowedClasses) > 0 && !containsString(access.AllowedClasses, class.Key) && !containsString(access.AllowedClasses, class.Name) {
		return core.Object{}, fmt.Errorf("%w: Klasse %q ist für diesen Benutzer nicht freigegeben", core.ErrForbidden, class.Name)
	}
	// ReferenceCMS-style tree inheritance: a new object of a class that allows
	// inheritance under an object parent of the same class is always an
	// inheriting child; its payload is stored as explicit overrides only.
	if s.inheritanceWritesEnabled && parent != nil &&
		parent.Type == core.ObjectTypeObject && parent.ClassID != nil &&
		*parent.ClassID == class.ID && definition.AllowInheritance {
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
// equivalent of ReferenceCMS's createFolderByPath). Existing segments must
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
// published-only template reads). ReferenceCMS-style getValidKey.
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
			return core.ObjectVersionResult{}, fmt.Errorf("%w: Objektvererbung ist noch nicht freigegeben", core.ErrConflict)
		}
		return s.publishInheritedObjectActor(ctx, core.UserAccess{IsAdmin: true}, 0, objectID, -1, true)
	}
	if err := requireSupportedObjectWrite(object); err != nil {
		return core.ObjectVersionResult{}, err
	}
	if object.Locked {
		return core.ObjectVersionResult{}, fmt.Errorf("%w: Objekt ist gegen Schreiben gesperrt", core.ErrConflict)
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
			return core.ObjectVersionResult{}, fmt.Errorf("%w: Objektvererbung ist noch nicht freigegeben", core.ErrConflict)
		}
		return s.unpublishInheritedObjectActor(ctx, core.UserAccess{IsAdmin: true}, 0, objectID, -1, true)
	}
	if err := requireSupportedObjectWrite(object); err != nil {
		return core.ObjectVersionResult{}, err
	}
	if object.Locked {
		return core.ObjectVersionResult{}, fmt.Errorf("%w: Objekt ist gegen Schreiben gesperrt", core.ErrConflict)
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
			return core.ObjectVersionResult{}, fmt.Errorf("%w: Objektvererbung ist noch nicht freigegeben", core.ErrConflict)
		}
		note := "form update"
		return s.saveInheritedObjectActor(ctx, core.UserAccess{IsAdmin: true}, 0, objectID, data, -1, &note, true)
	}
	if err := requireSupportedObjectWrite(object); err != nil {
		return core.ObjectVersionResult{}, err
	}
	if object.Locked {
		return core.ObjectVersionResult{}, fmt.Errorf("%w: Objekt ist gegen Schreiben gesperrt", core.ErrConflict)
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
	result, err := s.objects.SaveVersion(ctx, command)
	if err != nil {
		return core.ObjectVersionResult{}, err
	}
	runHookAfter(s.hooks, ctx, core.ElementKindObject, hooks.ActionSave, object.ID, object.Path, 0)
	s.emitEvent(events.Event{Type: events.TypeObjectSaved, Kind: events.KindObject, ID: object.ID})
	return result, nil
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
		return core.ObjectVersionResult{}, fmt.Errorf("%w: Objekt ist gegen Schreiben gesperrt", core.ErrConflict)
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
	result, err := s.objects.SaveVersion(ctx, command)
	if err != nil {
		return core.ObjectVersionResult{}, err
	}
	// An explicit save discards the autosave draft (rule 3).
	if _, err := s.versions.DeleteDraft(ctx, core.ElementObject, object.ID, userID); err != nil {
		return core.ObjectVersionResult{}, err
	}
	s.emitEvent(events.Event{Type: events.TypeObjectSaved, Kind: events.KindObject, ID: object.ID})
	runHookAfter(s.hooks, ctx, core.ElementKindObject, hooks.ActionSave, object.ID, object.Path, userID)
	return result, nil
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
			return core.ObjectVersionResult{}, fmt.Errorf("%w: Objektvererbung ist noch nicht freigegeben", core.ErrConflict)
		}
		return s.publishInheritedObject(ctx, access, userID, objectID, baseVersion)
	}
	if err := requireSupportedObjectWrite(object); err != nil {
		return core.ObjectVersionResult{}, err
	}
	if object.Locked {
		return core.ObjectVersionResult{}, fmt.Errorf("%w: Objekt ist gegen Schreiben gesperrt", core.ErrConflict)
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
			return core.ObjectVersionResult{}, fmt.Errorf("%w: Objektvererbung ist noch nicht freigegeben", core.ErrConflict)
		}
		return s.unpublishInheritedObject(ctx, access, userID, objectID, baseVersion)
	}
	if err := requireSupportedObjectWrite(object); err != nil {
		return core.ObjectVersionResult{}, err
	}
	if object.Locked {
		return core.ObjectVersionResult{}, fmt.Errorf("%w: Objekt ist gegen Schreiben gesperrt", core.ErrConflict)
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
			return core.ObjectVersionResult{}, fmt.Errorf("%w: Objektvererbung ist noch nicht freigegeben", core.ErrConflict)
		}
		return s.restoreInheritedObject(ctx, access, userID, objectID, number)
	}
	if err := requireSupportedObjectWrite(object); err != nil {
		return core.ObjectVersionResult{}, err
	}
	if object.Locked {
		return core.ObjectVersionResult{}, fmt.Errorf("%w: Objekt ist gegen Schreiben gesperrt", core.ErrConflict)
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
	result, err := s.objects.SaveVersion(ctx, command)
	if err != nil {
		return core.ObjectVersionResult{}, err
	}
	runHookAfter(s.hooks, ctx, core.ElementKindObject, hooks.ActionSave, object.ID, object.Path, userID)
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

// ResolveLocalizedTemplateData flattens localized object values for the
// public template output: localized fields (per the class definition)
// become the value of the requested language, falling back to the
// configured default language and then to any stored value.
func (s *ObjectService) ResolveLocalizedTemplateData(ctx context.Context, classKey string, data map[string]any, language string) error {
	if len(data) == 0 {
		return nil
	}
	class, err := s.classes.GetByKey(ctx, classKey)
	if err != nil {
		return err
	}
	if class == nil {
		return nil
	}
	definition, err := ParsedDefinition(*class)
	if err != nil {
		return err
	}
	var localized []string
	for _, field := range definition.Fields {
		if field.Localized {
			localized = append(localized, field.Name)
		}
	}
	if len(localized) == 0 {
		return nil
	}
	fallback, _ := s.defaultLanguageCode(ctx)
	for _, name := range localized {
		value, present := data[name]
		if !present {
			continue
		}
		localizedValues, ok := value.(map[string]any)
		if !ok {
			continue
		}
		picked := ""
		if stored, hasLanguage := localizedValues[language]; hasLanguage {
			if text, isText := stored.(string); isText {
				picked = text
			}
		}
		if picked == "" && fallback != "" {
			if stored, hasLanguage := localizedValues[fallback]; hasLanguage {
				if text, isText := stored.(string); isText {
					picked = text
				}
			}
		}
		if picked == "" {
			for _, stored := range localizedValues {
				if text, isText := stored.(string); isText && text != "" {
					picked = text
					break
				}
			}
		}
		data[name] = picked
	}
	return nil
}

func (s *ObjectService) defaultLanguageCode(ctx context.Context) (string, error) {
	if s.languages == nil {
		return "", fmt.Errorf("restore localized field data: default language provider is not configured")
	}
	code, err := s.languages.DefaultLanguage(ctx)
	if err != nil {
		return "", fmt.Errorf("restore localized field data: %w", err)
	}
	if strings.TrimSpace(code) == "" {
		return "", fmt.Errorf("restore localized field data: configured default language is empty")
	}
	return code, nil
}

// Get returns an object by id; it requires can_view on its path.
func (s *ObjectService) Get(ctx context.Context, access core.UserAccess, id int64) (*core.Object, error) {
	object, err := s.objects.Get(ctx, id)
	if err != nil {
		return nil, err
	}
	if object != nil {
		if err := requireRight(access, core.ElementObject, object.Path, core.RightView); err != nil {
			return nil, err
		}
	}
	return object, nil
}

// GetByPath returns an object by its full path; it requires can_view.
func (s *ObjectService) GetByPath(ctx context.Context, access core.UserAccess, path string) (*core.Object, error) {
	object, err := s.objects.GetByPath(ctx, path)
	if err != nil {
		return nil, err
	}
	if object != nil {
		if err := requireRight(access, core.ElementObject, object.Path, core.RightView); err != nil {
			return nil, err
		}
	}
	return object, nil
}

// ListChildren returns the children of a node; it requires can_list on
// the parent path.
func (s *ObjectService) ListChildren(ctx context.Context, access core.UserAccess, parentID int64) ([]core.Object, error) {
	parent, err := s.objects.Get(ctx, parentID)
	if err != nil {
		return nil, err
	}
	if parent == nil {
		return nil, core.ErrNotFound
	}
	if err := requireRight(access, core.ElementObject, parent.Path, core.RightList); err != nil {
		return nil, err
	}
	return s.objects.ListChildren(ctx, parentID)
}

// ListRoots returns the root nodes; it requires can_list on the root.
func (s *ObjectService) ListRoots(ctx context.Context, access core.UserAccess) ([]core.Object, error) {
	if err := requireRight(access, core.ElementObject, "/", core.RightList); err != nil {
		return nil, err
	}
	return s.objects.ListRoots(ctx)
}

// SearchResult groups the matches of a search over classes and objects.
type SearchResult struct {
	Classes []core.ObjectClass
	Objects []core.Object
}

// Search finds classes by name and objects by key or path. Objects the
// caller may not view are filtered out (default deny).
func (s *ObjectService) Search(ctx context.Context, access core.UserAccess, term string) (SearchResult, error) {
	result := SearchResult{}
	if term == "" {
		return result, nil
	}
	matchedClasses, err := s.classes.Search(ctx, term)
	if err != nil {
		return result, err
	}
	for _, class := range matchedClasses {
		if access.IsAdmin || access.HasPermission(PermissionClassesManage) || len(access.AllowedClasses) == 0 ||
			containsString(access.AllowedClasses, class.Key) || containsString(access.AllowedClasses, class.Name) {
			result.Classes = append(result.Classes, class)
		}
	}
	matchedObjects, err := s.objects.Search(ctx, term)
	if err != nil {
		return result, err
	}
	result.Objects = make([]core.Object, 0, len(matchedObjects))
	for _, object := range matchedObjects {
		if !access.Allows(core.ElementObject, object.Path, core.RightView) {
			continue
		}
		result.Objects = append(result.Objects, object)
	}
	return result, nil
}

// History returns the version list of an object, newest first; it
// requires can_view on the object path.
func (s *ObjectService) History(ctx context.Context, access core.UserAccess, objectID int64) ([]versioning.Version, error) {
	object, err := s.objects.Get(ctx, objectID)
	if err != nil {
		return nil, err
	}
	if object == nil {
		return nil, core.ErrNotFound
	}
	if err := requireRight(access, core.ElementObject, object.Path, core.RightView); err != nil {
		return nil, err
	}
	return s.versions.List(ctx, core.ElementObject, objectID)
}

// Rename changes the key of an object and updates its path. Children
// keep their paths until the subtree move lands; the rename is refused
// for locked nodes.
func (s *ObjectService) Rename(ctx context.Context, access core.UserAccess, objectID int64, newKey string) (core.Object, error) {
	object, err := s.objects.Get(ctx, objectID)
	if err != nil {
		return core.Object{}, err
	}
	if object == nil {
		return core.Object{}, core.ErrNotFound
	}
	if err := requireRight(access, core.ElementObject, object.Path, core.RightRename); err != nil {
		return core.Object{}, err
	}
	if object.Locked {
		return core.Object{}, fmt.Errorf("%w: Objekt ist gesperrt", core.ErrConflict)
	}
	if err := validateKey(newKey); err != nil {
		return core.Object{}, err
	}
	newPath := object.Path[:len(object.Path)-len(object.Key)] + newKey
	if err := runHookBefore(s.hooks, ctx, core.ElementKindObject, hooks.ActionRename, objectID, object.Path, access.UserID); err != nil {
		return core.Object{}, err
	}
	renamed, err := s.objects.Rename(ctx, objectID, newKey, newPath, object.Path)
	if err == nil {
		s.emitEvent(events.Event{Type: events.TypeObjectRenamed, Kind: events.KindObject, ID: objectID})
		runHookAfter(s.hooks, ctx, core.ElementKindObject, hooks.ActionRename, objectID, renamed.Path, access.UserID)
	}
	return renamed, err
}

// SetLocked toggles the write protection of an object; locked objects
// refuse saves and renames until unlocked.
func (s *ObjectService) SetLocked(ctx context.Context, access core.UserAccess, objectID int64, locked bool) (core.Object, error) {
	object, err := s.objects.Get(ctx, objectID)
	if err != nil {
		return core.Object{}, err
	}
	if object == nil {
		return core.Object{}, core.ErrNotFound
	}
	if err := requireRight(access, core.ElementObject, object.Path, core.RightSave); err != nil {
		return core.Object{}, err
	}
	return s.objects.SetLocked(ctx, objectID, locked)
}

// Reorder changes only the sort order of one complete sibling list. It
// never changes parent_id, so inherited objects remain under their parent.
func (s *ObjectService) Reorder(ctx context.Context, access core.UserAccess, parentID *int64, ids []int64) error {
	if len(ids) == 0 {
		return fmt.Errorf("%w: mindestens ein Objekt erforderlich", core.ErrInvalid)
	}

	var siblings []core.Object
	if parentID == nil {
		if err := requireRight(access, core.ElementObject, "/", core.RightSave); err != nil {
			return err
		}
		var err error
		siblings, err = s.objects.ListRoots(ctx)
		if err != nil {
			return err
		}
	} else {
		parent, err := s.objects.Get(ctx, *parentID)
		if err != nil {
			return err
		}
		if parent == nil {
			return core.ErrNotFound
		}
		if err := requireRight(access, core.ElementObject, parent.Path, core.RightSave); err != nil {
			return err
		}
		siblings, err = s.objects.ListChildren(ctx, *parentID)
		if err != nil {
			return err
		}
	}

	if len(ids) != len(siblings) {
		return fmt.Errorf("%w: Sortierung muss alle Geschwister enthalten", core.ErrConflict)
	}
	byID := make(map[int64]core.Object, len(siblings))
	for _, sibling := range siblings {
		byID[sibling.ID] = sibling
	}
	seen := make(map[int64]struct{}, len(ids))
	for _, id := range ids {
		if _, duplicate := seen[id]; duplicate {
			return fmt.Errorf("%w: doppelte Objekt-ID in Sortierung", core.ErrInvalid)
		}
		seen[id] = struct{}{}
		sibling, found := byID[id]
		if !found {
			return fmt.Errorf("%w: Objekt %d gehört nicht unter diesen Elternteil", core.ErrConflict, id)
		}
		if sibling.Locked {
			return fmt.Errorf("%w: Objekt %s ist gesperrt", core.ErrConflict, sibling.Key)
		}
	}
	return s.objects.Reorder(ctx, parentID, ids)
}

// Move moves an object below a new parent folder; locked objects refuse
// the move and cycles are refused. The subtree paths update in one
// transaction (ARCHITECTURE.md §5).
func (s *ObjectService) Move(ctx context.Context, access core.UserAccess, objectID int64, parentID *int64) (core.Object, error) {
	object, err := s.objects.Get(ctx, objectID)
	if err != nil {
		return core.Object{}, err
	}
	if object == nil {
		return core.Object{}, core.ErrNotFound
	}
	if err := requireRight(access, core.ElementObject, object.Path, core.RightRename); err != nil {
		return core.Object{}, err
	}
	if err := requireSupportedObjectWrite(object); err != nil {
		return core.Object{}, err
	}
	if object.Locked {
		return core.Object{}, fmt.Errorf("%w: Objekt ist gesperrt", core.ErrConflict)
	}

	var parent *core.Object
	if parentID != nil {
		parent, err = s.objects.Get(ctx, *parentID)
		if err != nil {
			return core.Object{}, err
		}
		if parent == nil {
			return core.Object{}, core.ErrNotFound
		}
		if parent.Type != core.ObjectTypeFolder {
			return core.Object{}, fmt.Errorf("%w: Ziel ist für diese Aktion ungeeignet", core.ErrConflict)
		}
		// Cycle: the target must not sit below the source.
		if strings.HasPrefix(parent.Path+"/", object.Path+"/") {
			return core.Object{}, fmt.Errorf("%w: Ziel liegt unterhalb der Quelle", core.ErrConflict)
		}
	}
	var newPath string
	if parent != nil {
		newPath = parent.Path + "/" + object.Key
	} else if object.ParentID != nil {
		newPath = "/" + object.Key
	} else {
		// Already a root node with no target: nothing to do.
		return *object, nil
	}
	if newPath == object.Path {
		return *object, nil
	}
	targetPath := "/"
	if parent != nil {
		targetPath = parent.Path
	}
	if err := requireRight(access, core.ElementObject, targetPath, core.RightCreate); err != nil {
		return core.Object{}, err
	}
	if existing, err := s.objects.GetByPath(ctx, newPath); err != nil {
		return core.Object{}, err
	} else if existing != nil && existing.ID != objectID {
		return core.Object{}, fmt.Errorf("%w: Ziel ist bereits belegt", core.ErrConflict)
	}
	if err := runHookBefore(s.hooks, ctx, core.ElementKindObject, hooks.ActionMove, objectID, object.Path, access.UserID); err != nil {
		return core.Object{}, err
	}
	if err := s.objects.MoveObject(ctx, objectID, parentID, newPath, object.Path); err != nil {
		return core.Object{}, err
	}
	moved, err := s.objects.Get(ctx, objectID)
	if err != nil {
		return core.Object{}, err
	}
	if moved == nil {
		return core.Object{}, core.ErrNotFound
	}
	s.emitEvent(events.Event{Type: events.TypeObjectMoved, Kind: events.KindObject, ID: objectID})
	runHookAfter(s.hooks, ctx, core.ElementKindObject, hooks.ActionMove, objectID, moved.Path, access.UserID)
	return *moved, nil
}

// Delete removes an object without children together with its versions
// and drafts (rule 11); it requires can_delete on the object path.
func (s *ObjectService) Delete(ctx context.Context, access core.UserAccess, objectID int64) error {
	return s.deleteWithAccess(ctx, access, objectID, false)
}

// DeleteForced is used after the admin dependency guard or an explicit
// force request. It still checks the caller's deletion permission.
func (s *ObjectService) DeleteForced(ctx context.Context, access core.UserAccess, objectID int64) error {
	return s.deleteWithAccess(ctx, access, objectID, true)
}

func (s *ObjectService) deleteWithAccess(ctx context.Context, access core.UserAccess, objectID int64, force bool) error {
	object, err := s.objects.Get(ctx, objectID)
	if err != nil {
		return err
	}
	if object == nil {
		return core.ErrNotFound
	}
	if err := requireRight(access, core.ElementObject, object.Path, core.RightDelete); err != nil {
		return err
	}
	return s.deleteObjectGuarded(ctx, object, access, access.UserID, force)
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

func (s *ObjectService) deleteObjectGuarded(ctx context.Context, object *core.Object, access core.UserAccess, userID int64, force bool) error {
	if !force && s.dependencies != nil {
		return s.dependencies.guardDeletion(ctx, core.ElementKindObject, object.ID, object.Path, func() error {
			return s.deleteObject(ctx, object, access, userID)
		})
	}
	return s.deleteObject(ctx, object, access, userID)
}

func (s *ObjectService) deleteObject(ctx context.Context, object *core.Object, access core.UserAccess, userID int64) error {
	// Deleting a folder deletes the whole subtree (objects with
	// their versions, drafts and extras). Referenced documents and
	// assets are never deleted with it; external references to
	// elements inside the subtree are refused by the dependency
	// guard. Inheriting descendants die with the subtree, so no
	// survivor can lose its inheritance parent.
	subtree, err := s.objectSubtree(ctx, *object)
	if err != nil {
		return err
	}
	for i := range subtree {
		if err := requireRight(access, core.ElementObject, subtree[i].Path, core.RightDelete); err != nil {
			return err
		}
	}
	for i := range subtree {
		if err := runHookBefore(s.hooks, ctx, core.ElementKindObject, hooks.ActionDelete, subtree[i].ID, subtree[i].Path, userID); err != nil {
			return err
		}
	}
	for i := range subtree {
		s.recycleSnapshot(ctx, &subtree[i], userID)
	}
	ids := make([]int64, len(subtree))
	for i := range subtree {
		ids[i] = subtree[i].ID
	}
	if err := s.objects.DeleteSubtree(ctx, ids); err != nil {
		return err
	}
	for i := range subtree {
		if _, err := s.versions.DeleteAll(ctx, core.ElementObject, subtree[i].ID); err != nil {
			return err
		}
		if _, err := s.versions.DeleteDraftsForElement(ctx, core.ElementObject, subtree[i].ID); err != nil {
			return err
		}
		s.cleanupExtras(ctx, subtree[i].ID)
	}
	for i := range subtree {
		s.emitEvent(events.Event{Type: events.TypeObjectDeleted, Kind: events.KindObject, ID: subtree[i].ID})
		runHookAfter(s.hooks, ctx, core.ElementKindObject, hooks.ActionDelete, subtree[i].ID, subtree[i].Path, userID)
	}
	return nil
}

// objectSubtree returns root plus all descendants, descendants
// first (deepest first) so parents never outlive their children.
func (s *ObjectService) objectSubtree(ctx context.Context, root core.Object) ([]core.Object, error) {
	var out []core.Object
	var walk func(parent core.Object) error
	walk = func(parent core.Object) error {
		children, err := s.objects.ListChildren(ctx, parent.ID)
		if err != nil {
			return err
		}
		for i := range children {
			if err := walk(children[i]); err != nil {
				return err
			}
		}
		out = append(out, parent)
		return nil
	}
	if err := walk(root); err != nil {
		return nil, err
	}
	return out, nil
}

// Copy duplicates an object (including the whole subtree below a
// folder) under targetParentID (nil = root). The copy keeps the
// source working-state data; a published source is republished, an
// unpublished one stays a draft. Folder copies recurse. Key
// collisions get a numeric suffix. Inheriting sources are refused:
// a copy cannot guess which parent it should inherit from, and the
// regular write paths reject inherited objects anyway.
func (s *ObjectService) Copy(ctx context.Context, access core.UserAccess, userID, sourceID int64, targetParentID *int64) (core.Object, error) {
	source, err := s.objects.Get(ctx, sourceID)
	if err != nil {
		return core.Object{}, err
	}
	if source == nil {
		return core.Object{}, core.ErrNotFound
	}
	if err := requireRight(access, core.ElementObject, source.Path, core.RightView); err != nil {
		return core.Object{}, err
	}
	if err := requireSupportedObjectWrite(source); err != nil {
		return core.Object{}, err
	}
	if targetParentID != nil {
		parent, err := s.objects.Get(ctx, *targetParentID)
		if err != nil {
			return core.Object{}, err
		}
		if parent == nil {
			return core.Object{}, core.ErrNotFound
		}
		if parent.Type != core.ObjectTypeFolder {
			return core.Object{}, fmt.Errorf("%w: Ziel ist für diese Aktion ungeeignet", core.ErrConflict)
		}
		if parent.ID == source.ID || strings.HasPrefix(parent.Path+"/", source.Path+"/") {
			return core.Object{}, fmt.Errorf("%w: Ziel liegt im eigenen Teilbaum", core.ErrConflict)
		}
	}
	subtree, err := s.objectSubtree(ctx, *source)
	if err != nil {
		return core.Object{}, err
	}
	// Subtree is deepest-first; the root is last and starts the copy.
	copied := make(map[int64]int64, len(subtree))
	var rootCopy core.Object
	for i := len(subtree) - 1; i >= 0; i-- {
		node := subtree[i]
		if err := requireRight(access, core.ElementObject, node.Path, core.RightView); err != nil {
			return core.Object{}, err
		}
		if err := requireSupportedObjectWrite(&node); err != nil {
			return core.Object{}, err
		}
		parentID := targetParentID
		if node.ID != source.ID {
			newParentID := copied[*node.ParentID]
			parentID = &newParentID
		}
		key, err := s.uniqueObjectKey(ctx, parentID, node.Key)
		if err != nil {
			return core.Object{}, err
		}
		if node.Type == core.ObjectTypeFolder {
			created, err := s.CreateFolder(ctx, access, userID, parentID, key, node.SortIndex)
			if err != nil {
				return core.Object{}, err
			}
			copied[node.ID] = created.ID
			if node.ID == source.ID {
				rootCopy = created
			}
			continue
		}
		if node.ClassID == nil {
			return core.Object{}, fmt.Errorf("%w: object without class", core.ErrConflict)
		}
		class, err := s.classes.Get(ctx, *node.ClassID)
		if err != nil {
			return core.Object{}, err
		}
		if class == nil {
			return core.Object{}, fmt.Errorf("%w: class of object is gone", core.ErrNotFound)
		}
		snapshot, err := s.workingState(ctx, &node)
		if err != nil {
			return core.Object{}, err
		}
		data, ok := decodeWithNumbers(snapshot).(map[string]any)
		if !ok {
			return core.Object{}, fmt.Errorf("copy: snapshot of object %d is not an object", node.ID)
		}
		created, err := s.createObject(ctx, access, &userID, parentID, key, class.Name, data, node.SortIndex)
		if err != nil {
			return core.Object{}, err
		}
		if node.Published {
			if _, err := s.Publish(ctx, access, userID, created.ID, 1); err != nil {
				return core.Object{}, err
			}
		}
		copied[node.ID] = created.ID
		if node.ID == source.ID {
			rootCopy = created
		}
	}
	final, err := s.objects.Get(ctx, rootCopy.ID)
	if err != nil || final == nil {
		return rootCopy, err
	}
	return *final, nil
}

// uniqueObjectKey returns key, or key-2, key-3 ... while a sibling
// already uses it.
func (s *ObjectService) uniqueObjectKey(ctx context.Context, parentID *int64, key string) (string, error) {
	for suffix := 1; ; suffix++ {
		candidate := key
		if suffix > 1 {
			candidate = fmt.Sprintf("%s-%d", key, suffix)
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
		if suffix > 100 {
			return "", fmt.Errorf("%w: kein freier Key unter %s", core.ErrConflict, key)
		}
	}
}

func requireSupportedObjectWrite(object *core.Object) error {
	if object.InheritParent {
		return fmt.Errorf("%w: vererbte Objekte können noch nicht bearbeitet werden", core.ErrConflict)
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

// VersionData returns one version's stored snapshot data (the
// version-history field preview); view right on the object required.
func (s *ObjectService) VersionData(ctx context.Context, access core.UserAccess, objectID int64, number int) (map[string]any, error) {
	object, class, err := s.mustObjectWithClass(ctx, objectID)
	if err != nil {
		return nil, err
	}
	if err := requireRight(access, core.ElementObject, object.Path, core.RightView); err != nil {
		return nil, err
	}
	version, err := s.versions.Get(ctx, core.ElementObject, objectID, number)
	if err != nil {
		return nil, err
	}
	if version == nil {
		return nil, core.ErrNotFound
	}
	data, ok := decodeWithNumbers(version.Snapshot).(map[string]any)
	if !ok {
		return nil, fmt.Errorf("version snapshot is not an object")
	}
	stripPasswordFields(*class, data)
	return data, nil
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
				missingMessage = fmt.Sprintf("Pflichtfeld %s fehlt in: %s", field.Name, strings.Join(mandatory, ", "))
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
					missingMessage = fmt.Sprintf("Pflichtfeld %s fehlt in: %s", field.Name, language)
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
			return fmt.Errorf("%w: Feldsammlung %q ist nicht definiert", core.ErrInvalid, entryType)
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
			return fmt.Errorf("%w: Feldsammlung %q: %v", core.ErrInvalid, entryType, err)
		}
		entry["data"] = normalizedEntry
	}
	return nil
}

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
		return nil, fmt.Errorf("%w: ungültige Feldsammlung %q", core.ErrInvalid, field.Name)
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
			return nil, fmt.Errorf("%w: Feldsammlung %q ist nicht definiert", core.ErrInvalid, entryType)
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
			return nil, fmt.Errorf("%w: ungültige Relation in Feld %q", core.ErrInvalid, field.Name)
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
				return nil, fmt.Errorf("%w: ungültige Relation in Feld %q", core.ErrInvalid, field.Name)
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
			return nil, fmt.Errorf("%w: ungültige Relation in Feld %q", core.ErrInvalid, field.Name)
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
			return nil, fmt.Errorf("%w: Elementtyp %q in Feld %q ist nicht erlaubt", core.ErrInvalid, targetType, field.Name)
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
			return nil, fmt.Errorf("%w: ungültiger Relationstyp %q", core.ErrInvalid, targetType)
		}
		if !alreadyChecked {
			target, err := s.objects.Get(ctx, targetID)
			if err != nil {
				return nil, fmt.Errorf("load relation target %d in field %q: %w", targetID, field.Name, err)
			}
			if target == nil || target.Type != core.ObjectTypeObject || target.ClassID == nil {
				return nil, fmt.Errorf("%w: Objekt %d in Feld %q existiert nicht", core.ErrInvalid, targetID, field.Name)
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
					return nil, fmt.Errorf("%w: Objekt %d in Feld %q hat keine erlaubte Klasse", core.ErrInvalid, targetID, field.Name)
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
		return fmt.Errorf("%w: Asset %d in Feld %q existiert nicht", core.ErrInvalid, id, field.Name)
	}
	if err := requireRight(access, core.ElementAsset, target.Path, core.RightView); err != nil {
		return err
	}
	allowedTypes := field.AllowedAssetTypes
	if field.FieldType == fields.FieldAsset || field.FieldType == fields.FieldAssets {
		allowedTypes = field.Allowed
	}
	if len(allowedTypes) > 0 && !containsString(allowedTypes, target.Type) {
		return fmt.Errorf("%w: Asset %d in Feld %q hat keinen erlaubten Typ", core.ErrInvalid, id, field.Name)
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
		return fmt.Errorf("%w: Dokument %d in Feld %q existiert nicht", core.ErrInvalid, id, field.Name)
	}
	if err := requireRight(access, core.ElementDocument, target.Path, core.RightView); err != nil {
		return err
	}
	if len(field.AllowedDocumentTypes) > 0 && !containsString(field.AllowedDocumentTypes, target.Type) {
		return fmt.Errorf("%w: Dokument %d in Feld %q hat keinen erlaubten Typ", core.ErrInvalid, id, field.Name)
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

func (s *ObjectService) buildPath(ctx context.Context, parentID *int64, key string) (string, *core.Object, error) {
	if parentID == nil {
		return "/" + key, nil, nil
	}
	parent, err := s.objects.Get(ctx, *parentID)
	if err != nil {
		return "", nil, err
	}
	if parent == nil {
		return "", nil, core.ErrNotFound
	}
	return parent.Path + "/" + key, parent, nil
}

// requireRight enforces a workspace right (ARCHITECTURE.md §5.1); the
// default-deny resolution lives in core.
func requireRight(access core.UserAccess, elementType core.ElementType, path string, right core.PathRight) error {
	if !access.Allows(elementType, path, right) {
		return core.ErrForbidden
	}
	return nil
}

// parentPathOf maps the parent object of a create call to the path the
// can_create right is checked against; the root is "/".
func parentPathOf(parent *core.Object) string {
	if parent == nil {
		return "/"
	}
	return parent.Path
}

func validateKey(key string) error {
	if key == "" || len(key) > 255 {
		return fmt.Errorf("%w: object key must be 1 to 255 characters", core.ErrConflict)
	}
	if key == "." || key == ".." {
		return fmt.Errorf("%w: object key must not be '.' or '..'", core.ErrConflict)
	}
	for i := 0; i < len(key); i++ {
		if key[i] == '/' {
			return fmt.Errorf("%w: object key must not contain '/'", core.ErrConflict)
		}
	}
	return nil
}

func containsString(list []string, needle string) bool {
	for _, item := range list {
		if item == needle {
			return true
		}
	}
	return false
}

// ResolveSourcedSelects replaces stored object IDs of
// class-sourced select fields with the resolved object
// summaries (published only, one level). Used by the render
// layer so templates receive objects instead of bare IDs;
// other values pass through unchanged.
func (s *ObjectService) ResolveSourcedSelects(ctx context.Context, summary core.ObjectSummary, data map[string]any) map[string]any {
	if s.classes == nil || s.selectOptions == nil {
		return data
	}
	class, err := s.classes.GetByKey(ctx, summary.ClassKey)
	if err != nil || class == nil {
		return data
	}
	definition, err := ParsedDefinition(*class)
	if err != nil {
		return data
	}
	for _, field := range definition.Fields {
		if field.OptionsProvider == "" {
			continue
		}
		raw, ok := data[field.Name]
		if !ok {
			continue
		}
		svc, ok := s.selectOptions.(*SelectOptionService)
		if !ok {
			return data
		}
		list, err := svc.store.Get(ctx, field.OptionsProvider)
		if err != nil || list == nil || list.SourceClassKey == "" {
			continue
		}
		id, ok := sourcedSelectID(raw)
		if !ok {
			continue
		}
		resolved, err := s.ObjectForTemplate(ctx, &id, "")
		if err != nil || resolved == nil {
			continue
		}
		data[field.Name] = resolved
	}
	return data
}

func sourcedSelectID(value any) (int64, bool) {
	switch v := value.(type) {
	case float64:
		id := int64(v)
		return id, v == float64(id)
	case json.Number:
		id, err := v.Int64()
		return id, err == nil
	case string:
		id, err := strconv.ParseInt(strings.TrimSpace(v), 10, 64)
		return id, err == nil
	case int64:
		return v, true
	case int:
		return int64(v), true
	}
	return 0, false
}
