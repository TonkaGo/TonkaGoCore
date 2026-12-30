package service

import (
	"context"
	"fmt"
	"maps"

	"github.com/TonkaGo/TonkaGoCore/internal/core"
	"github.com/TonkaGo/TonkaGoCore/site"
)

type pageObjectWriter struct {
	pageObjectReader
}

// NewPageObjects lets a controller manage objects with the system identity.
func NewPageObjects(objects *ObjectService, language string) site.Objects {
	if objects == nil {
		return nil
	}
	return pageObjectWriter{pageObjectReader{objects: objects, language: language}}
}

func (w pageObjectWriter) Create(ctx context.Context, classKey, path string, data map[string]any, options ...site.CreateOption) (site.CreatedObject, error) {
	parentPath, key, collected, err := splitCreatePath(path, options)
	if err != nil {
		return site.CreatedObject{}, err
	}
	decoded, err := JSONObjectData(data)
	if err != nil {
		return site.CreatedObject{}, err
	}
	parentID, err := w.parent(ctx, parentPath)
	if err != nil {
		return site.CreatedObject{}, fmt.Errorf("create object %s: %w", path, err)
	}
	created, err := pageCreate[core.Object, site.CreatedObject]{
		find: func(key string) (*core.Object, error) {
			return w.objects.objects.GetByPath(ctx, joinDocumentPath(parentPath, key))
		},
		unique: func() (string, error) { return w.objects.UniqueSystemKey(ctx, parentID, key) },
		create: func(key string) (site.CreatedObject, error) {
			object, err := w.objects.CreateSystemObject(ctx, parentID, key, classKey, maps.Clone(decoded), 0)
			return site.CreatedObject{ID: object.ID, Key: object.Key, Path: object.Path}, err
		},
		update: func(existing *core.Object) (site.CreatedObject, error) {
			class, err := w.objects.mustClass(ctx, classKey)
			if err != nil {
				return site.CreatedObject{}, err
			}
			if existing.Type != core.ObjectTypeObject || existing.ClassID == nil || *existing.ClassID != class.ID {
				return site.CreatedObject{}, fmt.Errorf("the existing entry is not of the class %s", classKey)
			}
			return site.CreatedObject{ID: existing.ID, Key: existing.Key, Path: existing.Path, Updated: true}, w.Update(ctx, existing.ID, data)
		},
	}.run(parentPath, key, collected)
	if err != nil {
		return site.CreatedObject{}, fmt.Errorf("create object: %w", err)
	}
	if collected.Published {
		if err := w.Publish(ctx, created.ID); err != nil {
			return site.CreatedObject{}, err
		}
	}
	return created, nil
}

// parent returns the entry at the path; missing levels become folders. An
// object can hold others as well, for example the variants of a product.
func (w pageObjectWriter) parent(ctx context.Context, path string) (*int64, error) {
	if path == "/" {
		return nil, nil
	}
	existing, err := w.objects.objects.GetByPath(ctx, path)
	if err != nil {
		return nil, err
	}
	if existing != nil {
		return &existing.ID, nil
	}
	id, err := w.EnsureFolder(ctx, path)
	return &id, err
}

func (w pageObjectWriter) EnsureFolder(ctx context.Context, path string) (int64, error) {
	folder, err := w.objects.EnsureSystemFolderByPath(ctx, path)
	if err != nil {
		return 0, fmt.Errorf("ensure folder %q: %w", path, err)
	}
	return folder.ID, nil
}

// Update merges into the working data: drafts, the other languages of the
// fields and the hash of a password stay.
func (w pageObjectWriter) Update(ctx context.Context, id int64, data map[string]any) error {
	object, err := LoadFlowObject(ctx, w.objects, id)
	if err != nil {
		return fmt.Errorf("update object %d: %w", id, err)
	}
	if object == nil {
		return fmt.Errorf("update object %d: %w", id, core.ErrNotFound)
	}
	maps.Copy(object.Data, data)
	return w.Replace(ctx, id, object.Data)
}

func (w pageObjectWriter) Replace(ctx context.Context, id int64, data map[string]any) error {
	data, err := JSONObjectData(data)
	if err != nil {
		return err
	}
	if _, err := w.objects.UpdateSystemObject(ctx, id, data); err != nil {
		return fmt.Errorf("update object %d: %w", id, err)
	}
	return nil
}

func (w pageObjectWriter) Delete(ctx context.Context, id int64) error {
	if err := w.objects.DeleteSystemObject(ctx, id); err != nil {
		return fmt.Errorf("delete object %d: %w", id, err)
	}
	return nil
}

func (w pageObjectWriter) Publish(ctx context.Context, id int64) error {
	if _, err := w.objects.PublishSystemObject(ctx, id); err != nil {
		return fmt.Errorf("publish object %d: %w", id, err)
	}
	return nil
}

func (w pageObjectWriter) Unpublish(ctx context.Context, id int64) error {
	if _, err := w.objects.UnpublishSystemObject(ctx, id); err != nil {
		return fmt.Errorf("unpublish object %d: %w", id, err)
	}
	return nil
}
