package service

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/patina-cms/patina/internal/core"
	"github.com/patina-cms/patina/internal/core/versioning"
)

// DocumentTreeStore is the document persistence the service needs.
type DocumentTreeStore interface {
	Create(ctx context.Context, document core.NewDocument) (core.Document, error)
	Get(ctx context.Context, id int64) (*core.Document, error)
	GetByPath(ctx context.Context, path string) (*core.Document, error)
	ListChildren(ctx context.Context, parentID int64) ([]core.Document, error)
	ListRoots(ctx context.Context) ([]core.Document, error)
	CountChildren(ctx context.Context, id int64) (int, error)
	UpdateSettings(ctx context.Context, id int64, settings core.Document) (core.Document, error)
	Rename(ctx context.Context, id int64, key, path string) (core.Document, error)
	MoveDocument(ctx context.Context, id int64, parentID *int64, newPath, oldPath string) error
	SetLocked(ctx context.Context, id int64, locked bool) (core.Document, error)
	SetPublished(ctx context.Context, id int64, published bool) (core.Document, error)
	Delete(ctx context.Context, id int64) error
	ReplaceEditablesLive(ctx context.Context, documentID int64, editables []core.DocumentEditable) error
	ListEditablesLive(ctx context.Context, documentID int64) ([]core.DocumentEditable, error)
	SaveEditablesDraft(ctx context.Context, documentID int64, editables []core.DocumentEditable) error
	ListEditablesDraft(ctx context.Context, documentID int64) ([]core.DocumentEditable, error)
	ClearEditablesDraft(ctx context.Context, documentID int64) error
	ListSites(ctx context.Context) ([]core.Site, error)
	GetSite(ctx context.Context, id int64) (*core.Site, error)
	FindSiteByDomain(ctx context.Context, host string) (*core.Site, error)
	UpdateSite(ctx context.Context, site core.Site) (core.Site, error)
}

// DocumentVersionStore persists document versions (§5.7).
type DocumentVersionStore interface {
	Insert(ctx context.Context, version versioning.Version) (versioning.Version, error)
	Get(ctx context.Context, elementType core.ElementType, elementID int64, number int) (*versioning.Version, error)
	List(ctx context.Context, elementType core.ElementType, elementID int64) ([]versioning.Version, error)
	DeleteAll(ctx context.Context, elementType core.ElementType, elementID int64) (int64, error)
	DeleteDraftsForElement(ctx context.Context, elementType core.ElementType, elementID int64) (int64, error)
}

// DocumentService implements the document use cases: tree management,
// settings (SEO/navigation), publish with editables and versioned saves.
type DocumentService struct {
	documents DocumentTreeStore
	versions  DocumentVersionStore
}

func NewDocumentService(documents DocumentTreeStore, versions DocumentVersionStore) *DocumentService {
	return &DocumentService{documents: documents, versions: versions}
}

// ListSites returns the configured sites (multi-site).
func (s *DocumentService) ListSites(ctx context.Context) ([]core.Site, error) {
	return s.documents.ListSites(ctx)
}

// ListRoots returns the root documents.
func (s *DocumentService) ListRoots(ctx context.Context, access core.UserAccess) ([]core.Document, error) {
	if err := requireRight(access, core.ElementDocument, "/", core.RightList); err != nil {
		return nil, err
	}
	return s.documents.ListRoots(ctx)
}

// ListChildren returns the children of a node.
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
	path, parent, err := s.buildPath(ctx, document.ParentID, document.Key)
	if err != nil {
		return core.Document{}, err
	}
	if err := requireRight(access, core.ElementDocument, documentParentPath(parent), core.RightCreate); err != nil {
		return core.Document{}, err
	}
	return s.documents.Create(ctx, core.NewDocument{
		SiteID:    document.SiteID,
		ParentID:  document.ParentID,
		Key:       document.Key,
		Path:      path,
		Type:      document.Type,
		Template:  document.Template,
		Language:  document.Language,
		SortIndex: document.SortIndex,
		CreatedBy: &userID,
	})
}

// UpdateSettings replaces the SEO/navigation fields of a document.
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
	if document.Locked {
		return core.Document{}, fmt.Errorf("%w: Dokument ist gesperrt", core.ErrConflict)
	}
	return s.documents.UpdateSettings(ctx, id, settings)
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
	if document.Locked {
		return 0, fmt.Errorf("%w: Dokument ist gesperrt", core.ErrConflict)
	}
	if document.Type != core.DocumentTypePage && document.Type != core.DocumentTypeSnippet {
		return 0, fmt.Errorf("%w: nur Pages und Snippets haben Editables", core.ErrConflict)
	}

	// Normalize before storing (doubly-encoded strings → objects) and
	// build the version snapshot from the clean shape.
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
	return result.Number, nil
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
	if document.Locked {
		return 0, fmt.Errorf("%w: Dokument ist gesperrt", core.ErrConflict)
	}
	if document.Type != core.DocumentTypePage && document.Type != core.DocumentTypeSnippet {
		return 0, fmt.Errorf("%w: nur Pages und Snippets haben Editables", core.ErrConflict)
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
	// Publish discards the working draft (rule 5).
	if err := s.documents.ClearEditablesDraft(ctx, id); err != nil {
		return 0, err
	}
	return result.Number, nil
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
	newPath := document.Path[:len(document.Path)-len(document.Key)] + newKey
	return s.documents.Rename(ctx, id, newKey, newPath)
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
	return s.documents.SetLocked(ctx, id, locked)
}

// Delete removes a document without children together with its versions.
func (s *DocumentService) Delete(ctx context.Context, access core.UserAccess, id int64) error {
	document, err := s.documents.Get(ctx, id)
	if err != nil {
		return err
	}
	if document == nil {
		return core.ErrNotFound
	}
	if err := requireRight(access, core.ElementDocument, document.Path, core.RightDelete); err != nil {
		return err
	}
	children, err := s.documents.CountChildren(ctx, id)
	if err != nil {
		return err
	}
	if children > 0 {
		return core.ErrConflict
	}
	if err := s.documents.Delete(ctx, id); err != nil {
		return err
	}
	if _, err := s.versions.DeleteAll(ctx, core.ElementDocument, id); err != nil {
		return err
	}
	if _, err := s.versions.DeleteDraftsForElement(ctx, core.ElementDocument, id); err != nil {
		return err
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
	return parent.Path + "/" + key, parent, nil
}

// Navigation returns the navigation entries of the site a document
// belongs to: published, non-hidden roots of the same site. The active
// entry matches by path.
func (s *DocumentService) Navigation(ctx context.Context, document *core.Document) []core.NavEntry {
	entries := []core.NavEntry{}

	// ReferenceCMS-style multi-site: the navigation starts below the site's
	// root document (Startseite) when one is configured.
	site, err := s.documents.GetSite(ctx, document.SiteID)
	if err == nil && site != nil && site.RootDocumentID != nil {
		root, rootErr := s.documents.Get(ctx, *site.RootDocumentID)
		if rootErr == nil && root != nil {
			children, childErr := s.documents.ListChildren(ctx, root.ID)
			if childErr == nil {
				for _, child := range children {
					if !child.Published || child.NavHidden {
						continue
					}
					if child.Type == core.DocumentTypeLink {
						entries = append(entries, core.NavEntry{URL: child.LinkTarget, Label: child.NavName, Active: false})
						continue
					}
					entries = append(entries, core.NavEntry{
						URL:    child.Path,
						Label:  child.NavName,
						Active: child.Path == document.Path,
					})
				}
			}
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
		if root.Type == core.DocumentTypeLink {
			entries = append(entries, core.NavEntry{URL: root.LinkTarget, Label: root.NavName, Active: false})
			continue
		}
		entries = append(entries, core.NavEntry{
			URL:    root.Path,
			Label:  root.NavName,
			Active: root.Path == document.Path,
		})
	}
	return entries
}

// SiteRoot stores the ReferenceCMS-style site definition: root document
// (Startseite), domains and the 404 page. Requires settings.manage.
func (s *DocumentService) UpdateSiteRoot(ctx context.Context, access core.UserAccess, siteID int64, rootDocumentID *int64, domains []string, errorDocumentID *int64) (core.Site, error) {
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
	site.RootDocumentID = rootDocumentID
	site.Domains = domains
	site.ErrorDocumentID = errorDocumentID
	return s.documents.UpdateSite(ctx, *site)
}

// FindSiteByHost resolves a request host against the site domains.
func (s *DocumentService) FindSiteByHost(ctx context.Context, host string) (*core.Site, error) {
	return s.documents.FindSiteByDomain(ctx, host)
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
	// A document cannot move into its own subtree.
	if parent != nil && (parent.ID == document.ID || strings.HasPrefix(parent.Path, document.Path+"/")) {
		return core.Document{}, fmt.Errorf("%w: Ziel liegt im eigenen Teilbaum", core.ErrConflict)
	}
	newPath := newParentPath + "/" + document.Key
	if newParentPath == "/" {
		newPath = "/" + document.Key
	}
	if document.Path == newPath {
		return *document, nil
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
	return *moved, nil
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
