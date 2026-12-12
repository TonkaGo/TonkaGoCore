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
	"strings"

	"github.com/tonkago/tonkago/internal/core"
	"github.com/tonkago/tonkago/internal/core/fields"
	"github.com/tonkago/tonkago/internal/store"
)

// SelectOptionStore is the persistence the service needs.
type SelectOptionStore interface {
	List(ctx context.Context) ([]store.SelectOption, error)
	Get(ctx context.Context, key string) (*store.SelectOption, error)
	Create(ctx context.Context, key, title string, optionsJSON json.RawMessage) (store.SelectOption, error)
	Update(ctx context.Context, key, title string, optionsJSON json.RawMessage) (store.SelectOption, error)
	Delete(ctx context.Context, key string) error
}

// OptionEntry is one value/label pair of a select option list.
type OptionEntry struct {
	Value string `json:"value"`
	Label string `json:"label"`
}

// SelectOptionService manages the named lists.
type SelectOptionService struct {
	store SelectOptionStore
}

// NewSelectOptionService wires the service.
func NewSelectOptionService(store SelectOptionStore) *SelectOptionService {
	return &SelectOptionService{store: store}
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

// ValuesFor returns the values of one list for validation; a
// missing list yields an empty slice (validation then rejects
// every submitted value, fail-closed like unknown collections).
func (s *SelectOptionService) ValuesFor(ctx context.Context, key string) []string {
	list, err := s.store.Get(ctx, key)
	if err != nil || list == nil {
		return nil
	}
	entries, err := ParseOptionEntries(list.Options)
	if err != nil {
		return nil
	}
	values := make([]string, 0, len(entries))
	for _, entry := range entries {
		values = append(values, entry.Value)
	}
	return values
}

// Create validates and stores a list.
func (s *SelectOptionService) Create(ctx context.Context, access core.UserAccess, key, title string, optionsJSON json.RawMessage) (store.SelectOption, error) {
	if !access.HasPermission(PermissionClassesManage) {
		return store.SelectOption{}, core.ErrForbidden
	}
	normalized, err := normalizeSelectOption(key, title, optionsJSON)
	if err != nil {
		return store.SelectOption{}, err
	}
	return s.store.Create(ctx, normalized.key, normalized.title, normalized.options)
}

// Update replaces title and options (the key is immutable).
func (s *SelectOptionService) Update(ctx context.Context, access core.UserAccess, key, title string, optionsJSON json.RawMessage) (store.SelectOption, error) {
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
	normalized, err := normalizeSelectOption(key, title, optionsJSON)
	if err != nil {
		return store.SelectOption{}, err
	}
	return s.store.Update(ctx, normalized.key, normalized.title, normalized.options)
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

// normalizedOptions is the validated create/update payload.
type normalizedOptions struct {
	key     string
	title   string
	options json.RawMessage
}

// normalizeSelectOption validates the key and every entry: values
// unique and non-empty, labels non-empty, at least one entry.
func normalizeSelectOption(key, title string, optionsJSON json.RawMessage) (normalizedOptions, error) {
	key = strings.ToLower(strings.TrimSpace(key))
	if !fields.IsIdentifier(key) {
		return normalizedOptions{}, &ValidationError{
			Message: "Der Listen-Key muss ein Identifier sein.",
			Fields:  map[string][]string{"key": {"invalid"}},
		}
	}
	entries, err := ParseOptionEntries(optionsJSON)
	if err != nil {
		return normalizedOptions{}, fmt.Errorf("%w: options müssen ein [{value,label}] Array sein", core.ErrInvalid)
	}
	if len(entries) == 0 {
		return normalizedOptions{}, fmt.Errorf("%w: eine Auswahlliste braucht mindestens einen Eintrag", core.ErrInvalid)
	}
	seen := map[string]bool{}
	for _, entry := range entries {
		if strings.TrimSpace(entry.Value) == "" || strings.TrimSpace(entry.Label) == "" || seen[entry.Value] {
			return normalizedOptions{}, &ValidationError{
				Message: "Jeder Eintrag braucht einen eindeutigen Wert und eine Beschriftung.",
				Fields:  map[string][]string{"options": {"invalid"}},
			}
		}
		seen[entry.Value] = true
	}
	return normalizedOptions{key: key, title: strings.TrimSpace(title), options: optionsJSON}, nil
}
