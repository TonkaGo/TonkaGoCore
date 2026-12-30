package service

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"regexp"
	"strings"

	"github.com/TonkaGo/TonkaGoCore/internal/core"
	"github.com/TonkaGo/TonkaGoCore/site"
)

var pageObjectField = regexp.MustCompile(`^[a-z][a-z0-9_]*$`)
var pageObjectOrder = regexp.MustCompile(`^[a-z][a-z0-9_]*( (asc|desc))?$`)

type pageObjectReader struct {
	objects  *ObjectService
	language string
}

// NewPageObjectReader exposes the published-only template object
// queries; language resolves localized object values (the document's
// language).
func NewPageObjectReader(objects *ObjectService, language string) site.ObjectReader {
	if objects == nil {
		return nil
	}
	return pageObjectReader{objects: objects, language: language}
}

// JSONObjectData turns the Go values of a controller or bundle (int, float64
// from a decoded object, []string, structs) into the decoded JSON form the
// field types check.
func JSONObjectData(data map[string]any) (map[string]any, error) {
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

type pageObjectCreator struct {
	pageObjectReader
}

// NewPageObjectCreator exposes system-attributed creation to a protected form.
func NewPageObjectCreator(objects *ObjectService, language string) site.FormObjects {
	if objects == nil {
		return nil
	}
	return pageObjectCreator{pageObjectReader{objects: objects, language: language}}
}

func (c pageObjectCreator) Create(ctx context.Context, input site.NewObject) (site.CreatedObject, error) {
	data, err := JSONObjectData(input.Data)
	if err != nil {
		return site.CreatedObject{}, err
	}
	object, err := c.objects.CreateSystemObject(ctx, input.ParentID, input.Key, input.ClassKey, data, input.SortIndex)
	if err != nil {
		return site.CreatedObject{}, fmt.Errorf("create form object: %w", err)
	}
	if input.Published {
		if _, err := c.objects.PublishSystemObject(ctx, object.ID); err != nil {
			return site.CreatedObject{}, fmt.Errorf("publish form object: %w", err)
		}
	}
	return site.CreatedObject{ID: object.ID, Key: object.Key, Path: object.Path}, nil
}

// EnsureFolder resolves the path to a folder, creating missing levels
// (editor-style createFolderByPath).
func (c pageObjectCreator) EnsureFolder(ctx context.Context, path string) (int64, error) {
	folder, err := c.objects.EnsureSystemFolderByPath(ctx, path)
	if err != nil {
		return 0, fmt.Errorf("ensure folder %q: %w", path, err)
	}
	return folder.ID, nil
}

// UniqueKey sanitizes a base key and appends -2, -3 ... until it is
// free among the parent's children (editor-style getValidKey).
func (c pageObjectCreator) UniqueKey(ctx context.Context, parentID *int64, base string) (string, error) {
	key, err := c.objects.UniqueSystemKey(ctx, parentID, base)
	if err != nil {
		return "", fmt.Errorf("unique key: %w", err)
	}
	return key, nil
}

// Publish makes an object live with the system identity.
func (c pageObjectCreator) Publish(ctx context.Context, id int64) error {
	if _, err := c.objects.PublishSystemObject(ctx, id); err != nil {
		return fmt.Errorf("publish form object %d: %w", id, err)
	}
	return nil
}

// Unpublish takes an object offline with the system identity.
func (c pageObjectCreator) Unpublish(ctx context.Context, id int64) error {
	if _, err := c.objects.UnpublishSystemObject(ctx, id); err != nil {
		return fmt.Errorf("unpublish form object %d: %w", id, err)
	}
	return nil
}

// Update writes validated data as a new version with the system
// identity; a published object keeps its live content until the next
// publish.
func (c pageObjectCreator) Update(ctx context.Context, id int64, data map[string]any) error {
	data, err := JSONObjectData(data)
	if err != nil {
		return err
	}
	if _, err := c.objects.UpdateSystemObject(ctx, id, data); err != nil {
		return fmt.Errorf("update form object %d: %w", id, err)
	}
	return nil
}

// WorkingData returns the stored working data of an object as the base of
// an update. Password fields keep their hash, which a save stores unchanged
// (a save without the field would remove the password).
func (c pageObjectCreator) WorkingData(ctx context.Context, id int64) (map[string]any, error) {
	object, err := LoadFlowObject(ctx, c.objects, id)
	if err != nil {
		return nil, fmt.Errorf("load form object %d: %w", id, err)
	}
	if object == nil {
		return nil, core.ErrNotFound
	}
	return object.Data, nil
}

// Delete moves an object to the recycle bin with the system identity
// (never a hard delete from a public form).
func (c pageObjectCreator) Delete(ctx context.Context, id int64) error {
	if err := c.objects.DeleteSystemObject(ctx, id); err != nil {
		return fmt.Errorf("delete form object %d: %w", id, err)
	}
	return nil
}

func (r pageObjectReader) List(ctx context.Context, filter site.ObjectFilter) (site.ObjectPage, error) {
	if strings.TrimSpace(filter.ClassKey) == "" {
		return site.ObjectPage{}, fmt.Errorf("object list requires a class key")
	}
	if filter.Order != "" && !pageObjectOrder.MatchString(filter.Order) {
		return site.ObjectPage{}, fmt.Errorf("invalid object list order %q", filter.Order)
	}
	conditions := make([]core.ListCondition, 0, len(filter.Fields))
	for _, field := range filter.Fields {
		if !pageObjectField.MatchString(field.Field) {
			return site.ObjectPage{}, fmt.Errorf("invalid object list field %q", field.Field)
		}
		conditions = append(conditions, core.ListCondition{Field: field.Field, Like: field.Like, Value: field.Value})
	}
	page, err := r.objects.ListForTemplate(ctx, core.ObjectListFilter{
		ClassKey: filter.ClassKey, ID: filter.ID, ParentID: filter.ParentID, Path: filter.Path,
		Fields: conditions, Order: filter.Order, Page: filter.Page, PerPage: filter.PerPage,
	})
	if err != nil {
		return site.ObjectPage{}, fmt.Errorf("list published objects: %w", err)
	}
	result := site.ObjectPage{Items: make([]site.Object, 0, len(page.Items)), Page: page.Page, PerPage: page.PerPage, Total: page.Total, Pages: page.Pages}
	if len(page.Items) == 0 {
		return result, nil
	}
	locale, err := r.objects.templateLocale(ctx, filter.ClassKey, r.language)
	if err != nil {
		return site.ObjectPage{}, err
	}
	for _, summary := range page.Items {
		object, err := locale.pageObject(summary)
		if err != nil {
			return site.ObjectPage{}, err
		}
		result.Items = append(result.Items, object)
	}
	return result, nil
}

func (r pageObjectReader) ByID(ctx context.Context, id int64) (*site.Object, error) {
	if id <= 0 {
		return nil, fmt.Errorf("object id must be positive")
	}
	return r.get(ctx, &id, "")
}

func (r pageObjectReader) ByPath(ctx context.Context, path string) (*site.Object, error) {
	if !strings.HasPrefix(path, "/") {
		return nil, fmt.Errorf("object path must be absolute")
	}
	return r.get(ctx, nil, path)
}

func (r pageObjectReader) get(ctx context.Context, id *int64, path string) (*site.Object, error) {
	summary, err := r.objects.ObjectForTemplate(ctx, id, path)
	if err != nil {
		return nil, fmt.Errorf("get published object: %w", err)
	}
	if summary == nil {
		return nil, nil
	}
	locale, err := r.objects.templateLocale(ctx, summary.ClassKey, r.language)
	if err != nil {
		return nil, err
	}
	object, err := locale.pageObject(*summary)
	if err != nil {
		return nil, err
	}
	return &object, nil
}

func (l templateLocale) pageObject(summary core.ObjectSummary) (site.Object, error) {
	var data map[string]any
	if err := json.Unmarshal(summary.Data, &data); err != nil {
		return site.Object{}, fmt.Errorf("decode object %d data: %w", summary.ID, err)
	}
	if data == nil {
		return site.Object{}, fmt.Errorf("decode object %d data: expected an object", summary.ID)
	}
	l.apply(data)
	return site.Object{ID: summary.ID, Key: summary.Key, Path: summary.Path, ClassKey: summary.ClassKey, InheritParent: summary.InheritParent, Data: data}, nil
}

type pageAssetCreator struct {
	assets *AssetService
}

// NewPageAssetCreator stores form uploads as assets (system identity,
// same content checks as studio uploads).
func NewPageAssetCreator(assets *AssetService) site.FormAssets {
	if assets == nil {
		return nil
	}
	return pageAssetCreator{assets: assets}
}

func (c pageAssetCreator) Upload(ctx context.Context, upload site.AssetUpload) (site.CreatedAsset, error) {
	asset, err := c.assets.UploadSystem(ctx, upload.Folder, upload.Filename, bytes.NewReader(upload.Data))
	if err != nil {
		return site.CreatedAsset{}, fmt.Errorf("store form upload: %w", err)
	}
	return site.CreatedAsset{ID: asset.ID, Path: asset.Path, MimeType: asset.MimeType}, nil
}

// LoadFlowObject reads the object of a running form flow: its working
// data (unpublished drafts included, not localized). The caller has
// verified the visitor's signed flow cookie; nil when the object is
// gone (deleted) or not a data object.
func LoadFlowObject(ctx context.Context, objects *ObjectService, id int64) (*site.FlowObject, error) {
	if objects == nil || id < 1 {
		return nil, nil
	}
	object, err := objects.objects.Get(ctx, id)
	if err != nil || object == nil || object.Type != core.ObjectTypeObject {
		return nil, err
	}
	// A published object keeps its live content in Data; the draft is the
	// newest version.
	raw, err := objects.workingState(ctx, object)
	if err != nil {
		return nil, err
	}
	data := map[string]any{}
	if len(raw) > 0 {
		decoder := json.NewDecoder(bytes.NewReader(raw))
		decoder.UseNumber()
		if err := decoder.Decode(&data); err != nil {
			return nil, fmt.Errorf("decode flow object %d: %w", id, err)
		}
	}
	return &site.FlowObject{ID: object.ID, Path: object.Path, Data: data}, nil
}
