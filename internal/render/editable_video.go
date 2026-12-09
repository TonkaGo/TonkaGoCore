package render

import (
	"fmt"
	"html/template"

	"github.com/tonkago/tonkago/internal/core"
)

// Video embeds a local video asset. Remote sources and player customization
// options are intentionally unsupported.
func (v *DocumentView) Video(name string, options ...Options) (template.HTML, error) {
	if err := validateEditableOptions(options, "class"); err != nil {
		return "", err
	}
	class := ""
	if value := v.option(options, "class"); value != nil {
		var ok bool
		class, ok = value.(string)
		if !ok {
			return "", fmt.Errorf("video %q: class must be a string", name)
		}
	}
	id := ""
	if editable, exists := v.editables[name]; exists {
		if editable.Type != core.EditableTypeVideo {
			return "", fmt.Errorf("video %q: stored editable has type %q", name, editable.Type)
		}
		var err error
		id, err = core.VideoEditableAssetID(editable.Data)
		if err != nil {
			return "", fmt.Errorf("video %q: invalid stored value: %w", name, err)
		}
	}
	attrs := ""
	if class != "" {
		attrs = ` class="` + template.HTMLEscapeString(class) + `"`
	}
	if v.editmode {
		return template.HTML(`<span data-tonkago-editable="` + template.HTMLEscapeString(name) +
			`" data-tonkago-type="core/video" data-tonkago-value="` + id + `"` + attrs + `></span>`), nil
	}
	if id == "" {
		return "", nil
	}
	url := "/asset/" + id
	return template.HTML(`<video controls preload="metadata" src="` + url + `"` + attrs + `></video>`), nil
}
