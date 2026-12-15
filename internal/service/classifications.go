package service

// ClassificationService administers the classification store
// (ReferenceCMS-style reusable attribute definitions): groups of typed
// keys that can be assigned to object classes. Assignment
// materializes the keys as real class fields (prefixed
// cs_<group>_<key>), so validation, the object editor and
// templates treat them exactly like native fields — no special
// casing downstream. Administration requires classes.manage.

import (
	"context"
	"encoding/json"
	"fmt"
	"regexp"
	"strings"

	"github.com/tonkago/tonkago/internal/core"
	"github.com/tonkago/tonkago/internal/store"
)

var classificationKeyPattern = regexp.MustCompile(`^[a-z][a-z0-9_]*$`)

// ClassificationService manages classification groups and keys.
type ClassificationService struct {
	store   *store.Classifications
	classes *ClassService
}

// NewClassificationService wires the service.
func NewClassificationService(classifications *store.Classifications, classes *ClassService) *ClassificationService {
	return &ClassificationService{store: classifications, classes: classes}
}

func (s *ClassificationService) requireManage(access core.UserAccess) error {
	if !access.HasPermission(PermissionClassesManage) {
		return core.ErrForbidden
	}
	return nil
}

// List returns all groups with their keys.
func (s *ClassificationService) List(ctx context.Context, access core.UserAccess) ([]core.ClassificationGroup, error) {
	if err := s.requireManage(access); err != nil {
		return nil, err
	}
	return s.store.ListGroups(ctx)
}

// CreateGroup adds a group.
func (s *ClassificationService) CreateGroup(ctx context.Context, access core.UserAccess, key, name, description string) (core.ClassificationGroup, error) {
	if err := s.requireManage(access); err != nil {
		return core.ClassificationGroup{}, err
	}
	key = strings.ToLower(strings.TrimSpace(key))
	if !classificationKeyPattern.MatchString(key) {
		return core.ClassificationGroup{}, &ValidationError{
			Message: "Der Gruppen-Key muss aus Kleinbuchstaben, Ziffern und Unterstrichen bestehen und mit einem Buchstaben beginnen.",
			Fields:  map[string][]string{"key": {"invalid"}},
		}
	}
	if strings.TrimSpace(name) == "" {
		return core.ClassificationGroup{}, &ValidationError{
			Message: "Der Gruppen-Name ist erforderlich.",
			Fields:  map[string][]string{"name": {"required"}},
		}
	}
	return s.store.CreateGroup(ctx, key, strings.TrimSpace(name), strings.TrimSpace(description))
}

// UpdateGroup replaces name and description.
func (s *ClassificationService) UpdateGroup(ctx context.Context, access core.UserAccess, id int64, name, description string) (core.ClassificationGroup, error) {
	if err := s.requireManage(access); err != nil {
		return core.ClassificationGroup{}, err
	}
	if strings.TrimSpace(name) == "" {
		return core.ClassificationGroup{}, &ValidationError{
			Message: "Der Gruppen-Name ist erforderlich.",
			Fields:  map[string][]string{"name": {"required"}},
		}
	}
	return s.store.UpdateGroup(ctx, id, strings.TrimSpace(name), strings.TrimSpace(description))
}

// DeleteGroup removes a group with its keys.
func (s *ClassificationService) DeleteGroup(ctx context.Context, access core.UserAccess, id int64) error {
	if err := s.requireManage(access); err != nil {
		return err
	}
	return s.store.DeleteGroup(ctx, id)
}

// CreateKey adds a typed key to a group.
func (s *ClassificationService) CreateKey(ctx context.Context, access core.UserAccess, groupID int64, key, name, typ string, options []string, unit, description string) (core.ClassificationKey, error) {
	if err := s.requireManage(access); err != nil {
		return core.ClassificationKey{}, err
	}
	key = strings.ToLower(strings.TrimSpace(key))
	if !classificationKeyPattern.MatchString(key) {
		return core.ClassificationKey{}, &ValidationError{
			Message: "Der Schlüssel muss aus Kleinbuchstaben, Ziffern und Unterstrichen bestehen und mit einem Buchstaben beginnen.",
			Fields:  map[string][]string{"key": {"invalid"}},
		}
	}
	options, err := normalizeClassificationKey(typ, options)
	if err != nil {
		return core.ClassificationKey{}, err
	}
	return s.store.CreateKey(ctx, groupID, key, strings.TrimSpace(name), typ, options, strings.TrimSpace(unit), strings.TrimSpace(description))
}

// UpdateKey replaces a key's editable attributes (the key itself
// stays immutable because assigned classes reference it).
func (s *ClassificationService) UpdateKey(ctx context.Context, access core.UserAccess, id int64, name, typ string, options []string, unit, description string) (core.ClassificationKey, error) {
	if err := s.requireManage(access); err != nil {
		return core.ClassificationKey{}, err
	}
	options, err := normalizeClassificationKey(typ, options)
	if err != nil {
		return core.ClassificationKey{}, err
	}
	return s.store.UpdateKey(ctx, id, strings.TrimSpace(name), typ, options, strings.TrimSpace(unit), strings.TrimSpace(description))
}

// DeleteKey removes a key.
func (s *ClassificationService) DeleteKey(ctx context.Context, access core.UserAccess, id int64) error {
	if err := s.requireManage(access); err != nil {
		return err
	}
	return s.store.DeleteKey(ctx, id)
}

func normalizeClassificationKey(typ string, options []string) ([]string, error) {
	switch typ {
	case core.ClassificationText, core.ClassificationNumber, core.ClassificationBoolean:
		return []string{}, nil
	case core.ClassificationSelect:
		cleaned := []string{}
		seen := map[string]bool{}
		for _, option := range options {
			option = strings.TrimSpace(option)
			if option == "" || seen[option] {
				continue
			}
			seen[option] = true
			cleaned = append(cleaned, option)
		}
		if len(cleaned) == 0 {
			return nil, &ValidationError{
				Message: "Für Select-Schlüssel ist mindestens eine Option erforderlich.",
				Fields:  map[string][]string{"options": {"required"}},
			}
		}
		return cleaned, nil
	default:
		return nil, &ValidationError{
			Message: "Unbekannter Schlüssel-Typ.",
			Fields:  map[string][]string{"type": {"invalid"}},
		}
	}
}

// AssignToClass materializes the group's keys as fields of the
// class (additive definition change through the regular class
// update path, so inheritance guards and data migration rules
// apply unchanged).
func (s *ClassificationService) AssignToClass(ctx context.Context, access core.UserAccess, groupID, classID int64) (core.ObjectClass, error) {
	if err := s.requireManage(access); err != nil {
		return core.ObjectClass{}, err
	}
	group, err := s.store.GetGroup(ctx, groupID)
	if err != nil {
		return core.ObjectClass{}, err
	}
	if group == nil {
		return core.ObjectClass{}, core.ErrNotFound
	}
	class, err := s.classes.Get(ctx, classID)
	if err != nil {
		return core.ObjectClass{}, err
	}
	if class == nil {
		return core.ObjectClass{}, core.ErrNotFound
	}
	definition, err := classificationDefinition(class.Definition, group, true)
	if err != nil {
		return core.ObjectClass{}, err
	}
	return s.classes.Update(ctx, access, classID, definition, false)
}

// UnassignFromClass removes the group's materialized fields from
// the class (confirmed data loss: stored values of those fields
// are migrated away by the regular class update machinery).
func (s *ClassificationService) UnassignFromClass(ctx context.Context, access core.UserAccess, groupID, classID int64) (core.ObjectClass, error) {
	if err := s.requireManage(access); err != nil {
		return core.ObjectClass{}, err
	}
	group, err := s.store.GetGroup(ctx, groupID)
	if err != nil {
		return core.ObjectClass{}, err
	}
	if group == nil {
		return core.ObjectClass{}, core.ErrNotFound
	}
	class, err := s.classes.Get(ctx, classID)
	if err != nil {
		return core.ObjectClass{}, err
	}
	if class == nil {
		return core.ObjectClass{}, core.ErrNotFound
	}
	definition, err := classificationDefinition(class.Definition, group, false)
	if err != nil {
		return core.ObjectClass{}, err
	}
	return s.classes.Update(ctx, access, classID, definition, true)
}

// classificationFieldName is the materialized class field name of
// one classification key.
func classificationFieldName(groupKey, key string) string {
	return "cs_" + groupKey + "_" + key
}

// classificationDefinition adds (assign=true) or removes
// (assign=false) the group's fields in the raw class definition,
// preserving every other property verbatim.
func classificationDefinition(definition json.RawMessage, group *core.ClassificationGroup, assign bool) (json.RawMessage, error) {
	var properties map[string]json.RawMessage
	if err := json.Unmarshal(definition, &properties); err != nil {
		return nil, fmt.Errorf("decode class definition: %w", err)
	}
	var existingFields []json.RawMessage
	if raw, ok := properties["fields"]; ok {
		if err := json.Unmarshal(raw, &existingFields); err != nil {
			return nil, fmt.Errorf("decode class fields: %w", err)
		}
	}
	fieldNames := make(map[string]bool, len(existingFields))
	for _, raw := range existingFields {
		var probe struct {
			Name string `json:"name"`
		}
		if err := json.Unmarshal(raw, &probe); err == nil {
			fieldNames[probe.Name] = true
		}
	}
	prefix := "cs_" + group.Key + "_"
	if assign {
		for _, key := range group.Keys {
			fieldName := classificationFieldName(group.Key, key.Key)
			if fieldNames[fieldName] {
				return nil, fmt.Errorf("%w: Feld %s existiert bereits in der Klasse", core.ErrConflict, fieldName)
			}
			fieldObject := map[string]any{
				"name":  fieldName,
				"type":  classificationFieldType(key.Type),
				"title": classificationFieldTitle(key),
			}
			if key.Type == core.ClassificationSelect {
				fieldObject["options"] = key.Options
			}
			raw, err := json.Marshal(fieldObject)
			if err != nil {
				return nil, err
			}
			existingFields = append(existingFields, raw)
		}
	} else {
		kept := existingFields[:0]
		for _, raw := range existingFields {
			var probe struct {
				Name string `json:"name"`
			}
			name := ""
			if err := json.Unmarshal(raw, &probe); err == nil {
				name = probe.Name
			}
			if !strings.HasPrefix(name, prefix) {
				kept = append(kept, raw)
			}
		}
		existingFields = kept
	}
	fieldsJSON, err := json.Marshal(existingFields)
	if err != nil {
		return nil, err
	}
	properties["fields"] = fieldsJSON
	return json.Marshal(properties)
}

func classificationFieldType(classificationType string) string {
	switch classificationType {
	case core.ClassificationSelect:
		return "select"
	case core.ClassificationNumber:
		return "number"
	case core.ClassificationBoolean:
		return "checkbox"
	default:
		return "input"
	}
}

func classificationFieldTitle(key core.ClassificationKey) string {
	title := key.Name
	if title == "" {
		title = key.Key
	}
	if key.Unit != "" {
		title += " (" + key.Unit + ")"
	}
	return title
}
