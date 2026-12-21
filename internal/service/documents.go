package service

import (
	"context"
	"encoding/json"
	"time"

	"github.com/tonkago/tonkago/internal/core"
	"github.com/tonkago/tonkago/internal/core/versioning"
	"github.com/tonkago/tonkago/internal/events"
)

// DocumentTreeStore is the document persistence the service needs.
type DocumentTreeStore interface {
	WorkingEditableBatch(ctx context.Context, ids []int64, visible func(string) bool) (map[int64][]core.DocumentEditable, error)
	DocumentBatch(ctx context.Context, filter core.DocumentScan, after string, size int32) ([]core.Document, error)
	Create(ctx context.Context, document core.NewDocument) (core.Document, error)
	Get(ctx context.Context, id int64) (*core.Document, error)
	GetByPath(ctx context.Context, path string) (*core.Document, error)
	ListChildren(ctx context.Context, parentID int64) ([]core.Document, error)
	ListRoots(ctx context.Context) ([]core.Document, error)
	CountChildren(ctx context.Context, id int64) (int, error)
	SearchGrid(ctx context.Context, term, typeFilter string, limit, offset int32) ([]core.Document, error)
	CountGrid(ctx context.Context, term, typeFilter string) (int64, error)
	UpdateSettings(ctx context.Context, id int64, settings core.Document) (core.Document, error)
	Rename(ctx context.Context, id int64, key, path string) (core.Document, error)
	MoveDocument(ctx context.Context, id int64, parentID *int64, newPath, oldPath string) error
	Reorder(ctx context.Context, parentID *int64, ids []int64) error
	SetLocked(ctx context.Context, id int64, locked bool) (core.Document, error)
	Subtree(ctx context.Context, id int64) ([]core.Document, error)
	SetPublished(ctx context.Context, id int64, published bool) (core.Document, error)
	MarkStaticGenerated(ctx context.Context, id int64, at time.Time) error
	ClearStaticGenerated(ctx context.Context, id int64) error
	UpdateType(ctx context.Context, id int64, newType string) (core.Document, error)
	Delete(ctx context.Context, id int64) error
	// DeleteSubtree removes the whole subtree in one transaction
	// (relations mirror rows sourced by the deleted documents go
	// with them; referenced assets/objects are never touched).
	DeleteSubtree(ctx context.Context, ids []int64) error
	LinkTranslation(ctx context.Context, id int64, groupID *int64) error
	ListByTranslationGroup(ctx context.Context, groupID int64) ([]core.Document, error)
	NextTranslationGroup(ctx context.Context) (int64, error)
	ReplaceEditablesLive(ctx context.Context, documentID int64, editables []core.DocumentEditable) error
	ListEditablesLive(ctx context.Context, documentID int64) ([]core.DocumentEditable, error)
	SaveEditablesDraft(ctx context.Context, documentID int64, editables []core.DocumentEditable) error
	ListEditablesDraft(ctx context.Context, documentID int64) ([]core.DocumentEditable, error)
	ClearEditablesDraft(ctx context.Context, documentID int64) error
	ContentReferenceSources(ctx context.Context, targetType string, targetID int64) ([]core.ContentReferenceSource, error)
	ListAllDocumentIDs(ctx context.Context) ([]int64, error)
	ListSites(ctx context.Context) ([]core.Site, error)
	DocumentSitePaths(ctx context.Context) ([]core.SiteBoundary, error)
	GetSite(ctx context.Context, id int64) (*core.Site, error)
	FindSiteByDomain(ctx context.Context, host string) (*core.Site, error)
	UpdateSite(ctx context.Context, site core.Site) (core.Site, error)
	CreateSite(ctx context.Context, site core.Site) (core.Site, error)
}

// DocumentVersionStore persists document versions and autosave drafts
// (§5.7).
type DocumentVersionStore interface {
	Insert(ctx context.Context, version versioning.Version) (versioning.Version, error)
	Get(ctx context.Context, elementType core.ElementType, elementID int64, number int) (*versioning.Version, error)
	List(ctx context.Context, elementType core.ElementType, elementID int64) ([]versioning.Version, error)
	DeleteOne(ctx context.Context, elementType core.ElementType, elementID int64, number int) (bool, error)
	DeleteAll(ctx context.Context, elementType core.ElementType, elementID int64) (int64, error)
	DeleteDraftsForElement(ctx context.Context, elementType core.ElementType, elementID int64) (int64, error)
	UpsertDraft(ctx context.Context, draft versioning.Draft) error
	GetDraft(ctx context.Context, elementType core.ElementType, elementID, userID int64) (*versioning.Draft, error)
	DeleteDraft(ctx context.Context, elementType core.ElementType, elementID, userID int64) (bool, error)
	DeleteDraftBefore(ctx context.Context, elementType core.ElementType, elementID, userID int64, before time.Time) (bool, error)
}

// DocumentService implements the document use cases: tree management,
// settings (SEO/navigation), publish with editables and versioned saves.
type DocumentService struct {
	documents       DocumentTreeStore
	versions        DocumentVersionStore
	emit            func(events.Event)
	extras          extrasCleaner
	workflows       extrasCleaner
	schedules       extrasCleaner
	recycle         recycleBinWriter
	hooks           hookRunner
	bricks          BrickTypeLookup
	brickAssets     brickAssetLookup
	brickThumbnails brickThumbnailLookup
	brickObjects    brickObjectLookup
	brickClasses    brickClassLookup
	controllerKeys  ControllerKeyValidator
}

// SetHooks wires the lifecycle hook registry (optional).
func (s *DocumentService) SetHooks(runner hookRunner) {
	s.hooks = runner
}

// ControllerKeyValidator reports whether a controller key is
// registered for a site (document-level controller selection,
// template-independent); wired from the document controller
// registry. Without it, documents cannot pin a controller key.
type ControllerKeyValidator interface {
	HasControllerKey(siteKey, key string) bool
}

// SetControllerKeyValidator wires the controller key validator
// (optional; without it pinned controller keys are rejected).
func (s *DocumentService) SetControllerKeyValidator(validator ControllerKeyValidator) {
	s.controllerKeys = validator
}

type brickAssetLookup interface {
	Get(context.Context, core.UserAccess, int64) (*core.Asset, error)
	ListChildren(context.Context, core.UserAccess, int64) ([]core.Asset, error)
}

type brickThumbnailLookup interface {
	GetByName(context.Context, string) (*core.ThumbnailConfig, error)
}

type brickObjectLookup interface {
	Get(context.Context, core.UserAccess, int64) (*core.Object, error)
}

type brickClassLookup interface {
	Get(context.Context, int64) (*core.ObjectClass, error)
}

func (s *DocumentService) SetBrickAssets(assets brickAssetLookup) {
	s.brickAssets = assets
}

func (s *DocumentService) SetBrickThumbnails(thumbnails brickThumbnailLookup) {
	s.brickThumbnails = thumbnails
}

func (s *DocumentService) SetBrickObjects(objects brickObjectLookup, classes brickClassLookup) {
	s.brickObjects = objects
	s.brickClasses = classes
}

// BrickTypeLookup resolves brick definitions; wysiwyg sanitizing inside
// area rows needs the field types.
type BrickTypeLookup interface {
	Type(key string) (core.BrickType, bool)
}

// SetBricks wires the brick registry (optional; without it only flat
// wysiwyg editables are sanitized).
func (s *DocumentService) SetBricks(bricks BrickTypeLookup) {
	s.bricks = bricks
}

// recycleBinWriter stores a snapshot before the tree row is removed
// (wired after construction; nil-safe everywhere).
type recycleBinWriter func(ctx context.Context, entry core.NewRecycleBinEntry)

// SetRecycleBin wires the recycle bin snapshot writer (optional).
func (s *DocumentService) SetRecycleBin(write recycleBinWriter) {
	s.recycle = write
}

func (s *DocumentService) recycleSnapshot(ctx context.Context, document *core.Document, userID, boundaryID int64) {
	if s.recycle == nil {
		return
	}
	payload, err := json.Marshal(struct {
		*core.Document
		BoundaryID int64
	}{document, boundaryID})
	if err != nil {
		return
	}
	s.recycle(ctx, core.NewRecycleBinEntry{
		ElementKind: core.ElementKindDocument,
		ElementID:   document.ID,
		Path:        document.Path,
		KeyName:     document.Key,
		ElementType: document.Type,
		Payload:     payload,
		DeletedBy:   userID,
	})
}

// extrasCleaner removes the element extras of deleted elements (wired
// after construction; nil-safe everywhere).
type extrasCleaner func(ctx context.Context, kind string, id int64) error

// SetExtrasCleanup wires the extras cleanup (optional).
func (s *DocumentService) SetExtrasCleanup(clean extrasCleaner) {
	s.extras = clean
}

// SetWorkflowCleanup wires the workflow-state cleanup (optional).
func (s *DocumentService) SetWorkflowCleanup(clean extrasCleaner) {
	s.workflows = clean
}

// SetSchedulesCleanup wires the schedule cleanup (optional).
func (s *DocumentService) SetSchedulesCleanup(clean extrasCleaner) {
	s.schedules = clean
}

func (s *DocumentService) cleanupExtras(ctx context.Context, id int64) {
	if s.extras != nil {
		_ = s.extras(ctx, core.ElementKindDocument, id)
	}
	if s.workflows != nil {
		_ = s.workflows(ctx, core.ElementKindDocument, id)
	}
	if s.schedules != nil {
		_ = s.schedules(ctx, core.ElementKindDocument, id)
	}
}

func NewDocumentService(documents DocumentTreeStore, versions DocumentVersionStore) *DocumentService {
	return &DocumentService{documents: documents, versions: versions}
}

// SetEmitter wires the studio event hub (optional); the service emits
// element events after every tree-affecting mutation.
func (s *DocumentService) SetEmitter(emit func(events.Event)) {
	s.emit = emit
}

// emitEvent publishes an event when an emitter is wired (nil-safe).
func (s *DocumentService) emitEvent(event events.Event) {
	if s.emit != nil {
		s.emit(event)
	}
}
