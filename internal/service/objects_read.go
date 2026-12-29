package service

import (
	"context"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"

	"github.com/TonkaGo/TonkaGoCore/internal/core"
	"github.com/TonkaGo/TonkaGoCore/internal/core/fields"
	"github.com/TonkaGo/TonkaGoCore/internal/core/versioning"
)

// GridForStudio backs the studio object grid: objects of one class (or
// all), search, published filter, order and pagination — including
// unpublished objects. Requires can_list at the root.
func (s *ObjectService) GridForStudio(ctx context.Context, access core.UserAccess, filter core.ObjectGridFilter) (core.ObjectListPage, error) {
	if err := requireRight(access, core.ElementObject, "/", core.RightList); err != nil {
		return core.ObjectListPage{}, err
	}
	conditions, err := s.checkGridConditions(ctx, filter.ClassKey, filter.Conditions)
	if err != nil {
		return core.ObjectListPage{}, err
	}
	filter.Conditions = conditions
	if filter.PerPage < 1 {
		filter.PerPage = 25
	}
	if filter.PerPage > 100 {
		filter.PerPage = 100
	}
	if filter.Page < 1 {
		filter.Page = 1
	}
	if filter.ParentID > 0 {
		parent, err := s.objects.Get(ctx, filter.ParentID)
		if err != nil {
			return core.ObjectListPage{}, fmt.Errorf("grid parent: %w", err)
		}
		if parent == nil {
			return core.ObjectListPage{}, fmt.Errorf("grid parent: %w", core.ErrNotFound)
		}
		filter.ParentPath = parent.Path
	}
	targets, err := s.dependencies.gridTargets(ctx, access, core.ElementKindObject)
	if err != nil {
		return core.ObjectListPage{}, err
	}
	filter.LinkedIDs = nil
	if targets != nil && strings.HasPrefix(filter.Order, "grid_linked ") {
		filter.LinkedIDs = make([]int64, 0, len(targets))
		for id := range targets {
			filter.LinkedIDs = append(filter.LinkedIDs, id)
		}
	}
	page, err := s.objects.ListForStudio(ctx, access, filter)
	if targets != nil {
		for i := range page.Items {
			page.Items[i].Linked = new(targets[page.Items[i].ID])
		}
	}
	if err != nil {
		return core.ObjectListPage{}, err
	}
	// The class definitions are needed to strip password fields before the
	// data leaves the server. If they cannot be loaded the grid fails
	// closed rather than returning unredacted data.
	classes, err := s.classes.List(ctx)
	if err != nil {
		return core.ObjectListPage{}, fmt.Errorf("grid classes: %w", err)
	}
	definitions := make(map[string]fields.ClassDefinition, len(classes))
	for _, class := range classes {
		if parsed, err := ParsedDefinition(class); err == nil {
			definitions[class.Key] = parsed
		}
	}
	languages, err := s.activeLanguageCodes(ctx)
	if err != nil {
		return core.ObjectListPage{}, err
	}
	for i := range page.Items {
		item := &page.Items[i]
		if len(item.Data) == 0 {
			continue
		}
		var data map[string]any
		definition, ok := definitions[item.ClassKey]
		if !ok {
			// Without the definition the password fields cannot be found,
			// so the raw data must not leave the server.
			item.Data = nil
			continue
		}
		if err := json.Unmarshal(item.Data, &data); err != nil {
			item.Data = nil
			continue
		}
		for _, entry := range fields.Completeness(definition, data, languages) {
			if item.Completeness == nil {
				item.Completeness = map[string]int{}
			}
			item.Completeness[entry.Language] = entry.Percent
		}
		stripPasswordFields(definition, data)
		if marshaled, err := json.Marshal(data); err == nil {
			item.Data = marshaled
		} else {
			item.Data = nil
		}
	}
	return page, nil
}

// ListForTemplate backs the template object listing: published objects// of one class with conditions and pagination. Per page is clamped to
// 1..100, the page starts at 1.
func (s *ObjectService) ListForTemplate(ctx context.Context, filter core.ObjectListFilter) (core.ObjectListPage, error) {
	if filter.PerPage < 1 {
		filter.PerPage = 10
	}
	if filter.PerPage > 100 {
		filter.PerPage = 100
	}
	if filter.Page < 1 {
		filter.Page = 1
	}
	page, err := s.objects.ListForTemplate(ctx, filter)
	if err != nil {
		return core.ObjectListPage{}, fmt.Errorf("template listing: %w", err)
	}
	return page, nil
}

// ObjectForTemplate returns one published object by id or path for the
// template; nil when missing or unpublished.
func (s *ObjectService) ObjectForTemplate(ctx context.Context, id *int64, path string) (*core.ObjectSummary, error) {
	summary, err := s.objects.ObjectForTemplate(ctx, id, path)
	if err != nil {
		return nil, fmt.Errorf("template object: %w", err)
	}
	return summary, nil
}

// RedactPasswordFields removes the password-typed fields of a class
// from object data (stored hashes never leave the core: bundles and
// other external readers get the same view as the studio).
func (s *ObjectService) RedactPasswordFields(ctx context.Context, classKey string, data map[string]any) error {
	if len(data) == 0 || classKey == "" {
		return nil
	}
	class, err := s.classes.GetByKey(ctx, classKey)
	if err != nil {
		return err
	}
	if class == nil {
		return nil
	}
	definition, err := ParsedDefinition(*class)
	if err != nil {
		return err
	}
	stripPasswordFields(definition, data)
	return nil
}

// A page contains objects of one class. Resolve its fields and fallback
// once per listing without retaining configuration across requests.
type templateLocale struct {
	fields             []string
	language, fallback string
}

func (s *ObjectService) templateLocale(ctx context.Context, classKey, language string) (templateLocale, error) {
	class, err := s.classes.GetByKey(ctx, classKey)
	if err != nil {
		return templateLocale{}, err
	}
	if class == nil {
		return templateLocale{}, nil
	}
	definition, err := ParsedDefinition(*class)
	if err != nil {
		return templateLocale{}, err
	}
	var localized []string
	for _, field := range definition.Fields {
		if field.Localized {
			localized = append(localized, field.Name)
		}
	}
	if len(localized) == 0 {
		return templateLocale{}, nil
	}
	fallback, _ := s.defaultLanguageCode(ctx)
	return templateLocale{fields: localized, language: language, fallback: fallback}, nil
}

func (l templateLocale) apply(data map[string]any) {
	for _, name := range l.fields {
		value, present := data[name]
		if !present {
			continue
		}
		localizedValues, ok := value.(map[string]any)
		if !ok {
			continue
		}
		picked := ""
		if stored, hasLanguage := localizedValues[l.language]; hasLanguage {
			if text, isText := stored.(string); isText {
				picked = text
			}
		}
		if picked == "" && l.fallback != "" {
			if stored, hasLanguage := localizedValues[l.fallback]; hasLanguage {
				if text, isText := stored.(string); isText {
					picked = text
				}
			}
		}
		if picked == "" {
			for _, stored := range localizedValues {
				if text, isText := stored.(string); isText && text != "" {
					picked = text
					break
				}
			}
		}
		data[name] = picked
	}
}

func (s *ObjectService) defaultLanguageCode(ctx context.Context) (string, error) {
	if s.languages == nil {
		return "", fmt.Errorf("restore localized field data: default language provider is not configured")
	}
	code, err := s.languages.DefaultLanguage(ctx)
	if err != nil {
		return "", fmt.Errorf("restore localized field data: %w", err)
	}
	if strings.TrimSpace(code) == "" {
		return "", fmt.Errorf("restore localized field data: configured default language is empty")
	}
	return code, nil
}

// Get returns an object by id; it requires can_view on its path.
func (s *ObjectService) Get(ctx context.Context, access core.UserAccess, id int64) (*core.Object, error) {
	object, err := s.objects.Get(ctx, id)
	if err != nil {
		return nil, err
	}
	if object != nil {
		if err := requireRight(access, core.ElementObject, object.Path, core.RightView); err != nil {
			return nil, err
		}
	}
	return object, nil
}

// GetByPath returns an object by its full path; it requires can_view.
func (s *ObjectService) GetByPath(ctx context.Context, access core.UserAccess, path string) (*core.Object, error) {
	object, err := s.objects.GetByPath(ctx, path)
	if err != nil {
		return nil, err
	}
	if object != nil {
		if err := requireRight(access, core.ElementObject, object.Path, core.RightView); err != nil {
			return nil, err
		}
	}
	return object, nil
}

// ListChildren returns the children of a node; it requires can_list on
// the parent path.
func (s *ObjectService) ListChildren(ctx context.Context, access core.UserAccess, parentID int64) ([]core.Object, error) {
	parent, err := s.objects.Get(ctx, parentID)
	if err != nil {
		return nil, err
	}
	if parent == nil {
		return nil, core.ErrNotFound
	}
	if err := requireRight(access, core.ElementObject, parent.Path, core.RightList); err != nil {
		return nil, err
	}
	children, err := s.objects.ListChildren(ctx, parentID)
	if err != nil {
		return nil, err
	}
	return listableOnly(access, core.ElementObject, children, func(o core.Object) string { return o.Path }), nil
}

// ListRoots returns the root nodes; it requires can_list on the root.
func (s *ObjectService) ListRoots(ctx context.Context, access core.UserAccess) ([]core.Object, error) {
	if err := requireRight(access, core.ElementObject, "/", core.RightList); err != nil {
		return nil, err
	}
	roots, err := s.objects.ListRoots(ctx)
	if err != nil {
		return nil, err
	}
	return listableOnly(access, core.ElementObject, roots, func(o core.Object) string { return o.Path }), nil
}

// SearchResult groups the matches of a search over classes and objects.
type SearchResult struct {
	Classes []core.ObjectClass
	Objects []core.Object
}

// Search finds classes by name and objects by key or path. Objects the
// caller may not view are filtered out (default deny).
func (s *ObjectService) Search(ctx context.Context, access core.UserAccess, term string) (SearchResult, error) {
	result := SearchResult{}
	if term == "" {
		return result, nil
	}
	matchedClasses, err := s.classes.Search(ctx, term)
	if err != nil {
		return result, err
	}
	for _, class := range matchedClasses {
		if access.IsAdmin || access.HasPermission(PermissionClassesManage) || len(access.AllowedClasses) == 0 ||
			containsString(access.AllowedClasses, class.Key) || containsString(access.AllowedClasses, class.Name) {
			result.Classes = append(result.Classes, class)
		}
	}
	matchedObjects, err := s.objects.Search(ctx, term)
	if err != nil {
		return result, err
	}
	result.Objects = make([]core.Object, 0, len(matchedObjects))
	for _, object := range matchedObjects {
		if !access.Allows(core.ElementObject, object.Path, core.RightView) {
			continue
		}
		result.Objects = append(result.Objects, object)
	}
	return result, nil
}

// History returns the version list of an object, newest first; it
// requires can_view on the object path.
func (s *ObjectService) History(ctx context.Context, access core.UserAccess, objectID int64) ([]versioning.Version, error) {
	object, err := s.objects.Get(ctx, objectID)
	if err != nil {
		return nil, err
	}
	if object == nil {
		return nil, core.ErrNotFound
	}
	if err := requireRight(access, core.ElementObject, object.Path, core.RightView); err != nil {
		return nil, err
	}
	return s.versions.List(ctx, core.ElementObject, objectID)
}

// VersionData returns one version's stored snapshot data (the
// version-history field preview); view right on the object required.
func (s *ObjectService) VersionData(ctx context.Context, access core.UserAccess, objectID int64, number int) (map[string]any, error) {
	object, class, err := s.mustObjectWithClass(ctx, objectID)
	if err != nil {
		return nil, err
	}
	if err := requireRight(access, core.ElementObject, object.Path, core.RightView); err != nil {
		return nil, err
	}
	version, err := s.versions.Get(ctx, core.ElementObject, objectID, number)
	if err != nil {
		return nil, err
	}
	if version == nil {
		return nil, core.ErrNotFound
	}
	data, ok := decodeWithNumbers(version.Snapshot).(map[string]any)
	if !ok {
		return nil, fmt.Errorf("version snapshot is not an object")
	}
	stripPasswordFields(*class, data)
	return data, nil
}

// ResolveSourcedSelects replaces stored object IDs of
// class-sourced select fields with the resolved object
// summaries (published only, one level). Used by the render
// layer so templates receive objects instead of bare IDs;
// other values pass through unchanged.
func (s *ObjectService) ResolveSourcedSelects(ctx context.Context, summary core.ObjectSummary, data map[string]any) map[string]any {
	if s.classes == nil || s.selectOptions == nil {
		return data
	}
	class, err := s.classes.GetByKey(ctx, summary.ClassKey)
	if err != nil || class == nil {
		return data
	}
	definition, err := ParsedDefinition(*class)
	if err != nil {
		return data
	}
	for _, field := range definition.Fields {
		if field.OptionsProvider == "" {
			continue
		}
		raw, ok := data[field.Name]
		if !ok {
			continue
		}
		svc, ok := s.selectOptions.(*SelectOptionService)
		if !ok {
			return data
		}
		list, err := svc.store.Get(ctx, field.OptionsProvider)
		if err != nil || list == nil || list.SourceClassKey == "" {
			continue
		}
		id, ok := sourcedSelectID(raw)
		if !ok {
			continue
		}
		resolved, err := s.ObjectForTemplate(ctx, &id, "")
		if err != nil || resolved == nil {
			continue
		}
		data[field.Name] = resolved
	}
	return data
}

func sourcedSelectID(value any) (int64, bool) {
	switch v := value.(type) {
	case float64:
		id := int64(v)
		return id, v == float64(id)
	case json.Number:
		id, err := v.Int64()
		return id, err == nil
	case string:
		id, err := strconv.ParseInt(strings.TrimSpace(v), 10, 64)
		return id, err == nil
	case int64:
		return v, true
	case int:
		return int64(v), true
	}
	return 0, false
}
