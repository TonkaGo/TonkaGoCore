package service

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"reflect"
	"regexp"
	"strings"

	"github.com/TonkaGo/TonkaGoCore/internal/core"
	"github.com/TonkaGo/TonkaGoCore/internal/core/fields"
)

// ObjectClassStore is the persistence the class service needs;
// internal/store implements it.
type ObjectClassStore interface {
	Create(ctx context.Context, class core.NewObjectClass) (core.ObjectClass, error)
	Get(ctx context.Context, id int64) (*core.ObjectClass, error)
	GetByName(ctx context.Context, name string) (*core.ObjectClass, error)
	GetByKey(ctx context.Context, key string) (*core.ObjectClass, error)
	List(ctx context.Context) ([]core.ObjectClass, error)
	Search(ctx context.Context, term string) ([]core.ObjectClass, error)
	Update(ctx context.Context, id int64, definition json.RawMessage) (core.ObjectClass, error)
	UpdateIdentity(ctx context.Context, id int64, name, group string) (core.ObjectClass, error)
	UpdateIcon(ctx context.Context, id int64, icon string) (core.ObjectClass, error)
	Delete(ctx context.Context, id int64) error
}

// ClassDataMigrator updates a class and migrates its object data atomically;
// internal/store implements it.
type ClassDataMigrator interface {
	UpdateClassDefinition(ctx context.Context, classID int64, expected, definition json.RawMessage, operations []fields.MigrationOperation, restrictInherited bool) (core.ObjectClass, error)
}

// Permission guarding class management (ARCHITECTURE.md §5.1).
const PermissionClassesManage = "classes.manage"

// ClassService manages object classes: definitions are validated against
// the schema before they are stored.
type ClassService struct {
	classes      ObjectClassStore
	dataMigrator ClassDataMigrator
}

func NewClassService(classes ObjectClassStore) *ClassService {
	return &ClassService{classes: classes}
}

// NewClassServiceWithMigration wires the class service with the data
// migrator so field changes can migrate stored object data.
func NewClassServiceWithMigration(classes ObjectClassStore, migrator ClassDataMigrator) *ClassService {
	return &ClassService{classes: classes, dataMigrator: migrator}
}

// Create validates the definition JSON and stores the class with a
// unique lowercase key. The key is immutable; the name is a display
// label. It requires the global classes.manage permission (default
// deny).
func (s *ClassService) Create(ctx context.Context, access core.UserAccess, key, name string, definition json.RawMessage) (core.ObjectClass, error) {
	if !access.HasPermission(PermissionClassesManage) {
		return core.ObjectClass{}, core.ErrForbidden
	}
	if !fields.IsClassName(name) {
		return core.ObjectClass{}, &fields.SchemaError{Kind: fields.KindInvalidClassName, Value: name}
	}
	classKey := strings.ToLower(strings.TrimSpace(key))
	if classKey == "" {
		classKey = strings.ToLower(name)
	}
	if !fields.IsIdentifier(classKey) {
		return core.ObjectClass{}, &ValidationError{
			Message: "Der Klassen-Key muss ein Identifier sein.",
			Fields:  map[string][]string{"key": {"invalid"}},
		}
	}
	if existing, err := s.classes.GetByName(ctx, name); err != nil {
		return core.ObjectClass{}, err
	} else if existing != nil {
		return core.ObjectClass{}, fmt.Errorf("%w: Klasse „%s“ existiert bereits", core.ErrConflict, name)
	}
	if _, err := fields.ParseClassDefinition(decodeWithNumbers(definition)); err != nil {
		return core.ObjectClass{}, err
	}
	return s.classes.Create(ctx, core.NewObjectClass{
		Key:        classKey,
		Name:       name,
		Definition: definition,
	})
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

// ByKey resolves a class by its key (nil when missing or empty key).
func (s *ClassService) ByKey(ctx context.Context, key string) (*core.ObjectClass, error) {
	if strings.TrimSpace(key) == "" {
		return nil, nil
	}
	return s.classes.GetByKey(ctx, strings.ToLower(strings.TrimSpace(key)))
}

// DataLossWarning is the response when a class update would drop stored
// object data; the client confirms and retries with ConfirmDataLoss.
type DataLossWarning struct {
	Message string               `json:"message"`
	Changes []fields.FieldChange `json:"changes"`
	Reasons []string             `json:"reasons"`
}

// Error implements the error interface so handlers can map it.
func (e *DataLossWarning) Error() string {
	return e.Message
}

// Update replaces the definition after validating it against the schema.
// It requires the global classes.manage permission. When the change would
// drop object data and ConfirmDataLoss is false, the update answers with
// the analysis instead of applying it; with confirmation the migratable
// changes and the definition are applied atomically.
func (s *ClassService) Update(ctx context.Context, access core.UserAccess, id int64, definition json.RawMessage, confirmDataLoss bool) (core.ObjectClass, error) {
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
	parsed, err := fields.ParseClassDefinition(decodeWithNumbers(definition))
	if err != nil {
		return core.ObjectClass{}, err
	}
	previous, err := fields.ParseClassDefinition(decodeWithNumbers(existing.Definition))
	if err != nil {
		return core.ObjectClass{}, err
	}
	if previous.AllowInheritance {
		var properties map[string]json.RawMessage
		if err := json.Unmarshal(definition, &properties); err != nil {
			return core.ObjectClass{}, fmt.Errorf("decode class definition: %w", err)
		}
		if _, present := properties["allow_inheritance"]; !present {
			properties["allow_inheritance"] = json.RawMessage("true")
			definition, err = json.Marshal(properties)
			if err != nil {
				return core.ObjectClass{}, fmt.Errorf("preserve class inheritance option: %w", err)
			}
			parsed.AllowInheritance = true
		}
	}

	changes := fields.DiffClassDefinition(previous, parsed)
	if fields.DataLoss(changes) && !confirmDataLoss {
		warning := &DataLossWarning{Changes: changes, Reasons: []string{}}
		warning.Message = "Die Änderung kann gespeicherte Objektdaten entfernen. Bestätigen, um fortzufahren."
		for _, change := range changes {
			if change.Reason != "" &&
				(change.Kind == fields.ChangeRemoved || change.Kind == fields.ChangeTypeChanged ||
					change.Kind == fields.ChangeLocalizedChanged) && !change.Migratable {
				warning.Reasons = append(warning.Reasons, fmt.Sprintf("%s: %s", change.OldName, change.Reason))
			}
		}
		return core.ObjectClass{}, warning
	}

	operations := fields.BuildMigrationOperations(changes)
	if s.dataMigrator == nil {
		if previous.AllowInheritance || parsed.AllowInheritance || len(operations) > 0 {
			return core.ObjectClass{}, fmt.Errorf("%w: Klassenänderung benötigt eine transaktionale Datenmigration", core.ErrConflict)
		}
		return s.classes.Update(ctx, id, definition)
	}
	// Purely additive changes (brand-new fields, layout-only edits)
	// are safe for inheriting objects: stored overrides stay
	// untouched and missing fields simply inherit as empty. Any
	// change to an existing field (removed, renamed, type/localized
	// change, required/options change) or disabling inheritance
	// still serializes against inheriting writes and is rejected
	// while inheriting objects exist.
	restrictInherited := !parsed.AllowInheritance || fieldsTouchExisting(previous, parsed)
	return s.dataMigrator.UpdateClassDefinition(ctx, id, existing.Definition, definition, operations, restrictInherited)
}

// fieldsTouchExisting reports whether the update alters any
// pre-existing field of the class (by name): removal, rename, type
// or localized change, or any other definition change on a field
// that already exists. Brand-new fields and pure reordering do not
// count — they cannot invalidate stored overrides.
func fieldsTouchExisting(previous, parsed fields.ClassDefinition) bool {
	byName := make(map[string]fields.FieldDefinition, len(previous.Fields))
	for _, field := range previous.Fields {
		byName[field.Name] = field
	}
	seen := make(map[string]bool, len(parsed.Fields))
	for _, field := range parsed.Fields {
		seen[field.Name] = true
		old, existed := byName[field.Name]
		if !existed {
			continue
		}
		if !reflect.DeepEqual(old, field) {
			return true
		}
	}
	for _, field := range previous.Fields {
		if !seen[field.Name] {
			return true
		}
	}
	return false
}

// classificationKeyPattern validates identifier-style keys and
// icon names (lowercase letters, digits, underscores).
var classificationKeyPattern = regexp.MustCompile(`^[a-z][a-z0-9_]*$`)

// SetIcon sets the display icon of a class (material symbol
// name; "" clears it). Requires classes.manage.
func (s *ClassService) SetIcon(ctx context.Context, access core.UserAccess, id int64, icon string) (core.ObjectClass, error) {
	if !access.HasPermission(PermissionClassesManage) {
		return core.ObjectClass{}, core.ErrForbidden
	}
	icon = strings.TrimSpace(icon)
	if icon != "" && (len(icon) > 48 || !classificationKeyPattern.MatchString(icon)) {
		return core.ObjectClass{}, &ValidationError{
			Message: "Der Icon-Name ist ungültig.",
			Fields:  map[string][]string{"icon": {"invalid"}},
		}
	}
	return s.classes.UpdateIcon(ctx, id, icon)
}

// UpdateIdentity changes the display name and group of a class
// (classes.manage); the key stays immutable.
func (s *ClassService) UpdateIdentity(ctx context.Context, access core.UserAccess, id int64, name, group string) (core.ObjectClass, error) {
	if !access.HasPermission(PermissionClassesManage) {
		return core.ObjectClass{}, core.ErrForbidden
	}
	if !fields.IsClassName(name) {
		return core.ObjectClass{}, &fields.SchemaError{Kind: fields.KindInvalidClassName, Value: name}
	}
	return s.classes.UpdateIdentity(ctx, id, name, group)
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
