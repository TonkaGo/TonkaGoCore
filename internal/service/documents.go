package service

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"net"
	"net/url"
	"regexp"
	"strings"
	"time"

	"github.com/tonkago/tonkago/internal/core"
	"github.com/tonkago/tonkago/internal/core/fields"
	"github.com/tonkago/tonkago/internal/core/htmlsan"
	"github.com/tonkago/tonkago/internal/core/versioning"
	"github.com/tonkago/tonkago/internal/events"
	"github.com/tonkago/tonkago/internal/hooks"
)

// DocumentTreeStore is the document persistence the service needs.
type DocumentTreeStore interface {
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

func (s *DocumentService) recycleSnapshot(ctx context.Context, document *core.Document, userID int64) {
	if s.recycle == nil {
		return
	}
	payload, err := json.Marshal(document)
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

// ListSites returns the configured sites (multi-site).
func (s *DocumentService) ListSites(ctx context.Context) ([]core.Site, error) {
	return s.documents.ListSites(ctx)
}

// DocumentGrid is one page of the studio document grid with
// pagination metadata.
type DocumentGrid struct {
	Items   []core.Document
	Page    int
	PerPage int
	Total   int64
	Pages   int
}

// Grid returns the studio document grid: all documents (recursively),
// search and type filter, ordered by path, paginated. Rows outside
// the caller's view rights are dropped before pagination. Requires
// can_list at the root.
func (s *DocumentService) Grid(ctx context.Context, access core.UserAccess, term, typeFilter string, page, perPage int) (DocumentGrid, error) {
	if err := requireRight(access, core.ElementDocument, "/", core.RightList); err != nil {
		return DocumentGrid{}, err
	}
	if perPage < 1 {
		perPage = 25
	}
	if perPage > 100 {
		perPage = 100
	}
	if page < 1 {
		page = 1
	}
	// Stream the matches in bounded batches: rights filtering and
	// pagination stay in Go (grants are path-prefix based), but at
	// most one batch plus the requested page sits in memory.
	const batchSize = 500
	start := (page - 1) * perPage
	items := []core.Document{}
	total := 0
	for offset := int32(0); ; offset += batchSize {
		matched, err := s.documents.SearchGrid(ctx, term, typeFilter, batchSize, offset)
		if err != nil {
			return DocumentGrid{}, err
		}
		if len(matched) == 0 {
			break
		}
		for _, item := range matched {
			if !access.Allows(core.ElementDocument, item.Path, core.RightView) {
				continue
			}
			if total >= start && len(items) < perPage {
				items = append(items, item)
			}
			total++
		}
		if len(matched) < batchSize {
			break
		}
	}
	pages := total / perPage
	if total%perPage > 0 {
		pages++
	}
	return DocumentGrid{Items: items, Page: page, PerPage: perPage, Total: int64(total), Pages: pages}, nil
}

// ListRoots returns the root documents.
func (s *DocumentService) ListRoots(ctx context.Context, access core.UserAccess) ([]core.Document, error) {
	if err := requireRight(access, core.ElementDocument, "/", core.RightList); err != nil {
		return nil, err
	}
	return s.documents.ListRoots(ctx)
}

// ListChildren returns the children of a node.
// GetByPath resolves one document by its path (template helper
// lookup); missing paths read as (nil, nil) like other lookups.
func (s *DocumentService) GetByPath(ctx context.Context, access core.UserAccess, path string) (*core.Document, error) {
	document, err := s.documents.GetByPath(ctx, path)
	if err != nil {
		return nil, err
	}
	if document == nil {
		return nil, nil
	}
	if err := requireRight(access, core.ElementDocument, document.Path, core.RightView); err != nil {
		return nil, err
	}
	return document, nil
}

func (s *DocumentService) ListChildren(ctx context.Context, access core.UserAccess, parentID int64) ([]core.Document, error) {
	parent, err := s.documents.Get(ctx, parentID)
	if err != nil {
		return nil, err
	}
	if parent == nil {
		return nil, core.ErrNotFound
	}
	if err := requireRight(access, core.ElementDocument, parent.Path, core.RightList); err != nil {
		return nil, err
	}
	return s.documents.ListChildren(ctx, parentID)
}

// Get returns a document; it requires can_view.
func (s *DocumentService) Get(ctx context.Context, access core.UserAccess, id int64) (*core.Document, error) {
	document, err := s.documents.Get(ctx, id)
	if err != nil {
		return nil, err
	}
	if document != nil {
		if err := requireRight(access, core.ElementDocument, document.Path, core.RightView); err != nil {
			return nil, err
		}
	}
	return document, nil
}

// Editables returns the published editables of a document.
func (s *DocumentService) Editables(ctx context.Context, access core.UserAccess, id int64) ([]core.DocumentEditable, error) {
	document, err := s.documents.Get(ctx, id)
	if err != nil {
		return nil, err
	}
	if document == nil {
		return nil, core.ErrNotFound
	}
	if err := requireRight(access, core.ElementDocument, document.Path, core.RightView); err != nil {
		return nil, err
	}
	return s.documents.ListEditablesLive(ctx, id)
}

// Create adds a document node (page/snippet/link/folder).
func (s *DocumentService) Create(ctx context.Context, access core.UserAccess, userID int64, document core.NewDocument) (core.Document, error) {
	if err := validateKey(document.Key); err != nil {
		return core.Document{}, err
	}
	if !core.ValidDocumentType(document.Type) {
		return core.Document{}, fmt.Errorf("%w: unbekannter Dokumenttyp %q", core.ErrInvalid, document.Type)
	}
	path, parent, err := s.buildPath(ctx, document.ParentID, document.Key)
	if err != nil {
		return core.Document{}, err
	}
	if err := requireRight(access, core.ElementDocument, documentParentPath(parent), core.RightCreate); err != nil {
		return core.Document{}, err
	}
	if parent != nil && parent.Type == core.DocumentTypeLink {
		return core.Document{}, fmt.Errorf("%w: unter Links ist nichts ablegbar", core.ErrConflict)
	}
	if parent != nil && document.SiteID != 0 && document.SiteID != parent.SiteID {
		return core.Document{}, fmt.Errorf("%w: Site passt nicht zum übergeordneten Dokument", core.ErrInvalid)
	}
	if err := runHookBefore(s.hooks, ctx, core.ElementKindDocument, hooks.ActionCreate, 0, path, userID); err != nil {
		return core.Document{}, err
	}
	// SiteID 0 (system paths and bundles that don't pin a site) means
	// the default site; otherwise the FK would reject the insert.
	siteID := document.SiteID
	if siteID == 0 && parent != nil {
		siteID = parent.SiteID
	}
	if siteID == 0 {
		if def, err := s.DefaultSite(ctx); err == nil && def != nil {
			siteID = def.ID
		}
	}
	// Language inheritance: an explicit language wins; otherwise
	// the parent page's language carries down, then the default
	// site's default language for new roots.
	language := strings.ToLower(strings.TrimSpace(document.Language))
	if language == "" && parent != nil {
		language = parent.Language
	}
	if language == "" && siteID != 0 {
		if def, err := s.DefaultSite(ctx); err == nil && def != nil && def.ID == siteID {
			language = def.DefaultLanguage
		}
	}
	if err := s.validateControllerKey(ctx, siteID, document.Type, document.Controller); err != nil {
		return core.Document{}, err
	}
	// System creates (userID 0) have no user row: leave CreatedBy
	// NULL instead of pointing at a non-existent user.
	var createdBy *int64
	if userID != 0 {
		createdBy = &userID
	}
	created, err := s.documents.Create(ctx, core.NewDocument{
		SiteID:     siteID,
		ParentID:   document.ParentID,
		Key:        document.Key,
		Path:       path,
		Type:       document.Type,
		Template:   document.Template,
		Controller: document.Controller,
		Language:   language,
		SortIndex:  document.SortIndex,
		CreatedBy:  createdBy,
		SeoTitle:   document.SeoTitle,
		NavName:    document.NavName,
	})
	if err != nil {
		return core.Document{}, err
	}
	runHookAfter(s.hooks, ctx, core.ElementKindDocument, hooks.ActionCreate, created.ID, created.Path, userID)
	return created, nil
}

// UpdateSettings replaces the SEO/navigation fields of a document.
// The lock protects the document's existence (delete/move/rename),
// not its settings: an admin can change template/class/view of the
// seeded root page without unlocking it.
func (s *DocumentService) UpdateSettings(ctx context.Context, access core.UserAccess, id int64, settings core.Document) (core.Document, error) {
	document, err := s.documents.Get(ctx, id)
	if err != nil {
		return core.Document{}, err
	}
	if document == nil {
		return core.Document{}, core.ErrNotFound
	}
	if err := requireRight(access, core.ElementDocument, document.Path, core.RightSave); err != nil {
		return core.Document{}, err
	}
	if err := s.validateControllerKey(ctx, document.SiteID, document.Type, settings.Controller); err != nil {
		return core.Document{}, err
	}
	if settings.StaticLifetimeMinutes < 0 {
		return core.Document{}, fmt.Errorf("%w: statische Lebensdauer darf nicht negativ sein", core.ErrInvalid)
	}
	if document.Type == core.DocumentTypeLink {
		if err := validateLinkDocument(settings); err != nil {
			return core.Document{}, err
		}
		if err := s.authorizeLinkTarget(ctx, access, id, settings); err != nil {
			return core.Document{}, err
		}
	}
	if err := runHookBefore(s.hooks, ctx, core.ElementKindDocument, hooks.ActionSave, id, document.Path, access.UserID); err != nil {
		return core.Document{}, err
	}
	updated, err := s.documents.UpdateSettings(ctx, id, settings)
	if err != nil {
		return core.Document{}, err
	}
	if (updated.StaticEnabled != document.StaticEnabled || updated.StaticLifetimeMinutes != document.StaticLifetimeMinutes) && updated.StaticGeneratedAt != nil {
		_ = s.documents.ClearStaticGenerated(ctx, id)
		updated.StaticGeneratedAt = nil
	}
	runHookAfter(s.hooks, ctx, core.ElementKindDocument, hooks.ActionSave, id, updated.Path, access.UserID)
	return updated, nil
}

// validateLinkDocument enforces the editor-style link rules: exactly
// one target — an external URL (http/https), a mailto: address or an
// internal reference to a document/asset by ID.
func validateLinkDocument(document core.Document) error {
	set := 0
	for _, has := range []bool{
		document.LinkTarget != "",
		document.LinkDocumentID != nil,
		document.LinkAssetID != nil,
	} {
		if has {
			set++
		}
	}
	if set == 0 {
		return fmt.Errorf("%w: Link-Ziel fehlt", core.ErrInvalid)
	}
	if set > 1 {
		return fmt.Errorf("%w: nur ein Link-Ziel (URL, E-Mail, Seite oder Asset)", core.ErrInvalid)
	}
	if document.LinkTarget != "" {
		if err := validateLinkTarget(document.LinkTarget); err != nil {
			return err
		}
	}
	return nil
}

// authorizeLinkTarget loads the internal target of a link document
// and requires view rights on it, so an editor cannot publish links
// to restricted assets/documents (which would make them public).
func (s *DocumentService) authorizeLinkTarget(ctx context.Context, access core.UserAccess, selfID int64, settings core.Document) error {
	if settings.LinkAssetID != nil {
		if s.brickAssets == nil {
			return core.ErrForbidden
		}
		asset, err := s.brickAssets.Get(ctx, access, *settings.LinkAssetID)
		if err != nil {
			return err
		}
		if asset == nil {
			return fmt.Errorf("%w: Link-Asset existiert nicht", core.ErrInvalid)
		}
		if asset.Type == core.AssetTypeFolder {
			return fmt.Errorf("%w: Link-Ziel ist ein Ordner", core.ErrInvalid)
		}
	}
	if settings.LinkDocumentID != nil {
		target, err := s.documents.Get(ctx, *settings.LinkDocumentID)
		if err != nil {
			return err
		}
		if target == nil {
			return fmt.Errorf("%w: Link-Seite existiert nicht", core.ErrInvalid)
		}
		if target.Type == core.DocumentTypeFolder || target.Type == core.DocumentTypeEmail || target.Type == core.DocumentTypeSnippet {
			return fmt.Errorf("%w: Link-Zieltyp ist nicht erlaubt", core.ErrInvalid)
		}
		if err := requireRight(access, core.ElementDocument, target.Path, core.RightView); err != nil {
			return err
		}
	}
	return nil
}

// validateLinkTarget accepts absolute http/https URLs, mailto: and tel:
// targets; everything else is rejected so broken links never publish.
func validateLinkTarget(target string) error {
	lower := strings.ToLower(target)
	if strings.HasPrefix(lower, "mailto:") || strings.HasPrefix(lower, "tel:") {
		if !fields.IsContactLink(target) {
			return fmt.Errorf("%w: mailto:-Ziel braucht eine E-Mail-Adresse, tel:-Ziel eine Nummer ohne Leerzeichen", core.ErrInvalid)
		}
		return nil
	}
	parsed, err := url.Parse(target)
	if err != nil {
		return fmt.Errorf("%w: Link-Ziel ist keine gültige URL", core.ErrInvalid)
	}
	if (parsed.Scheme != "http" && parsed.Scheme != "https") || parsed.Host == "" {
		return fmt.Errorf("%w: Link-Ziel muss eine http(s)-URL oder ein mailto: sein", core.ErrInvalid)
	}
	return nil
}

// LinkTargetOf resolves the URL a link document points to at read time:
// internal references resolve over the current path of the target
// document (moves and renames keep working) or the public asset URL;
// external targets pass through. Empty result when the internal target
// is missing or unpublished.
func (s *DocumentService) LinkTargetOf(ctx context.Context, document *core.Document) string {
	visited := make(map[int64]bool)
	for document != nil && document.LinkDocumentID != nil {
		id := *document.LinkDocumentID
		if visited[id] {
			slog.WarnContext(ctx, "cyclic link target", "document_id", id)
			return ""
		}
		visited[id] = true
		target, err := s.documents.Get(ctx, id)
		if err != nil || target == nil || !target.Published {
			return ""
		}
		if target.Type == core.DocumentTypeLink {
			document = target
			continue
		}
		return target.Path
	}
	if document == nil {
		return ""
	}
	if document.LinkAssetID != nil {
		return fmt.Sprintf("/asset/%d", *document.LinkAssetID)
	}
	return document.LinkTarget
}

// LinkTargetForSite resolves a link document against the site serving
// the request. A target under another home uses that site's main domain.
func (s *DocumentService) LinkTargetForSite(ctx context.Context, document *core.Document, current *core.Site) (string, error) {
	visited := make(map[int64]bool)
	for document != nil && document.LinkDocumentID != nil {
		id := *document.LinkDocumentID
		if visited[id] {
			return "", fmt.Errorf("%w: zyklisches Link-Ziel", core.ErrInvalid)
		}
		visited[id] = true
		target, err := s.documents.Get(ctx, id)
		if err != nil {
			return "", fmt.Errorf("load link target: %w", err)
		}
		if target == nil || !target.Published {
			return "", nil
		}
		if target.Type != core.DocumentTypeLink {
			return s.documentURLForSite(ctx, target.Path, current)
		}
		document = target
	}
	if document == nil {
		return "", nil
	}
	if document.LinkAssetID != nil {
		return fmt.Sprintf("/asset/%d", *document.LinkAssetID), nil
	}
	return document.LinkTarget, nil
}

// siteForPath returns the site whose root is the longest match for the
// path (nil when no site root matches) and that root's path.
func (s *DocumentService) siteForPath(ctx context.Context, path string) (*core.Site, string, error) {
	sites, err := s.documents.ListSites(ctx)
	if err != nil {
		return nil, "", fmt.Errorf("list sites for link target: %w", err)
	}
	var selected *core.Site
	rootPath := ""
	for i := range sites {
		if sites[i].RootDocumentID == nil {
			continue
		}
		root, err := s.documents.Get(ctx, *sites[i].RootDocumentID)
		if err != nil {
			return nil, "", fmt.Errorf("load site root for link target: %w", err)
		}
		if root == nil {
			continue
		}
		// A "/" root sits above every path but only matches when no
		// longer (more specific) site root does.
		rootCandidate := strings.TrimSuffix(root.Path, "/")
		if rootCandidate == "" {
			rootCandidate = "/"
		}
		if (path == rootCandidate || strings.HasPrefix(path, rootCandidate+"/")) && len(rootCandidate) > len(rootPath) {
			selected = &sites[i]
			rootPath = rootCandidate
		}
	}
	return selected, rootPath, nil
}

func (s *DocumentService) documentURLForSite(ctx context.Context, path string, current *core.Site) (string, error) {
	selected, rootPath, err := s.siteForPath(ctx, path)
	if err != nil {
		return "", err
	}
	if selected == nil {
		return path, nil
	}
	relative := path
	if rootPath != "/" {
		relative = strings.TrimPrefix(path, rootPath)
	}
	if relative == "" {
		relative = "/"
	}
	if current != nil && current.ID == selected.ID || len(selected.Domains) == 0 {
		return relative, nil
	}
	scheme := "https://"
	if selected.Domains[0] == "localhost" || net.ParseIP(selected.Domains[0]) != nil && net.ParseIP(selected.Domains[0]).IsLoopback() {
		scheme = "http://"
	}
	return scheme + selected.Domains[0] + relative, nil
}

// Publish writes the given editables to the live state and records a
// publish version (rule 6, §6.4).
// SaveEditables stores the working draft (rule 3) and records a save
// version. The live state of a published document stays untouched; the
// preview shows the draft for editors.
func (s *DocumentService) SaveEditables(ctx context.Context, access core.UserAccess, userID int64, id int64, editables []core.DocumentEditable) (int, error) {
	document, err := s.documents.Get(ctx, id)
	if err != nil {
		return 0, err
	}
	if document == nil {
		return 0, core.ErrNotFound
	}
	if err := requireRight(access, core.ElementDocument, document.Path, core.RightSave); err != nil {
		return 0, err
	}
	if document.Type != core.DocumentTypeDocument && document.Type != core.DocumentTypeSnippet && document.Type != core.DocumentTypeEmail {
		return 0, fmt.Errorf("%w: nur Pages, Snippets und E-Mails haben Editables", core.ErrConflict)
	}
	if err := s.validateBrickSettings(ctx, access, editables); err != nil {
		return 0, err
	}
	if err := runHookBefore(s.hooks, ctx, core.ElementKindDocument, hooks.ActionSave, id, document.Path, userID); err != nil {
		return 0, err
	}

	// Normalize before storing (doubly-encoded strings → objects) and
	// build the version snapshot from the clean shape.
	if document.Type == core.DocumentTypeEmail {
		for i := range editables {
			editables[i].Data = normalizeEditableData(editables[i].Data)
		}
	}
	s.sanitizeEditables(editables)
	if err := s.normalizeReferences(ctx, id, editables); err != nil {
		return 0, err
	}
	editablesMap := map[string]any{}
	for i := range editables {
		editables[i].Data = normalizeEditableData(editables[i].Data)
		var decoded any
		if err := json.Unmarshal(editables[i].Data, &decoded); err != nil {
			return 0, fmt.Errorf("decode editable %s: %w", editables[i].Name, err)
		}
		editablesMap[editables[i].Name] = decoded
	}

	if err := s.documents.SaveEditablesDraft(ctx, id, editables); err != nil {
		return 0, err
	}

	snapshot := map[string]any{"editables": editablesMap}
	hash, err := versioning.ContentHash(snapshot)
	if err != nil {
		return 0, err
	}
	data, err := json.Marshal(snapshot)
	if err != nil {
		return 0, err
	}
	latest := s.latestVersion(ctx, id)
	result, err := s.versions.Insert(ctx, versioning.Version{
		ElementType:   core.ElementDocument,
		ElementID:     id,
		Number:        latest + 1,
		Kind:          versioning.KindSave,
		UserID:        &userID,
		SchemaVersion: versioning.SchemaVersion,
		ContentHash:   hash,
		Snapshot:      data,
	})
	if err != nil {
		return 0, err
	}
	// An explicit save discards autosave drafts that are not newer than
	// this version; a concurrent newer autosave draft survives (rule 3).
	if _, err := s.versions.DeleteDraftBefore(ctx, core.ElementDocument, id, userID, result.CreatedAt); err != nil {
		return 0, err
	}
	runHookAfter(s.hooks, ctx, core.ElementKindDocument, hooks.ActionSave, id, document.Path, userID)
	return result.Number, nil
}

// SaveAutoSaveDraft upserts the calling user's autosave draft (rule 3,
// §5.7): validated and sanitized like an explicit save, but without a
// version, without changing the shared working draft and without save
// hooks. The snapshot carries typed editable rows so the editor and the
// preview can resume the draft directly.
func (s *DocumentService) SaveAutoSaveDraft(ctx context.Context, access core.UserAccess, userID int64, id int64, editables []core.DocumentEditable) (*versioning.Draft, error) {
	document, err := s.documents.Get(ctx, id)
	if err != nil {
		return nil, err
	}
	if document == nil {
		return nil, core.ErrNotFound
	}
	if err := requireRight(access, core.ElementDocument, document.Path, core.RightSave); err != nil {
		return nil, err
	}
	if document.Type != core.DocumentTypeDocument && document.Type != core.DocumentTypeSnippet && document.Type != core.DocumentTypeEmail {
		return nil, fmt.Errorf("%w: nur Pages, Snippets und E-Mails haben Editables", core.ErrConflict)
	}
	if err := s.validateBrickSettings(ctx, access, editables); err != nil {
		return nil, err
	}
	if document.Type == core.DocumentTypeEmail {
		for i := range editables {
			editables[i].Data = normalizeEditableData(editables[i].Data)
		}
	}
	s.sanitizeEditables(editables)
	if err := s.normalizeReferences(ctx, id, editables); err != nil {
		return nil, err
	}
	rows := make([]map[string]any, 0, len(editables))
	for i := range editables {
		editables[i].Data = normalizeEditableData(editables[i].Data)
		var decoded any
		if err := json.Unmarshal(editables[i].Data, &decoded); err != nil {
			return nil, fmt.Errorf("decode editable %s: %w", editables[i].Name, err)
		}
		rows = append(rows, map[string]any{"name": editables[i].Name, "type": editables[i].Type, "data": decoded})
	}
	data, err := json.Marshal(map[string]any{"editables": rows})
	if err != nil {
		return nil, err
	}
	base := s.latestVersion(ctx, id)
	if err := s.versions.UpsertDraft(ctx, versioning.Draft{
		ElementType: core.ElementDocument,
		ElementID:   id,
		UserID:      userID,
		BaseVersion: &base,
		Snapshot:    data,
	}); err != nil {
		return nil, err
	}
	return s.versions.GetDraft(ctx, core.ElementDocument, id, userID)
}

// AutoSaveDraft returns the calling user's autosave draft, or nil when
// none exists.
func (s *DocumentService) AutoSaveDraft(ctx context.Context, access core.UserAccess, userID int64, id int64) (*versioning.Draft, error) {
	document, err := s.documents.Get(ctx, id)
	if err != nil {
		return nil, err
	}
	if document == nil {
		return nil, core.ErrNotFound
	}
	if err := requireRight(access, core.ElementDocument, document.Path, core.RightView); err != nil {
		return nil, err
	}
	return s.versions.GetDraft(ctx, core.ElementDocument, id, userID)
}

// AutoSaveDraftEditables decodes the autosave draft snapshot into typed
// editable rows for the GET endpoint and the preview overlay.
func (s *DocumentService) AutoSaveDraftEditables(ctx context.Context, access core.UserAccess, userID int64, id int64) (*versioning.Draft, []core.DocumentEditable, error) {
	draft, err := s.AutoSaveDraft(ctx, access, userID, id)
	if err != nil || draft == nil {
		return nil, nil, err
	}
	var body struct {
		Editables []core.DocumentEditable `json:"editables"`
	}
	if err := json.Unmarshal(draft.Snapshot, &body); err != nil {
		return nil, nil, fmt.Errorf("decode autosave draft: %w", err)
	}
	return draft, body.Editables, nil
}

// DiscardAutoSaveDraft removes the calling user's autosave draft
// ("Entwurf verwerfen") and reports whether one existed.
func (s *DocumentService) DiscardAutoSaveDraft(ctx context.Context, access core.UserAccess, userID int64, id int64) (bool, error) {
	document, err := s.documents.Get(ctx, id)
	if err != nil {
		return false, err
	}
	if document == nil {
		return false, core.ErrNotFound
	}
	if err := requireRight(access, core.ElementDocument, document.Path, core.RightSave); err != nil {
		return false, err
	}
	return s.versions.DeleteDraft(ctx, core.ElementDocument, id, userID)
}

// Publish writes the given editables to the live state and records a
// publish version (rule 6, §6.4).
func (s *DocumentService) Publish(ctx context.Context, access core.UserAccess, userID int64, id int64, editables []core.DocumentEditable) (int, error) {
	document, err := s.documents.Get(ctx, id)
	if err != nil {
		return 0, err
	}
	if document == nil {
		return 0, core.ErrNotFound
	}
	if err := requireRight(access, core.ElementDocument, document.Path, core.RightPublish); err != nil {
		return 0, err
	}
	if err := s.validateBrickSettings(ctx, access, editables); err != nil {
		return 0, err
	}
	if err := runHookBefore(s.hooks, ctx, core.ElementKindDocument, hooks.ActionPublish, id, document.Path, userID); err != nil {
		return 0, err
	}

	// Link, folder and email documents have no page snapshot; publish
	// writes the given editables (email body) and the settings state.
	if document.Type != core.DocumentTypeDocument && document.Type != core.DocumentTypeSnippet {
		if document.Type != core.DocumentTypeLink && document.Type != core.DocumentTypeFolder && document.Type != core.DocumentTypeEmail {
			return 0, fmt.Errorf("%w: Typ kann nicht veröffentlicht werden", core.ErrConflict)
		}
		if document.Type == core.DocumentTypeLink {
			if err := validateLinkDocument(*document); err != nil {
				return 0, err
			}
			if err := s.authorizeLinkTarget(ctx, access, id, *document); err != nil {
				return 0, err
			}
		}
		var emailContent map[string]any
		if document.Type == core.DocumentTypeEmail {
			for i := range editables {
				editables[i].Data = normalizeEditableData(editables[i].Data)
			}
			s.sanitizeEditables(editables)
			if err := s.normalizeReferences(ctx, id, editables); err != nil {
				return 0, err
			}
			emailContent = make(map[string]any, len(editables))
			for _, editable := range editables {
				var value any
				if err := json.Unmarshal(normalizeEditableData(editable.Data), &value); err != nil {
					return 0, fmt.Errorf("decode email editable %s: %w", editable.Name, err)
				}
				emailContent[editable.Name] = value
			}
		}
		if err := s.documents.ReplaceEditablesLive(ctx, id, editables); err != nil {
			return 0, err
		}
		if _, err := s.documents.SetPublished(ctx, id, true); err != nil {
			return 0, err
		}
		latest := s.latestVersion(ctx, id)
		snapshot := map[string]any{
			"link_target": document.LinkTarget,
			"nav_name":    document.NavName,
		}
		if document.LinkDocumentID != nil {
			snapshot["link_document_id"] = *document.LinkDocumentID
		}
		if document.LinkAssetID != nil {
			snapshot["link_asset_id"] = *document.LinkAssetID
		}
		if document.Type == core.DocumentTypeEmail {
			snapshot["email_subject"] = document.EmailSubject
			snapshot["email_from"] = document.EmailFrom
			snapshot["email_to"] = document.EmailTo
			snapshot["email_reply_to"] = document.EmailReplyTo
			snapshot["template"] = document.Template
			snapshot["editables"] = emailContent
		}
		hash, err := versioning.ContentHash(snapshot)
		if err != nil {
			return 0, err
		}
		data, err := json.Marshal(snapshot)
		if err != nil {
			return 0, err
		}
		result, err := s.versions.Insert(ctx, versioning.Version{
			ElementType:   core.ElementDocument,
			ElementID:     id,
			Number:        latest + 1,
			Kind:          versioning.KindPublish,
			UserID:        &userID,
			SchemaVersion: versioning.SchemaVersion,
			ContentHash:   hash,
			Snapshot:      data,
		})
		if err != nil {
			return 0, err
		}
		// Publishing discards the user's stale autosave draft (rule 3).
		if _, err := s.versions.DeleteDraftBefore(ctx, core.ElementDocument, id, userID, result.CreatedAt); err != nil {
			return 0, err
		}
		if document.Type == core.DocumentTypeEmail {
			if err := s.documents.ClearEditablesDraft(ctx, id); err != nil {
				return 0, err
			}
		}
		runHookAfter(s.hooks, ctx, core.ElementKindDocument, hooks.ActionPublish, id, document.Path, userID)
		return result.Number, nil
	}

	// Sanitize first: the live state, the draft and the version
	// snapshot must all carry clean HTML.
	s.sanitizeEditables(editables)
	if err := s.normalizeReferences(ctx, id, editables); err != nil {
		return 0, err
	}
	if err := s.documents.ReplaceEditablesLive(ctx, id, editables); err != nil {
		return 0, err
	}
	if _, err := s.documents.SetPublished(ctx, id, true); err != nil {
		return 0, err
	}

	// Version snapshot: document fields + editables in one canonical map.
	editablesMap := map[string]any{}
	for i := range editables {
		editables[i].Data = normalizeEditableData(editables[i].Data)
		var decoded any
		if err := json.Unmarshal(editables[i].Data, &decoded); err != nil {
			return 0, fmt.Errorf("decode editable %s: %w", editables[i].Name, err)
		}
		editablesMap[editables[i].Name] = decoded
	}
	snapshot := map[string]any{"editables": editablesMap}
	hash, err := versioning.ContentHash(snapshot)
	if err != nil {
		return 0, err
	}
	latest := s.latestVersion(ctx, id)

	data, err := json.Marshal(snapshot)
	if err != nil {
		return 0, err
	}
	result, err := s.versions.Insert(ctx, versioning.Version{
		ElementType:   core.ElementDocument,
		ElementID:     id,
		Number:        latest + 1,
		Kind:          versioning.KindPublish,
		UserID:        &userID,
		SchemaVersion: versioning.SchemaVersion,
		ContentHash:   hash,
		Snapshot:      data,
	})
	if err != nil {
		return 0, err
	}
	// Publishing discards the user's stale autosave draft (rule 3).
	if _, err := s.versions.DeleteDraftBefore(ctx, core.ElementDocument, id, userID, result.CreatedAt); err != nil {
		return 0, err
	}
	// Publish discards the working draft (rule 5).
	if err := s.documents.ClearEditablesDraft(ctx, id); err != nil {
		return 0, err
	}
	if document.StaticEnabled {
		_ = s.documents.ClearStaticGenerated(ctx, id)
	}
	s.emitEvent(events.Event{Type: events.TypeDocumentPublished, Kind: events.KindDocument, ID: id})
	runHookAfter(s.hooks, ctx, core.ElementKindDocument, hooks.ActionPublish, id, document.Path, userID)
	return result.Number, nil
}

// Unpublish takes a published document offline: published=false plus an
// unpublish version (the live editables stay, a re-publish keeps them).
// Idempotent: an already unpublished document returns the latest number
// without writing.
func (s *DocumentService) Unpublish(ctx context.Context, access core.UserAccess, userID int64, id int64) (int, error) {
	document, err := s.documents.Get(ctx, id)
	if err != nil {
		return 0, err
	}
	if document == nil {
		return 0, core.ErrNotFound
	}
	if err := requireRight(access, core.ElementDocument, document.Path, core.RightPublish); err != nil {
		return 0, err
	}
	if !document.Published {
		return s.latestVersion(ctx, id), nil
	}
	if err := runHookBefore(s.hooks, ctx, core.ElementKindDocument, hooks.ActionUnpublish, id, document.Path, userID); err != nil {
		return 0, err
	}
	if _, err := s.documents.SetPublished(ctx, id, false); err != nil {
		return 0, err
	}
	// Snapshot the offline state (live editables for pages/snippets,
	// link/nav fields for the other types).
	snapshot := map[string]any{"published": false}
	if document.Type == core.DocumentTypeDocument || document.Type == core.DocumentTypeSnippet {
		editablesMap := map[string]any{}
		editables, err := s.documents.ListEditablesLive(ctx, id)
		if err != nil {
			return 0, err
		}
		for _, editable := range editables {
			var decoded any
			if err := json.Unmarshal(editable.Data, &decoded); err != nil {
				return 0, fmt.Errorf("decode editable %s: %w", editable.Name, err)
			}
			editablesMap[editable.Name] = decoded
		}
		snapshot["editables"] = editablesMap
	} else {
		snapshot["nav_name"] = document.NavName
		if document.Type == core.DocumentTypeLink {
			snapshot["link_target"] = document.LinkTarget
		}
	}
	hash, err := versioning.ContentHash(snapshot)
	if err != nil {
		return 0, err
	}
	data, err := json.Marshal(snapshot)
	if err != nil {
		return 0, err
	}
	latest := s.latestVersion(ctx, id)
	result, err := s.versions.Insert(ctx, versioning.Version{
		ElementType:   core.ElementDocument,
		ElementID:     id,
		Number:        latest + 1,
		Kind:          versioning.KindUnpublish,
		UserID:        &userID,
		SchemaVersion: versioning.SchemaVersion,
		ContentHash:   hash,
		Snapshot:      data,
	})
	if err != nil {
		return 0, err
	}
	if document.StaticEnabled {
		_ = s.documents.ClearStaticGenerated(ctx, id)
	}
	s.emitEvent(events.Event{Type: events.TypeDocumentUnpublished, Kind: events.KindDocument, ID: id})
	runHookAfter(s.hooks, ctx, core.ElementKindDocument, hooks.ActionUnpublish, id, document.Path, userID)
	return result.Number, nil
}

// Convert changes the document type (editor-style): page ↔ snippet ↔
// email ↔ link. Refused for folders (children semantics), roots, locked
// and published documents; converting to link clears the editables.
func (s *DocumentService) Convert(ctx context.Context, access core.UserAccess, userID int64, id int64, targetType string) (core.Document, error) {
	document, err := s.documents.Get(ctx, id)
	if err != nil {
		return core.Document{}, err
	}
	if document == nil {
		return core.Document{}, core.ErrNotFound
	}
	if err := requireRight(access, core.ElementDocument, document.Path, core.RightSave); err != nil {
		return core.Document{}, err
	}
	if !core.ValidDocumentType(targetType) {
		return core.Document{}, fmt.Errorf("%w: unbekannter Dokumenttyp %q", core.ErrInvalid, targetType)
	}
	if targetType == core.DocumentTypeFolder || document.Type == core.DocumentTypeFolder {
		return core.Document{}, fmt.Errorf("%w: Ordner können nicht umgebaut werden", core.ErrConflict)
	}
	if document.ParentID == nil {
		return core.Document{}, fmt.Errorf("%w: Startseiten können nicht umgebaut werden", core.ErrConflict)
	}
	if err := s.rejectSiteRootInSubtree(ctx, []core.Document{*document}); err != nil {
		return core.Document{}, err
	}
	if document.Locked {
		return core.Document{}, fmt.Errorf("%w: Dokument ist gesperrt", core.ErrConflict)
	}
	if document.Published {
		return core.Document{}, fmt.Errorf("%w: Veröffentlichte Dokumente erst depublizieren", core.ErrConflict)
	}
	children, err := s.documents.CountChildren(ctx, id)
	if err != nil {
		return core.Document{}, err
	}
	if children > 0 {
		return core.Document{}, fmt.Errorf("%w: Dokumente mit Unterseiten können nicht umgebaut werden", core.ErrConflict)
	}
	if document.Type == targetType {
		return *document, nil
	}
	// Link documents have no editables; clear live and draft.
	if targetType == core.DocumentTypeLink {
		if err := s.documents.ReplaceEditablesLive(ctx, id, nil); err != nil {
			return core.Document{}, err
		}
		if err := s.documents.ClearEditablesDraft(ctx, id); err != nil {
			return core.Document{}, err
		}
	}
	converted, err := s.documents.UpdateType(ctx, id, targetType)
	if err != nil {
		return core.Document{}, err
	}
	// The type is part of the version snapshot: document the convert.
	snapshot := map[string]any{
		"converted_from": document.Type,
		"converted_to":   targetType,
		"key":            document.Key,
	}
	hash, err := versioning.ContentHash(snapshot)
	if err != nil {
		return core.Document{}, err
	}
	data, err := json.Marshal(snapshot)
	if err != nil {
		return core.Document{}, err
	}
	latest := s.latestVersion(ctx, id)
	if _, err := s.versions.Insert(ctx, versioning.Version{
		ElementType:   core.ElementDocument,
		ElementID:     id,
		Number:        latest + 1,
		Kind:          versioning.KindSave,
		UserID:        &userID,
		SchemaVersion: versioning.SchemaVersion,
		ContentHash:   hash,
		Snapshot:      data,
	}); err != nil {
		return core.Document{}, err
	}
	s.emitEvent(events.Event{Type: events.TypeDocumentConverted, Kind: events.KindDocument, ID: id})
	return converted, nil
}

// Translations lists the members of the document's translation group
// (view right; the document itself is included, no group → only it).
func (s *DocumentService) Translations(ctx context.Context, access core.UserAccess, id int64) ([]core.Document, error) {
	document, err := s.documents.Get(ctx, id)
	if err != nil {
		return nil, err
	}
	if document == nil {
		return nil, core.ErrNotFound
	}
	if err := requireRight(access, core.ElementDocument, document.Path, core.RightView); err != nil {
		return nil, err
	}
	if document.TranslationGroupID == nil {
		return []core.Document{*document}, nil
	}
	members, err := s.documents.ListByTranslationGroup(ctx, *document.TranslationGroupID)
	if err != nil {
		return nil, err
	}
	filtered := make([]core.Document, 0, len(members))
	for _, member := range members {
		if access.Allows(core.ElementDocument, member.Path, core.RightView) {
			filtered = append(filtered, member)
		}
	}
	return filtered, nil
}

// CreateTranslation creates the translation of a document in another
// language under the matching language folder (editor-style):
// /home/en/Test → /home/de/Test. The parent chain mirrors the source
// path with the source-language segment replaced by the target
// language; missing folders are created on the way. Key collisions
// get a numeric suffix instead of a raw unique violation. With
// inherit, the source working-draft editables are copied; otherwise
// the new document starts empty. The new document joins the source
// translation group and is returned unpublished.
func (s *DocumentService) CreateTranslation(ctx context.Context, access core.UserAccess, userID, sourceID int64, language string, inherit bool) (core.Document, error) {
	language = strings.TrimSpace(language)
	if language == "" {
		return core.Document{}, fmt.Errorf("%w: Zielsprache fehlt", core.ErrInvalid)
	}
	source, err := s.documents.Get(ctx, sourceID)
	if err != nil {
		return core.Document{}, err
	}
	if source == nil {
		return core.Document{}, core.ErrNotFound
	}
	if err := requireRight(access, core.ElementDocument, source.Path, core.RightSave); err != nil {
		return core.Document{}, err
	}
	if source.Type != core.DocumentTypeDocument && source.Type != core.DocumentTypeSnippet {
		return core.Document{}, fmt.Errorf("%w: Übersetzungen gibt es nur für Seiten und Snippets", core.ErrInvalid)
	}
	if source.Language == language {
		return core.Document{}, fmt.Errorf("%w: eine Übersetzung braucht eine andere Sprache als %s", core.ErrInvalid, language)
	}
	// Already translated into this language?
	members, err := s.Translations(ctx, access, sourceID)
	if err != nil {
		return core.Document{}, err
	}
	for _, member := range members {
		if member.Language == language {
			return core.Document{}, fmt.Errorf("%w: Übersetzung (%s) existiert bereits: %s", core.ErrConflict, language, member.Path)
		}
	}
	parentPath := translationTargetParentPath(source.Path, source.Language, language)
	parentID, err := s.ensureDocumentPath(ctx, access, userID, source.SiteID, parentPath)
	if err != nil {
		return core.Document{}, err
	}
	key := source.Key
	for suffix := 2; ; suffix++ {
		targetPath := joinDocumentPath(parentPath, key)
		existing, getErr := s.documents.GetByPath(ctx, targetPath)
		if getErr != nil {
			return core.Document{}, getErr
		}
		if existing == nil {
			break
		}
		key = fmt.Sprintf("%s-%d", source.Key, suffix)
		if suffix > 100 {
			return core.Document{}, fmt.Errorf("%w: kein freier Key unter %s", core.ErrConflict, parentPath)
		}
	}
	created, err := s.Create(ctx, access, userID, core.NewDocument{
		SiteID:     source.SiteID,
		ParentID:   parentID,
		Key:        key,
		Type:       source.Type,
		Template:   source.Template,
		Controller: source.Controller,
		Language:   language,
		SortIndex:  source.SortIndex,
	})
	if err != nil {
		return core.Document{}, err
	}
	if inherit && (source.Type == core.DocumentTypeDocument || source.Type == core.DocumentTypeSnippet) {
		editables, listErr := s.documents.ListEditablesDraft(ctx, source.ID)
		if listErr != nil {
			return core.Document{}, listErr
		}
		if len(editables) == 0 {
			editables, listErr = s.documents.ListEditablesLive(ctx, source.ID)
			if listErr != nil {
				return core.Document{}, listErr
			}
		}
		if len(editables) > 0 {
			if _, saveErr := s.SaveEditables(ctx, access, userID, created.ID, editables); saveErr != nil {
				return core.Document{}, saveErr
			}
		}
	}
	if err := s.LinkTranslation(ctx, access, source.ID, created.ID); err != nil {
		return created, err
	}
	linked, err := s.documents.Get(ctx, created.ID)
	if err != nil || linked == nil {
		return created, err
	}
	return *linked, nil
}

// translationTargetParentPath mirrors the source parent path into
// the target language: the first segment equal to the source
// language becomes the target language; without a language segment
// the target language segment is prepended under the site root
// chain (parent of the top-level segment). Root "/" stays "/"+lang.
func translationTargetParentPath(sourcePath, sourceLanguage, targetLanguage string) string {
	if sourceLanguage == "" {
		sourceLanguage = "en"
	}
	parent := sourcePath
	if idx := strings.LastIndex(parent, "/"); idx >= 0 {
		parent = parent[:idx]
		if parent == "" {
			parent = "/"
		}
	}
	if parent == "/" || parent == "" {
		return "/" + targetLanguage
	}
	segments := strings.Split(strings.Trim(parent, "/"), "/")
	for i, segment := range segments {
		if segment == sourceLanguage {
			segments[i] = targetLanguage
			return "/" + strings.Join(segments, "/")
		}
	}
	return "/" + targetLanguage + "/" + strings.Join(segments, "/")
}

// ensureDocumentPath walks/creates the folder chain for path under
// the site and returns the deepest folder id (nil for the root).
// Existing folders are reused; non-folder obstacles conflict.
func (s *DocumentService) ensureDocumentPath(ctx context.Context, access core.UserAccess, userID, siteID int64, path string) (*int64, error) {
	if path == "/" || path == "" {
		return nil, nil
	}
	segments := strings.Split(strings.Trim(path, "/"), "/")
	var parentID *int64
	current := ""
	for _, segment := range segments {
		if segment == "" {
			continue
		}
		current += "/" + segment
		existing, err := s.documents.GetByPath(ctx, current)
		if err != nil {
			return nil, err
		}
		if existing != nil {
			if existing.Type != core.DocumentTypeFolder {
				return nil, fmt.Errorf("%w: %s ist kein Ordner", core.ErrConflict, current)
			}
			id := existing.ID
			parentID = &id
			continue
		}
		created, err := s.Create(ctx, access, userID, core.NewDocument{
			SiteID:   siteID,
			ParentID: parentID,
			Key:      segment,
			Type:     core.DocumentTypeFolder,
			Language: segmentLanguageHint(segments, segment),
		})
		if err != nil {
			return nil, err
		}
		id := created.ID
		parentID = &id
	}
	return parentID, nil
}

func segmentLanguageHint(segments []string, segment string) string {
	// Folder languages stay empty except a leading language segment,
	// which carries the language code for readability in the tree.
	if len(segments) > 0 && segments[0] == segment {
		if len(segment) == 2 || len(segment) == 5 {
			return segment
		}
	}
	return ""
}

// LinkTranslation puts the target into the source's translation group
// (save right on both). A source without group gets a fresh group;
// both documents must be pages or snippets of the same type and
// different languages.
func (s *DocumentService) LinkTranslation(ctx context.Context, access core.UserAccess, sourceID, targetID int64) error {
	if sourceID == targetID {
		return fmt.Errorf("%w: Quelle und Ziel sind dasselbe Dokument", core.ErrInvalid)
	}
	source, err := s.documents.Get(ctx, sourceID)
	if err != nil {
		return err
	}
	if source == nil {
		return core.ErrNotFound
	}
	target, err := s.documents.Get(ctx, targetID)
	if err != nil {
		return err
	}
	if target == nil {
		return core.ErrNotFound
	}
	if err := requireRight(access, core.ElementDocument, source.Path, core.RightSave); err != nil {
		return err
	}
	if err := requireRight(access, core.ElementDocument, target.Path, core.RightSave); err != nil {
		return err
	}
	if source.Type != target.Type {
		return fmt.Errorf("%w: nur Dokumente desselben Typs verknüpfen", core.ErrInvalid)
	}
	if source.Type != core.DocumentTypeDocument && source.Type != core.DocumentTypeSnippet {
		return fmt.Errorf("%w: nur Seiten und Snippets verknüpfen", core.ErrInvalid)
	}
	if source.Language == target.Language {
		return fmt.Errorf("%w: beide Dokumente haben die Sprache %q", core.ErrInvalid, source.Language)
	}
	groupID := source.TranslationGroupID
	if groupID == nil {
		next, err := s.documents.NextTranslationGroup(ctx)
		if err != nil {
			return err
		}
		groupID = &next
		if err := s.documents.LinkTranslation(ctx, sourceID, groupID); err != nil {
			return err
		}
	}
	return s.documents.LinkTranslation(ctx, targetID, groupID)
}

// UnlinkTranslation removes the target from its translation group
// (save right on the target).
func (s *DocumentService) UnlinkTranslation(ctx context.Context, access core.UserAccess, targetID int64) error {
	target, err := s.documents.Get(ctx, targetID)
	if err != nil {
		return err
	}
	if target == nil {
		return core.ErrNotFound
	}
	if err := requireRight(access, core.ElementDocument, target.Path, core.RightSave); err != nil {
		return err
	}
	return s.documents.LinkTranslation(ctx, targetID, nil)
}

// EmailBody returns the body editables of an email document: the live
// set for published documents, the working draft otherwise (the sender
// reads the current state, editor-style).
func (s *DocumentService) EmailBody(ctx context.Context, document *core.Document) ([]core.DocumentEditable, error) {
	var editables []core.DocumentEditable
	var err error
	if document.Published {
		editables, err = s.documents.ListEditablesLive(ctx, document.ID)
	} else {
		editables, err = s.documents.ListEditablesDraft(ctx, document.ID)
	}
	if err != nil {
		return nil, err
	}
	site, err := s.sourceSite(ctx, document.ID)
	if err != nil {
		return nil, err
	}
	return core.ResolveLinkValues(editables, s.MailReferenceResolver(ctx, site))
}

// History returns the version list of a document, newest first.
func (s *DocumentService) History(ctx context.Context, access core.UserAccess, id int64) ([]versioning.Version, error) {
	document, err := s.documents.Get(ctx, id)
	if err != nil {
		return nil, err
	}
	if document == nil {
		return nil, core.ErrNotFound
	}
	if err := requireRight(access, core.ElementDocument, document.Path, core.RightView); err != nil {
		return nil, err
	}
	return s.versions.List(ctx, core.ElementDocument, id)
}

// RestoreVersion loads an old page/snippet version into the working
// draft (§6.4 rule 5): the preview and the editor show it, publishing
// makes it live. A new save version documents the restore.
func (s *DocumentService) RestoreVersion(ctx context.Context, access core.UserAccess, userID int64, id int64, number int) (int, error) {
	document, err := s.documents.Get(ctx, id)
	if err != nil {
		return 0, err
	}
	if document == nil {
		return 0, core.ErrNotFound
	}
	if err := requireRight(access, core.ElementDocument, document.Path, core.RightSave); err != nil {
		return 0, err
	}
	if document.Type != core.DocumentTypeDocument && document.Type != core.DocumentTypeSnippet {
		return 0, fmt.Errorf("%w: nur Pages und Snippets haben Versionen mit Editables", core.ErrConflict)
	}
	version, err := s.versions.Get(ctx, core.ElementDocument, id, number)
	if err != nil {
		return 0, err
	}
	if version == nil {
		return 0, core.ErrNotFound
	}
	// A restore writes a new save version; hooks veto it like a save.
	// Snapshots predating the sanitizer are re-sanitized in decode.
	editables, err := s.decodeVersionEditables(ctx, access, id, version)
	if err != nil {
		return 0, err
	}
	if err := runHookBefore(s.hooks, ctx, core.ElementKindDocument, hooks.ActionSave, id, document.Path, userID); err != nil {
		return 0, err
	}
	if err := s.documents.SaveEditablesDraft(ctx, id, editables); err != nil {
		return 0, err
	}
	latest := s.latestVersion(ctx, id)
	result, err := s.versions.Insert(ctx, versioning.Version{
		ElementType:   core.ElementDocument,
		ElementID:     id,
		Number:        latest + 1,
		Kind:          versioning.KindSave,
		UserID:        &userID,
		RestoredFrom:  &number,
		SchemaVersion: versioning.SchemaVersion,
		ContentHash:   version.ContentHash,
		Snapshot:      version.Snapshot,
	})
	if err != nil {
		return 0, err
	}
	// A restore discards the user's stale autosave draft (rule 3).
	if _, err := s.versions.DeleteDraftBefore(ctx, core.ElementDocument, id, userID, result.CreatedAt); err != nil {
		return 0, err
	}
	runHookAfter(s.hooks, ctx, core.ElementKindDocument, hooks.ActionSave, id, document.Path, userID)
	return result.Number, nil
}

// decodeVersionEditables reads the editables of one snapshot version
// (shared by preview and publish-version). Snapshot rows written
// before the sanitizer existed are re-sanitized at use, exactly like
// RestoreVersion.
func (s *DocumentService) decodeVersionEditables(ctx context.Context, access core.UserAccess, id int64, version *versioning.Version) ([]core.DocumentEditable, error) {
	var snapshot map[string]any
	if err := json.Unmarshal(version.Snapshot, &snapshot); err != nil {
		return nil, fmt.Errorf("decode snapshot: %w", err)
	}
	raw, ok := snapshot["editables"]
	if !ok {
		return nil, fmt.Errorf("%w: Version enthält keine Editables", core.ErrInvalid)
	}
	editablesMap, ok := raw.(map[string]any)
	if !ok {
		return nil, fmt.Errorf("%w: Version enthält keine Editables", core.ErrInvalid)
	}
	editables := make([]core.DocumentEditable, 0, len(editablesMap))
	for name, data := range editablesMap {
		encoded, err := json.Marshal(data)
		if err != nil {
			return nil, fmt.Errorf("encode editable %s: %w", name, err)
		}
		editables = append(editables, core.DocumentEditable{Name: name, Data: encoded})
	}
	if err := s.validateBrickSettings(ctx, access, editables); err != nil {
		return nil, err
	}
	s.sanitizeEditables(editables)
	return editables, nil
}

// VersionEditables returns the sanitized editables of one version for
// the read-only version preview (can_view). Missing or malformed
// snapshots are errors, never an empty list — a broken preview must
// surface instead of silently showing the current state.
func (s *DocumentService) VersionEditables(ctx context.Context, access core.UserAccess, id int64, number int) (*versioning.Version, []core.DocumentEditable, error) {
	document, err := s.documents.Get(ctx, id)
	if err != nil {
		return nil, nil, err
	}
	if document == nil {
		return nil, nil, core.ErrNotFound
	}
	if err := requireRight(access, core.ElementDocument, document.Path, core.RightView); err != nil {
		return nil, nil, err
	}
	if document.Type != core.DocumentTypeDocument && document.Type != core.DocumentTypeSnippet {
		return nil, nil, fmt.Errorf("%w: nur Pages und Snippets haben Versionen mit Vorschau", core.ErrConflict)
	}
	version, err := s.versions.Get(ctx, core.ElementDocument, id, number)
	if err != nil {
		return nil, nil, err
	}
	if version == nil {
		return nil, nil, core.ErrNotFound
	}
	editables, err := s.decodeVersionEditables(ctx, access, id, version)
	if err != nil {
		return nil, nil, err
	}
	return version, editables, nil
}

// PublishVersion publishes one old version directly (editor-style
// "Veröffentlichen" on a version card): the snapshot becomes live in
// one step. It reuses the regular publish path (rights, hooks,
// validation, sanitizing) after restoring the snapshot into the
// working draft, so a pre-publish hook veto aborts before anything
// goes live.
func (s *DocumentService) PublishVersion(ctx context.Context, access core.UserAccess, userID int64, id int64, number int) (int, error) {
	if _, err := s.RestoreVersion(ctx, access, userID, id, number); err != nil {
		return 0, err
	}
	editables, err := s.documents.ListEditablesDraft(ctx, id)
	if err != nil {
		return 0, err
	}
	return s.Publish(ctx, access, userID, id, editables)
}

// ListEditablesDraft exposes the working draft for the preview
// (edit-mode rendering).
func (s *DocumentService) ListEditablesDraft(ctx context.Context, access core.UserAccess, id int64) ([]core.DocumentEditable, error) {
	document, err := s.documents.Get(ctx, id)
	if err != nil {
		return nil, err
	}
	if document == nil {
		return nil, core.ErrNotFound
	}
	if err := requireRight(access, core.ElementDocument, document.Path, core.RightView); err != nil {
		return nil, err
	}
	return s.documents.ListEditablesDraft(ctx, id)
}

// GetPublishedByPath loads a published document by path for the public
// delivery (no rights check — the published state is public).
func (s *DocumentService) GetPublishedByPath(ctx context.Context, path string) (*core.Document, error) {
	document, err := s.documents.GetByPath(ctx, path)
	if err != nil {
		return nil, err
	}
	if document == nil || !document.Published {
		return nil, nil
	}
	return document, nil
}

// ListEditablesPublished returns the live editables for the public
// delivery.
func (s *DocumentService) ListEditablesPublished(ctx context.Context, id int64) ([]core.DocumentEditable, error) {
	return s.documents.ListEditablesLive(ctx, id)
}

// Rename changes the key and path of a document.
func (s *DocumentService) Rename(ctx context.Context, access core.UserAccess, id int64, newKey string) (core.Document, error) {
	document, err := s.documents.Get(ctx, id)
	if err != nil {
		return core.Document{}, err
	}
	if document == nil {
		return core.Document{}, core.ErrNotFound
	}
	if err := requireRight(access, core.ElementDocument, document.Path, core.RightRename); err != nil {
		return core.Document{}, err
	}
	if document.Locked {
		return core.Document{}, fmt.Errorf("%w: Dokument ist gesperrt", core.ErrConflict)
	}
	if err := validateKey(newKey); err != nil {
		return core.Document{}, err
	}
	// The root document lives at "/" (it has no key segment of its
	// own); renaming it only changes its (display) key.
	newPath := document.Path
	if document.Path != "/" {
		newPath = document.Path[:len(document.Path)-len(document.Key)] + newKey
	}
	if err := runHookBefore(s.hooks, ctx, core.ElementKindDocument, hooks.ActionRename, id, document.Path, access.UserID); err != nil {
		return core.Document{}, err
	}
	renamed, err := s.documents.Rename(ctx, id, newKey, newPath)
	if err == nil {
		s.emitEvent(events.Event{Type: events.TypeDocumentRenamed, Kind: events.KindDocument, ID: id})
		runHookAfter(s.hooks, ctx, core.ElementKindDocument, hooks.ActionRename, id, renamed.Path, access.UserID)
	}
	return renamed, err
}

// SetLocked toggles the write protection of a document.
func (s *DocumentService) SetLocked(ctx context.Context, access core.UserAccess, id int64, locked bool) (core.Document, error) {
	document, err := s.documents.Get(ctx, id)
	if err != nil {
		return core.Document{}, err
	}
	if document == nil {
		return core.Document{}, core.ErrNotFound
	}
	if err := requireRight(access, core.ElementDocument, document.Path, core.RightSave); err != nil {
		return core.Document{}, err
	}
	lockedDocument, err := s.documents.SetLocked(ctx, id, locked)
	if err == nil {
		s.emitEvent(events.Event{Type: events.TypeDocumentLocked, Kind: events.KindDocument, ID: id})
	}
	return lockedDocument, err
}

// SetLockedSubtree locks (or unlocks) a document and all its
// descendants (Editor "Sperren und auf Kinder übertragen"). The
// caller needs the save right on every affected node; the first
// node without the right fails the whole operation.
func (s *DocumentService) SetLockedSubtree(ctx context.Context, access core.UserAccess, id int64, locked bool) (int, error) {
	document, err := s.documents.Get(ctx, id)
	if err != nil {
		return 0, err
	}
	if document == nil {
		return 0, core.ErrNotFound
	}
	subtree, err := s.documents.Subtree(ctx, id)
	if err != nil {
		return 0, err
	}
	for _, node := range subtree {
		if err := requireRight(access, core.ElementDocument, node.Path, core.RightSave); err != nil {
			return 0, err
		}
	}
	count := 0
	for _, node := range subtree {
		if _, err := s.documents.SetLocked(ctx, node.ID, locked); err != nil {
			return count, err
		}
		s.emitEvent(events.Event{Type: events.TypeDocumentLocked, Kind: events.KindDocument, ID: node.ID})
		count++
	}
	return count, nil
}

// Delete removes a document together with its whole subtree (pages,
// snippets, links, folders - including their editables, bricks/areas,
// versions, drafts and extras). Referenced assets and objects are
// never deleted with it; external references to elements inside the
// subtree are refused by the dependency guard in the admin layer.
// Every element needs its own recycle-bin snapshot, and a site
// start page inside the subtree blocks the deletion.
func (s *DocumentService) Delete(ctx context.Context, access core.UserAccess, id int64) error {
	root, err := s.documents.Get(ctx, id)
	if err != nil {
		return err
	}
	if root == nil {
		return core.ErrNotFound
	}
	subtree, err := s.documentSubtree(ctx, *root)
	if err != nil {
		return err
	}
	if err := s.rejectSiteRootInSubtree(ctx, subtree); err != nil {
		return err
	}
	for i := range subtree {
		if err := requireRight(access, core.ElementDocument, subtree[i].Path, core.RightDelete); err != nil {
			return err
		}
	}
	for i := range subtree {
		if err := runHookBefore(s.hooks, ctx, core.ElementKindDocument, hooks.ActionDelete, subtree[i].ID, subtree[i].Path, access.UserID); err != nil {
			return err
		}
	}
	for i := range subtree {
		s.recycleSnapshot(ctx, &subtree[i], access.UserID)
	}
	ids := make([]int64, len(subtree))
	for i := range subtree {
		ids[i] = subtree[i].ID
	}
	if err := s.documents.DeleteSubtree(ctx, ids); err != nil {
		return err
	}
	for i := range subtree {
		if _, err := s.versions.DeleteAll(ctx, core.ElementDocument, subtree[i].ID); err != nil {
			return err
		}
		if _, err := s.versions.DeleteDraftsForElement(ctx, core.ElementDocument, subtree[i].ID); err != nil {
			return err
		}
		s.cleanupExtras(ctx, subtree[i].ID)
	}
	for i := range subtree {
		s.emitEvent(events.Event{Type: events.TypeDocumentDeleted, Kind: events.KindDocument, ID: subtree[i].ID})
		runHookAfter(s.hooks, ctx, core.ElementKindDocument, hooks.ActionDelete, subtree[i].ID, subtree[i].Path, access.UserID)
	}
	return nil
}

// Copy duplicates a document (including the whole subtree below a
// folder) under targetParentID (nil = root). The copy keeps type,
// template, language, settings and working-draft editables; a
// published source is republished, an unpublished one stays a draft.
// Key collisions get a numeric suffix instead of a raw unique
// violation - including collisions below copied folders, where every
// copied child resolves its own free key under its copied parent.
// Translation groups are never joined: a copy stands alone.
func (s *DocumentService) Copy(ctx context.Context, access core.UserAccess, userID, sourceID int64, targetParentID *int64) (core.Document, error) {
	source, err := s.documents.Get(ctx, sourceID)
	if err != nil {
		return core.Document{}, err
	}
	if source == nil {
		return core.Document{}, core.ErrNotFound
	}
	if err := requireRight(access, core.ElementDocument, source.Path, core.RightView); err != nil {
		return core.Document{}, err
	}
	if source.Path == "/" {
		return core.Document{}, core.NewCodedConflict("root_copy_forbidden", "Die Startseite kann nicht kopiert werden")
	}
	subtree, err := s.documentSubtree(ctx, *source)
	if err != nil {
		return core.Document{}, err
	}
	// Subtree is deepest-first (children before parents, root last);
	// iterate it backwards so parents are created before children.
	// parentFor must hand out a FRESH pointer per call: a shared
	// loop variable would alias every child's parent to the last
	// copied id.
	copied := make(map[int64]int64, len(subtree))
	parentFor := func(oldParentID int64) *int64 {
		newID := copied[oldParentID]
		return &newID
	}
	var rootCopy core.Document
	for i := len(subtree) - 1; i >= 0; i-- {
		node := subtree[i]
		if err := requireRight(access, core.ElementDocument, node.Path, core.RightView); err != nil {
			return core.Document{}, err
		}
		parentID := targetParentID
		var parentPath string
		if node.ID == source.ID {
			parentPath, err = s.parentPathOf(ctx, targetParentID)
			if err != nil {
				return core.Document{}, err
			}
			if parentPath == source.Path || strings.HasPrefix(parentPath, source.Path+"/") {
				return core.Document{}, fmt.Errorf("%w: Ziel liegt im eigenen Teilbaum", core.ErrConflict)
			}
		} else {
			parentID = parentFor(*node.ParentID)
			parentPath = ""
			if parentID != nil {
				parent, err := s.documents.Get(ctx, *parentID)
				if err != nil {
					return core.Document{}, err
				}
				if parent == nil {
					return core.Document{}, core.ErrNotFound
				}
				parentPath = parent.Path
			}
		}
		key, err := s.uniqueDocumentKey(ctx, parentPath, node.Key)
		if err != nil {
			return core.Document{}, err
		}
		created, err := s.Create(ctx, access, userID, core.NewDocument{
			SiteID:     node.SiteID,
			ParentID:   parentID,
			Key:        key,
			Type:       node.Type,
			Template:   node.Template,
			Controller: node.Controller,
			Language:   node.Language,
			SortIndex:  node.SortIndex,
		})
		if err != nil {
			return core.Document{}, err
		}
		copied[node.ID] = created.ID
		// Settings ride along (SEO/nav/link/email fields); the
		// translation group is deliberately dropped.
		settings := node
		settings.TranslationGroupID = nil
		if _, err := s.UpdateSettings(ctx, access, created.ID, settings); err != nil {
			return core.Document{}, err
		}
		switch node.Type {
		case core.DocumentTypeDocument, core.DocumentTypeSnippet, core.DocumentTypeEmail:
			editables, listErr := s.documents.ListEditablesDraft(ctx, node.ID)
			if listErr != nil {
				return core.Document{}, listErr
			}
			if len(editables) == 0 {
				editables, listErr = s.documents.ListEditablesLive(ctx, node.ID)
				if listErr != nil {
					return core.Document{}, listErr
				}
			}
			if len(editables) > 0 {
				if _, saveErr := s.SaveEditables(ctx, access, userID, created.ID, editables); saveErr != nil {
					return core.Document{}, saveErr
				}
			}
			if node.Published {
				if _, pubErr := s.Publish(ctx, access, userID, created.ID, editables); pubErr != nil {
					return core.Document{}, pubErr
				}
			}
		default:
			// Link and folder documents publish without a snapshot body.
			if node.Published {
				if _, pubErr := s.Publish(ctx, access, userID, created.ID, nil); pubErr != nil {
					return core.Document{}, pubErr
				}
			}
		}
		if node.ID == source.ID {
			rootCopy = created
		}
	}
	// Load the finished root so callers see the final state
	// (published flag included).
	final, err := s.documents.Get(ctx, rootCopy.ID)
	if err != nil || final == nil {
		return rootCopy, err
	}
	return *final, nil
}

// parentPathOf resolves a parent id to its path ("/" for the root).
func (s *DocumentService) parentPathOf(ctx context.Context, parentID *int64) (string, error) {
	if parentID == nil {
		return "/", nil
	}
	parent, err := s.documents.Get(ctx, *parentID)
	if err != nil {
		return "", err
	}
	if parent == nil {
		return "", core.ErrNotFound
	}
	if parent.Type == core.DocumentTypeLink {
		return "", fmt.Errorf("%w: unter Links ist nichts ablegbar", core.ErrConflict)
	}
	return parent.Path, nil
}

// uniqueDocumentKey returns key, or key-2, key-3 ... while a document
// already sits at that path under parentPath.
func (s *DocumentService) uniqueDocumentKey(ctx context.Context, parentPath, key string) (string, error) {
	for suffix := 1; ; suffix++ {
		candidate := key
		if suffix > 1 {
			candidate = fmt.Sprintf("%s-%d", key, suffix)
		}
		existing, err := s.documents.GetByPath(ctx, joinDocumentPath(parentPath, candidate))
		if err != nil {
			return "", err
		}
		if existing == nil {
			return candidate, nil
		}
		if suffix > 100 {
			return "", fmt.Errorf("%w: kein freier Key unter %s", core.ErrConflict, parentPath)
		}
	}
}

// documentSubtree returns root plus all descendants, descendants
// first (deepest first) so parents never outlive their children.
func (s *DocumentService) documentSubtree(ctx context.Context, root core.Document) ([]core.Document, error) {
	var out []core.Document
	var walk func(parent core.Document) error
	walk = func(parent core.Document) error {
		children, err := s.documents.ListChildren(ctx, parent.ID)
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

// rejectSiteRootInSubtree refuses the deletion when any element of
// the subtree is the start page of a site.
func (s *DocumentService) rejectSiteRootInSubtree(ctx context.Context, subtree []core.Document) error {
	sites, err := s.documents.ListSites(ctx)
	if err != nil {
		return err
	}
	if len(sites) == 0 {
		return nil
	}
	ids := make(map[int64]struct{}, len(subtree))
	for i := range subtree {
		ids[subtree[i].ID] = struct{}{}
	}
	for i := range sites {
		if sites[i].RootDocumentID == nil {
			continue
		}
		if _, found := ids[*sites[i].RootDocumentID]; found {
			return fmt.Errorf("%w: %s ist die Startseite einer Website und kann nicht gelöscht werden", core.ErrConflict, sites[i].Name)
		}
	}
	return nil
}

func (s *DocumentService) latestVersion(ctx context.Context, id int64) int {
	history, err := s.versions.List(ctx, core.ElementDocument, id)
	if err != nil || len(history) == 0 {
		return 0
	}
	return history[0].Number
}

func (s *DocumentService) buildPath(ctx context.Context, parentID *int64, key string) (string, *core.Document, error) {
	if parentID == nil {
		return "/" + key, nil, nil
	}
	parent, err := s.documents.Get(ctx, *parentID)
	if err != nil {
		return "", nil, err
	}
	if parent == nil {
		return "", nil, core.ErrNotFound
	}
	return joinDocumentPath(parent.Path, key), parent, nil
}

// joinDocumentPath appends a key to a parent path. The site root lives
// at "/" (editor-style), so its children are "/key" rather than
// "//key".
func joinDocumentPath(parentPath, key string) string {
	if parentPath == "/" {
		return "/" + key
	}
	return parentPath + "/" + key
}

// Navigation returns the navigation entries of the site a document
// belongs to: published, non-hidden pages of the site's root document
// (Startseite), recursively and unbounded — subpages become nested
// children, folders render as group entries with their children, link
// documents resolve their target at read time. The active entry
// matches the path and its ancestors. (The tree is acyclic via the
// parent_id foreign key, so the recursion is finite.)
func (s *DocumentService) Navigation(ctx context.Context, document *core.Document) []core.NavEntry {
	entries := []core.NavEntry{}

	// editor-style multi-site: the navigation starts below the site's
	// root document (Startseite) when one is configured.
	site, err := s.documents.GetSite(ctx, document.SiteID)
	if err == nil && site != nil && site.RootDocumentID != nil {
		root, rootErr := s.documents.Get(ctx, *site.RootDocumentID)
		if rootErr == nil && root != nil {
			entries = s.navChildren(ctx, root, document.Path)
		}
		if len(entries) > 0 || root != nil && root.Published && !root.NavHidden {
			return entries
		}
		// Root not published or none configured → fall through to the
		// legacy roots listing.
	}

	roots, err := s.documents.ListRoots(ctx)
	if err != nil {
		return entries
	}
	for _, root := range roots {
		if root.SiteID != document.SiteID || !root.Published || root.NavHidden {
			continue
		}
		if entry, ok := s.navEntry(ctx, &root, document.Path); ok {
			entries = append(entries, entry)
		}
	}
	return entries
}

// NavigationForSite resolves navigation against the domain's site rather
// than the document's original site assignment.
func (s *DocumentService) NavigationForSite(ctx context.Context, document *core.Document, site *core.Site) ([]core.NavEntry, error) {
	if site == nil || site.RootDocumentID == nil {
		return s.Navigation(ctx, document), nil
	}
	root, err := s.documents.Get(ctx, *site.RootDocumentID)
	if err != nil {
		return nil, err
	}
	if root == nil {
		return nil, core.ErrNotFound
	}
	entries := s.navChildren(ctx, root, document.Path)
	var makeRelative func([]core.NavEntry) error
	makeRelative = func(rows []core.NavEntry) error {
		for i := range rows {
			if rows[i].TargetDocumentID != nil {
				target, err := s.LinkTargetForSite(ctx, &core.Document{LinkDocumentID: rows[i].TargetDocumentID}, site)
				if err != nil {
					return err
				}
				rows[i].URL = target
			} else if root.Path != "/" && rows[i].URL == root.Path {
				rows[i].URL = "/"
			} else if root.Path != "/" && strings.HasPrefix(rows[i].URL, root.Path+"/") {
				rows[i].URL = strings.TrimPrefix(rows[i].URL, root.Path)
			}
			if err := makeRelative(rows[i].Children); err != nil {
				return err
			}
		}
		return nil
	}
	if err := makeRelative(entries); err != nil {
		return nil, fmt.Errorf("resolve navigation links: %w", err)
	}
	return entries, nil
}

// navChildren builds the navigation entries of a node's children.
func (s *DocumentService) navChildren(ctx context.Context, parent *core.Document, activePath string) []core.NavEntry {
	children, err := s.documents.ListChildren(ctx, parent.ID)
	if err != nil {
		return nil
	}
	entries := make([]core.NavEntry, 0, len(children))
	for _, child := range children {
		if entry, ok := s.navEntry(ctx, &child, activePath); ok {
			entries = append(entries, entry)
		}
	}
	return entries
}

// navEntry builds one navigation entry: pages nest their subpages,
// folders act as groups (label only, hidden without published
// children), links resolve their target; anything unpublished or
// hidden is skipped.
func (s *DocumentService) navEntry(ctx context.Context, document *core.Document, activePath string) (core.NavEntry, bool) {
	if !document.Published || document.NavHidden {
		return core.NavEntry{}, false
	}
	// Email documents are no public pages: never in the navigation.
	if document.Type == core.DocumentTypeEmail {
		return core.NavEntry{}, false
	}
	label := document.NavName
	if label == "" {
		label = document.Key
	}
	entry := core.NavEntry{Label: label}
	switch document.Type {
	case core.DocumentTypeLink:
		entry.URL = s.LinkTargetOf(ctx, document)
		entry.TargetDocumentID = document.LinkDocumentID
		entry.Active = false
		if entry.URL == "" {
			return core.NavEntry{}, false
		}
	case core.DocumentTypeFolder:
		entry.Children = s.navChildren(ctx, document, activePath)
		if len(entry.Children) == 0 {
			return core.NavEntry{}, false
		}
		// A folder itself is not clickable.
		entry.URL = ""
	default:
		entry.URL = document.Path
		entry.Active = document.Path == activePath
		entry.Children = s.navChildren(ctx, document, activePath)
		// Ancestors of the open page count as active.
		if !entry.Active && document.Path != "/" && strings.HasPrefix(activePath, document.Path+"/") {
			entry.Active = true
		}
	}
	return entry, true
}

// SiteRoot stores the editor-style site definition: root document
// (Startseite), domains and the 404 page. Requires settings.manage.
func (s *DocumentService) UpdateSiteRoot(ctx context.Context, access core.UserAccess, siteID int64, rootDocumentID *int64, domains []string, errorDocumentID *int64) (core.Site, error) {
	return s.UpdateSite(ctx, access, siteID, SiteUpdate{
		RootDocumentID:  rootDocumentID,
		Domains:         &domains,
		ErrorDocumentID: errorDocumentID,
	})
}

// SiteUpdate carries one site update (nil pointers keep the values).
type SiteUpdate struct {
	RootDocumentID         *int64
	ClearRootDocument      bool
	Domains                *[]string
	ErrorDocumentID        *int64
	ClearErrorDocument     bool
	RedirectToMainDomain   *bool
	ErrorDocuments         map[string]int64
	IsDefault              *bool
	RedirectUnknownDomains *bool
}

const siteDomainPattern = `^[a-z0-9](?:[a-z0-9-]{0,61}[a-z0-9])?(?:\.[a-z0-9](?:[a-z0-9-]{0,61}[a-z0-9])?)*$`

func normalizeSiteDomains(domains []string) ([]string, error) {
	result := make([]string, 0, len(domains))
	seen := make(map[string]bool)
	pattern, err := regexp.Compile(siteDomainPattern)
	if err != nil {
		return nil, fmt.Errorf("compile domain validation: %w", err)
	}
	for _, value := range domains {
		domain := strings.ToLower(strings.TrimSpace(value))
		if len(domain) > 253 || (net.ParseIP(domain) == nil && !pattern.MatchString(domain)) {
			return nil, fmt.Errorf("%w: ungültige Domain %q (ohne Protokoll und Port)", core.ErrInvalid, value)
		}
		if seen[domain] {
			return nil, fmt.Errorf("%w: Domain %q mehrfach angegeben", core.ErrInvalid, domain)
		}
		seen[domain] = true
		result = append(result, domain)
	}
	return result, nil
}

func (s *DocumentService) CreateSite(ctx context.Context, access core.UserAccess, rootID int64, update SiteUpdate) (core.Site, error) {
	if !access.HasPermission(PermissionSettingsManage) {
		return core.Site{}, fmt.Errorf("%w: settings.manage fehlt", core.ErrForbidden)
	}
	document, err := s.Get(ctx, access, rootID)
	if err != nil {
		return core.Site{}, err
	}
	if document == nil {
		return core.Site{}, core.ErrNotFound
	}
	if document.Type != core.DocumentTypeDocument {
		return core.Site{}, fmt.Errorf("%w: nur Seiten können Startseiten sein", core.ErrInvalid)
	}
	site := core.Site{Key: fmt.Sprintf("site-%d", rootID), Name: document.Key, DefaultLanguage: document.Language, RootDocumentID: &rootID, Domains: []string{}, ErrorDocuments: map[string]int64{}}
	if err := applySiteUpdate(&site, update); err != nil {
		return core.Site{}, err
	}
	site.RootDocumentID = &rootID
	result, err := s.documents.CreateSite(ctx, site)
	if err == nil {
		s.emitEvent(events.Event{Type: events.TypeDocumentMoved, Kind: events.KindDocument, ID: rootID})
	}
	return result, err
}

// UpdateSite stores the site configuration (settings.manage); fields
// not present in the update keep their value (ErrorDocuments replaces
// the whole map when non-nil).
func (s *DocumentService) UpdateSite(ctx context.Context, access core.UserAccess, siteID int64, update SiteUpdate) (core.Site, error) {
	if !access.HasPermission(PermissionSettingsManage) {
		return core.Site{}, fmt.Errorf("%w: settings.manage fehlt", core.ErrForbidden)
	}
	site, err := s.documents.GetSite(ctx, siteID)
	if err != nil {
		return core.Site{}, err
	}
	if site == nil {
		return core.Site{}, core.ErrNotFound
	}
	// The topmost home (path "/" of the effective default site) is
	// protected: its home status cannot be removed via the API.
	if update.ClearRootDocument && site.RootDocumentID != nil {
		if def, err := s.DefaultSite(ctx); err == nil && def != nil && def.ID == site.ID && site.IsDefault {
			if root, err := s.documents.Get(ctx, *site.RootDocumentID); err == nil && root != nil && root.Path == "/" {
				return core.Site{}, core.NewCodedConflict("root_remove_forbidden", "Die oberste Startseite kann nicht entfernt werden")
			}
		}
	}
	if update.RootDocumentID != nil {
		document, err := s.Get(ctx, access, *update.RootDocumentID)
		if err != nil {
			return core.Site{}, err
		}
		if document == nil {
			return core.Site{}, core.ErrNotFound
		}
		if document.Type != core.DocumentTypeDocument {
			return core.Site{}, fmt.Errorf("%w: nur Seiten können Startseiten sein", core.ErrInvalid)
		}
	}
	if err := applySiteUpdate(site, update); err != nil {
		return core.Site{}, err
	}
	result, err := s.documents.UpdateSite(ctx, *site)
	if err == nil && site.RootDocumentID != nil {
		s.emitEvent(events.Event{Type: events.TypeDocumentMoved, Kind: events.KindDocument, ID: *site.RootDocumentID})
	}
	return result, err
}

func applySiteUpdate(site *core.Site, update SiteUpdate) error {
	if update.RootDocumentID != nil {
		site.RootDocumentID = update.RootDocumentID
	} else if update.ClearRootDocument {
		site.RootDocumentID = nil
	}
	if update.Domains != nil {
		domains, err := normalizeSiteDomains(*update.Domains)
		if err != nil {
			return err
		}
		site.Domains = domains
	}
	if update.ErrorDocumentID != nil {
		site.ErrorDocumentID = update.ErrorDocumentID
	} else if update.ClearErrorDocument {
		site.ErrorDocumentID = nil
	}
	if update.RedirectToMainDomain != nil {
		site.RedirectToMainDomain = *update.RedirectToMainDomain
	}
	if update.RedirectUnknownDomains != nil {
		site.RedirectUnknownDomains = *update.RedirectUnknownDomains
	}
	if update.ErrorDocuments != nil {
		site.ErrorDocuments = update.ErrorDocuments
	}
	if update.IsDefault != nil {
		site.IsDefault = *update.IsDefault
	}
	return nil
}

// DefaultSite selects the explicit default or the first home in tree order.
func (s *DocumentService) DefaultSite(ctx context.Context) (*core.Site, error) {
	sites, err := s.documents.ListSites(ctx)
	if err != nil {
		return nil, err
	}
	byRoot := make(map[int64]*core.Site, len(sites))
	for i := range sites {
		if sites[i].RootDocumentID == nil {
			continue
		}
		if sites[i].IsDefault {
			return &sites[i], nil
		}
		byRoot[*sites[i].RootDocumentID] = &sites[i]
	}
	if len(byRoot) == 0 {
		return nil, nil
	}
	roots, err := s.documents.ListRoots(ctx)
	if err != nil {
		return nil, err
	}
	var visit func([]core.Document) (*core.Site, error)
	visit = func(documents []core.Document) (*core.Site, error) {
		for _, document := range documents {
			if site := byRoot[document.ID]; site != nil {
				return site, nil
			}
			children, err := s.documents.ListChildren(ctx, document.ID)
			if err != nil {
				return nil, err
			}
			if site, err := visit(children); site != nil || err != nil {
				return site, err
			}
		}
		return nil, nil
	}
	return visit(roots)
}

// FindSiteByHost resolves a request host against the site domains.
func (s *DocumentService) FindSiteByHost(ctx context.Context, host string) (*core.Site, error) {
	return s.documents.FindSiteByDomain(ctx, host)
}

// SiteKey returns the theme key of a site ("" for id 0) for per-site
// template resolution in previews and mail rendering.
func (s *DocumentService) SiteKey(ctx context.Context, id int64) (string, error) {
	if id <= 0 {
		return "", nil
	}
	site, err := s.documents.GetSite(ctx, id)
	if err != nil || site == nil {
		return "", err
	}
	return site.Key, nil
}

// validateControllerKey enforces document-level controller
// selection: pages only, and the key must be registered for the
// document's site + template.
func (s *DocumentService) validateControllerKey(ctx context.Context, siteID int64, docType, key string) error {
	if key == "" {
		return nil
	}
	if docType != core.DocumentTypeDocument && docType != core.DocumentTypeEmail {
		return fmt.Errorf("%w: Template-Controller nur für Seiten und E-Mails", core.ErrInvalid)
	}
	if s.controllerKeys == nil {
		return fmt.Errorf("%w: unbekannter Template-Controller %q", core.ErrInvalid, key)
	}
	site, err := s.documents.GetSite(ctx, siteID)
	if err != nil || site == nil || !s.controllerKeys.HasControllerKey(site.Key, key) {
		return fmt.Errorf("%w: unbekannter Template-Controller %q", core.ErrInvalid, key)
	}
	return nil
}

// MarkStaticGenerated stamps the static generation time of a document.
func (s *DocumentService) MarkStaticGenerated(ctx context.Context, id int64) error {
	return s.documents.MarkStaticGenerated(ctx, id, time.Now().UTC())
}

// ClearStaticGenerated drops the static generation stamp so the next
// public request regenerates the static rendering.
func (s *DocumentService) ClearStaticGenerated(ctx context.Context, id int64) error {
	return s.documents.ClearStaticGenerated(ctx, id)
}

// DocumentPath returns the path of one document for the public root
// resolution (no rights check, no content).
func (s *DocumentService) DocumentPath(ctx context.Context, id int64) (string, error) {
	document, err := s.documents.Get(ctx, id)
	if err != nil {
		return "", err
	}
	if document == nil {
		return "", core.ErrNotFound
	}
	return document.Path, nil
}

// PublishedDocumentWithEditables loads one published document with its
// live editables for the public error page (no rights check, no draft).
func (s *DocumentService) PublishedDocumentWithEditables(ctx context.Context, id int64) (*core.Document, []core.DocumentEditable, error) {
	document, err := s.documents.Get(ctx, id)
	if err != nil {
		return nil, nil, err
	}
	if document == nil || !document.Published {
		return nil, nil, core.ErrNotFound
	}
	editables, err := s.documents.ListEditablesLive(ctx, document.ID)
	if err != nil {
		return nil, nil, err
	}
	return document, editables, nil
}

// MoveDocument moves a document below a new parent (drag & drop):
// rights on the target, locked sources refuse, subtree paths follow in
// one transaction (store).
func (s *DocumentService) MoveDocument(ctx context.Context, access core.UserAccess, id int64, parentID *int64) (core.Document, error) {
	document, err := s.documents.Get(ctx, id)
	if err != nil {
		return core.Document{}, err
	}
	if document == nil {
		return core.Document{}, core.ErrNotFound
	}
	if document.Locked {
		return core.Document{}, fmt.Errorf("%w: Dokument ist gesperrt", core.ErrConflict)
	}
	if err := requireRight(access, core.ElementDocument, document.Path, core.RightRename); err != nil {
		return core.Document{}, err
	}
	var parent *core.Document
	if parentID != nil {
		parent, err = s.documents.Get(ctx, *parentID)
		if err != nil {
			return core.Document{}, err
		}
		if parent == nil {
			return core.Document{}, core.ErrNotFound
		}
		if parent.Type == core.DocumentTypeLink {
			return core.Document{}, fmt.Errorf("%w: unter Links ist nichts ablegbar", core.ErrConflict)
		}
	}
	newParentPath := documentParentPath(parent)
	if err := requireRight(access, core.ElementDocument, newParentPath, core.RightCreate); err != nil {
		return core.Document{}, err
	}
	// A document cannot move into its own subtree. The "/" root
	// contains every path, so it cannot move anywhere either.
	if document.Path == "/" {
		return core.Document{}, core.NewCodedConflict("root_move_forbidden", "Die Startseite kann nicht verschoben werden")
	}
	if parent != nil && (parent.ID == document.ID || strings.HasPrefix(parent.Path, document.Path+"/")) {
		return core.Document{}, fmt.Errorf("%w: Ziel liegt im eigenen Teilbaum", core.ErrConflict)
	}
	newPath := joinDocumentPath(newParentPath, document.Key)
	if document.Path == newPath {
		// Same path: a real no-op only when the parent is unchanged
		// too. An orphan at the right path (parent NULL, path below
		// the root) reattaches: the store updates parent_id and
		// rewrites the subtree to the same paths — harmless.
		if (parent == nil) == (document.ParentID == nil) &&
			(parent == nil || parent.ID == *document.ParentID) {
			return *document, nil
		}
	}
	if err := runHookBefore(s.hooks, ctx, core.ElementKindDocument, hooks.ActionMove, id, document.Path, access.UserID); err != nil {
		return core.Document{}, err
	}
	if err := s.documents.MoveDocument(ctx, id, parentID, newPath, document.Path); err != nil {
		return core.Document{}, err
	}
	moved, err := s.documents.Get(ctx, id)
	if err != nil {
		return core.Document{}, err
	}
	if moved == nil {
		return core.Document{}, core.ErrNotFound
	}
	s.emitEvent(events.Event{Type: events.TypeDocumentMoved, Kind: events.KindDocument, ID: id})
	runHookAfter(s.hooks, ctx, core.ElementKindDocument, hooks.ActionMove, id, moved.Path, access.UserID)
	return *moved, nil
}

// Reorder writes the sibling order of one parent's children (drag &
// drop sorting): ids in the new order get sort_index 0..n in one
// transaction. Locked nodes refuse; every id must belong to the parent.
func (s *DocumentService) Reorder(ctx context.Context, access core.UserAccess, parentID *int64, ids []int64) error {
	if len(ids) == 0 {
		return nil
	}
	path := "/"
	if parentID != nil {
		parent, err := s.documents.Get(ctx, *parentID)
		if err != nil {
			return err
		}
		if parent == nil {
			return core.ErrNotFound
		}
		if parent.Type == core.DocumentTypeLink {
			return fmt.Errorf("%w: unter Links ist nichts ablegbar", core.ErrConflict)
		}
		path = parent.Path
	}
	if err := requireRight(access, core.ElementDocument, path, core.RightSave); err != nil {
		return err
	}
	for _, id := range ids {
		document, err := s.documents.Get(ctx, id)
		if err != nil {
			return err
		}
		if document == nil {
			return core.ErrNotFound
		}
		if document.Locked {
			return fmt.Errorf("%w: Dokument %s ist gesperrt", core.ErrConflict, document.Key)
		}
	}
	return s.documents.Reorder(ctx, parentID, ids)
}

// documentParentPath maps the parent selection to the checked path.
func documentParentPath(parent *core.Document) string {
	if parent == nil {
		return "/"
	}
	return parent.Path
}

// normalizeEditableData unwraps a doubly-encoded JSON string: clients
// sometimes send data as {"data": "{\"bricks\":...}"} (string instead of
// object); both shapes store identically afterwards.
func normalizeEditableData(data json.RawMessage) json.RawMessage {
	trimmed := bytes.TrimSpace(data)
	if len(trimmed) > 1 && trimmed[0] == '"' {
		var inner string
		if err := json.Unmarshal(trimmed, &inner); err == nil && json.Valid([]byte(inner)) {
			return json.RawMessage(inner)
		}
	}
	return data
}

// sanitizeEditables sanitizes wysiwyg content in place before storage:
// flat wysiwyg editables and wysiwyg brick fields inside area rows go
// through the shared HTML allowlist (script, handler and unsafe URL
// content never reach the store).
func (s *DocumentService) sanitizeEditables(editables []core.DocumentEditable) {
	for i := range editables {
		if editables[i].Type == "wysiwyg" {
			editables[i].Data = sanitizeWysiwygText(editables[i].Data)
			continue
		}
		if editables[i].Type != "block" || !strings.HasPrefix(editables[i].Name, "areas:") || s.bricks == nil {
			continue
		}
		var parsed struct {
			Bricks []struct {
				ID   string         `json:"id"`
				Type string         `json:"type"`
				Data map[string]any `json:"data"`
			} `json:"bricks"`
		}
		decoder := json.NewDecoder(bytes.NewReader(editables[i].Data))
		decoder.UseNumber()
		if err := decoder.Decode(&parsed); err != nil {
			continue
		}
		changed := false
		for j := range parsed.Bricks {
			brickType, ok := s.bricks.Type(parsed.Bricks[j].Type)
			if !ok {
				continue
			}
			for _, field := range brickType.Fields {
				if field.Type != "wysiwyg" {
					continue
				}
				raw, present := parsed.Bricks[j].Data[field.Name]
				if !present {
					continue
				}
				var text string
				if value, ok := raw.(string); ok {
					text = value
				} else if number, ok := raw.(json.Number); ok {
					text = string(number)
				} else {
					continue
				}
				if clean := htmlsan.Sanitize(text); clean != text {
					parsed.Bricks[j].Data[field.Name] = clean
					changed = true
				}
			}
		}
		if changed {
			if data, err := json.Marshal(parsed); err == nil {
				editables[i].Data = data
			}
		}
	}
}

// --- System identity (bundle automations, ARCHITECTURE §Erweiterbarkeit)
// Mirrors the object system paths: bundles acting with Access.UserID 0
// (system) create, save, publish and delete documents through the same
// validation, hooks and recycle-bin machinery as the studio, without a
// user account.

// CreateSystemDocument creates a document with the system identity.
func (s *DocumentService) CreateSystemDocument(ctx context.Context, document core.NewDocument) (core.Document, error) {
	return s.Create(ctx, core.UserAccess{IsAdmin: true}, 0, document)
}

// SaveSystemEditables saves the working draft of a document as the
// system (validated + sanitized like a studio save).
func (s *DocumentService) SaveSystemEditables(ctx context.Context, id int64, editables []core.DocumentEditable) (int, error) {
	return s.SaveEditables(ctx, core.UserAccess{IsAdmin: true}, 0, id, editables)
}

// PublishSystemDocument publishes a document as the system.
func (s *DocumentService) PublishSystemDocument(ctx context.Context, id int64, editables []core.DocumentEditable) (int, error) {
	return s.Publish(ctx, core.UserAccess{IsAdmin: true}, 0, id, editables)
}

// UnpublishSystemDocument unpublishes a document as the system.
func (s *DocumentService) UnpublishSystemDocument(ctx context.Context, id int64) (int, error) {
	return s.Unpublish(ctx, core.UserAccess{IsAdmin: true}, 0, id)
}

// DeleteSystemDocument deletes a document subtree as the system
// (recycle-bin snapshot included).
func (s *DocumentService) DeleteSystemDocument(ctx context.Context, id int64) error {
	return s.Delete(ctx, core.UserAccess{IsAdmin: true}, id)
}

// UpdateSystemDocumentSettings replaces SEO/navigation fields as the system.
func (s *DocumentService) UpdateSystemDocumentSettings(ctx context.Context, id int64, settings core.Document) (core.Document, error) {
	return s.UpdateSettings(ctx, core.UserAccess{IsAdmin: true}, id, settings)
}

// sanitizeWysiwygText sanitizes the {"text": "<html>"} payload of one
// flat wysiwyg editable.
func sanitizeWysiwygText(data json.RawMessage) json.RawMessage {
	var payload struct {
		Text string `json:"text"`
	}
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.UseNumber()
	if err := decoder.Decode(&payload); err != nil || payload.Text == "" {
		return data
	}
	clean := htmlsan.Sanitize(payload.Text)
	if clean == payload.Text {
		return data
	}
	encoded, err := json.Marshal(map[string]string{"text": clean})
	if err != nil {
		return data
	}
	return encoded
}
