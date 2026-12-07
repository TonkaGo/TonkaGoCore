package service

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/tonkago/tonkago/internal/core"
	"github.com/tonkago/tonkago/internal/core/fields"
	"github.com/tonkago/tonkago/internal/core/versioning"
	"github.com/tonkago/tonkago/internal/events"
	"github.com/tonkago/tonkago/internal/store"
)

// ObjectTreeStore is the object persistence the object service needs.
type ObjectTreeStore interface {
	Create(ctx context.Context, object core.Object, firstVersion core.ObjectVersionCommand) (core.Object, error)
	Get(ctx context.Context, id int64) (*core.Object, error)
	GetByPath(ctx context.Context, path string) (*core.Object, error)
	ListChildren(ctx context.Context, parentID int64) ([]core.Object, error)
	ListRoots(ctx context.Context) ([]core.Object, error)
	Search(ctx context.Context, term string) ([]core.Object, error)
	CountChildren(ctx context.Context, id int64) (int, error)
	SaveVersion(ctx context.Context, command core.ObjectVersionCommand) (core.ObjectVersionResult, error)
	Rename(ctx context.Context, id int64, key, path string) (core.Object, error)
	MoveObject(ctx context.Context, id int64, parentID *int64, newPath, oldPath string) error
	SetLocked(ctx context.Context, id int64, locked bool) (core.Object, error)
	Delete(ctx context.Context, id int64) error
	// Template listings (render-time reads, published-only).
	ListForTemplate(ctx context.Context, filter core.ObjectListFilter) (core.ObjectListPage, error)
	ObjectForTemplate(ctx context.Context, id *int64, path string) (*core.ObjectSummary, error)
	// Studio grid (also unpublished objects).
	ListForStudio(ctx context.Context, filter core.ObjectGridFilter) (core.ObjectListPage, error)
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
	objects     ObjectTreeStore
	versions    ObjectVersionStore
	classes     ObjectClassStore
	languages   DefaultLanguageProvider
	collections CollectionDefinitionLookup
	emit        func(events.Event)
	extras      extrasCleaner
	workflows   extrasCleaner
	schedules   extrasCleaner
	recycle     recycleBinWriter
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

func NewObjectService(objects ObjectTreeStore, versions ObjectVersionStore, classes ObjectClassStore) *ObjectService {
	return &ObjectService{objects: objects, versions: versions, classes: classes}
}

func (s *ObjectService) SetDefaultLanguageProvider(provider DefaultLanguageProvider) {
	s.languages = provider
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
	return s.objects.ListForStudio(ctx, filter)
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
	return s.objects.Create(ctx, core.Object{
		ParentID:  parentID,
		Key:       key,
		Path:      path,
		Type:      core.ObjectTypeFolder,
		SortIndex: sortIndex,
		CreatedBy: &userID,
		Data:      json.RawMessage("{}"),
	}, core.ObjectVersionCommand{})
}

// CreateObject validates the data against the class definition and stores
// the object with its first version (number 1, kind save). It requires
// can_create on the parent path (or the root for top-level objects).
func (s *ObjectService) CreateObject(ctx context.Context, access core.UserAccess, userID int64, parentID *int64, key, className string, data map[string]any, sortIndex int) (core.Object, error) {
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
	// Class whitelist (ReferenceCMS users.classes parity): a non-empty
	// AllowedClasses list from the user's roles restricts creation to
	// those class keys (matched against the class key OR name).
	if !access.IsAdmin && len(access.AllowedClasses) > 0 && !containsString(access.AllowedClasses, class.Key) && !containsString(access.AllowedClasses, class.Name) {
		return core.Object{}, fmt.Errorf("%w: Klasse %q ist für diesen Benutzer nicht freigegeben", core.ErrForbidden, class.Name)
	}

	command, err := s.prepareCommand(ctx, definition, data, core.ObjectVersionCommand{
		UserID:      userID,
		Kind:        versioning.KindSave,
		BaseVersion: -1,
		Version:     1,
	})
	if err != nil {
		return core.Object{}, err
	}
	return s.objects.Create(ctx, core.Object{
		ParentID:  parentID,
		Key:       key,
		Path:      path,
		Type:      core.ObjectTypeObject,
		ClassID:   &class.ID,
		Published: false,
		Data:      command.Data,
		SortIndex: sortIndex,
		CreatedBy: &userID,
	}, command)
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
	if object.Locked {
		return core.ObjectVersionResult{}, fmt.Errorf("%w: Objekt ist gegen Schreiben gesperrt", core.ErrConflict)
	}
	command, err := s.prepareCommand(ctx, *class, data, core.ObjectVersionCommand{
		UserID:      userID,
		ObjectID:    object.ID,
		Kind:        versioning.KindSave,
		Note:        note,
		BaseVersion: baseVersion,
	})
	if err != nil {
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
	snapshot, err := s.workingState(ctx, object)
	if err != nil {
		return core.ObjectVersionResult{}, err
	}
	// The snapshot was validated when it was saved; a re-validation
	// against the current class protects against changes since then.
	if _, err := fields.ValidateObjectData(*class, decodeWithNumbers(snapshot), nil); err != nil {
		return core.ObjectVersionResult{}, err
	}
	hash, err := versioning.ContentHash(decodeWithNumbers(snapshot))
	if err != nil {
		return core.ObjectVersionResult{}, err
	}
	published := true
	result, err := s.objects.SaveVersion(ctx, core.ObjectVersionCommand{
		UserID:      userID,
		ObjectID:    object.ID,
		Kind:        versioning.KindPublish,
		Data:        snapshot,
		Published:   &published,
		ContentHash: hash,
		BaseVersion: baseVersion,
	})
	if err != nil {
		return core.ObjectVersionResult{}, err
	}
	if _, err := s.versions.DeleteDraft(ctx, core.ElementObject, object.ID, userID); err != nil {
		return core.ObjectVersionResult{}, err
	}
	s.emitEvent(events.Event{Type: events.TypeObjectSaved, Kind: events.KindObject, ID: object.ID})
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
	if !object.Published {
		return core.ObjectVersionResult{}, core.ErrConflict
	}
	hash, err := versioning.ContentHash(decodeWithNumbers(object.Data))
	if err != nil {
		return core.ObjectVersionResult{}, err
	}
	unpublished := false
	return s.objects.SaveVersion(ctx, core.ObjectVersionCommand{
		UserID:      userID,
		ObjectID:    object.ID,
		Kind:        versioning.KindUnpublish,
		Data:        object.Data,
		Published:   &unpublished,
		ContentHash: hash,
		BaseVersion: baseVersion,
	})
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
	// Drop fields the current class no longer knows (rule 6).
	data := make(map[string]any, len(source))
	defaultLanguage := ""
	for _, field := range class.Fields {
		value, present := source[field.Name]
		if !present {
			continue
		}
		if field.Localized {
			if _, localized := value.(map[string]any); !localized {
				if defaultLanguage == "" {
					defaultLanguage, err = s.defaultLanguageCode(ctx)
					if err != nil {
						return core.ObjectVersionResult{}, err
					}
				}
				value = map[string]any{defaultLanguage: value}
			}
		} else if localizedValues, localized := value.(map[string]any); localized {
			if defaultLanguage == "" {
				defaultLanguage, err = s.defaultLanguageCode(ctx)
				if err != nil {
					return core.ObjectVersionResult{}, err
				}
			}
			value, present = localizedValues[defaultLanguage]
			if !present {
				continue
			}
		}
		data[field.Name] = value
	}

	command, err := s.prepareCommand(ctx, *class, data, core.ObjectVersionCommand{
		UserID:       userID,
		ObjectID:     object.ID,
		Kind:         versioning.KindSave,
		RestoredFrom: &number,
		BaseVersion:  -1,
	})
	if err != nil {
		return core.ObjectVersionResult{}, err
	}

	return s.objects.SaveVersion(ctx, command)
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
	result.Classes = matchedClasses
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
	renamed, err := s.objects.Rename(ctx, objectID, newKey, newPath)
	if err == nil {
		s.emitEvent(events.Event{Type: events.TypeObjectRenamed, Kind: events.KindObject, ID: objectID})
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
			return core.Object{}, fmt.Errorf("%w: Ziel ist kein Ordner", core.ErrConflict)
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
	if existing, err := s.objects.GetByPath(ctx, newPath); err != nil {
		return core.Object{}, err
	} else if existing != nil && existing.ID != objectID {
		return core.Object{}, fmt.Errorf("%w: %s existiert bereits", core.ErrConflict, newPath)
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
	return *moved, nil
}

// Delete removes an object without children together with its versions
// and drafts (rule 11); it requires can_delete on the object path.
func (s *ObjectService) Delete(ctx context.Context, access core.UserAccess, objectID int64) error {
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
	children, err := s.objects.CountChildren(ctx, objectID)
	if err != nil {
		return err
	}
	if children > 0 {
		return core.ErrConflict
	}
	s.recycleSnapshot(ctx, object, access.UserID)
	if err := s.objects.Delete(ctx, objectID); err != nil {
		return err
	}
	if _, err := s.versions.DeleteAll(ctx, core.ElementObject, objectID); err != nil {
		return err
	}
	if _, err := s.versions.DeleteDraftsForElement(ctx, core.ElementObject, objectID); err != nil {
		return err
	}
	s.cleanupExtras(ctx, objectID)
	s.emitEvent(events.Event{Type: events.TypeObjectDeleted, Kind: events.KindObject, ID: objectID})
	return nil
}

// prepareCommand validates data against the class, enforces the allowed
// classes of relations, and fills the normalized data, content hash and
// relation mirror of the command.
func (s *ObjectService) prepareCommand(ctx context.Context, class fields.ClassDefinition, data map[string]any, command core.ObjectVersionCommand) (core.ObjectVersionCommand, error) {
	if data == nil {
		data = map[string]any{}
	}
	normalized, err := fields.ValidateObjectData(class, data, nil)
	if err != nil {
		return core.ObjectVersionCommand{}, err
	}
	if err := s.validateCollectionEntries(ctx, class, normalized.(map[string]any)); err != nil {
		return core.ObjectVersionCommand{}, err
	}
	encoded, err := json.Marshal(normalized)
	if err != nil {
		return core.ObjectVersionCommand{}, fmt.Errorf("encode object data: %w", err)
	}
	relations, err := s.checkRelations(ctx, class, normalized.(map[string]any))
	if err != nil {
		return core.ObjectVersionCommand{}, err
	}
	hash, err := versioning.ContentHash(normalized)
	if err != nil {
		return core.ObjectVersionCommand{}, err
	}
	command.Data = encoded
	command.ContentHash = hash
	command.Relations = relations
	return command, nil
}

// validateCollectionEntries validates the entry data of fieldcollection
// fields against the referenced collection definitions (deep
// validation; unknown fields inside entries are rejected).
func (s *ObjectService) validateCollectionEntries(ctx context.Context, class fields.ClassDefinition, data map[string]any) error {
	if s.collections == nil {
		return nil
	}
	for i := range class.Fields {
		field := &class.Fields[i]
		if field.FieldType != fields.FieldCollection {
			continue
		}
		entries, _ := data[field.Name].([]any)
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
			normalizedEntry, err := fields.ValidateObjectData(definition, entryData, nil)
			if err != nil {
				return fmt.Errorf("%w: Feldsammlung %q: %v", core.ErrInvalid, entryType, err)
			}
			entry["data"] = normalizedEntry
		}
	}
	return nil
}

// checkRelations enforces allowed_classes (ARCHITECTURE.md §7) and
// returns the relations to mirror.
func (s *ObjectService) checkRelations(ctx context.Context, class fields.ClassDefinition, data map[string]any) ([]core.Relation, error) {
	var relations []core.Relation
	for i := range class.Fields {
		field := &class.Fields[i]
		value, present := data[field.Name]
		if !present {
			continue
		}
		switch field.FieldType {
		case fields.FieldRelation:
			ids := []any{value}
			relations = append(relations, s.relationChecks(ctx, field, ids)...)
		case fields.FieldRelations:
			relations = append(relations, s.relationChecks(ctx, field, value.([]any))...)
		case fields.FieldCollection:
			relations = append(relations, s.collectionRelations(ctx, field, value)...)
		}
	}
	return relations, nil
}

// collectionRelations mirrors the relations inside field collection
// entries; the field name carries the path
// "<collectionField>.<entryField>".
func (s *ObjectService) collectionRelations(ctx context.Context, field *fields.FieldDefinition, value any) []core.Relation {
	if s.collections == nil {
		return nil
	}
	entries, ok := value.([]any)
	if !ok {
		return nil
	}
	var relations []core.Relation
	for _, entryAny := range entries {
		entry, ok := entryAny.(map[string]any)
		if !ok {
			continue
		}
		entryType, _ := entry["type"].(string)
		collection, err := s.collections.Get(ctx, entryType)
		if err != nil || collection == nil {
			continue
		}
		definition, err := fields.ParseClassDefinition(decodeWithNumbers(collection.Fields))
		if err != nil {
			continue
		}
		entryData, _ := entry["data"].(map[string]any)
		for j := range definition.Fields {
			entryField := &definition.Fields[j]
			entryValue, present := entryData[entryField.Name]
			if !present {
				continue
			}
			nested := fields.FieldDefinition{
				Name:           field.Name + "." + entryField.Name,
				FieldType:      entryField.FieldType,
				AllowedClasses: entryField.AllowedClasses,
			}
			switch entryField.FieldType {
			case fields.FieldRelation:
				relations = append(relations, s.relationChecks(ctx, &nested, []any{entryValue})...)
			case fields.FieldRelations:
				if list, ok := entryValue.([]any); ok {
					relations = append(relations, s.relationChecks(ctx, &nested, list)...)
				}
			}
		}
	}
	return relations
}

func (s *ObjectService) relationChecks(ctx context.Context, field *fields.FieldDefinition, ids []any) []core.Relation {
	var relations []core.Relation
	for position, id := range ids {
		targetID, ok := id.(int64)
		if !ok {
			// Validation guarantees integers; a defensive skip keeps
			// unexpected shapes from breaking the save.
			continue
		}
		relation := core.Relation{
			FieldName:  field.Name,
			TargetType: core.RelationTargetObject,
			TargetID:   targetID,
			Position:   position,
		}
		if len(field.AllowedClasses) > 0 {
			target, err := s.objects.Get(ctx, targetID)
			if err != nil || target == nil {
				// Unknown targets are rejected by the caller through the
				// validation error path.
				continue
			}
			class, err := s.classes.Get(ctx, deref(target.ClassID))
			if err != nil || class == nil || !containsString(field.AllowedClasses, class.Name) {
				continue
			}
		}
		relations = append(relations, relation)
	}
	return relations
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
	for i := 0; i < len(key); i++ {
		if key[i] == '/' {
			return fmt.Errorf("%w: object key must not contain '/'", core.ErrConflict)
		}
	}
	return nil
}

func deref(value *int64) int64 {
	if value == nil {
		return 0
	}
	return *value
}

func containsString(list []string, needle string) bool {
	for _, item := range list {
		if item == needle {
			return true
		}
	}
	return false
}
