package render

import (
	"fmt"
	"html/template"

	"github.com/tonkago/tonkago/internal/core"
)

// PDF embeds a PDF asset; document conversion and thumbnail options are not supported.
func (v *DocumentView) PDF(name string, options ...Options) (template.HTML, error) {
	if err := validateEditableOptions(options, "class"); err != nil {
		return "", err
	}
	class := ""
	if value := v.option(options, "class"); value != nil {
		var ok bool
		class, ok = value.(string)
		if !ok {
			return "", fmt.Errorf("PDF %q: class must be a string", name)
		}
	}
	id := ""
	if editable, exists := v.editables[name]; exists {
		if editable.Type != core.EditableTypePDF {
			return "", fmt.Errorf("PDF %q: stored editable has type %q", name, editable.Type)
		}
		var err error
		id, err = core.PDFEditableAssetID(editable.Data)
		if err != nil {
			return "", fmt.Errorf("PDF %q: invalid stored value: %w", name, err)
		}
	}
	attrs := ""
	if class != "" {
		attrs = ` class="` + template.HTMLEscapeString(class) + `"`
	}
	if v.editmode {
		return template.HTML(`<span data-tonkago-editable="` + template.HTMLEscapeString(name) +
			`" data-tonkago-type="core/pdf" data-tonkago-value="` + id + `"` + attrs + `></span>`), nil
	}
	if id == "" {
		return "", nil
	}
	url := "/asset/" + id
	return template.HTML(`<object type="application/pdf" data="` + url + `"` + attrs +
		`><a href="` + url + `">PDF öffnen</a></object>`), nil
}
