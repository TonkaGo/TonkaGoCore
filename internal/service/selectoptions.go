package service

// SelectOptionService (editor-style Select Options): named
// value/label lists; a class field of type select/multiselect
// with options_provider set validates against the list values
// (resolved by the object service at validation time).
// Administration requires classes.manage.

import (
	"context"
	"encoding/json"
	"fmt"
	"sort"
	"strconv"
	"strings"

	"github.com/TonkaGo/TonkaGoCore/internal/core"
	"github.com/TonkaGo/TonkaGoCore/internal/core/fields"
	"github.com/TonkaGo/TonkaGoCore/internal/store"
)

// SelectOptionStore is the persistence the service needs.
type SelectOptionStore interface {
	List(ctx context.Context) ([]store.SelectOption, error)
	Get(ctx context.Context, key string) (*store.SelectOption, error)
	Create(ctx context.Context, key, title, groupName string, adminOnly bool, optionsJSON json.RawMessage, sourceClassKey, sourceField string, sourceFilter json.RawMessage) (store.SelectOption, error)
	Update(ctx context.Context, key, title, groupName string, adminOnly bool, optionsJSON json.RawMessage, sourceClassKey, sourceField string, sourceFilter json.RawMessage) (store.SelectOption, error)
	Delete(ctx context.Context, key string) error
}

// OptionEntry is one value/label pair of a select option list.
type OptionEntry struct {
	Value string `json:"value"`
	Label string `json:"label"`
}

// SelectOptionUsage is one class field referencing a list.
type SelectOptionUsage struct {
	ClassKey   string `json:"class_key"`
	ClassName  string `json:"class_name"`
	ClassID    int64  `json:"class_id"`
	FieldName  string `json:"field_name"`
	FieldType  string `json:"field_type"`
	Collection string `json:"collection,omitempty"`
}

// SelectOptionClassLister lists class definitions for usage
// searches; the class store implements it.
type SelectOptionClassLister interface {
	List(ctx context.Context) ([]core.ObjectClass, error)
}

// SelectOptionService manages the named lists.
type SelectOptionService struct {
	store   SelectOptionStore
	classes SelectOptionClassLister
	objects SelectOptionObjectLister
}

// NewSelectOptionService wires the service.
func NewSelectOptionService(store SelectOptionStore) *SelectOptionService {
	return &SelectOptionService{store: store}
}

// SetClassLister wires the usage lookup (optional; without it
// Usage returns an empty list).
func (s *SelectOptionService) SetClassLister(lister SelectOptionClassLister) {
	s.classes = lister
}

// Usage lists every class field whose options_provider points at
// the given list key (the "Verwendungen" section of the editor).
func (s *SelectOptionService) Usage(ctx context.Context, access core.UserAccess, key string) ([]SelectOptionUsage, error) {
	if !access.HasPermission(PermissionClassesManage) {
		return nil, core.ErrForbidden
	}
	if s.classes == nil {
		return []SelectOptionUsage{}, nil
	}
	classes, err := s.classes.List(ctx)
	if err != nil {
		return nil, err
	}
	key = strings.ToLower(strings.TrimSpace(key))
	usage := []SelectOptionUsage{}
	for _, class := range classes {
		var definition struct {
			Fields []struct {
				Name            string `json:"name"`
				Type            string `json:"type"`
				OptionsProvider string `json:"options_provider"`
			} `json:"fields"`
		}
		if err := json.Unmarshal(class.Definition, &definition); err != nil {
			continue
		}
		for _, field := range definition.Fields {
			if strings.EqualFold(field.OptionsProvider, key) {
				usage = append(usage, SelectOptionUsage{
					ClassKey: class.Key, ClassName: class.Name, ClassID: class.ID,
					FieldName: field.Name, FieldType: field.Type,
				})
			}
		}
	}
	return usage, nil
}

// passwordFieldsOf names the password-typed fields of a class.
func (s *SelectOptionService) passwordFieldsOf(ctx context.Context, classKey string) []string {
	if s.classes == nil {
		return nil
	}
	classes, err := s.classes.List(ctx)
	if err != nil {
		return nil
	}
	for _, class := range classes {
		if class.Key != classKey {
			continue
		}
		var definition struct {
			Fields []struct {
				Name string `json:"name"`
				Type string `json:"type"`
			} `json:"fields"`
		}
		if json.Unmarshal(class.Definition, &definition) != nil {
			return nil
		}
		names := []string{}
		for _, field := range definition.Fields {
			if field.Type == "password" {
				names = append(names, field.Name)
			}
		}
		return names
	}
	return nil
}

// List returns all lists (login required; the studio uses them for
// the class editor and the object editor).
func (s *SelectOptionService) List(ctx context.Context, access core.UserAccess) ([]store.SelectOption, error) {
	if !access.HasPermission(PermissionClassesManage) {
		return nil, core.ErrForbidden
	}
	return s.store.List(ctx)
}

// Get returns one list (nil when missing).
func (s *SelectOptionService) Get(ctx context.Context, access core.UserAccess, key string) (*store.SelectOption, error) {
	if !access.HasPermission(PermissionClassesManage) {
		return nil, core.ErrForbidden
	}
	return s.store.Get(ctx, key)
}

// EntriesFor returns the values of one list with their labels, nil for a
// missing list.
func (s *SelectOptionService) EntriesFor(ctx context.Context, key string) []OptionEntry {
	list, err := s.store.Get(ctx, key)
	if err != nil || list == nil {
		return nil
	}
	entries := []OptionEntry{}
	if list.SourceClassKey != "" {
		for _, option := range s.resolvedForList(ctx, list, nil) {
			entries = append(entries, OptionEntry(option))
		}
		return entries
	}
	if len(list.Options) > 0 {
		_ = json.Unmarshal(list.Options, &entries)
	}
	return entries
}

// ValuesFor returns the values of one list for validation; a
// missing list yields an empty slice (validation then rejects
// every submitted value, fail-closed like unknown collections).
func (s *SelectOptionService) ValuesFor(ctx context.Context, key string) []string {
	entries := s.EntriesFor(ctx, key)
	if entries == nil {
		return nil
	}
	values := make([]string, 0, len(entries))
	for _, entry := range entries {
		values = append(values, entry.Value)
	}
	return values
}

func (s *SelectOptionService) Create(ctx context.Context, access core.UserAccess, key, title, groupName string, adminOnly bool, optionsJSON json.RawMessage, sourceClassKey, sourceField string, sourceFilter json.RawMessage) (store.SelectOption, error) {
	if !access.HasPermission(PermissionClassesManage) {
		return store.SelectOption{}, core.ErrForbidden
	}
	normalized, err := normalizeSelectOption(key, title, groupName, adminOnly, optionsJSON, sourceClassKey)
	if err != nil {
		return store.SelectOption{}, err
	}
	return s.store.Create(ctx, normalized.key, normalized.title, normalized.groupName, normalized.adminOnly, normalized.options, strings.TrimSpace(sourceClassKey), strings.TrimSpace(sourceField), filterOrEmpty(sourceFilter))
}

// Update replaces title and options (the key is immutable).
func (s *SelectOptionService) Update(ctx context.Context, access core.UserAccess, key, title, groupName string, adminOnly bool, optionsJSON json.RawMessage, sourceClassKey, sourceField string, sourceFilter json.RawMessage) (store.SelectOption, error) {
	if !access.HasPermission(PermissionClassesManage) {
		return store.SelectOption{}, core.ErrForbidden
	}
	existing, err := s.store.Get(ctx, key)
	if err != nil {
		return store.SelectOption{}, err
	}
	if existing == nil {
		return store.SelectOption{}, core.ErrNotFound
	}
	normalized, err := normalizeSelectOption(key, title, groupName, adminOnly, optionsJSON, sourceClassKey)
	if err != nil {
		return store.SelectOption{}, err
	}
	return s.store.Update(ctx, normalized.key, normalized.title, normalized.groupName, normalized.adminOnly, normalized.options, strings.TrimSpace(sourceClassKey), strings.TrimSpace(sourceField), filterOrEmpty(sourceFilter))
}

// Delete removes a list; fields may still reference the key — the
// object validation then rejects every value (fail-closed).
func (s *SelectOptionService) Delete(ctx context.Context, access core.UserAccess, key string) error {
	if !access.HasPermission(PermissionClassesManage) {
		return core.ErrForbidden
	}
	return s.store.Delete(ctx, key)
}

// ParseOptionEntries decodes a stored options JSON into entries.
func ParseOptionEntries(raw json.RawMessage) ([]OptionEntry, error) {
	var entries []OptionEntry
	if len(raw) == 0 {
		return nil, nil
	}
	if err := json.Unmarshal(raw, &entries); err != nil {
		return nil, err
	}
	return entries, nil
}

// filterOrEmpty stores a missing filter as an empty one.
func filterOrEmpty(filter json.RawMessage) json.RawMessage {
	if len(filter) == 0 {
		return json.RawMessage(`{}`)
	}
	return filter
}

// normalizedOptions is the validated create/update payload.
type normalizedOptions struct {
	key       string
	title     string
	groupName string
	adminOnly bool
	options   json.RawMessage
}

// normalizeSelectOption validates the key and every entry: values
// unique and non-empty, labels non-empty, at least one entry.
func normalizeSelectOption(key, title, groupName string, adminOnly bool, optionsJSON json.RawMessage, sourceClassKey string) (normalizedOptions, error) {
	key = strings.ToLower(strings.TrimSpace(key))
	if !fields.IsIdentifier(key) {
		return normalizedOptions{}, &ValidationError{
			Message: "The list key must be an identifier.",
			Fields:  map[string][]string{"key": {"invalid"}},
		}
	}
	entries, err := ParseOptionEntries(optionsJSON)
	if err != nil {
		return normalizedOptions{}, fmt.Errorf("%w: options must be a [{value,label}] array", core.ErrInvalid)
	}
	if len(entries) == 0 && strings.TrimSpace(sourceClassKey) == "" {
		return normalizedOptions{}, fmt.Errorf("%w: a select list needs at least one entry", core.ErrInvalid)
	}
	seen := map[string]bool{}
	for _, entry := range entries {
		if strings.TrimSpace(entry.Value) == "" || strings.TrimSpace(entry.Label) == "" || seen[entry.Value] {
			return normalizedOptions{}, &ValidationError{
				Message: "Each entry needs a unique value and a label.",
				Fields:  map[string][]string{"options": {"invalid"}},
			}
		}
		seen[entry.Value] = true
	}
	return normalizedOptions{key: key, title: strings.TrimSpace(title), groupName: strings.TrimSpace(groupName), adminOnly: adminOnly, options: optionsJSON}, nil
}

// SelectOptionExport is the portable document of one option list.
type SelectOptionExport struct {
	Key            string          `json:"key"`
	Title          string          `json:"title"`
	GroupName      string          `json:"group_name"`
	AdminOnly      bool            `json:"admin_only"`
	Options        json.RawMessage `json:"options"`
	SourceClassKey string          `json:"source_class_key"`
	SourceField    string          `json:"source_field"`
	SourceFilter   json.RawMessage `json:"source_filter"`
}

// ExportList returns the portable document of one option list.
func (s *SelectOptionService) ExportList(ctx context.Context, access core.UserAccess, key string) (SelectOptionExport, error) {
	list, err := s.Get(ctx, access, key)
	if err != nil {
		return SelectOptionExport{}, err
	}
	if list == nil {
		return SelectOptionExport{}, core.ErrNotFound
	}
	return SelectOptionExport{
		Key: list.Key, Title: list.Title, GroupName: list.GroupName,
		AdminOnly: list.AdminOnly, Options: list.Options,
		SourceClassKey: list.SourceClassKey, SourceField: list.SourceField, SourceFilter: list.SourceFilter,
	}, nil
}

// ImportList creates or updates an option list from a portable
// document (create-or-update by key).
func (s *SelectOptionService) ImportList(ctx context.Context, access core.UserAccess, key, title, groupName string, adminOnly bool, optionsJSON json.RawMessage, sourceClassKey, sourceField string, sourceFilter json.RawMessage) (store.SelectOption, error) {
	if !access.HasPermission(PermissionClassesManage) {
		return store.SelectOption{}, core.ErrForbidden
	}
	existing, err := s.store.Get(ctx, key)
	if err != nil {
		return store.SelectOption{}, err
	}
	if existing == nil {
		return s.Create(ctx, access, key, title, groupName, adminOnly, optionsJSON, sourceClassKey, sourceField, sourceFilter)
	}
	return s.Update(ctx, access, key, title, groupName, adminOnly, optionsJSON, sourceClassKey, sourceField, sourceFilter)
}

// SelectOptionObjectLister lists published objects of a class
// for class-sourced option resolution (the object service).
type SelectOptionObjectLister interface {
	ListForTemplate(ctx context.Context, filter core.ObjectListFilter) (core.ObjectListPage, error)
}

// SetObjectLister wires the class-source resolution (optional;
// without it sourced lists resolve to no values, fail-closed).
func (s *SelectOptionService) SetObjectLister(lister SelectOptionObjectLister) {
	s.objects = lister
}

// ResolvedOption is one value/label pair of a resolved list.
type ResolvedOption struct {
	Value string `json:"value"`
	Label string `json:"label"`
}

// sourceFilterSpec is the optional contains-filter of a sourced
// list ({field, contains} over the objects' working data).
type sourceFilterSpec struct {
	Field    string `json:"field"`
	Contains string `json:"contains"`
}

func parseSourceFilter(raw json.RawMessage) sourceFilterSpec {
	filter := sourceFilterSpec{}
	if len(raw) > 0 {
		_ = json.Unmarshal(raw, &filter)
	}
	return filter
}

// sourceFieldString extracts a display string from stored data:
// localized maps prefer "de", then the first sorted key.
func sourceFieldString(data map[string]any, field string) string {
	if field == "" || data == nil {
		return ""
	}
	switch value := data[field].(type) {
	case string:
		return value
	case map[string]any:
		if text, ok := value["de"].(string); ok && text != "" {
			return text
		}
		keys := make([]string, 0, len(value))
		for key := range value {
			keys = append(keys, key)
		}
		sort.Strings(keys)
		for _, key := range keys {
			if text, ok := value[key].(string); ok && text != "" {
				return text
			}
		}
		return ""
	case nil:
		return ""
	default:
		return fmt.Sprint(value)
	}
}

// resolvedForList resolves a class-sourced list to object
// options: value = object ID, label = the configured field
// (falling back to the object key).
// A non-nil access drops objects the caller may not view (editor
// lists); validation (ValuesFor) resolves without it. Password-typed
// fields are never used as label or filter (their hashes stay hidden).
func (s *SelectOptionService) resolvedForList(ctx context.Context, list *store.SelectOption, access *core.UserAccess) []ResolvedOption {
	if s.objects == nil || list.SourceClassKey == "" {
		return nil
	}
	filter := parseSourceFilter(list.SourceFilter)
	hidden := s.passwordFieldsOf(ctx, list.SourceClassKey)
	results := []ResolvedOption{}
	for page := 1; page <= 100; page++ {
		result, err := s.objects.ListForTemplate(ctx, core.ObjectListFilter{
			ClassKey: list.SourceClassKey, Page: page, PerPage: 100,
		})
		if err != nil {
			break
		}
		for _, item := range result.Items {
			if access != nil && !access.Allows(core.ElementObject, item.Path, core.RightView) {
				continue
			}
			var data map[string]any
			_ = json.Unmarshal(item.Data, &data)
			for _, name := range hidden {
				delete(data, name)
			}
			if filter.Field != "" && !strings.Contains(strings.ToLower(sourceFieldString(data, filter.Field)), strings.ToLower(filter.Contains)) {
				continue
			}
			label := sourceFieldString(data, list.SourceField)
			if label == "" {
				label = item.Key
			}
			results = append(results, ResolvedOption{Value: strconv.FormatInt(item.ID, 10), Label: label})
			if len(results) >= 10000 {
				return results
			}
		}
		if result.Pages == 0 || page >= result.Pages {
			break
		}
	}
	return results
}

// ResolvedOptions returns the effective options of a list for
// the object editor: fixed entries as stored, or the resolved
// class objects for sourced lists. Sourced lists additionally
// require view access to the source class (classes.manage,
// admin, or an AllowedClasses match).
func (s *SelectOptionService) ResolvedOptions(ctx context.Context, access core.UserAccess, key string) ([]ResolvedOption, error) {
	list, err := s.store.Get(ctx, key)
	if err != nil {
		return nil, err
	}
	if list == nil {
		return nil, core.ErrNotFound
	}
	if list.SourceClassKey != "" {
		if !access.IsAdmin && !access.HasPermission(PermissionClassesManage) && len(access.AllowedClasses) > 0 {
			allowed := false
			if s.classes != nil {
				if classes, listErr := s.classes.List(ctx); listErr == nil {
					for _, class := range classes {
						if class.Key != list.SourceClassKey {
							continue
						}
						for _, allowedKey := range access.AllowedClasses {
							if allowedKey == class.Key || allowedKey == class.Name {
								allowed = true
							}
						}
					}
				}
			}
			if !allowed {
				return nil, core.ErrForbidden
			}
		}
		return s.resolvedForList(ctx, list, &access), nil
	}
	entries := []OptionEntry{}
	if len(list.Options) > 0 {
		_ = json.Unmarshal(list.Options, &entries)
	}
	resolved := make([]ResolvedOption, 0, len(entries))
	for _, entry := range entries {
		resolved = append(resolved, ResolvedOption(entry))
	}
	return resolved, nil
}
