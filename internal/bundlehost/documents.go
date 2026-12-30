package bundlehost

import (
	"context"
	"encoding/json"
	"fmt"

	"strings"

	"github.com/TonkaGo/TonkaGoCore/bundle"

	"github.com/TonkaGo/TonkaGoCore/internal/core"
)

func (h *Host) GetDocument(ctx context.Context, access bundle.Access, id int64) (*bundle.Document, error) {
	if h.documents == nil {
		return nil, core.ErrNotFound
	}
	document, err := h.documents.Get(ctx, h.toCoreAccess(access), id)
	if err != nil {
		return nil, err
	}
	if document == nil {
		return nil, nil
	}
	out := toBundleDocument(*document)
	return &out, nil
}

func toBundleDocument(document core.Document) bundle.Document {
	return bundle.Document{
		ID: document.ID, ParentID: document.ParentID, Key: document.Key, Path: document.Path,
		Type: document.Type, Template: document.Template, Language: document.Language,
		Published: document.Published, SeoTitle: document.SeoTitle,
		SeoDescription: document.SeoDescription, NavName: document.NavName,
		LinkTarget: document.LinkTarget, TranslationGroupID: document.TranslationGroupID,
		UpdatedAt: document.UpdatedAt,
	}
}

func (h *Host) ListDocuments(ctx context.Context, access bundle.Access, filter bundle.DocumentFilter) (bundle.DocumentPage, error) {
	if h.documents == nil {
		return bundle.DocumentPage{}, core.ErrNotFound
	}
	perPage := filter.PerPage
	if perPage <= 0 {
		perPage = 50
	}
	if perPage > 500 {
		perPage = 500
	}
	page := filter.Page
	if page <= 0 {
		page = 1
	}
	result := bundle.DocumentPage{Items: []bundle.Document{}, Page: page, PerPage: perPage}
	err := h.EachDocument(ctx, access, filter, func(item bundle.Document) bool {
		// Divide to avoid overflowing a user-supplied page offset.
		if result.Total/int64(perPage) == int64(page-1) {
			result.Items = append(result.Items, item)
		}
		result.Total++
		return true
	})
	if err != nil {
		return bundle.DocumentPage{}, err
	}
	return result, nil
}

// EachDocument implements the optional bundle.DocumentIterator.
func (h *Host) EachDocument(ctx context.Context, access bundle.Access, filter bundle.DocumentFilter, visit func(bundle.Document) bool) error {
	if h.documents == nil {
		return core.ErrNotFound
	}
	if visit == nil {
		return core.ErrInvalid
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	var resolveSite func(core.Document) string
	if filter.IncludeSite || filter.SiteKey != "" {
		var err error
		resolveSite, err = h.documents.DocumentSiteResolver(ctx)
		if err != nil {
			return err
		}
	}
	scan := core.DocumentScan{Query: filter.Query, Type: filter.Type, Language: filter.Language, PathPrefix: filter.PathPrefix, Published: filter.Published, ExcludeTypes: filter.ExcludeTypes}
	return h.documents.EachVisible(ctx, h.toCoreAccess(access), scan, func(document core.Document) bool {
		if !filter.UpdatedSince.IsZero() && !document.UpdatedAt.After(filter.UpdatedSince) {
			return true
		}
		item := toBundleDocument(document)
		if resolveSite != nil {
			item.SiteKey = resolveSite(document)
			if filter.SiteKey != "" && item.SiteKey != filter.SiteKey {
				return true
			}
		}
		return visit(item)
	})
}

func (h *Host) DocumentEditables(ctx context.Context, access bundle.Access, id int64) ([]bundle.Editable, error) {
	if h.documents == nil {
		return nil, core.ErrNotFound
	}
	editables, err := h.documents.WorkingEditables(ctx, h.toCoreAccess(access), id)
	if err != nil {
		return nil, err
	}
	return bundleEditables(editables), nil
}

// DocumentEditablesBatch implements bundle.EditableBatchHost without changing Host.
func (h *Host) DocumentEditablesBatch(ctx context.Context, access bundle.Access, ids []int64) (map[int64][]bundle.Editable, error) {
	if h.documents == nil {
		return nil, core.ErrNotFound
	}
	if len(ids) > bundle.EditableBatchSize {
		return nil, core.ErrInvalid
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	rows, err := h.documents.WorkingEditableBatch(ctx, h.toCoreAccess(access), ids)
	if err != nil {
		return nil, err
	}
	result := make(map[int64][]bundle.Editable, len(rows))
	for id, fields := range rows {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		result[id] = bundleEditables(fields)
	}
	return result, nil
}

func bundleEditables(editables []core.DocumentEditable) []bundle.Editable {
	out := make([]bundle.Editable, 0, len(editables))
	for _, editable := range editables {
		data := map[string]any{}
		if len(editable.Data) > 0 {
			if err := json.Unmarshal(editable.Data, &data); err != nil {
				// Non-object payloads (legacy scalars) ride along as "value".
				var value any
				if json.Unmarshal(editable.Data, &value) == nil {
					data = map[string]any{"value": value}
				}
			}
		}
		out = append(out, bundle.Editable{Name: editable.Name, Type: editable.Type, Data: data})
	}
	return out
}

// DraftEditables implements bundle.DocumentDraftHost.
func (h *Host) DraftEditables(ctx context.Context, access bundle.Access, id int64) ([]bundle.Editable, error) {
	if err := h.draftAccess(access); err != nil {
		return nil, err
	}
	editables, err := h.documents.DraftEditables(ctx, h.toCoreAccess(access), access.UserID(), id)
	if err != nil {
		return nil, err
	}
	return bundleEditables(editables), nil
}

// SaveDraftEditables implements bundle.DocumentDraftHost.
func (h *Host) SaveDraftEditables(ctx context.Context, access bundle.Access, id int64, editables []bundle.Editable) (writeErr error) {
	ctx = h.writeContext(ctx, access, "SaveDraftEditables")
	defer h.deniedWrite(ctx, &writeErr)
	if err := h.draftAccess(access); err != nil {
		return err
	}
	_, err := h.documents.SaveAutoSaveDraft(ctx, h.toCoreAccess(access), access.UserID(), id, editableDataJSON(editables))
	if err == nil {
		h.securityWrite(ctx, "security.bundle_draft", map[string]any{"document_id": id})
	}
	return err
}

func (h *Host) draftAccess(access bundle.Access) error {
	if h.documents == nil {
		return core.ErrNotFound
	}
	if !access.Valid() {
		return bundle.ErrNoAccess
	}
	if access.IsSystem() {
		return fmt.Errorf("%w: an editor draft belongs to a user", core.ErrForbidden)
	}
	return nil
}

var _ bundle.DocumentDraftHost = (*Host)(nil)

func (h *Host) CreateDocument(ctx context.Context, access bundle.Access, newDocument bundle.NewDocument) (result bundle.CreatedDocument, writeErr error) {
	ctx = h.writeContext(ctx, access, "CreateDocument")
	defer h.deniedWrite(ctx, &writeErr)
	if h.documents == nil {
		return bundle.CreatedDocument{}, core.ErrNotFound
	}
	coreDoc := core.NewDocument{
		ParentID: newDocument.ParentID, Key: newDocument.Key, Type: newDocument.Type,
		Template: newDocument.Template, Language: newDocument.Language,
		SortIndex: newDocument.SortIndex, SeoTitle: newDocument.SeoTitle, NavName: newDocument.NavName,
	}
	var created core.Document
	var err error
	if h.system(access, "CreateDocument", 0) {
		created, err = h.documents.CreateSystemDocument(ctx, coreDoc)
	} else {
		created, err = h.documents.Create(ctx, h.toCoreAccess(access), access.UserID(), coreDoc)
	}
	if err != nil {
		return bundle.CreatedDocument{}, err
	}
	return bundle.CreatedDocument{ID: created.ID, Key: created.Key, Path: created.Path}, nil
}

func editableDataJSON(editables []bundle.Editable) []core.DocumentEditable {
	out := make([]core.DocumentEditable, 0, len(editables))
	for _, editable := range editables {
		raw, _ := json.Marshal(editable.Data)
		out = append(out, core.DocumentEditable{Name: editable.Name, Type: editable.Type, Data: raw})
	}
	return out
}

func (h *Host) SaveDocumentEditables(ctx context.Context, access bundle.Access, id int64, editables []bundle.Editable) (writeErr error) {
	ctx = h.writeContext(ctx, access, "SaveDocumentEditables")
	defer h.deniedWrite(ctx, &writeErr)
	if h.documents == nil {
		return core.ErrNotFound
	}
	coreEditables := editableDataJSON(editables)
	if h.system(access, "SaveDocumentEditables", id) {
		_, err := h.documents.SaveSystemEditables(ctx, id, coreEditables)
		return err
	}
	_, err := h.documents.SaveEditables(ctx, h.toCoreAccess(access), access.UserID(), id, coreEditables)
	return err
}

func (h *Host) PublishDocument(ctx context.Context, access bundle.Access, id int64, editables []bundle.Editable) (writeErr error) {
	ctx = h.writeContext(ctx, access, "PublishDocument")
	defer h.deniedWrite(ctx, &writeErr)
	if h.documents == nil {
		return core.ErrNotFound
	}
	coreEditables := editableDataJSON(editables)
	if h.system(access, "PublishDocument", id) {
		_, err := h.documents.PublishSystemDocument(ctx, id, coreEditables)
		return err
	}
	_, err := h.documents.Publish(ctx, h.toCoreAccess(access), access.UserID(), id, coreEditables)
	return err
}

func (h *Host) UnpublishDocument(ctx context.Context, access bundle.Access, id int64) (writeErr error) {
	ctx = h.writeContext(ctx, access, "UnpublishDocument")
	defer h.deniedWrite(ctx, &writeErr)
	if h.documents == nil {
		return core.ErrNotFound
	}
	if h.system(access, "UnpublishDocument", id) {
		_, err := h.documents.UnpublishSystemDocument(ctx, id)
		return err
	}
	_, err := h.documents.Unpublish(ctx, h.toCoreAccess(access), access.UserID(), id)
	return err
}

// UpdateDocumentSettings changes SEO title and navigation name; every
// other setting (template, language, description, controller …) stays.
func (h *Host) UpdateDocumentSettings(ctx context.Context, access bundle.Access, id int64, seoTitle, navName string) error {
	return h.PatchDocumentSettings(ctx, access, id, bundle.DocumentSettingsPatch{SeoTitle: &seoTitle, NavName: &navName})
}

// maxSettingText bounds one patched settings text.
const maxSettingText = 1000

// PatchDocumentSettings implements bundle.DocumentSettingsHost: only the
// fields set in the patch change, on top of the stored document.
func (h *Host) PatchDocumentSettings(ctx context.Context, access bundle.Access, id int64, patch bundle.DocumentSettingsPatch) (writeErr error) {
	ctx = h.writeContext(ctx, access, "PatchDocumentSettings")
	defer h.deniedWrite(ctx, &writeErr)
	if h.documents == nil {
		return core.ErrNotFound
	}
	if !access.Valid() {
		return bundle.ErrNoAccess
	}
	for _, value := range []*string{patch.SeoTitle, patch.SeoDescription, patch.NavName, patch.NavTitle, patch.EmailSubject} {
		if value != nil && len([]rune(*value)) > maxSettingText {
			return fmt.Errorf("%w: Text too long (max. %d characters)", core.ErrInvalid, maxSettingText)
		}
	}
	if patch.EmailSubject != nil && strings.ContainsAny(*patch.EmailSubject, "\r\n") {
		return fmt.Errorf("%w: The email subject must be one line", core.ErrInvalid)
	}
	system := h.system(access, "PatchDocumentSettings", id)
	readAccess := h.toCoreAccess(access)
	if system {
		readAccess = core.UserAccess{IsAdmin: true}
	}
	current, err := h.documents.Get(ctx, readAccess, id)
	if err != nil {
		return err
	}
	if current == nil {
		return core.ErrNotFound
	}
	settings := *current
	if patch.SeoTitle != nil {
		settings.SeoTitle = strings.TrimSpace(*patch.SeoTitle)
	}
	if patch.SeoDescription != nil {
		settings.SeoDescription = strings.TrimSpace(*patch.SeoDescription)
	}
	if patch.NavName != nil {
		settings.NavName = strings.TrimSpace(*patch.NavName)
	}
	if patch.NavTitle != nil {
		settings.NavTitle = strings.TrimSpace(*patch.NavTitle)
	}
	if patch.NavHidden != nil {
		settings.NavHidden = *patch.NavHidden
	}
	if patch.EmailSubject != nil {
		settings.EmailSubject = strings.TrimSpace(*patch.EmailSubject)
	}
	if system {
		_, err = h.documents.UpdateSystemDocumentSettings(ctx, id, settings)
		return err
	}
	_, err = h.documents.UpdateSettings(ctx, h.toCoreAccess(access), id, settings)
	return err
}

var _ bundle.DocumentSettingsHost = (*Host)(nil)

func (h *Host) DeleteDocument(ctx context.Context, access bundle.Access, id int64) (writeErr error) {
	ctx = h.writeContext(ctx, access, "DeleteDocument")
	defer h.deniedWrite(ctx, &writeErr)
	if h.documents == nil {
		return core.ErrNotFound
	}
	if h.system(access, "DeleteDocument", id) {
		return h.documents.DeleteSystemDocument(ctx, id)
	}
	return h.documents.Delete(ctx, h.toCoreAccess(access), id)
}

func (h *Host) TranslateDocumentBranch(ctx context.Context, a bundle.Access, id int64, language string, tree bool, targetID int64, progress func(int, int, string), transform func(string, []bundle.Editable) ([]bundle.Editable, error)) (created, kept int, writeErr error) {
	ctx = h.writeContext(ctx, a, "TranslateDocumentBranch")
	defer h.deniedWrite(ctx, &writeErr)
	if h.documents == nil || h.languages == nil || a.UserID() <= 0 || transform == nil {
		return 0, 0, core.ErrForbidden
	}
	active, err := h.languages.IsActive(ctx, language)
	if err != nil {
		return 0, 0, err
	}
	if !active {
		return 0, 0, core.ErrInvalid
	}
	return h.documents.TranslateBranch(ctx, h.toCoreAccess(a), a.UserID(), id, language, tree, targetID, progress, func(src core.Document, rows []core.DocumentEditable) ([]core.DocumentEditable, error) {
		out, err := transform(src.Language, bundleEditables(rows))
		if err != nil {
			return nil, err
		}
		return editableDataJSON(out), nil
	})
}

// PublishedDocument deliberately avoids the working draft.
func (h *Host) PublishedDocument(ctx context.Context, a bundle.Access, id int64, path string) (*bundle.Document, []bundle.Editable, error) {
	if h.documents == nil || !a.Valid() || id < 0 || (id == 0) == (path == "") {
		return nil, nil, core.ErrInvalid
	}
	if path != "" {
		found, err := h.documents.GetPublishedByPath(ctx, path)
		if err != nil || found == nil {
			return nil, nil, err
		}
		id = found.ID
	}
	access := h.toCoreAccess(a)
	doc, err := h.documents.Get(ctx, access, id)
	if err != nil || doc == nil || !doc.Published || path != "" && doc.Path != path {
		return nil, nil, err
	}
	resolve, err := h.documents.DocumentSiteResolver(ctx)
	if err != nil {
		return nil, nil, err
	}
	values, err := h.documents.Editables(ctx, access, id)
	if err != nil {
		return nil, nil, err
	}
	check, err := h.documents.Get(ctx, access, id)
	if err != nil || check == nil || !check.Published || check.Path != doc.Path || !check.UpdatedAt.Equal(doc.UpdatedAt) {
		return nil, nil, err
	}
	result := toBundleDocument(*doc)
	result.SiteKey = resolve(*doc)
	return &result, bundleEditables(values), nil
}
