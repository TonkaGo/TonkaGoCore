package service

import (
	"context"
	"fmt"
	"log/slog"
	"net/url"
	"strings"

	"github.com/TonkaGo/TonkaGoCore/internal/core"
	"github.com/TonkaGo/TonkaGoCore/internal/core/fields"
	"github.com/TonkaGo/TonkaGoCore/internal/store"
)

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
		return fmt.Errorf("%w: Link target is missing", core.ErrInvalid)
	}
	if set > 1 {
		return fmt.Errorf("%w: only one link target (URL, email, page or asset)", core.ErrInvalid)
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
			return fmt.Errorf("%w: The link asset does not exist", core.ErrInvalid)
		}
		if asset.Type == core.AssetTypeFolder {
			return fmt.Errorf("%w: The link target is a folder", core.ErrInvalid)
		}
	}
	if settings.LinkDocumentID != nil {
		target, err := s.documents.Get(ctx, *settings.LinkDocumentID)
		if err != nil {
			return err
		}
		if target == nil {
			return fmt.Errorf("%w: The link page does not exist", core.ErrInvalid)
		}
		if target.Type == core.DocumentTypeFolder || target.Type == core.DocumentTypeEmail || target.Type == core.DocumentTypeSnippet {
			return fmt.Errorf("%w: The link target type is not allowed", core.ErrInvalid)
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
			return fmt.Errorf("%w: mailto: target needs an email address, tel: target a number without spaces", core.ErrInvalid)
		}
		return nil
	}
	parsed, err := url.Parse(target)
	if err != nil {
		return fmt.Errorf("%w: The link target is not a valid URL", core.ErrInvalid)
	}
	if (parsed.Scheme != "http" && parsed.Scheme != "https") || parsed.Host == "" {
		return fmt.Errorf("%w: The link target must be an http(s) URL or a mailto: address", core.ErrInvalid)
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
			return "", fmt.Errorf("%w: cyclic link target", core.ErrInvalid)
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
		if member.SiteID == document.SiteID && access.Allows(core.ElementDocument, member.Path, core.RightView) {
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
	if language == "" || strings.ContainsAny(language, "/\\\\.") {
		return core.Document{}, fmt.Errorf("%w: Target language missing", core.ErrInvalid)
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
		return core.Document{}, fmt.Errorf("%w: Translations exist only for pages and snippets", core.ErrInvalid)
	}
	if source.Language == language {
		return core.Document{}, fmt.Errorf("%w: a translation needs a language other than %s", core.ErrInvalid, language)
	}
	// Already translated into this language?
	members, err := s.Translations(ctx, access, sourceID)
	if err != nil {
		return core.Document{}, err
	}
	for _, member := range members {
		if member.Language == language {
			return core.Document{}, fmt.Errorf("%w: Translation (%s) already exists: %s", core.ErrConflict, language, member.Path)
		}
	}
	parentPath, parentID, err := s.translationParent(ctx, access, userID, *source, language)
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
			return core.Document{}, fmt.Errorf("%w: no free key under %s", core.ErrConflict, parentPath)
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
		if strings.EqualFold(segment, sourceLanguage) {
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
			if existing.SiteID != siteID || !access.Allows(core.ElementDocument, existing.Path, core.RightView) {
				return nil, core.ErrForbidden
			}
			if existing.Type != core.DocumentTypeFolder && existing.Type != core.DocumentTypeDocument {
				return nil, fmt.Errorf("%w: %s is not a folder", core.ErrConflict, current)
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
// both documents must belong to the same site and type and use
// different languages.
func (s *DocumentService) LinkTranslation(ctx context.Context, access core.UserAccess, sourceID, targetID int64) error {
	return s.changeTranslation(ctx, access, sourceID, targetID, false)
}

func (s *DocumentService) DetachTranslation(ctx context.Context, access core.UserAccess, sourceID, targetID int64) error {
	return s.changeTranslation(ctx, access, sourceID, targetID, true)
}

func (s *DocumentService) changeTranslation(ctx context.Context, access core.UserAccess, sourceID, targetID int64, detach bool) error {
	if db, ok := s.documents.(*store.Documents); ok {
		return db.WithTranslationLock(ctx, func(tx *store.Documents) error {
			return changeGroup(ctx, tx, access, sourceID, targetID, detach)
		})
	}
	return changeGroup(ctx, s.documents, access, sourceID, targetID, detach)
}

func changeGroup(ctx context.Context, docs DocumentTreeStore, access core.UserAccess, sourceID, targetID int64, detach bool) error {
	if sourceID == targetID {
		return fmt.Errorf("%w: Source and target are the same document", core.ErrInvalid)
	}
	source, err := docs.Get(ctx, sourceID)
	if err != nil {
		return err
	}
	if source == nil {
		return core.ErrNotFound
	}
	target, err := docs.Get(ctx, targetID)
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
	if err := docs.CheckEditors(ctx, []int64{sourceID, targetID}, access.UserID); err != nil {
		return err
	}
	if source.SiteID != target.SiteID {
		return core.ErrForbidden
	}
	if detach {
		if source.TranslationGroupID == nil || target.TranslationGroupID == nil || *source.TranslationGroupID != *target.TranslationGroupID {
			return core.ErrConflict
		}
		return docs.LinkTranslation(ctx, targetID, nil)
	}
	if source.Type != target.Type {
		return fmt.Errorf("%w: only documents of the same type can be linked", core.ErrInvalid)
	}
	if !core.ValidDocumentType(source.Type) {
		return fmt.Errorf("%w: only pages and snippets can be linked", core.ErrInvalid)
	}
	if strings.EqualFold(source.Language, target.Language) {
		return fmt.Errorf("%w: both documents have the language %q", core.ErrInvalid, source.Language)
	}
	groupID := source.TranslationGroupID
	if target.TranslationGroupID != nil {
		if groupID != nil && *groupID == *target.TranslationGroupID {
			return nil
		}
		// Never silently move a document away from its other counterparts.
		group, err := docs.ListByTranslationGroup(ctx, *target.TranslationGroupID)
		if err != nil {
			return err
		}
		if len(group) > 1 {
			if groupID != nil {
				return core.ErrConflict
			}
			for _, m := range group {
				if strings.EqualFold(m.Language, source.Language) {
					return core.ErrConflict
				}
			}
			return docs.LinkTranslation(ctx, sourceID, target.TranslationGroupID)
		}
	}
	if groupID != nil {
		group, err := docs.ListByTranslationGroup(ctx, *groupID)
		if err != nil {
			return err
		}
		for _, m := range group {
			if strings.EqualFold(m.Language, target.Language) {
				return core.ErrConflict
			}
		}
	}
	if groupID == nil {
		next, err := docs.NextTranslationGroup(ctx)
		if err != nil {
			return err
		}
		groupID = &next
		if err := docs.LinkTranslation(ctx, sourceID, groupID); err != nil {
			return err
		}
	}
	return docs.LinkTranslation(ctx, targetID, groupID)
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

// PublishedTranslations filters the group before exposing it to public templates.
func (s *DocumentService) PublishedTranslations(ctx context.Context, id int64) ([]core.Document, error) {
	store.PageDependsOn(ctx, "documents")
	rows, err := s.Translations(ctx, core.UserAccess{IsAdmin: true}, id)
	if err != nil {
		return nil, err
	}
	out := rows[:0]
	for _, row := range rows {
		if row.Published && row.Type == core.DocumentTypeDocument {
			out = append(out, row)
		}
	}
	return out, nil
}
