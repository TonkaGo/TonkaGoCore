package render

import (
	"fmt"
	"html/template"

	"github.com/tonkago/tonkago/internal/core"
)

func (v *DocumentView) Renderlet(name string, options ...Options) (template.HTML, error) {
	if name == "" {
		return "", fmt.Errorf("renderlet name is required")
	}
	if len(options) > 1 {
		return "", fmt.Errorf("renderlet %q accepts at most one options map", name)
	}
	if v.renderletRenderer == nil {
		return "", fmt.Errorf("renderlet %q: renderer unavailable", name)
	}
	var values map[string]any
	if len(options) == 1 {
		values = options[0]
	}
	content, err := v.renderletRenderer(name, values)
	if err != nil {
		return "", fmt.Errorf("renderlet %q: %w", name, err)
	}
	if !v.editmode {
		return content, nil
	}
	return template.HTML(`<div data-tonkago-editable="` + template.HTMLEscapeString(name) +
		`" data-tonkago-type="` + core.EditableTypeRenderlet + `">` + string(content) + `</div>`), nil
}
