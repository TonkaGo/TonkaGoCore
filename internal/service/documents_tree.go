package service

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/TonkaGo/TonkaGoCore/internal/core"
	"github.com/TonkaGo/TonkaGoCore/internal/core/versioning"
	"github.com/TonkaGo/TonkaGoCore/internal/events"
	"github.com/TonkaGo/TonkaGoCore/internal/hooks"
	"github.com/TonkaGo/TonkaGoCore/internal/store"
)

// Create adds a document node (page/snippet/link/folder).
func (s *DocumentService) Create(ctx context.Context, access core.UserAccess, userID int64, document core.NewDocument) (core.Document, error) {
	if err := validateKey(document.Key); err != nil {
		return core.Document{}, err
	}
	if !core.ValidDocumentType(document.Type) {
		return core.Document{}, fmt.Errorf("%w: unknown document type %q", core.ErrInvalid, document.Type)
	}
	if document.ParentID == nil {
		top, err := s.topPage(ctx)
		if err != nil {
			return core.Document{}, err
		}
		// A site without the top page keeps its own top level.
		if top != nil && (document.SiteID == 0 || document.SiteID == top.SiteID) {
			document.ParentID = &top.ID
		}
	}
	path, parent, err := s.buildPath(ctx, document.ParentID, document.Key)
	if err != nil {
		return core.Document{}, err
	}
	if err := requireRight(access, core.ElementDocument, documentParentPath(parent), core.RightCreate); err != nil {
		return core.Document{}, err
	}
	if parent != nil && parent.Type == core.DocumentTypeLink {
		return core.Document{}, fmt.Errorf("%w: nothing can be placed under links", core.ErrConflict)
	}
	if parent != nil && document.SiteID != 0 && document.SiteID != parent.SiteID {
		return core.Document{}, fmt.Errorf("%w: Site does not match the parent document", core.ErrInvalid)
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
	// Settings have no draft: on a published document they change the
	// live page (title, link target), which is a publish. Folders are
	// always live.
	if document.Published || document.Type == core.DocumentTypeFolder {
		if err := requireRight(access, core.ElementDocument, document.Path, core.RightPublish); err != nil {
			return core.Document{}, err
		}
	}
	if err := s.validateControllerKey(ctx, document.SiteID, document.Type, settings.Controller); err != nil {
		return core.Document{}, err
	}
	// The translation group is managed by LinkTranslation only: a
	// settings save keeps it (the query writes the column, so an absent
	// value would unlink the language versions).
	settings.TranslationGroupID = document.TranslationGroupID
	if settings.StaticLifetimeMinutes < 0 {
		return core.Document{}, fmt.Errorf("%w: static lifetime must not be negative", core.ErrInvalid)
	}
	if document.Type == core.DocumentTypeLink {
		if err := validateLinkDocument(settings); err != nil {
			return core.Document{}, err
		}
		if err := s.authorizeLinkTarget(ctx, access, id, settings); err != nil {
			return core.Document{}, err
		}
	} else {
		// Link targets belong to link documents only: a stored
		// link_asset_id on a page would make the asset public
		// without the target check above.
		settings.LinkTarget = ""
		settings.LinkDocumentID = nil
		settings.LinkAssetID = nil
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
		return core.Document{}, fmt.Errorf("%w: unknown document type %q", core.ErrInvalid, targetType)
	}
	if targetType == core.DocumentTypeFolder || document.Type == core.DocumentTypeFolder {
		return core.Document{}, fmt.Errorf("%w: Folders cannot be converted", core.ErrConflict)
	}
	if document.ParentID == nil {
		return core.Document{}, fmt.Errorf("%w: Home pages cannot be converted", core.ErrConflict)
	}
	if err := s.rejectSiteRootInSubtree(ctx, []core.Document{*document}); err != nil {
		return core.Document{}, err
	}
	if document.Locked {
		return core.Document{}, fmt.Errorf("%w: Document is locked", core.ErrConflict)
	}
	if document.Published {
		return core.Document{}, fmt.Errorf("%w: Unpublish published documents first", core.ErrConflict)
	}
	children, err := s.documents.CountChildren(ctx, id)
	if err != nil {
		return core.Document{}, err
	}
	if children > 0 {
		return core.Document{}, fmt.Errorf("%w: Documents with subpages cannot be converted", core.ErrConflict)
	}
	if document.Type == targetType {
		return *document, nil
	}
	// Link documents have no editables; clear live and draft.
	if targetType == core.DocumentTypeLink {
		if err := s.documents.ReplaceEditablesLive(store.WithDocumentWriter(ctx, userID), id, nil); err != nil {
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

// Rename changes the key and path of a document.
// rightsNotElevated refuses (for non-admins) a rename or move whose new
// path would grant the caller a right they do not already hold on the
// old path, so a narrower path-specific restriction cannot be shed by
// moving the element under a broader grant.
func rightsNotElevated(access core.UserAccess, elementType core.ElementType, oldPath, newPath string) error {
	if access.IsAdmin {
		return nil
	}
	for right := core.RightList; right <= core.RightDelete; right++ {
		if access.Allows(elementType, newPath, right) && !access.Allows(elementType, oldPath, right) {
			return fmt.Errorf("%w: the new location would grant more rights than the old", core.ErrForbidden)
		}
	}
	return nil
}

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
		return core.Document{}, fmt.Errorf("%w: Document is locked", core.ErrConflict)
	}
	if err := validateKey(newKey); err != nil {
		return core.Document{}, err
	}
	// The root document lives at "/" (it has no key segment of its
	// own); renaming it only changes its (display) key.
	newPath := document.Path
	if document.Path != "/" {
		newPath = document.Path[:len(document.Path)-len(document.Key)] + newKey
		// Descendants are re-pathed with it: locked ones refuse (as for
		// delete and move), a non-admin needs rename on each, and no
		// node may gain rights at its new path.
		subtree, err := s.documents.Subtree(ctx, id)
		if err != nil {
			return core.Document{}, err
		}
		for _, node := range subtree {
			if node.ID != id && node.Locked {
				return core.Document{}, fmt.Errorf("%w: a contained document is locked", core.ErrConflict)
			}
			nodeNewPath := newPath + node.Path[len(document.Path):]
			if err := rightsNotElevated(access, core.ElementDocument, node.Path, nodeNewPath); err != nil {
				return core.Document{}, err
			}
			if !access.IsAdmin {
				if err := requireRight(access, core.ElementDocument, node.Path, core.RightRename); err != nil {
					return core.Document{}, err
				}
			}
		}
	}
	if err := runHookBefore(s.hooks, ctx, core.ElementKindDocument, hooks.ActionRename, id, document.Path, access.UserID); err != nil {
		return core.Document{}, err
	}
	renamed, err := s.documents.Rename(ctx, id, newKey, newPath, document.Path)
	if err == nil {
		s.emitEvent(events.Event{Type: events.TypeDocumentRenamed, Kind: events.KindDocument, ID: id})
		runHookAfterData(s.hooks, ctx, core.ElementKindDocument, hooks.ActionRename, id, renamed.Path, access.UserID, movedData(document.Path, renamed.Path))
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
	if root.Path == "/" {
		return core.NewCodedConflict("root_remove_forbidden", "The top-level home page cannot be removed")
	}
	subtree, err := s.documentSubtree(ctx, *root)
	if err != nil {
		return err
	}
	if err := s.rejectSiteRootInSubtree(ctx, subtree); err != nil {
		return err
	}
	for i := range subtree {
		// A locked document (root or any descendant) must be unlocked
		// first, as asset and object delete already require.
		if subtree[i].Locked {
			return fmt.Errorf("%w: Document %s is locked", core.ErrConflict, subtree[i].Key)
		}
		if err := requireRight(access, core.ElementDocument, subtree[i].Path, core.RightDelete); err != nil {
			return err
		}
	}
	ids := make([]int64, len(subtree))
	for i := range subtree {
		ids[i] = subtree[i].ID
	}
	if err := s.documents.CheckEditors(ctx, ids, access.UserID); err != nil {
		return err
	}
	for i := range subtree {
		if err := runHookBefore(s.hooks, ctx, core.ElementKindDocument, hooks.ActionDelete, subtree[i].ID, subtree[i].Path, access.UserID); err != nil {
			return err
		}
	}
	var snapshots []core.DocumentSnapshot
	if s.recycle {
		roots, err := s.documents.DocumentSitePaths(ctx)
		if err != nil {
			return err
		}
		policy := core.SitePolicy{Roots: roots}
		for i := range subtree {
			boundary := policy.Match(subtree[i].Path).ID
			snapshots = append(snapshots, core.DocumentSnapshot{Document: subtree[i], BoundaryID: &boundary})
		}
	}
	if err := s.documents.DeleteSubtree(ctx, ids, snapshots, access.UserID); err != nil {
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
		return core.Document{}, core.NewCodedConflict("root_copy_forbidden", "The home page cannot be copied")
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
				return core.Document{}, fmt.Errorf("%w: Target is within its own subtree", core.ErrConflict)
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
		return "", fmt.Errorf("%w: nothing can be placed under links", core.ErrConflict)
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
			return "", fmt.Errorf("%w: no free key under %s", core.ErrConflict, parentPath)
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
			return fmt.Errorf("%w: %s is the home page of a website and cannot be deleted", core.ErrConflict, sites[i].Name)
		}
	}
	return nil
}

// topPage returns the page at "/" (nil without one). It stays above every
// other page: a document without a parent goes below it, not next to it.
func (s *DocumentService) topPage(ctx context.Context) (*core.Document, error) {
	return s.documents.GetByPath(ctx, "/")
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
		return core.Document{}, fmt.Errorf("%w: Document is locked", core.ErrConflict)
	}
	if err := requireRight(access, core.ElementDocument, document.Path, core.RightRename); err != nil {
		return core.Document{}, err
	}
	if parentID == nil && document.Path != "/" {
		top, err := s.topPage(ctx)
		if err != nil {
			return core.Document{}, err
		}
		if top != nil {
			parentID = &top.ID
		}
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
			return core.Document{}, fmt.Errorf("%w: nothing can be placed under links", core.ErrConflict)
		}
	}
	newParentPath := documentParentPath(parent)
	if err := requireRight(access, core.ElementDocument, newParentPath, core.RightCreate); err != nil {
		return core.Document{}, err
	}
	// A document cannot move into its own subtree. The "/" root
	// contains every path, so it cannot move anywhere either.
	if document.Path == "/" {
		return core.Document{}, core.NewCodedConflict("root_move_forbidden", "The home page cannot be moved")
	}
	if parent != nil && (parent.ID == document.ID || strings.HasPrefix(parent.Path, document.Path+"/")) {
		return core.Document{}, fmt.Errorf("%w: Target is within its own subtree", core.ErrConflict)
	}
	// The path check above trusts stored paths; the parent_id chain is
	// the ground truth and must not contain the moved document.
	if parent != nil {
		ancestor := parent
		for steps := 0; ancestor != nil && ancestor.ParentID != nil; steps++ {
			if *ancestor.ParentID == document.ID || steps > 10000 {
				return core.Document{}, fmt.Errorf("%w: Target is within its own subtree", core.ErrConflict)
			}
			if ancestor, err = s.documents.Get(ctx, *ancestor.ParentID); err != nil {
				return core.Document{}, err
			}
		}
	}
	// A move changes the path of every descendant, so the rename right
	// is needed on each of them (as delete needs the delete right);
	// locked descendants refuse, and no node may gain rights at its new
	// path.
	newPath := joinDocumentPath(newParentPath, document.Key)
	subtree, err := s.documents.Subtree(ctx, id)
	if err != nil {
		return core.Document{}, err
	}
	for _, node := range subtree {
		if node.ID != id && node.Locked {
			return core.Document{}, fmt.Errorf("%w: a contained document is locked", core.ErrConflict)
		}
		nodeNewPath := newPath + node.Path[len(document.Path):]
		if err := rightsNotElevated(access, core.ElementDocument, node.Path, nodeNewPath); err != nil {
			return core.Document{}, err
		}
		if err := requireRight(access, core.ElementDocument, node.Path, core.RightRename); err != nil {
			return core.Document{}, err
		}
	}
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
	runHookAfterData(s.hooks, ctx, core.ElementKindDocument, hooks.ActionMove, id, moved.Path, access.UserID, movedData(document.Path, moved.Path))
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
			return fmt.Errorf("%w: nothing can be placed under links", core.ErrConflict)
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
		// The id must be a child of the target parent: otherwise a
		// caller could probe arbitrary ids through the error below.
		if !sameParentID(document.ParentID, parentID) {
			return fmt.Errorf("%w: Document does not belong to the target", core.ErrConflict)
		}
		if document.Locked {
			return fmt.Errorf("%w: Document %s is locked", core.ErrConflict, document.Key)
		}
		if err := requireRight(access, core.ElementDocument, document.Path, core.RightSave); err != nil {
			return err
		}
		// Reordering re-pins the live navigation at once, so a published
		// page or a folder needs the publish right, not only save.
		if document.Published || document.Type == core.DocumentTypeFolder {
			if err := requireRight(access, core.ElementDocument, document.Path, core.RightPublish); err != nil {
				return err
			}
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
