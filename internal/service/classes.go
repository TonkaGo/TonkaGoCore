package service

import (
	"bytes"
	"context"
	"encoding/json"

	"github.com/patina-cms/patina/internal/core"
	"github.com/patina-cms/patina/internal/core/fields"
)

// ObjectClassStore is the persistence the class service needs;
// internal/store implements it.
type ObjectClassStore interface {
	Create(ctx context.Context, class core.NewObjectClass) (core.ObjectClass, error)
	Get(ctx context.Context, id int64) (*core.ObjectClass, error)
	GetByName(ctx context.Context, name string) (*core.ObjectClass, error)
	List(ctx context.Context) ([]core.ObjectClass, error)
	Search(ctx context.Context, term string) ([]core.ObjectClass, error)
	Update(ctx context.Context, id int64, definition json.RawMessage) (core.ObjectClass, error)
	Delete(ctx context.Context, id int64) error
}

// Permission guarding class management (ARCHITECTURE.md §5.1).
const PermissionClassesManage = "classes.manage"

// ClassService manages object classes: definitions are validated against
// the schema before they are stored.
type ClassService struct {
	classes ObjectClassStore
}

func NewClassService(classes ObjectClassStore) *ClassService {
	return &ClassService{classes: classes}
}

// Create validates the definition JSON and stores the class. The
// definition is stored as provided so overrides and round trips keep the
// original shape; the row name column is authoritative for the name. It
// requires the global classes.manage permission (default deny).
func (s *ClassService) Create(ctx context.Context, access core.UserAccess, name string, definition json.RawMessage) (core.ObjectClass, error) {
	if !access.HasPermission(PermissionClassesManage) {
		return core.ObjectClass{}, core.ErrForbidden
	}
	if !fields.IsClassName(name) {
		return core.ObjectClass{}, &fields.SchemaError{Kind: fields.KindInvalidClassName, Value: name}
	}
	if _, err := fields.ParseClassDefinition(decodeWithNumbers(definition)); err != nil {
		return core.ObjectClass{}, err
	}
	return s.classes.Create(ctx, core.NewObjectClass{Name: name, Definition: definition})
}

// Get returns nil when the class does not exist.
func (s *ClassService) Get(ctx context.Context, id int64) (*core.ObjectClass, error) {
	return s.classes.Get(ctx, id)
}

// GetByName returns nil when the class does not exist.
func (s *ClassService) GetByName(ctx context.Context, name string) (*core.ObjectClass, error) {
	return s.classes.GetByName(ctx, name)
}

// List returns all classes ordered by name.
func (s *ClassService) List(ctx context.Context) ([]core.ObjectClass, error) {
	return s.classes.List(ctx)
}

// Search returns classes whose name contains the term.
func (s *ClassService) Search(ctx context.Context, term string) ([]core.ObjectClass, error) {
	return s.classes.Search(ctx, term)
}

// Update replaces the definition after validating it against the schema.
// It requires the global classes.manage permission.
func (s *ClassService) Update(ctx context.Context, access core.UserAccess, id int64, definition json.RawMessage) (core.ObjectClass, error) {
	if !access.HasPermission(PermissionClassesManage) {
		return core.ObjectClass{}, core.ErrForbidden
	}
	existing, err := s.classes.Get(ctx, id)
	if err != nil {
		return core.ObjectClass{}, err
	}
	if existing == nil {
		return core.ObjectClass{}, core.ErrNotFound
	}
	if _, err := fields.ParseClassDefinition(decodeWithNumbers(definition)); err != nil {
		return core.ObjectClass{}, err
	}
	return s.classes.Update(ctx, id, definition)
}

// Delete removes a class that has no objects. It requires the global
// classes.manage permission.
func (s *ClassService) Delete(ctx context.Context, access core.UserAccess, id int64) error {
	if !access.HasPermission(PermissionClassesManage) {
		return core.ErrForbidden
	}
	return s.classes.Delete(ctx, id)
}

// ParsedDefinition decodes the stored definition into a schema
// ClassDefinition for consumers such as the object service.
func ParsedDefinition(class core.ObjectClass) (fields.ClassDefinition, error) {
	return fields.ParseClassDefinition(decodeWithNumbers(class.Definition))
}

// decodeWithNumbers decodes JSON with UseNumber so numbers keep their
// integer/float distinction (the project-wide JSON convention).
func decodeWithNumbers(raw json.RawMessage) any {
	var value any
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.UseNumber()
	// Parse failures surface as schema errors at the call sites; a broken
	// definition decodes to nil here.
	_ = decoder.Decode(&value)
	return value
}
