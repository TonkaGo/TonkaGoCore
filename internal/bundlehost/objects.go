package bundlehost

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"

	"strings"

	"github.com/TonkaGo/TonkaGoCore/bundle"

	"github.com/TonkaGo/TonkaGoCore/internal/core"
)

func (h *Host) ListObjects(ctx context.Context, access bundle.Access, filter bundle.ObjectFilter) (bundle.ObjectPage, error) {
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
func (h *Host) listObjectsCreatedSince(ctx context.Context, coreAccess core.UserAccess, filter bundle.ObjectFilter) (bundle.ObjectPage, error) {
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

func (h *Host) GetObject(ctx context.Context, access bundle.Access, id int64) (*bundle.Object, error) {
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

func (h *Host) CreateObject(ctx context.Context, access bundle.Access, newObject bundle.NewObject) (result bundle.CreatedObject, writeErr error) {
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

func (h *Host) UpdateObject(ctx context.Context, access bundle.Access, id int64, data map[string]any) (writeErr error) {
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

func (h *Host) PublishObject(ctx context.Context, access bundle.Access, id int64) (writeErr error) {
	ctx = h.writeContext(ctx, access, "PublishObject")
	defer h.deniedWrite(ctx, &writeErr)
	if h.system(access, "PublishObject", id) {
		_, err := h.objects.PublishSystemObject(ctx, id)
		return err
	}
	_, err := h.objects.Publish(ctx, h.toCoreAccess(access), access.UserID(), id, -1)
	return err
}

func (h *Host) UnpublishObject(ctx context.Context, access bundle.Access, id int64) (writeErr error) {
	ctx = h.writeContext(ctx, access, "UnpublishObject")
	defer h.deniedWrite(ctx, &writeErr)
	if h.system(access, "UnpublishObject", id) {
		_, err := h.objects.UnpublishSystemObject(ctx, id)
		return err
	}
	_, err := h.objects.Unpublish(ctx, h.toCoreAccess(access), access.UserID(), id, -1)
	return err
}

func (h *Host) DeleteObject(ctx context.Context, access bundle.Access, id int64) (writeErr error) {
	ctx = h.writeContext(ctx, access, "DeleteObject")
	defer h.deniedWrite(ctx, &writeErr)
	if h.system(access, "DeleteObject", id) {
		return h.objects.DeleteSystemObject(ctx, id)
	}
	return h.objects.Delete(ctx, h.toCoreAccess(access), id)
}

func (h *Host) EnsureFolder(ctx context.Context, access bundle.Access, path string) (result int64, writeErr error) {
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

func (h *Host) Classes(ctx context.Context) ([]bundle.ClassInfo, error) {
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

func (h *Host) classKeyOf(ctx context.Context, object core.Object) (string, error) {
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
