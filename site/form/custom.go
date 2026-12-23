package form

import (
	"fmt"
	"html/template"
	"strings"
)

// FieldType is an input a project or bundle adds to the built-in ones,
// for example a star rating. It is a plain value without registration:
// hand it to Definition.Custom, or to a bundle that offers field types.
type FieldType struct {
	// Name ([a-z][a-z0-9_-]*) becomes the kind of the field and the
	// class tonkago-form-field--<name>. Built-in kinds are refused.
	Name string
	// Label names the type for editors, e.g. in a form builder.
	Label string
	// Choices tells editors that the type needs a list of choices. The
	// value must then be one of them.
	Choices bool
	// Group renders a fieldset with a legend instead of a label. Use it
	// for a set of radio inputs.
	Group bool
	// Render returns the input without label, help and error. Escape
	// everything that is not constant, best with html/template.
	Render func(FieldInput) template.HTML
	// Validate checks a non-empty value and returns what is stored
	// (string, float64 or bool) or an error message for the visitor. Without
	// it the value stays a string. Required, length, choices, number
	// range, pattern and checks are applied by the form.
	Validate func(value string, field *Field, locale Locale) (typed any, message string)
	// Display returns the text for mails. Without it the stored value or
	// the label of the choice is used.
	Display func(value any, field *Field, locale Locale) string
}

// FieldInput is what a field type needs to print its input.
type FieldInput struct {
	Field *Field
	// ID belongs to the input the label points to. In a group add a
	// suffix for each input ("-1", "-2"), the fieldset uses the ID.
	ID    string
	Name  string
	Value string
	// Attributes holds the escaped name, ARIA, required, disabled and rule
	// attributes. Print it once in every input tag.
	Attributes template.HTMLAttr
	Required   bool
	Invalid    bool
	Disabled   bool
	Locale     Locale
}

var builtinKinds = map[Kind]bool{
	KindText: true, KindEmail: true, KindTel: true, KindURL: true, KindNumber: true,
	KindDate: true, KindTime: true, KindDateTimeLocal: true, KindTextarea: true,
	KindSelect: true, KindRadio: true, KindCheckbox: true, KindCheckboxes: true,
	KindHidden: true, KindFile: true,
}

// Check reports an incomplete field type or a name that is taken.
func (t FieldType) Check() error {
	switch {
	case !namePattern.MatchString(t.Name):
		return fmt.Errorf("form: invalid field type name %q", t.Name)
	case builtinKinds[Kind(t.Name)]:
		return fmt.Errorf("form: field type %q is built in", t.Name)
	case t.Render == nil:
		return fmt.Errorf("form: field type %q needs Render", t.Name)
	}
	return nil
}

// Options sets the choices of a field with an own type.
func Options(choices []Choice) FieldOption { return func(f *Field) { f.Choices = choices } }

// Custom adds a field with an own type.
func (d *Definition) Custom(name string, fieldType FieldType, options ...FieldOption) *Definition {
	if err := fieldType.Check(); err != nil {
		panic(fmt.Sprintf("form %s: %v", d.name, err))
	}
	d.add(name, Kind(fieldType.Name), nil, options)
	field := d.byName[name]
	field.custom = &fieldType
	if fieldType.Choices && len(field.Choices) == 0 {
		panic(fmt.Sprintf("form %s: field %q needs choices", d.name, name))
	}
	return d
}

// CustomType returns the own type of the field, nil for a built-in kind.
func (f *Field) CustomType() *FieldType { return f.custom }

func (d *Definition) renderCustom(field *Field, state RenderState, id, common string, invalid bool) string {
	var attributes strings.Builder
	attributes.WriteString(common)
	if field.custom.Group {
		// The rules and messages of a group belong to the fieldset.
		if field.Required {
			attributes.WriteString(` required`)
		}
	} else {
		attributes.WriteString(d.constraintAttributes(field))
		attributes.WriteString(d.messageAttributes(field, state.Locale))
	}
	return string(field.custom.Render(FieldInput{
		Field: field, ID: id, Name: field.Name, Value: d.stringValue(field, state),
		Attributes: template.HTMLAttr(strings.TrimSpace(attributes.String())), //nolint:gosec // built from escaped parts
		Required:   field.Required, Invalid: invalid, Disabled: state.Preview, Locale: state.Locale,
	}))
}
