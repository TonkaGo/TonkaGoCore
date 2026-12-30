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
