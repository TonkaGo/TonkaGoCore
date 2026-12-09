package render

import (
	"context"
	"fmt"
	"html/template"
	"strconv"

	"github.com/tonkago/tonkago/internal/core"
)

// Snippet places a referenced snippet as read-only content in edit mode.
func (v *DocumentView) Snippet(name string, options ...Options) (template.HTML, error) {
	if err := validateEditableOptions(options, "class"); err != nil {
		return "", err
	}
	class := ""
	if raw := v.option(options, "class"); raw != nil {
		var ok bool
		class, ok = raw.(string)
		if !ok {
			return "", fmt.Errorf("snippet %q: class must be a string", name)
		}
	}
	id := ""
	if editable, exists := v.editables[name]; exists {
		if editable.Type != core.EditableTypeSnippet {
			return "", fmt.Errorf("snippet %q: stored editable has type %q", name, editable.Type)
		}
		var err error
		id, err = core.EditableReferenceID(editable.Data, "document_id")
		if err != nil {
			return "", fmt.Errorf("snippet %q: %w", name, err)
		}
	}
	content := template.HTML("")
	if id != "" {
		if v.snippetRenderer == nil {
			return "", fmt.Errorf("snippet %q: renderer unavailable", name)
		}
		var err error
		content, err = v.snippetRenderer(id)
		if err != nil {
			return "", fmt.Errorf("snippet %q: %w", name, err)
		}
	}
	if !v.editmode {
		return content, nil
	}
	attrs := ""
	if class != "" {
		attrs = ` class="` + template.HTMLEscapeString(class) + `"`
	}
	return template.HTML(`<div data-tonkago-editable="` + template.HTMLEscapeString(name) +
		`" data-tonkago-type="core/snippet" data-tonkago-value="` + id + `"` + attrs + `>` +
		string(content) + `</div>`), nil
}

// SnippetLoader resolves one authorized or publicly available snippet.
type SnippetLoader func(context.Context, int64) (*core.Document, []core.DocumentEditable, error)

// PrepareSnippets resolves and bounds the complete snippet graph before the
// layout head is rendered, so its brick assets are available in the head.
func PrepareSnippets(root *DocumentView, rootID int64, engine *TemplateEngine, data map[string]any, load SnippetLoader) (bool, error) {
	if load == nil || engine == nil {
		return false, fmt.Errorf("snippet dependencies unavailable")
	}
	type node struct {
		document *core.Document
		view     *DocumentView
		height   int
	}
	nodes := make(map[int64]node)
	active := map[int64]bool{rootID: true}
	discovered := 0
	var prepare func(*DocumentView, int) (int, error)
	prepare = func(view *DocumentView, depth int) (int, error) {
		if depth > 16 {
			return 0, fmt.Errorf("snippet nesting exceeds 16 levels")
		}
		height := 0
		for _, editable := range view.editables {
			if editable.Type != core.EditableTypeSnippet {
				continue
			}
			rawID, err := core.EditableReferenceID(editable.Data, "document_id")
			if err != nil {
				return 0, fmt.Errorf("snippet %q: %w", editable.Name, err)
			}
			if rawID == "" {
				continue
			}
			id, err := strconv.ParseInt(rawID, 10, 64)
			if err != nil {
				return 0, fmt.Errorf("parse snippet ID: %w", err)
			}
			if active[id] {
				return 0, fmt.Errorf("recursive snippet reference %d", id)
			}
			if existing, found := nodes[id]; found {
				if depth+1+existing.height > 16 {
					return 0, fmt.Errorf("snippet nesting exceeds 16 levels")
				}
				if existing.height+1 > height {
					height = existing.height + 1
				}
				continue
			}
			if discovered >= 128 {
				return 0, fmt.Errorf("snippet count exceeds 128")
			}
			discovered++
			document, editables, err := load(view.ctx, id)
			if err != nil {
				return 0, fmt.Errorf("load snippet %d: %w", id, err)
			}
			if document == nil || document.Type != core.DocumentTypeSnippet {
				return 0, fmt.Errorf("snippet %d not found", id)
			}
			child := NewDocumentView(view.ctx, editables, view.bricks, view.types, view.assetFor, false, view.objects)
			child.assetFolderImages = view.assetFolderImages
			child.responsiveSources = view.responsiveSources
			active[id] = true
			childHeight, err := prepare(child, depth+1)
			if err != nil {
				return 0, err
			}
			delete(active, id)
			nodes[id] = node{document: document, view: child, height: childHeight}
			if childHeight+1 > height {
				height = childHeight + 1
			}
			for _, key := range child.usedBricks {
				root.trackBrick(*child.brickAssets[key])
			}
		}
		return height, nil
	}
	if _, err := prepare(root, 0); err != nil {
		return false, err
	}
	renderSnippet := func(id string) (template.HTML, error) {
		number, err := strconv.ParseInt(id, 10, 64)
		if err != nil {
			return "", fmt.Errorf("parse snippet ID: %w", err)
		}
		entry, found := nodes[number]
		if !found {
			return "", fmt.Errorf("snippet %d was not prepared", number)
		}
		childData := make(map[string]any, len(data))
		for key, value := range data {
			childData[key] = value
		}
		document := entry.document
		childData["Document"] = map[string]any{
			"ID": document.ID, "Path": document.Path, "Title": document.SeoTitle,
			"NavName": document.NavName, "Language": document.Language, "Published": document.Published,
		}
		childData["Doc"] = entry.view
		childData["Editmode"] = false
		name := document.Template
		if name == "" {
			name = "site/pages/default.html"
		}
		html, err := engine.RenderContent(name, childData)
		if err != nil {
			return "", err
		}
		return template.HTML(html), nil
	}
	root.snippetRenderer = renderSnippet
	for _, entry := range nodes {
		entry.view.snippetRenderer = renderSnippet
	}
	return len(nodes) > 0, nil
}
