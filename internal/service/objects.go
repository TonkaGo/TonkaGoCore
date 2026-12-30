package service

import (
	"context"
	"encoding/json"

	"github.com/TonkaGo/TonkaGoCore/internal/core"
	"github.com/TonkaGo/TonkaGoCore/internal/core/fields"
	"github.com/TonkaGo/TonkaGoCore/internal/core/versioning"
	"github.com/TonkaGo/TonkaGoCore/internal/events"
	"github.com/TonkaGo/TonkaGoCore/internal/store"
)

// ObjectTreeStore is the object persistence the object service needs.
type ObjectTreeStore interface {
	Create(ctx context.Context, object core.Object, firstVersion core.ObjectVersionCommand) (core.Object, error)
	Get(ctx context.Context, id int64) (*core.Object, error)
	GetByPath(ctx context.Context, path string) (*core.Object, error)
	InheritanceChain(ctx context.Context, id int64) ([]core.ObjectInheritanceSnapshot, error)
	ListChildren(ctx context.Context, parentID int64) ([]core.Object, error)
	ListRoots(ctx context.Context) ([]core.Object, error)
	Search(ctx context.Context, term string, limit, offset int32) ([]core.Object, error)
	CountChildren(ctx context.Context, id int64) (int, error)
	// FreeObjectKeyNumber returns the lowest free number of a key among
	// the siblings (1: the key itself, 2: key-2 ...); parentID nil looks
	// at the root objects.
	FreeObjectKeyNumber(ctx context.Context, parentID *int64, key string) (int64, error)
	SaveVersion(ctx context.Context, command core.ObjectVersionCommand) (core.ObjectVersionResult, error)
	Rename(ctx context.Context, id int64, key, newPath, oldPath string) (core.Object, error)
	MoveObject(ctx context.Context, id int64, parentID *int64, newPath, oldPath string) error
	Reorder(ctx context.Context, parentID *int64, ids []int64) error
	SetLocked(ctx context.Context, id int64, locked bool) (core.Object, error)
	Delete(ctx context.Context, id int64) error
	CheckEditors(ctx context.Context, ids []int64, writer int64) error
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
	DeleteOne(ctx context.Context, elementType core.ElementType, elementID int64, number int) (bool, error)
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
	activeLanguages          ActiveLanguagesProvider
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

// requireRight enforces a workspace right (ARCHITECTURE.md §5.1); the
// default-deny resolution lives in core.
func requireRight(access core.UserAccess, elementType core.ElementType, path string, right core.PathRight) error {
	if !access.Allows(elementType, path, right) {
		return core.ErrForbidden
	}
	return nil
}
