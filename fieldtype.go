package tonkago

import (
	"github.com/TonkaGo/TonkaGoCore/internal/core"
	"github.com/TonkaGo/TonkaGoCore/internal/core/fields"
)

// ErrHookVeto is the sentinel a before-hook rejects a mutation with;
// hosts answer with a conflict response carrying the hook's message.
// Wrap it: fmt.Errorf("...: %w", tonkago.ErrHookVeto).
var ErrHookVeto = core.ErrHookVeto

// HookVetoError is the typed rejection of a before hook; hosts answer
// with a conflict response carrying Message.
type HookVetoError = core.HookVetoError

// FieldSpec is the class-definition field a custom field type validator
// receives (mirror of the internal definition; the host converts).
type FieldSpec struct {
	Name                 string
	Required             bool
	Localized            bool
	Options              []string
	AllowedClasses       []string
	Allowed              []string
	AllowedAssetTypes    []string
	AllowedDocumentTypes []string
	Title                string
	Tooltip              string
	Width                string
}

// Editor kinds select the generic studio widget of a field type
// (custom kinds fall back to the text widget).
const (
	EditorKindText       = fields.EditorKindText
	EditorKindTextarea   = fields.EditorKindTextarea
	EditorKindWysiwyg    = fields.EditorKindWysiwyg
	EditorKindSelect     = fields.EditorKindSelect
	EditorKindCheckbox   = fields.EditorKindCheckbox
	EditorKindDate       = fields.EditorKindDate
	EditorKindNumber     = fields.EditorKindNumber
	EditorKindReference  = fields.EditorKindReference
	EditorKindCollection = fields.EditorKindCollection
)

// FieldTypeSpec describes one custom object field type. It appears in
// the class editor field type list (Label/Group) and the object editor
// renders it with the generic widget of EditorKind (see
// ARCHITECTURE.md §Erweiterbarkeit).
type FieldTypeSpec struct {
	Name            string
	Label           string
	Group           string
	EditorKind      string
	RequiresOptions bool
	// Validate normalizes one value; the second return is an API error
	// code ("type", "option") on rejection.
	Validate func(field FieldSpec, value any) (any, string)
}

// FieldTypeProvider is an optional Bundle extension point: bundles
// contribute custom object field types at startup (registered before
// class definitions are parsed).
type FieldTypeProvider interface {
	FieldTypes() []FieldTypeSpec
}

// RegisterFieldType registers a custom object field type. It must be
// called during startup wiring, before class definitions are parsed;
// names must be identifiers and duplicates are refused.
func RegisterFieldType(spec FieldTypeSpec) error {
	return fields.RegisterFieldType(fields.FieldTypeDefinition{
		Type: fields.FieldType(spec.Name),
		Validate: func(field *fields.FieldDefinition, value any) (any, string) {
			return spec.Validate(fieldSpecFromInternal(field), value)
		},
		RequiresOptions: spec.RequiresOptions,
		Label:           spec.Label,
		Group:           spec.Group,
		EditorKind:      spec.EditorKind,
	})
}

// FieldTypes returns the descriptors of all registered field types,
// sorted by name.
func FieldTypes() []FieldTypeSpec {
	specs := make([]FieldTypeSpec, 0, 16)
	for _, name := range fields.FieldTypes() {
		definition, ok := fields.LookupFieldType(name)
		if !ok {
			continue
		}
		specs = append(specs, FieldTypeSpec{
			Name:            string(definition.Type),
			Label:           definition.Label,
			Group:           definition.Group,
			EditorKind:      definition.EditorKind,
			RequiresOptions: definition.RequiresOptions,
		})
	}
	return specs
}

func fieldSpecFromInternal(field *fields.FieldDefinition) FieldSpec {
	if field == nil {
		return FieldSpec{}
	}
	return FieldSpec{
		Name:                 field.Name,
		Required:             field.Required,
		Localized:            field.Localized,
		Options:              field.Options,
		AllowedClasses:       field.AllowedClasses,
		Allowed:              field.Allowed,
		AllowedAssetTypes:    field.AllowedAssetTypes,
		AllowedDocumentTypes: field.AllowedDocumentTypes,
		Title:                field.Title,
		Tooltip:              field.Tooltip,
		Width:                field.Width,
	}
}
