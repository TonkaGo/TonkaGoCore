package tonkago

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/tonkago/tonkago/bundle"
	"github.com/tonkago/tonkago/internal/core"
	"github.com/tonkago/tonkago/internal/jobs"
	"github.com/tonkago/tonkago/internal/service"
	"github.com/tonkago/tonkago/site"
)

// bundleHost adapts the internal services to the public bundle.Host:
// rights-scoped reads, validated writes, class lookup and mail sending
// (ARCHITECTURE.md §Erweiterbarkeit).
type bundleHost struct {
	objects   *service.ObjectService
	classes   *service.ClassService
	mails     *service.MailService
	documents *service.DocumentService
	scheduler *jobs.Scheduler
	jobs      *jobs.Manager
}

func (h *bundleHost) toCoreAccess(access bundle.Access) core.UserAccess {
	return core.UserAccess{
		UserID:            access.UserID,
		IsAdmin:           access.IsAdmin,
		GlobalPermissions: access.GlobalPermissions,
	}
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
			items = append(items, bundle.Object{
				ID: object.ID, Key: object.Key, Path: object.Path,
				ClassKey: classKey, Published: object.Published, Data: data,
			})
		}
		return paginateObjects(items, filter.Page, filter.PerPage), nil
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
	return &bundle.Object{
		ID: object.ID, Key: object.Key, Path: object.Path,
		ClassKey: classKey, Published: object.Published, Data: data,
	}, nil
}

func (h *bundleHost) CreateObject(ctx context.Context, access bundle.Access, newObject bundle.NewObject) (bundle.CreatedObject, error) {
	var created core.Object
	var err error
	if access.UserID == 0 {
		created, err = h.objects.CreateSystemObject(ctx, newObject.ParentID, newObject.Key, newObject.ClassKey, newObject.Data, newObject.SortIndex)
	} else {
		created, err = h.objects.CreateObject(ctx, h.toCoreAccess(access), access.UserID, newObject.ParentID, newObject.Key, newObject.ClassKey, newObject.Data, newObject.SortIndex)
	}
	if err != nil {
		return bundle.CreatedObject{}, err
	}
	if newObject.Published {
		if access.UserID == 0 {
			if _, err = h.objects.PublishSystemObject(ctx, created.ID); err != nil {
				return bundle.CreatedObject{}, err
			}
		} else if _, err = h.objects.Publish(ctx, h.toCoreAccess(access), access.UserID, created.ID, -1); err != nil {
			return bundle.CreatedObject{}, err
		}
	}
	return bundle.CreatedObject{ID: created.ID, Key: created.Key, Path: created.Path}, nil
}

func (h *bundleHost) UpdateObject(ctx context.Context, access bundle.Access, id int64, data map[string]any) error {
	if access.UserID == 0 {
		_, err := h.objects.UpdateSystemObject(ctx, id, data)
		return err
	}
	_, err := h.objects.Save(ctx, h.toCoreAccess(access), access.UserID, id, data, -1, nil)
	return err
}

func (h *bundleHost) PublishObject(ctx context.Context, access bundle.Access, id int64) error {
	if access.UserID == 0 {
		_, err := h.objects.PublishSystemObject(ctx, id)
		return err
	}
	_, err := h.objects.Publish(ctx, h.toCoreAccess(access), access.UserID, id, -1)
	return err
}

func (h *bundleHost) UnpublishObject(ctx context.Context, access bundle.Access, id int64) error {
	if access.UserID == 0 {
		_, err := h.objects.UnpublishSystemObject(ctx, id)
		return err
	}
	_, err := h.objects.Unpublish(ctx, h.toCoreAccess(access), access.UserID, id, -1)
	return err
}

func (h *bundleHost) DeleteObject(ctx context.Context, access bundle.Access, id int64) error {
	if access.UserID == 0 {
		return h.objects.DeleteSystemObject(ctx, id)
	}
	return h.objects.Delete(ctx, h.toCoreAccess(access), id)
}

func (h *bundleHost) EnsureFolder(ctx context.Context, access bundle.Access, path string) (int64, error) {
	if access.UserID != 0 {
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
	entry, err := h.mails.SendSystemDocument(ctx, message.DocumentID, message.Recipients, message.Bcc, message.Data)
	if err != nil {
		return site.EmailReceipt{}, err
	}
	return site.EmailReceipt{LogID: entry.ID}, nil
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
	return &bundle.Document{
		ID: document.ID, Key: document.Key, Path: document.Path, Type: document.Type,
		Template: document.Template, Language: document.Language, Published: document.Published,
		SeoTitle: document.SeoTitle, NavName: document.NavName,
	}, nil
}

func (h *bundleHost) CreateDocument(ctx context.Context, access bundle.Access, newDocument bundle.NewDocument) (bundle.CreatedDocument, error) {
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
	if access.UserID == 0 {
		created, err = h.documents.CreateSystemDocument(ctx, coreDoc)
	} else {
		created, err = h.documents.Create(ctx, h.toCoreAccess(access), access.UserID, coreDoc)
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

func (h *bundleHost) SaveDocumentEditables(ctx context.Context, access bundle.Access, id int64, editables []bundle.Editable) error {
	if h.documents == nil {
		return core.ErrNotFound
	}
	coreEditables := editableDataJSON(editables)
	if access.UserID == 0 {
		_, err := h.documents.SaveSystemEditables(ctx, id, coreEditables)
		return err
	}
	_, err := h.documents.SaveEditables(ctx, h.toCoreAccess(access), access.UserID, id, coreEditables)
	return err
}

func (h *bundleHost) PublishDocument(ctx context.Context, access bundle.Access, id int64, editables []bundle.Editable) error {
	if h.documents == nil {
		return core.ErrNotFound
	}
	coreEditables := editableDataJSON(editables)
	if access.UserID == 0 {
		_, err := h.documents.PublishSystemDocument(ctx, id, coreEditables)
		return err
	}
	_, err := h.documents.Publish(ctx, h.toCoreAccess(access), access.UserID, id, coreEditables)
	return err
}

func (h *bundleHost) UnpublishDocument(ctx context.Context, access bundle.Access, id int64) error {
	if h.documents == nil {
		return core.ErrNotFound
	}
	if access.UserID == 0 {
		_, err := h.documents.UnpublishSystemDocument(ctx, id)
		return err
	}
	_, err := h.documents.Unpublish(ctx, h.toCoreAccess(access), access.UserID, id)
	return err
}

func (h *bundleHost) UpdateDocumentSettings(ctx context.Context, access bundle.Access, id int64, seoTitle, navName string) error {
	if h.documents == nil {
		return core.ErrNotFound
	}
	settings := core.Document{SeoTitle: seoTitle, NavName: navName}
	if access.UserID == 0 {
		_, err := h.documents.UpdateSystemDocumentSettings(ctx, id, settings)
		return err
	}
	_, err := h.documents.UpdateSettings(ctx, h.toCoreAccess(access), id, settings)
	return err
}

func (h *bundleHost) DeleteDocument(ctx context.Context, access bundle.Access, id int64) error {
	if h.documents == nil {
		return core.ErrNotFound
	}
	if access.UserID == 0 {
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
