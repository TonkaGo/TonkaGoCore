package tonkago

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/tonkago/tonkago/bundle"
	"github.com/tonkago/tonkago/internal/bundleaccess"
	"github.com/tonkago/tonkago/internal/core"
	"github.com/tonkago/tonkago/internal/eventbus"
	"github.com/tonkago/tonkago/internal/jobs"
	"github.com/tonkago/tonkago/internal/service"
	"github.com/tonkago/tonkago/internal/store"
	"github.com/tonkago/tonkago/site"
)

// bundleHost adapts the internal services to the public bundle.Host:
// rights-scoped reads, validated writes, class lookup and mail sending
// (ARCHITECTURE.md §Erweiterbarkeit). Each bundle gets its own copy
// (forBundle) so system writes are logged with the bundle key.
type bundleHost struct {
	// bus is the event bus (bundle.EventHost); nil disables EmitEvent.
	bus       *eventbus.Bus
	key       string
	objects   *service.ObjectService
	classes   *service.ClassService
	mails     *service.MailService
	documents *service.DocumentService
	assets    *service.AssetService
	languages *service.LanguageService
	auth      *service.AuthService
	pool      *pgxpool.Pool
	scheduler *jobs.Scheduler
	jobs      *jobs.Manager
	// projectFiles backs bundle.ProjectFilesHost (theme files).
	projectFiles *projectFiles
	// urls, objectQuery and allowClient back the optional host
	// extensions in bundlehost_mail.go.
	urls        *service.URLService
	objectQuery *store.ObjectQuery
	allowClient func(*http.Request) (time.Duration, error)
	// users and roles back bundle.DirectoryHost.
	users *store.Users
	roles *store.Roles
}

// forBundle returns the host copy bound to one bundle key.
func (h *bundleHost) forBundle(key string) *bundleHost {
	copied := *h
	copied.key = key
	return &copied
}

// toCoreAccess maps the opaque bundle access to the core rights (the
// zero value maps to "no rights"; workspaces and class whitelist ride
// along, so non-admin users see exactly what the studio shows them).
func (h *bundleHost) toCoreAccess(access bundle.Access) core.UserAccess {
	return bundleaccess.Core(access)
}

// system reports a system write and logs it with bundle and reason.
func (h *bundleHost) system(access bundle.Access, operation string, id int64) bool {
	if !access.IsSystem() {
		return false
	}
	slog.Info("bundle system write", "bundle", h.key, "reason", access.Reason(), "operation", operation, "id", id)
	return true
}

func (h *bundleHost) AccessFromRequest(r *http.Request) (bundle.Access, error) {
	if access, ok := bundleaccess.FromRequest(r.Context()); ok {
		return access, nil
	}
	return bundle.Access{}, bundle.ErrNoAccess
}

func (h *bundleHost) UserAccess(ctx context.Context, userID int64) (bundle.Access, error) {
	if h.auth == nil || userID <= 0 {
		return bundle.Access{}, bundle.ErrNoAccess
	}
	user, err := h.auth.FindUser(ctx, userID)
	if err != nil {
		return bundle.Access{}, err
	}
	if user == nil || !user.Active {
		return bundle.Access{}, bundle.ErrNoAccess
	}
	access, err := h.auth.Access(ctx, userID)
	if err != nil {
		return bundle.Access{}, err
	}
	return bundleaccess.FromUser(access), nil
}

func (h *bundleHost) SystemAccess(reason string) bundle.Access {
	if h.key != "" {
		reason = h.key + ": " + reason
	}
	return bundleaccess.System(reason)
}

func (h *bundleHost) DB() bundle.DB {
	if h.pool == nil {
		return nil
	}
	return h.pool
}

func (h *bundleHost) Can(ctx context.Context, access bundle.Access, kind, path, right string) (bool, error) {
	elementType, err := core.ParseElementType(kind)
	if err != nil {
		return false, err
	}
	pathRight, err := parsePathRight(right)
	if err != nil {
		return false, err
	}
	return h.toCoreAccess(access).Allows(elementType, path, pathRight), nil
}

func parsePathRight(right string) (core.PathRight, error) {
	switch right {
	case bundle.RightList:
		return core.RightList, nil
	case bundle.RightView:
		return core.RightView, nil
	case bundle.RightCreate:
		return core.RightCreate, nil
	case bundle.RightSave:
		return core.RightSave, nil
	case bundle.RightPublish:
		return core.RightPublish, nil
	case bundle.RightRename:
		return core.RightRename, nil
	case bundle.RightDelete:
		return core.RightDelete, nil
	default:
		return 0, fmt.Errorf("unknown path right: %s", right)
	}
}

func (h *bundleHost) ListObjects(ctx context.Context, access bundle.Access, filter bundle.ObjectFilter) (bundle.ObjectPage, error) {
	coreAccess := h.toCoreAccess(access)
	if filter.ParentID != nil {
		// Scoped listing: rights-checked children of one folder; class
		// and published filters and pagination run in memory (small
		// folder scopes).
		children, err := h.objects.ListChildren(ctx, coreAccess, *filter.ParentID)
		if err != nil {
			return bundle.ObjectPage{}, err
		}
		items := make([]bundle.Object, 0, len(children))
		for _, object := range children {
			if object.Type != core.ObjectTypeObject {
				continue
			}
			classKey, err := h.classKeyOf(ctx, object)
			if err != nil {
				return bundle.ObjectPage{}, err
			}
			if filter.ClassKey != "" && classKey != filter.ClassKey {
				continue
			}
			if filter.Published != nil && object.Published != *filter.Published {
				continue
			}
			if filter.Query != "" && !containsInsensitive(object.Key, filter.Query) {
				continue
			}
			data, err := decodeObjectData(object.Data)
			if err != nil {
				return bundle.ObjectPage{}, err
			}
			if err := h.objects.RedactPasswordFields(ctx, classKey, data); err != nil {
				return bundle.ObjectPage{}, err
			}
			items = append(items, bundle.Object{
				ID: object.ID, Key: object.Key, Path: object.Path,
				ClassKey: classKey, Published: object.Published, Data: data,
			})
		}
		return paginateObjects(items, filter.Page, filter.PerPage), nil
	}
	if !filter.CreatedSince.IsZero() {
		return h.listObjectsCreatedSince(ctx, coreAccess, filter)
	}
	// Unscoped listing: studio grid semantics (list right at the root,
	// store-side filters and pagination).
	page, err := h.objects.GridForStudio(ctx, coreAccess, core.ObjectGridFilter{
		ClassKey:  filter.ClassKey,
		Query:     filter.Query,
		Published: filter.Published,
		Page:      filter.Page,
		PerPage:   filter.PerPage,
	})
	if err != nil {
		return bundle.ObjectPage{}, err
	}
	items := make([]bundle.Object, 0, len(page.Items))
	for _, summary := range page.Items {
		data, err := decodeObjectData(summary.Data)
		if err != nil {
			return bundle.ObjectPage{}, err
		}
		items = append(items, bundle.Object{
			ID: summary.ID, Key: summary.Key, Path: summary.Path,
			ClassKey: summary.ClassKey, Published: summary.Published, Data: data,
		})
	}
	return bundle.ObjectPage{Items: items, Page: page.Page, PerPage: page.PerPage, Total: page.Total}, nil
}

// listObjectsCreatedSince walks the grid newest first and stops at the
// first object not newer than the limit.
func (h *bundleHost) listObjectsCreatedSince(ctx context.Context, coreAccess core.UserAccess, filter bundle.ObjectFilter) (bundle.ObjectPage, error) {
	items := []bundle.Object{}
	for gridPage := 1; gridPage <= 100; gridPage++ {
		page, err := h.objects.GridForStudio(ctx, coreAccess, core.ObjectGridFilter{
			ClassKey: filter.ClassKey, Query: filter.Query, Published: filter.Published,
			Order: "created_at desc", Page: gridPage, PerPage: 100,
		})
		if err != nil {
			return bundle.ObjectPage{}, err
		}
		for _, summary := range page.Items {
			if !summary.CreatedAt.After(filter.CreatedSince) {
				return paginateObjects(items, filter.Page, filter.PerPage), nil
			}
			data, err := decodeObjectData(summary.Data)
			if err != nil {
				return bundle.ObjectPage{}, err
			}
			items = append(items, bundle.Object{
				ID: summary.ID, Key: summary.Key, Path: summary.Path,
				ClassKey: summary.ClassKey, Published: summary.Published, Data: data,
			})
		}
		if len(page.Items) < 100 {
			break
		}
	}
	return paginateObjects(items, filter.Page, filter.PerPage), nil
}

func (h *bundleHost) GetObject(ctx context.Context, access bundle.Access, id int64) (*bundle.Object, error) {
	object, err := h.objects.Get(ctx, h.toCoreAccess(access), id)
	if err != nil {
		return nil, err
	}
	if object == nil || object.Type != core.ObjectTypeObject {
		if object != nil && object.Type == core.ObjectTypeFolder {
			return nil, core.ErrNotFound
		}
		return nil, nil
	}
	classKey, err := h.classKeyOf(ctx, *object)
	if err != nil {
		return nil, err
	}
	data, err := decodeObjectData(object.Data)
	if err != nil {
		return nil, err
	}
	if err := h.objects.RedactPasswordFields(ctx, classKey, data); err != nil {
		return nil, err
	}
	return &bundle.Object{
		ID: object.ID, Key: object.Key, Path: object.Path,
		ClassKey: classKey, Published: object.Published, Data: data,
	}, nil
}

func (h *bundleHost) CreateObject(ctx context.Context, access bundle.Access, newObject bundle.NewObject) (result bundle.CreatedObject, writeErr error) {
	ctx = h.writeContext(ctx, access, "CreateObject")
	defer h.deniedWrite(ctx, &writeErr)
	data, err := jsonData(newObject.Data)
	if err != nil {
		return bundle.CreatedObject{}, err
	}
	var created core.Object
	if h.system(access, "CreateObject", 0) {
		created, err = h.objects.CreateSystemObject(ctx, newObject.ParentID, newObject.Key, newObject.ClassKey, data, newObject.SortIndex)
	} else {
		created, err = h.objects.CreateObject(ctx, h.toCoreAccess(access), access.UserID(), newObject.ParentID, newObject.Key, newObject.ClassKey, data, newObject.SortIndex)
	}
	if err != nil {
		return bundle.CreatedObject{}, err
	}
	if newObject.Published {
		if h.system(access, "PublishObject", created.ID) {
			if _, err = h.objects.PublishSystemObject(ctx, created.ID); err != nil {
				return bundle.CreatedObject{}, err
			}
		} else if _, err = h.objects.Publish(ctx, h.toCoreAccess(access), access.UserID(), created.ID, -1); err != nil {
			return bundle.CreatedObject{}, err
		}
	}
	return bundle.CreatedObject{ID: created.ID, Key: created.Key, Path: created.Path}, nil
}

func (h *bundleHost) UpdateObject(ctx context.Context, access bundle.Access, id int64, data map[string]any) (writeErr error) {
	ctx = h.writeContext(ctx, access, "UpdateObject")
	defer h.deniedWrite(ctx, &writeErr)
	data, err := jsonData(data)
	if err != nil {
		return err
	}
	if h.system(access, "UpdateObject", id) {
		_, err := h.objects.UpdateSystemObject(ctx, id, data)
		return err
	}
	_, err = h.objects.Save(ctx, h.toCoreAccess(access), access.UserID(), id, data, -1, nil)
	return err
}

// jsonData turns the Go values of a bundle (int, int64, []string,
// structs) into the decoded JSON form the field types check.
func jsonData(data map[string]any) (map[string]any, error) {
	raw, err := json.Marshal(data)
	if err != nil {
		return nil, fmt.Errorf("%w: object data: %v", core.ErrInvalid, err)
	}
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.UseNumber()
	decoded := map[string]any{}
	if err := decoder.Decode(&decoded); err != nil {
		return nil, fmt.Errorf("%w: object data: %v", core.ErrInvalid, err)
	}
	return decoded, nil
}

func (h *bundleHost) PublishObject(ctx context.Context, access bundle.Access, id int64) (writeErr error) {
	ctx = h.writeContext(ctx, access, "PublishObject")
	defer h.deniedWrite(ctx, &writeErr)
	if h.system(access, "PublishObject", id) {
		_, err := h.objects.PublishSystemObject(ctx, id)
		return err
	}
	_, err := h.objects.Publish(ctx, h.toCoreAccess(access), access.UserID(), id, -1)
	return err
}

func (h *bundleHost) UnpublishObject(ctx context.Context, access bundle.Access, id int64) (writeErr error) {
	ctx = h.writeContext(ctx, access, "UnpublishObject")
	defer h.deniedWrite(ctx, &writeErr)
	if h.system(access, "UnpublishObject", id) {
		_, err := h.objects.UnpublishSystemObject(ctx, id)
		return err
	}
	_, err := h.objects.Unpublish(ctx, h.toCoreAccess(access), access.UserID(), id, -1)
	return err
}

func (h *bundleHost) DeleteObject(ctx context.Context, access bundle.Access, id int64) (writeErr error) {
	ctx = h.writeContext(ctx, access, "DeleteObject")
	defer h.deniedWrite(ctx, &writeErr)
	if h.system(access, "DeleteObject", id) {
		return h.objects.DeleteSystemObject(ctx, id)
	}
	return h.objects.Delete(ctx, h.toCoreAccess(access), id)
}

func (h *bundleHost) EnsureFolder(ctx context.Context, access bundle.Access, path string) (result int64, writeErr error) {
	ctx = h.writeContext(ctx, access, "EnsureFolder")
	defer h.deniedWrite(ctx, &writeErr)
	if !h.system(access, "ensure_folder", 0) {
		allowed, err := h.Can(ctx, access, bundle.KindObject, "/", bundle.RightCreate)
		if err != nil {
			return 0, err
		}
		if !allowed {
			return 0, core.ErrForbidden
		}
	}
	folder, err := h.objects.EnsureSystemFolderByPath(ctx, path)
	if err != nil {
		return 0, err
	}
	return folder.ID, nil
}

func (h *bundleHost) Classes(ctx context.Context) ([]bundle.ClassInfo, error) {
	list, err := h.classes.List(ctx)
	if err != nil {
		return nil, err
	}
	classes := make([]bundle.ClassInfo, 0, len(list))
	for _, class := range list {
		classes = append(classes, bundle.ClassInfo{Key: class.Key, Name: class.Name})
	}
	return classes, nil
}

func (h *bundleHost) Scheduler() *jobs.Scheduler {
	return h.scheduler
}

func (h *bundleHost) Jobs() []jobs.Job {
	if h.jobs == nil {
		return nil
	}
	return h.jobs.List()
}

func (h *bundleHost) SendMail(ctx context.Context, message site.EmailMessage) (site.EmailReceipt, error) {
	sender := service.NewPageEmailSender(h.mails)
	if sender == nil {
		return site.EmailReceipt{}, fmt.Errorf("%w: mail is unavailable", core.ErrInvalid)
	}
	return sender.Send(ctx, message)
}

func (h *bundleHost) GetDocument(ctx context.Context, access bundle.Access, id int64) (*bundle.Document, error) {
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

func (h *bundleHost) ListDocuments(ctx context.Context, access bundle.Access, filter bundle.DocumentFilter) (bundle.DocumentPage, error) {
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
func (h *bundleHost) EachDocument(ctx context.Context, access bundle.Access, filter bundle.DocumentFilter, visit func(bundle.Document) bool) error {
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

func (h *bundleHost) DocumentEditables(ctx context.Context, access bundle.Access, id int64) ([]bundle.Editable, error) {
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
func (h *bundleHost) DocumentEditablesBatch(ctx context.Context, access bundle.Access, ids []int64) (map[int64][]bundle.Editable, error) {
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
func (h *bundleHost) DraftEditables(ctx context.Context, access bundle.Access, id int64) ([]bundle.Editable, error) {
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
func (h *bundleHost) SaveDraftEditables(ctx context.Context, access bundle.Access, id int64, editables []bundle.Editable) (writeErr error) {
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

func (h *bundleHost) draftAccess(access bundle.Access) error {
	if h.documents == nil {
		return core.ErrNotFound
	}
	if !access.Valid() {
		return bundle.ErrNoAccess
	}
	if access.IsSystem() {
		return fmt.Errorf("%w: ein Editor-Entwurf gehört einem Benutzer", core.ErrForbidden)
	}
	return nil
}

var _ bundle.DocumentDraftHost = (*bundleHost)(nil)

func (h *bundleHost) AssetAvailability(ctx context.Context, access bundle.Access, ids []int64) (map[int64]bool, error) {
	if h.assets == nil {
		return nil, core.ErrNotFound
	}
	if len(ids) > bundle.AssetCheckBatchSize {
		return nil, core.ErrInvalid
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	return h.assets.AssetAvailability(ctx, h.toCoreAccess(access), ids)
}

func (h *bundleHost) GetAsset(ctx context.Context, access bundle.Access, id int64) (*bundle.Asset, error) {
	if h.assets == nil {
		return nil, core.ErrNotFound
	}
	asset, err := h.assets.Get(ctx, h.toCoreAccess(access), id)
	if err != nil || asset == nil {
		return nil, err
	}
	out := &bundle.Asset{ID: asset.ID, Path: asset.Path, Filename: asset.Filename, Type: asset.Type, MimeType: asset.MimeType}
	if asset.Width != nil {
		out.Width = int(*asset.Width)
	}
	if asset.Height != nil {
		out.Height = int(*asset.Height)
	}
	return out, nil
}

func (h *bundleHost) Languages(ctx context.Context) ([]bundle.Language, error) {
	if h.languages == nil {
		return nil, core.ErrNotFound
	}
	list, err := h.languages.List(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]bundle.Language, 0, len(list))
	for _, language := range list {
		entry := bundle.Language{Code: language.Code, Name: language.Name, IsDefault: language.IsDefault, Active: language.Active, Fallbacks: language.Fallbacks}
		if language.IsDefault {
			out = append([]bundle.Language{entry}, out...)
			continue
		}
		out = append(out, entry)
	}
	return out, nil
}

func (h *bundleHost) CreateDocument(ctx context.Context, access bundle.Access, newDocument bundle.NewDocument) (result bundle.CreatedDocument, writeErr error) {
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

func (h *bundleHost) SaveDocumentEditables(ctx context.Context, access bundle.Access, id int64, editables []bundle.Editable) (writeErr error) {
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

func (h *bundleHost) PublishDocument(ctx context.Context, access bundle.Access, id int64, editables []bundle.Editable) (writeErr error) {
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

func (h *bundleHost) UnpublishDocument(ctx context.Context, access bundle.Access, id int64) (writeErr error) {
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
func (h *bundleHost) UpdateDocumentSettings(ctx context.Context, access bundle.Access, id int64, seoTitle, navName string) error {
	return h.PatchDocumentSettings(ctx, access, id, bundle.DocumentSettingsPatch{SeoTitle: &seoTitle, NavName: &navName})
}

// maxSettingText bounds one patched settings text.
const maxSettingText = 1000

// PatchDocumentSettings implements bundle.DocumentSettingsHost: only the
// fields set in the patch change, on top of the stored document.
func (h *bundleHost) PatchDocumentSettings(ctx context.Context, access bundle.Access, id int64, patch bundle.DocumentSettingsPatch) (writeErr error) {
	ctx = h.writeContext(ctx, access, "PatchDocumentSettings")
	defer h.deniedWrite(ctx, &writeErr)
	if h.documents == nil {
		return core.ErrNotFound
	}
	if !access.Valid() {
		return bundle.ErrNoAccess
	}
	for _, value := range []*string{patch.SeoTitle, patch.SeoDescription, patch.NavName, patch.NavTitle} {
		if value != nil && len([]rune(*value)) > maxSettingText {
			return fmt.Errorf("%w: Text zu lang (max. %d Zeichen)", core.ErrInvalid, maxSettingText)
		}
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
	if system {
		_, err = h.documents.UpdateSystemDocumentSettings(ctx, id, settings)
		return err
	}
	_, err = h.documents.UpdateSettings(ctx, h.toCoreAccess(access), id, settings)
	return err
}

var _ bundle.DocumentSettingsHost = (*bundleHost)(nil)

func (h *bundleHost) DeleteDocument(ctx context.Context, access bundle.Access, id int64) (writeErr error) {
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

func (h *bundleHost) classKeyOf(ctx context.Context, object core.Object) (string, error) {
	if object.ClassID == nil {
		return "", nil
	}
	class, err := h.classes.Get(ctx, *object.ClassID)
	if err != nil {
		return "", err
	}
	if class == nil {
		return "", nil
	}
	return class.Key, nil
}

func containsInsensitive(value, query string) bool {
	return strings.Contains(strings.ToLower(value), strings.ToLower(query))
}

// decodeObjectData parses the stored object data into the public map
// shape (empty data yields an empty map).
func decodeObjectData(raw json.RawMessage) (map[string]any, error) {
	if len(raw) == 0 {
		return map[string]any{}, nil
	}
	var data map[string]any
	if err := json.Unmarshal(raw, &data); err != nil {
		return nil, fmt.Errorf("object data: %w", err)
	}
	if data == nil {
		data = map[string]any{}
	}
	return data, nil
}

func paginateObjects(items []bundle.Object, page, perPage int) bundle.ObjectPage {
	if perPage <= 0 {
		perPage = 50
	}
	if page <= 0 {
		page = 1
	}
	total := int64(len(items))
	start := (page - 1) * perPage
	if start > len(items) {
		start = len(items)
	}
	end := start + perPage
	if end > len(items) {
		end = len(items)
	}
	return bundle.ObjectPage{Items: items[start:end], Page: page, PerPage: perPage, Total: total}
}
