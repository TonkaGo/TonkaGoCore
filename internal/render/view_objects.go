// DocumentView is the template-facing API of a document render
// (ARCHITECTURE.md §6.2): page templates place editables and areas
// freely, editor-style — {{ .Doc.Editable.Input "headline" }}, {{ .Doc.Editable.Area
// "content" }} — with options (placeholder, class, thumbnail, store).
// In editmode (studio preview) every placement renders a marker the
// studio can attach inputs and drop targets to; the public render is
// one pass of plain HTML.
package render

import (
	"context"
	"encoding/json"
	"fmt"
	"sort"
	"strings"

	"github.com/TonkaGo/TonkaGoCore/internal/core"
	"github.com/TonkaGo/TonkaGoCore/site/pager"
)

// ObjectLister is the read API the template object placements use
// (implemented by the object service).
type ObjectLister interface {
	ListForTemplate(ctx context.Context, filter core.ObjectListFilter) (core.ObjectListPage, error)
	ObjectForTemplate(ctx context.Context, id *int64, path string) (*core.ObjectSummary, error)
}

// SourcedSelectResolver replaces class-sourced select values
// (stored object IDs) with their resolved object summaries
// before the entry is built (one level deep).
type SourcedSelectResolver func(ctx context.Context, summary core.ObjectSummary, data map[string]any) map[string]any

// SetSourcedSelectResolver wires the sourced-select resolution
// (optional; without it stored IDs pass through unchanged).
func (v *DocumentView) SetSourcedSelectResolver(resolver SourcedSelectResolver) {
	v.sourcedSelects = resolver
}

// ObjectEntry is one object as the template sees it: identity plus the
// field data as a map ({{ .Data.title }}).
type ObjectEntry struct {
	ID        int64
	Key       string
	Path      string
	ClassKey  string
	Published bool
	Data      map[string]any
	// language carries the render language support for Localized.
	language *LanguageSupport
}

// ObjectList is one page of objects with pagination metadata.
type ObjectList struct {
	Items   []ObjectEntry
	Page    int
	PerPage int
	Total   int64
	Pages   int
	// Pager builds the page links ({{ .Pager.Render }}, or loop
	// .Pager.Links for your own markup); see site/pager.
	Pager *pager.Pager
}

// entryOf maps a summary into the template shape.
func entryOf(ctx context.Context, summary core.ObjectSummary, support *LanguageSupport, resolver SourcedSelectResolver, depth int) ObjectEntry {
	data := map[string]any{}
	_ = json.Unmarshal(summary.Data, &data)
	if resolver != nil && depth == 0 {
		data = resolver(ctx, summary, data)
		for name, value := range data {
			if nested, ok := value.(*core.ObjectSummary); ok && nested != nil {
				entry := entryOf(ctx, *nested, support, resolver, depth+1)
				data[name] = &entry
			}
		}
	}
	return ObjectEntry{
		ID:        summary.ID,
		Key:       summary.Key,
		Path:      summary.Path,
		ClassKey:  summary.ClassKey,
		Published: summary.Published,
		Data:      data,
		language:  support,
	}
}

// Localized resolves one object field for the render language with the
// configured fallback chain (display-only: stored values stay
// untouched). Non-localized values pass through. Empty values resolve
// through the chain; a value in an unlisted language is the last resort.
func (o ObjectEntry) Localized(name string) any {
	raw, ok := o.Data[name]
	if !ok {
		return ""
	}
	values, isMap := raw.(map[string]any)
	if !isMap {
		return raw
	}
	if o.language == nil {
		return firstNonEmptyLocalized(values)
	}
	for _, code := range o.language.Chain(o.language.Language) {
		if value, ok := values[code]; ok && !isEmptyLocalized(value) {
			return value
		}
	}
	return firstNonEmptyLocalized(values)
}

func isEmptyLocalized(value any) bool {
	text, isString := value.(string)
	return value == nil || (isString && strings.TrimSpace(text) == "")
}

func firstNonEmptyLocalized(values map[string]any) any {
	names := make([]string, 0, len(values))
	for name := range values {
		names = append(names, name)
	}
	sort.Strings(names)
	for _, name := range names {
		if value := values[name]; !isEmptyLocalized(value) {
			return value
		}
	}
	return ""
}

func (v *DocumentView) numberOf(key string, options []Options) int64 {
	value := v.option(options, key)
	switch typed := value.(type) {
	case int:
		return int64(typed)
	case int64:
		return typed
	case float64:
		return int64(typed)
	case string:
		var parsed int64
		_, _ = fmt.Sscanf(typed, "%d", &parsed)
		return parsed
	default:
		return 0
	}
}

// Objects lists published objects of one class for the template
// (editor-style listing): conditions on class fields with
// {{ .Objects "artikel" (dict "title" "Hans" "title__like" "han"
// "page" 2 "per_page" 5 "order" "title asc") }} — plain keys compare
// equal, a "__like" suffix compares case-insensitively; "id",
// "parent_id" and "path" filter identity columns; "order" is
// "<field> asc|desc". Returns an empty list on errors so a broken
// placement never takes the page down.
func (v *DocumentView) objectList(classKey string, options ...Options) *ObjectList {
	if v.objects == nil {
		return &ObjectList{Items: []ObjectEntry{}, Pager: pager.New(0, 10, 1, "", nil)}
	}
	filter := core.ObjectListFilter{ClassKey: classKey}
	fieldOptions := []Options{}
	for _, set := range options {
		for key, value := range set {
			switch key {
			case "id":
				if id := v.numberOf(key, []Options{{key: value}}); id > 0 {
					filter.ID = &id
				}
			case "parent_id":
				if id := v.numberOf(key, []Options{{key: value}}); id > 0 {
					filter.ParentID = &id
				}
			case "path":
				filter.Path = stringOf(value)
			case "order":
				filter.Order = stringOf(value)
			case "page_param", "pager_window":
				// Handled below (pager); not a field condition.
			case "page":
				if page := v.numberOf(key, []Options{{key: value}}); page > 0 {
					filter.Page = int(page)
				}
			case "per_page":
				if perPage := v.numberOf(key, []Options{{key: value}}); perPage > 0 {
					filter.PerPage = int(perPage)
				}
			default:
				fieldOptions = append(fieldOptions, Options{key: value})
			}
		}
	}
	for _, set := range fieldOptions {
		for key, value := range set {
			condition := core.ListCondition{Field: key, Value: stringOf(value)}
			if strings.HasSuffix(key, "__like") {
				condition.Field = strings.TrimSuffix(key, "__like")
				condition.Like = true
			}
			if condition.Field != "" {
				filter.Fields = append(filter.Fields, condition)
			}
		}
	}
	// Without an explicit page the request's ?page= (or page_param)
	// decides, so a listing paginates without controller code.
	param := "page"
	window := 2
	for _, set := range options {
		if name := stringOf(set["page_param"]); name != "" {
			param = name
		}
		if n := v.numberOf("pager_window", []Options{{"pager_window": set["pager_window"]}}); n > 0 {
			window = int(n)
		}
	}
	explicitPage := false
	for _, set := range options {
		if _, ok := set["page"]; ok {
			explicitPage = true
		}
	}
	if !explicitPage && v.requestQuery != nil {
		filter.Page = pager.PageFrom(v.requestQuery, param)
	}
	page, err := v.objects.ListForTemplate(v.ctx, filter)
	if err != nil {
		return &ObjectList{Items: []ObjectEntry{}, Pager: pager.New(0, 10, 1, v.requestPath, v.requestQuery, pager.Param(param))}
	}
	list := &ObjectList{
		Items:   make([]ObjectEntry, 0, len(page.Items)),
		Page:    page.Page,
		PerPage: page.PerPage,
		Total:   page.Total,
		Pages:   page.Pages,
		Pager:   pager.New(page.Total, page.PerPage, page.Page, v.requestPath, v.requestQuery, pager.Param(param), pager.Window(window)),
	}
	for _, summary := range page.Items {
		list.Items = append(list.Items, entryOf(v.ctx, summary, v.languageSupport, v.sourcedSelects, 0))
	}
	return list
}

// ObjectByID returns one published object by id; nil when missing or
// unpublished (templates check with {{ if . }}).
func (v *DocumentView) objectByID(id any) *ObjectEntry {
	if v.objects == nil {
		return nil
	}
	objectID := v.numberOf("id", []Options{{"id": id}})
	if objectID <= 0 {
		return nil
	}
	summary, err := v.objects.ObjectForTemplate(v.ctx, &objectID, "")
	if err != nil || summary == nil {
		return nil
	}
	entry := entryOf(v.ctx, *summary, v.languageSupport, v.sourcedSelects, 0)
	return &entry
}

// ObjectByPath returns one published object by path; nil when missing
// or unpublished.
func (v *DocumentView) objectByPath(path string) *ObjectEntry {
	if v.objects == nil {
		return nil
	}
	summary, err := v.objects.ObjectForTemplate(v.ctx, nil, path)
	if err != nil || summary == nil {
		return nil
	}
	entry := entryOf(v.ctx, *summary, v.languageSupport, v.sourcedSelects, 0)
	return &entry
}
