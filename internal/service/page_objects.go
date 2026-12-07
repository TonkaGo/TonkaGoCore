package service

import (
	"context"
	"encoding/json"
	"fmt"
	"regexp"
	"strings"

	"github.com/tonkago/tonkago/internal/core"
	"github.com/tonkago/tonkago/site"
)

var pageObjectField = regexp.MustCompile(`^[a-z][a-z0-9_]*$`)
var pageObjectOrder = regexp.MustCompile(`^[a-z][a-z0-9_]*( (asc|desc))?$`)

type pageObjectReader struct {
	objects *ObjectService
}

// NewPageObjectReader exposes the published-only template object queries.
func NewPageObjectReader(objects *ObjectService) site.ObjectReader {
	if objects == nil {
		return nil
	}
	return pageObjectReader{objects: objects}
}

type pageObjectCreator struct {
	pageObjectReader
}

// NewPageObjectCreator exposes system-attributed creation to a protected form.
func NewPageObjectCreator(objects *ObjectService) site.FormObjects {
	if objects == nil {
		return nil
	}
	return pageObjectCreator{pageObjectReader{objects: objects}}
}

func (c pageObjectCreator) Create(ctx context.Context, input site.NewObject) (site.CreatedObject, error) {
	object, err := c.objects.CreateSystemObject(ctx, input.ParentID, input.Key, input.ClassKey, input.Data, input.SortIndex)
	if err != nil {
		return site.CreatedObject{}, fmt.Errorf("create form object: %w", err)
	}
	return site.CreatedObject{ID: object.ID, Key: object.Key, Path: object.Path}, nil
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
	for _, summary := range page.Items {
		object, err := pageObject(summary)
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
	object, err := pageObject(*summary)
	if err != nil {
		return nil, err
	}
	return &object, nil
}

func pageObject(summary core.ObjectSummary) (site.Object, error) {
	var data map[string]any
	if err := json.Unmarshal(summary.Data, &data); err != nil {
		return site.Object{}, fmt.Errorf("decode object %d data: %w", summary.ID, err)
	}
	if data == nil {
		return site.Object{}, fmt.Errorf("decode object %d data: expected an object", summary.ID)
	}
	return site.Object{ID: summary.ID, Key: summary.Key, Path: summary.Path, ClassKey: summary.ClassKey, Data: data}, nil
}
