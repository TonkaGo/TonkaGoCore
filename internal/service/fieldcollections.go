package service

// FieldCollectionService (editor-style Feldsammlungen): reusable named
// field sets; a class field of type 'fieldcollection' holds multiple
// entries of these sets. Administration requires classes.manage.

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/TonkaGo/TonkaGoCore/internal/core"
	"github.com/TonkaGo/TonkaGoCore/internal/core/fields"
	"github.com/TonkaGo/TonkaGoCore/internal/store"
)

// FieldCollectionStore is the persistence the service needs.
type FieldCollectionStore interface {
	List(ctx context.Context) ([]store.FieldCollection, error)
	Get(ctx context.Context, key string) (*store.FieldCollection, error)
	Create(ctx context.Context, key, title, groupName, icon string, fieldsJSON json.RawMessage) (store.FieldCollection, error)
	Update(ctx context.Context, key, title, groupName, icon string, fieldsJSON json.RawMessage) (store.FieldCollection, error)
	Delete(ctx context.Context, key string) error
}

// FieldCollectionService manages the definitions.
type FieldCollectionService struct {
	store FieldCollectionStore
}

// NewFieldCollectionService wires the service.
func NewFieldCollectionService(store FieldCollectionStore) *FieldCollectionService {
	return &FieldCollectionService{store: store}
}

// List returns all collections (login required; the studio uses them
// for field definitions and editors).
func (s *FieldCollectionService) List(ctx context.Context, access core.UserAccess) ([]store.FieldCollection, error) {
	if !access.HasPermission(PermissionClassesManage) {
		return nil, core.ErrForbidden
	}
	return s.store.List(ctx)
}

// Get returns one collection (nil when missing).
func (s *FieldCollectionService) Get(ctx context.Context, access core.UserAccess, key string) (*store.FieldCollection, error) {
	if !access.HasPermission(PermissionClassesManage) {
		return nil, core.ErrForbidden
	}
	return s.store.Get(ctx, key)
}

// Create validates and stores a collection.
func (s *FieldCollectionService) Create(ctx context.Context, access core.UserAccess, key, title, groupName, icon string, fieldsJSON json.RawMessage) (store.FieldCollection, error) {
	if !access.HasPermission(PermissionClassesManage) {
		return store.FieldCollection{}, core.ErrForbidden
	}
	normalized, err := normalizeFieldCollection(key, title, groupName, icon, fieldsJSON)
	if err != nil {
		return store.FieldCollection{}, err
	}
	return s.store.Create(ctx, normalized.key, normalized.title, normalized.groupName, normalized.icon, normalized.fields)
}

// Update replaces title and fields (the key is immutable).
func (s *FieldCollectionService) Update(ctx context.Context, access core.UserAccess, key, title, groupName, icon string, fieldsJSON json.RawMessage) (store.FieldCollection, error) {
	if !access.HasPermission(PermissionClassesManage) {
		return store.FieldCollection{}, core.ErrForbidden
	}
	existing, err := s.store.Get(ctx, key)
	if err != nil {
		return store.FieldCollection{}, err
	}
	if existing == nil {
		return store.FieldCollection{}, core.ErrNotFound
	}
	normalized, err := normalizeFieldCollection(key, title, groupName, icon, fieldsJSON)
	if err != nil {
		return store.FieldCollection{}, err
	}
	return s.store.Update(ctx, normalized.key, normalized.title, normalized.groupName, normalized.icon, normalized.fields)
}

// Delete removes a collection; classes may still reference the key —
// the object validation then rejects entries with unknown types.
func (s *FieldCollectionService) Delete(ctx context.Context, access core.UserAccess, key string) error {
	if !access.HasPermission(PermissionClassesManage) {
		return core.ErrForbidden
	}
	return s.store.Delete(ctx, key)
}

// FieldCollectionExport is the portable document of one collection.
type FieldCollectionExport struct {
	Key       string          `json:"key"`
	Title     string          `json:"title"`
	GroupName string          `json:"group_name"`
	Icon      string          `json:"icon"`
	Fields    json.RawMessage `json:"fields"`
}

// Export returns the portable document of one collection.
func (s *FieldCollectionService) Export(ctx context.Context, access core.UserAccess, key string) (FieldCollectionExport, error) {
	if !access.HasPermission(PermissionClassesManage) {
		return FieldCollectionExport{}, core.ErrForbidden
	}
	collection, err := s.store.Get(ctx, key)
	if err != nil {
		return FieldCollectionExport{}, err
	}
	if collection == nil {
		return FieldCollectionExport{}, core.ErrNotFound
	}
	return FieldCollectionExport{Key: collection.Key, Title: collection.Title, GroupName: collection.GroupName, Icon: collection.Icon, Fields: collection.Fields}, nil
}

// ImportCollection creates or updates a collection from a portable
// document (create-or-update by key, like the class import).
func (s *FieldCollectionService) ImportCollection(ctx context.Context, access core.UserAccess, key, title, groupName, icon string, fieldsJSON json.RawMessage) (store.FieldCollection, error) {
	if !access.HasPermission(PermissionClassesManage) {
		return store.FieldCollection{}, core.ErrForbidden
	}
	existing, err := s.store.Get(ctx, key)
	if err != nil {
		return store.FieldCollection{}, err
	}
	if existing == nil {
		return s.Create(ctx, access, key, title, groupName, icon, fieldsJSON)
	}
	return s.Update(ctx, access, key, title, groupName, icon, fieldsJSON)
}

// normalizedCollection is the validated create/update payload.
type normalizedCollection struct {
	key       string
	title     string
	groupName string
	icon      string
	fields    json.RawMessage
}

// normalizeFieldCollection validates the key and the embedded field
// definitions with the same registry as class definitions.
func normalizeFieldCollection(key, title, groupName, icon string, fieldsJSON json.RawMessage) (normalizedCollection, error) {
	key = strings.ToLower(strings.TrimSpace(key))
	if icon = strings.TrimSpace(icon); icon != "" && (len(icon) > 48 || !classificationKeyPattern.MatchString(icon)) {
		return normalizedCollection{}, &ValidationError{
			Message: "Der Icon-Name ist ungültig.",
			Fields:  map[string][]string{"icon": {"invalid"}},
		}
	}
	if !fields.IsIdentifier(key) {
		return normalizedCollection{}, &ValidationError{
			Message: "Der Sammlungs-Key muss ein Identifier sein.",
			Fields:  map[string][]string{"key": {"invalid"}},
		}
	}
	parsed, err := fields.ParseClassDefinition(decodeWithNumbers(fieldsJSON))
	if err != nil {
		return normalizedCollection{}, err
	}
	if len(parsed.Fields) == 0 {
		return normalizedCollection{}, fmt.Errorf("%w: eine Feldsammlung braucht mindestens ein Feld", core.ErrInvalid)
	}
	// Password fields are hashed and redacted at the class level only;
	// inside a collection entry they would be stored and returned in
	// clear text.
	for _, field := range parsed.Fields {
		if field.FieldType == fields.FieldPassword {
			return normalizedCollection{}, &ValidationError{
				Message: "Passwortfelder sind in Feldsammlungen nicht erlaubt.",
				Fields:  map[string][]string{"fields": {"password_not_allowed"}},
			}
		}
	}
	return normalizedCollection{key: key, title: strings.TrimSpace(title), fields: fieldsJSON}, nil
}
