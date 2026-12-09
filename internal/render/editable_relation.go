package render

import (
	"encoding/json"
	"fmt"
	"html/template"

	"github.com/tonkago/tonkago/internal/core"
)

func (v *DocumentView) relationValues(name, kind string) ([]core.EditableRelation, error) {
	editable, exists := v.editables[name]
	if !exists {
		return []core.EditableRelation{}, nil
	}
	if editable.Type != kind {
		return nil, fmt.Errorf("%w: Relation %q hat einen anderen Editable-Typ", core.ErrInvalid, name)
	}
	values, err := core.EditableRelations(kind, editable.Data)
	if err != nil {
		return nil, fmt.Errorf("%w: Relation %q: %v", core.ErrInvalid, name, err)
	}
	return values, nil
}

// RelationValue reads the selected element, or nil when no element is selected.
func (v *DocumentView) RelationValue(name string) (*core.EditableRelation, error) {
	values, err := v.relationValues(name, core.EditableTypeRelation)
	if err != nil || len(values) == 0 {
		return nil, err
	}
	return &values[0], nil
}

// RelationsValues reads the ordered selection.
func (v *DocumentView) RelationsValues(name string) ([]core.EditableRelation, error) {
	return v.relationValues(name, core.EditableTypeRelations)
}

func (v *DocumentView) relationMarker(name, kind string) (template.HTML, error) {
	values, err := v.relationValues(name, kind)
	if err != nil || !v.editmode {
		return "", err
	}
	var data any
	if kind == core.EditableTypeRelation {
		var value *core.EditableRelation
		if len(values) != 0 {
			value = &values[0]
		}
		data = map[string]any{"value": value}
	} else {
		data = map[string]any{"values": values}
	}
	encoded, err := json.Marshal(data)
	if err != nil {
		return "", err
	}
	return template.HTML(`<span data-tonkago-editable="` + template.HTMLEscapeString(name) +
		`" data-tonkago-type="` + kind + `" data-tonkago-data="` + template.HTMLEscapeString(string(encoded)) + `"></span>`), nil
}

// Relation renders a selector marker in edit mode; read its value with RelationValue.
func (v *DocumentView) Relation(name string) (template.HTML, error) {
	return v.relationMarker(name, core.EditableTypeRelation)
}

// Relations renders an ordered multiple selector marker in edit mode.
func (v *DocumentView) Relations(name string) (template.HTML, error) {
	return v.relationMarker(name, core.EditableTypeRelations)
}
