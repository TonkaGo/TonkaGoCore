package render

import (
	"encoding/json"
	"fmt"
	"html/template"
	"strings"

	"github.com/tonkago/tonkago/internal/core"
)

// BlockList is the template-facing repeated block and its edit-mode marker.
type BlockList struct {
	Marker template.HTML
	Items  []BlockItem
}

// BlockItem scopes editable names to one stable entry in a BlockList.
type BlockItem struct {
	ID     string
	Marker template.HTML
	view   *DocumentView
	prefix string
}

// Block returns the repeated editable entries declared by a template.
// Each item exposes normal editable methods using names scoped to that item.
func (v *DocumentView) Block(name string) (*BlockList, error) {
	ids := []string{}
	if editable, exists := v.editables[name]; exists {
		if editable.Type != core.EditableTypeBlock {
			return nil, fmt.Errorf("block %q: stored editable has type %q", name, editable.Type)
		}
		var err error
		ids, err = core.ParseBlockEditableData(normalizeBlockData(editable.Data))
		if err != nil {
			return nil, fmt.Errorf("block %q: %w", name, err)
		}
	}

	encoded, err := json.Marshal(map[string][]string{"items": ids})
	if err != nil {
		return nil, fmt.Errorf("block %q: encode items: %w", name, err)
	}
	result := &BlockList{Items: make([]BlockItem, 0, len(ids))}
	if v.editmode {
		result.Marker = template.HTML(`<span data-tonkago-editable="` +
			template.HTMLEscapeString(name) + `" data-tonkago-type="` +
			core.EditableTypeBlock + `" data-tonkago-data="` +
			template.HTMLEscapeString(string(encoded)) + `"></span>`)
	}
	for _, id := range ids {
		prefix := name + ":" + id + "."
		itemMarker := template.HTML("")
		if v.editmode {
			itemMarker = template.HTML(`<span data-tonkago-block-item="` +
				template.HTMLEscapeString(id) + `" data-tonkago-block-parent="` +
				template.HTMLEscapeString(name) + `"></span>`)
		}
		result.Items = append(result.Items, BlockItem{
			ID: id, Marker: itemMarker, view: v, prefix: prefix,
		})
	}
	return result, nil
}

func normalizeBlockData(raw []byte) []byte {
	trimmed := strings.TrimSpace(string(raw))
	if strings.HasPrefix(trimmed, `"`) {
		var inner string
		if json.Unmarshal([]byte(trimmed), &inner) == nil {
			return []byte(inner)
		}
	}
	return raw
}

func (item BlockItem) name(name string) string { return item.prefix + name }

func (item BlockItem) Editmode() bool { return item.view.Editmode() }

func (item BlockItem) Input(name string, options ...Options) template.HTML {
	return item.view.Input(item.name(name), options...)
}

func (item BlockItem) Textarea(name string, options ...Options) template.HTML {
	return item.view.Textarea(item.name(name), options...)
}

func (item BlockItem) Wysiwyg(name string, options ...Options) template.HTML {
	return item.view.Wysiwyg(item.name(name), options...)
}

func (item BlockItem) Custom(kind, name string, options ...Options) template.HTML {
	return item.view.Custom(kind, item.name(name), options...)
}

func (item BlockItem) Link(name string, options ...Options) template.HTML {
	return item.view.Link(item.name(name), options...)
}

func (item BlockItem) Image(name string, options ...Options) (template.HTML, error) {
	return item.view.Image(item.name(name), options...)
}

func (item BlockItem) Select(name string, options ...Options) template.HTML {
	return item.view.Select(item.name(name), options...)
}

func (item BlockItem) Checkbox(name string, options ...Options) (template.HTML, error) {
	return item.view.Checkbox(item.name(name), options...)
}

func (item BlockItem) Checked(name string) bool { return item.view.Checked(item.name(name)) }

func (item BlockItem) Value(name string) any { return item.view.Value(item.name(name)) }

func (item BlockItem) Table(name string, options ...Options) (template.HTML, error) {
	return item.view.Table(item.name(name), options...)
}

func (item BlockItem) TableData(name string) ([][]string, error) {
	return item.view.TableData(item.name(name))
}

func (item BlockItem) Numeric(name string, options ...Options) (template.HTML, error) {
	return item.view.Numeric(item.name(name), options...)
}

func (item BlockItem) Date(name string, options ...Options) (template.HTML, error) {
	return item.view.Date(item.name(name), options...)
}

func (item BlockItem) PDF(name string, options ...Options) (template.HTML, error) {
	return item.view.PDF(item.name(name), options...)
}

func (item BlockItem) Video(name string, options ...Options) (template.HTML, error) {
	return item.view.Video(item.name(name), options...)
}

func (item BlockItem) Snippet(name string, options ...Options) (template.HTML, error) {
	return item.view.Snippet(item.name(name), options...)
}

func (item BlockItem) Renderlet(name string, options ...Options) (template.HTML, error) {
	return item.view.Renderlet(item.name(name), options...)
}

func (item BlockItem) Relation(name string) (template.HTML, error) {
	return item.view.Relation(item.name(name))
}

func (item BlockItem) Relations(name string) (template.HTML, error) {
	return item.view.Relations(item.name(name))
}

func (item BlockItem) RelationValue(name string) (*core.EditableRelation, error) {
	return item.view.RelationValue(item.name(name))
}

func (item BlockItem) RelationsValues(name string) ([]core.EditableRelation, error) {
	return item.view.RelationsValues(item.name(name))
}

func (item BlockItem) Multiselect(name string, options ...Options) (template.HTML, error) {
	return item.view.Multiselect(item.name(name), options...)
}

func (item BlockItem) MultiselectValues(name string) ([]string, error) {
	return item.view.MultiselectValues(item.name(name))
}

func (item BlockItem) Area(name string) (template.HTML, error) {
	return item.view.Area(item.name(name))
}

func (item BlockItem) ScheduledBlock(name string) (template.HTML, error) {
	return item.view.ScheduledBlock(item.name(name))
}
