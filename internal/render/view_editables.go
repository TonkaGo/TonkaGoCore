// DocumentView is the template-facing API of a document render
// (ARCHITECTURE.md §6.2): page templates place editables and areas
// freely, editor-style — {{ .Doc.Editable.Input "headline" }}, {{ .Doc.Editable.Area
// "content" }} — with options (placeholder, class, thumbnail, store).
// In editmode (studio preview) every placement renders a marker the
// studio can attach inputs and drop targets to; the public render is
// one pass of plain HTML.
package render

import (
	"encoding/json"
	"fmt"
	"html/template"
	"net/url"
	"slices"
	"strconv"
	"strings"

	"github.com/TonkaGo/TonkaGoCore/internal/core"
	"github.com/TonkaGo/TonkaGoCore/internal/editables"
)

// stored returns the data map of one editable row (empty when unset).
// Rows stored by older builds carry doubly-encoded JSON strings; they
// are unwrapped here so renders stay stable.
func (v *DocumentView) stored(name string) map[string]any {
	editable, ok := v.editables[name]
	if !ok || len(editable.Data) == 0 {
		return map[string]any{}
	}
	data := decodeEditableJSON(editable.Data)
	if data == nil {
		return map[string]any{}
	}
	return data
}

func decodeEditableJSON(raw []byte) map[string]any {
	trimmed := strings.TrimSpace(string(raw))
	if strings.HasPrefix(trimmed, `"`) {
		var inner string
		if err := json.Unmarshal([]byte(trimmed), &inner); err == nil && json.Valid([]byte(inner)) {
			trimmed = inner
		}
	}
	var data map[string]any
	if err := json.Unmarshal([]byte(trimmed), &data); err != nil {
		return nil
	}
	return data
}

// renderTyped renders one placement through the editable type registry
// and wraps it in the editmode marker when needed. Unset editables
// render nothing in the frontend; in editmode they render an empty
// marker so the studio can attach an input.
func (v *DocumentView) renderTyped(kind, name string, options []Options, extra ...string) template.HTML {
	data := v.stored(name)
	editable, stored := v.editables[name]
	if stored && !sameEditableType(editable.Type, kind) {
		// The save-time reference checks depend on the stored type: a
		// row saved as "input" carrying {object_id} must not resolve
		// when the template places a renderlet under that name.
		stored, data = false, map[string]any{}
	}
	if !stored && !v.editmode {
		return ""
	}
	if v.editmode && typeOf(kind) == "core/table" && len(data) == 0 {
		// The studio table editor starts from the stored matrix.
		data = map[string]any{"data": []any{}}
	}
	if !v.editmode && !hasStoredContent(data) {
		// An empty editable is invisible to readers and in the read-only preview.
		return ""
	}
	attrs := `data-tonkago-editable="` + template.HTMLEscapeString(name) + `" data-tonkago-type="` + strings.ToLower(kind) + `"`
	// Disk-loaded editable types declare their studio widget; the
	// iframe editor consults the attribute for unknown types.
	if registryKey := typeOf(kind); registryKey != "" {
		if definition, ok := v.types.Type(registryKey); ok && definition.EditorKind != "" {
			attrs += ` data-tonkago-editor-kind="` + template.HTMLEscapeString(definition.EditorKind) + `"`
		}
	}
	for _, attribute := range extra {
		attrs += " " + attribute
	}
	if value, ok := data["text"]; ok {
		text, _ := value.(string)
		attrs += ` data-tonkago-value="` + template.HTMLEscapeString(text) + `"`
	} else if value, ok := data["value"]; ok && value != nil {
		// Numeric/date widgets seed their initial value from the
		// marker attribute (their stored shape is {value: ...}).
		attrs += ` data-tonkago-value="` + template.HTMLEscapeString(editables.PlainNumber(value)) + `"`
	} else if strings.EqualFold(kind, "core/video") || strings.EqualFold(kind, "core/pdf") {
		// Video/pdf widgets seed their initial asset id from the
		// marker attribute (stored shape is {asset_id: ...}).
		if value := data["asset_id"]; value != nil {
			attrs += ` data-tonkago-value="` + template.HTMLEscapeString(fmt.Sprint(value)) + `"`
		}
	} else if strings.EqualFold(kind, "core/snippet") {
		// The snippet widget seeds its initial document id from the
		// marker attribute (stored shape is {document_id: ...}).
		if value := data["document_id"]; value != nil {
			attrs += ` data-tonkago-value="` + template.HTMLEscapeString(fmt.Sprint(value)) + `"`
		}
	} else if strings.EqualFold(kind, "core/renderlet") {
		// The renderlet widget seeds its initial element id from the
		// marker attribute ({document_id: ...} or {object_id: ...}).
		if value := data["document_id"]; value != nil {
			attrs += ` data-tonkago-value="` + template.HTMLEscapeString(fmt.Sprint(value)) + `"`
		} else if value := data["object_id"]; value != nil {
			attrs += ` data-tonkago-value="` + template.HTMLEscapeString(fmt.Sprint(value)) + `"`
		}
	}
	if len(data) > 0 {
		// Relation/block widgets seed their initial state from the
		// whole stored object in this attribute.
		if raw, err := json.Marshal(data); err == nil {
			attrs += ` data-tonkago-data="` + template.HTMLEscapeString(string(raw)) + `"`
		}
	}
	if placeholder := v.optionString(options, "placeholder"); placeholder != "" {
		attrs += ` data-tonkago-placeholder="` + template.HTMLEscapeString(placeholder) + `"`
	}
	render := v.types.Render
	if v.editmode {
		// Templates branch on .editmode (e.g. multiselect select only
		// in editmode, text publicly; checkbox enabled only there).
		render = v.types.RenderEditable
	}
	switch typeOf(kind) {
	case "core/table":
		data = withValue(data, "data", tableRows(data["data"]))
	case "core/multiselect":
		values := textList(data["values"])
		data = withValue(data, "values", values)
		data["choices"] = v.choices(options, values)
	}
	if typeOf(kind) == "core/video" && v.videoThumbSources != nil {
		// Responsive renditions + poster for the seeded "poster"
		// config, like the VideoThumbnail helper: <source media>
		// per device class, falling back to the original file.
		if id, err := strconv.ParseInt(stringOf(data["asset_id"]), 10, 64); err == nil && id >= 1 {
			if sources, poster, serr := v.videoThumbSources(v.ctx, id, "poster"); serr == nil && (len(sources) > 0 || poster != "") {
				enriched := make(map[string]any, len(data)+2)
				for key, value := range data {
					enriched[key] = value
				}
				enriched["video_sources"] = sources
				enriched["poster_url"] = poster
				data = enriched
			}
		}
	}
	if (typeOf(kind) == "core/snippet" || typeOf(kind) == "core/renderlet") && v.snippetResolver != nil {
		resolvedKind, resolvedID := "", int64(-1)
		if docID := stringOf(data["document_id"]); docID != "" {
			if parsed, err := strconv.ParseInt(docID, 10, 64); err == nil {
				resolvedKind, resolvedID = "document", parsed
			}
		} else if objID := stringOf(data["object_id"]); objID != "" {
			if parsed, err := strconv.ParseInt(objID, 10, 64); err == nil {
				resolvedKind, resolvedID = "object", parsed
			}
		}
		if resolvedID >= 1 {
			if html, found, err := v.snippetResolver(v.ctx, resolvedKind, resolvedID); err == nil && found {
				if !v.editmode {
					return template.HTML(html)
				}
				return template.HTML("<span " + attrs + ">" + html + "</span>")
			}
		}
	}
	// Relation editables render only their editmode placeholder;
	// templates loop the resolved targets themselves via
	// .Doc.Editable.Relation(s) (no backend link list).
	// Videos and PDFs use their original file: their asset_url is the
	// content URL, not a thumbnail (public and preview alike).
	assetVariant := ""
	if key := typeOf(kind); key == "core/video" || key == "core/pdf" {
		assetVariant = AssetContentURL
	}
	rendered := render(typeOf(kind), data, func(assetID string) string {
		return v.assetFor(assetID, assetVariant)
	})
	if !v.editmode {
		return template.HTML(rendered)
	}
	return template.HTML("<span " + attrs + ">" + rendered + "</span>")
}

// parseRelationTarget reads one {type,id} reference from stored data.
func parseRelationTarget(raw any) (string, int64, bool) {
	target, ok := raw.(map[string]any)
	if !ok {
		return "", 0, false
	}
	targetType := stringOf(target["type"])
	var id int64
	switch typed := target["id"].(type) {
	case json.Number:
		parsed, err := typed.Int64()
		if err != nil {
			return "", 0, false
		}
		id = parsed
	case float64:
		id = int64(typed)
	case int64:
		id = typed
	case string:
		parsed, err := strconv.ParseInt(strings.TrimSpace(typed), 10, 64)
		if err != nil {
			return "", 0, false
		}
		id = parsed
	default:
		return "", 0, false
	}
	if targetType == "" || id < 1 {
		return "", 0, false
	}
	return targetType, id, true
}

// TemplateReference is one resolved relation target for templates:
// a single relation is used directly ({{ $rel := .Doc.Editable.Relation "x" }}),
// multiple relations loop ({{ range .Doc.Editable.Relations "x" }}).
// The backend no longer renders relation link lists; templates own
// the markup.
type TemplateReference struct {
	Type      string            `json:"type"`
	ID        int64             `json:"id"`
	Key       string            `json:"key"`
	Path      string            `json:"path"`
	Label     string            `json:"label"`
	Published bool              `json:"published"`
	Document  *TemplateDocument `json:"document,omitempty"`
	Asset     *TemplateAsset    `json:"asset,omitempty"`
	Object    *ObjectEntry      `json:"object,omitempty"`
}

func (v *DocumentView) resolveReference(targetType string, id int64) (*TemplateReference, bool) {
	switch targetType {
	case core.RelationTargetDocument:
		if v.documentLookup == nil {
			return nil, false
		}
		document, err := v.documentLookup(v.ctx, id)
		if err != nil || document == nil || document.Type == core.DocumentTypeFolder {
			return nil, false
		}
		label := document.SeoTitle
		if label == "" {
			label = document.NavName
		}
		if label == "" {
			label = document.Path
		}
		resolved := v.templateDocument(document)
		return &TemplateReference{Type: targetType, ID: id, Key: document.Key, Path: document.Path, Label: label, Published: document.Published, Document: &resolved}, true
	case core.RelationTargetAsset:
		if v.assetLookup == nil {
			return nil, false
		}
		asset, err := v.assetLookup(v.ctx, id)
		if err != nil || asset == nil || asset.Type == core.AssetTypeFolder {
			return nil, false
		}
		item, err := v.templateAsset(*asset)
		if err != nil {
			return nil, false
		}
		return &TemplateReference{Type: targetType, ID: id, Key: asset.Filename, Path: asset.Path, Label: asset.Path, Asset: &item}, true
	case core.RelationTargetObject:
		entry := v.objectByID(id)
		if entry == nil || entry.ClassKey == "" {
			return nil, false
		}
		return &TemplateReference{Type: targetType, ID: id, Key: entry.Key, Path: entry.Path, Label: entry.Path, Published: entry.Published, Object: entry}, true
	}
	return nil, false
}

func (v *DocumentView) referencesFromData(data map[string]any, multiple bool) []TemplateReference {
	var raws []any
	if multiple {
		raws, _ = data["values"].([]any)
	} else if value, ok := data["value"]; ok && value != nil {
		raws = []any{value}
	}
	result := make([]TemplateReference, 0, len(raws))
	for _, raw := range raws {
		targetType, id, ok := parseRelationTarget(raw)
		if !ok {
			continue
		}
		if ref, resolved := v.resolveReference(targetType, id); resolved {
			result = append(result, *ref)
		}
	}
	return result
}

// relationRefs resolves the targets of a relation(s) editable by name.
func (v *DocumentView) relationRefs(name string) ([]TemplateReference, error) {
	editable, ok := v.editables[name]
	// Only rows saved as relations (or untyped rows, checked by shape)
	// had their targets authorized.
	if !ok || (editable.Type != "" && editable.Type != "core/relation" && editable.Type != "core/relations") {
		return nil, nil
	}
	data := decodeEditableJSON(editable.Data)
	if data == nil {
		return nil, nil
	}
	return v.referencesFromData(data, editable.Type == "core/relations"), nil
}

// relationRef resolves the first target of a single relation editable.
func (v *DocumentView) relationRef(name string) (*TemplateReference, error) {
	refs, err := v.relationRefs(name)
	if err != nil || len(refs) == 0 {
		return nil, err
	}
	return &refs[0], nil
}

// relationRefs resolves the targets of a brick relation/relations field.
func (b *BrickDocumentView) relationRefs(name string) ([]TemplateReference, error) {
	raw := b.data[name]
	var raws []any
	switch typed := raw.(type) {
	case map[string]any:
		if inner, ok := typed["value"].(map[string]any); ok {
			raws = []any{inner}
		} else {
			raws = []any{typed}
		}
	case []any:
		raws = typed
	default:
		return nil, nil
	}
	result := make([]TemplateReference, 0, len(raws))
	for _, entry := range raws {
		targetType, id, ok := parseRelationTarget(entry)
		if !ok {
			continue
		}
		if ref, resolved := b.view.resolveReference(targetType, id); resolved {
			result = append(result, *ref)
		}
	}
	return result, nil
}

func (b *BrickDocumentView) relationRef(name string) (*TemplateReference, error) {
	refs, err := b.relationRefs(name)
	if err != nil || len(refs) == 0 {
		return nil, err
	}
	return &refs[0], nil
}

// sameEditableType compares a stored editable type with the kind the
// template places ("Input" ≙ "input", "core/select" ≙ "select"). Rows
// without a type (version snapshots, brick-scoped views) were checked
// by their data shape on save and match any kind.
func sameEditableType(stored, kind string) bool {
	if strings.TrimSpace(stored) == "" {
		return true
	}
	normalize := func(value string) string {
		return strings.TrimPrefix(strings.ToLower(strings.TrimSpace(value)), "core/")
	}
	return normalize(stored) == normalize(typeOf(kind))
}

// typeOf maps the template call to the registry type key.
func typeOf(kind string) string {
	switch kind {
	case "Input":
		return "input"
	case "Textarea":
		return "textarea"
	case "Wysiwyg":
		return "wysiwyg"
	case "Image":
		return "image"
	case "Link":
		return "link"
	default:
		return kind
	}
}

// Custom places an editable of any registry type by its kind key
// (e.g. a disk-loaded custom editable type) without a dedicated method
// (ARCHITECTURE.md §Erweiterbarkeit). The kind must match the registry
// key (lowercase identifiers); unknown kinds render as the registry
// fallback.
func (v *DocumentView) custom(kind, name string, options ...Options) template.HTML {
	return v.renderTyped(strings.ToLower(kind), name, options)
}

// Input places a one-line text editable.
func (v *DocumentView) input(name string, options ...Options) template.HTML {
	return v.renderTyped("Input", name, options)
}

// Textarea places a multi-line text editable.
func (v *DocumentView) textarea(name string, options ...Options) template.HTML {
	return v.renderTyped("Textarea", name, options)
}

// Wysiwyg places a formatted-text editable (HTML allowed).
func (v *DocumentView) wysiwyg(name string, options ...Options) (template.HTML, error) {
	if v.editmode {
		for _, set := range options {
			if toolbar, ok := set["toolbar"]; ok {
				encoded, err := json.Marshal(toolbar)
				if err != nil {
					return "", fmt.Errorf("wysiwyg %s toolbar: %w", name, err)
				}
				return v.renderTyped("Wysiwyg", name, options,
					`data-tonkago-toolbar="`+template.HTMLEscapeString(string(encoded))+`"`), nil
			}
		}
	}
	return v.renderTyped("Wysiwyg", name, options), nil
}

// Link places a link editable: frontend renders the anchor with the
// option's class.
func (v *DocumentView) link(name string, options ...Options) template.HTML {
	return v.renderLink(name, v.stored(name), options...)
}

func (v *DocumentView) renderLink(name string, stored map[string]any, options ...Options) template.HTML {
	data := linkAttributes(stored)
	if !v.editmode && !isSafeLinkTarget(stringOf(data["target"])) {
		// Empty, unpublished or broken targets render nothing for readers.
		return ""
	}
	if class := v.optionString(options, "class"); class != "" {
		data["class"] = strings.TrimSpace(class + " " + stringOf(data["class"]))
	}
	data["class"] = dedupeClasses(stringOf(data["class"]))
	rendered := v.types.Render("link", data, func(assetID string) string {
		return v.assetFor(assetID, "")
	})
	if !v.editmode {
		return template.HTML(rendered)
	}
	attrs := `data-tonkago-editable="` + template.HTMLEscapeString(name) + `" data-tonkago-type="link"` +
		` data-tonkago-value="` + template.HTMLEscapeString(stringOf(data["label"])) + `"` +
		` data-tonkago-target="` + template.HTMLEscapeString(stringOf(data["target"])) + `"` +
		` data-tonkago-class="` + template.HTMLEscapeString(v.optionString(options, "class")) + `"`
	if payload, err := json.Marshal(data); err == nil {
		attrs += ` data-tonkago-data="` + template.HTMLEscapeString(string(payload)) + `"`
	}
	return template.HTML("<span " + attrs + ">" + rendered + "</span>")
}

// hasStoredContent reports whether an editable holds something a reader
// can see. Empty strings, nil and empty collections are empty; numbers and
// booleans count as content.
func hasStoredContent(data map[string]any) bool {
	for _, value := range data {
		switch typed := value.(type) {
		case nil:
			continue
		case string:
			if strings.TrimSpace(typed) != "" {
				return true
			}
		case []any:
			if len(typed) > 0 {
				return true
			}
		case map[string]any:
			if len(typed) > 0 {
				return true
			}
		default:
			return true
		}
	}
	return false
}

// isSafeLinkTarget mirrors the studio-side link validation: only
// site-relative paths, http(s) absolute URLs and mailto/tel render
// as hrefs; anything else (javascript:, data:, whitespace) renders
// empty so stored payloads cannot smuggle script URLs into pages.
func isSafeLinkTarget(text string) bool {
	text = strings.TrimSpace(text)
	if text == "" || len(text) > 2048 {
		return false
	}
	for _, r := range text {
		if r <= 32 || r == 127 {
			return false
		}
	}
	if strings.HasPrefix(text, "/") {
		parsed, err := url.Parse(text)
		return err == nil && parsed.Scheme == ""
	}
	parsed, err := url.Parse(text)
	if err != nil {
		return false
	}
	switch parsed.Scheme {
	case "mailto", "tel":
		return parsed.Path != ""
	case "http", "https":
		return parsed.Host != ""
	}
	return false
}

// linkAttributes copies the stored link data and keeps only valid values
// for the optional anchor attributes.
func linkAttributes(stored map[string]any) map[string]any {
	data := make(map[string]any, len(stored))
	for key, value := range stored {
		data[key] = value
	}
	if target := stringOf(data["target"]); target != "" && !isSafeLinkTarget(target) {
		delete(data, "target")
	}
	if window := stringOf(data["window"]); window != "_blank" && window != "_self" && window != "_parent" && window != "_top" {
		delete(data, "window")
	}
	if tabindex := stringOf(data["tabindex"]); tabindex != "" {
		if _, err := strconv.Atoi(tabindex); err != nil {
			delete(data, "tabindex")
		}
	}
	if len([]rune(stringOf(data["accesskey"]))) > 1 {
		delete(data, "accesskey")
	}
	for _, key := range []string{"parameters", "anchor"} {
		data[key] = strings.TrimLeft(stringOf(data[key]), "?#")
	}
	href := stringOf(data["target"])
	if parameters := stringOf(data["parameters"]); parameters != "" {
		href += "?" + parameters
	}
	if anchor := stringOf(data["anchor"]); anchor != "" {
		href += "#" + anchor
	}
	data["href"] = href
	return data
}

// LinkData is the resolved link payload for custom template markup
// (buttons, linked images): templates build their own anchor from
// URL/Text/Title/Target instead of using the backend-rendered link.
// Empty is true when no usable target is stored.
type LinkData struct {
	URL       string `json:"url"`
	Text      string `json:"text"`
	Title     string `json:"title"`
	Target    string `json:"target"`
	Blank     bool   `json:"blank"`
	Rel       string `json:"rel"`
	Params    string `json:"parameters,omitempty"`
	Anchor    string `json:"anchor,omitempty"`
	AccessKey string `json:"accesskey,omitempty"`
	TabIndex  string `json:"tabindex,omitempty"`
	Class     string `json:"class,omitempty"`
	Empty     bool   `json:"empty"`
}

func linkDataFromStored(stored map[string]any) LinkData {
	data := linkAttributes(stored)
	window := stringOf(data["window"])
	rel := stringOf(data["rel"])
	if window == "_blank" && rel == "" {
		rel = "noopener"
	}
	href := stringOf(data["href"])
	return LinkData{
		URL:       href,
		Text:      stringOf(data["label"]),
		Title:     stringOf(data["title"]),
		Target:    window,
		Blank:     window == "_blank",
		Rel:       rel,
		Params:    stringOf(data["parameters"]),
		Anchor:    stringOf(data["anchor"]),
		AccessKey: stringOf(data["accesskey"]),
		TabIndex:  stringOf(data["tabindex"]),
		Class:     stringOf(data["class"]),
		Empty:     href == "",
	}
}

func (v *DocumentView) linkData(name string) LinkData {
	return linkDataFromStored(v.stored(name))
}

func (b *BrickDocumentView) linkData(name string) LinkData {
	stored, _ := b.data[name].(map[string]any)
	if stored == nil {
		stored = b.data
	}
	return linkDataFromStored(stored)
}

func wrapLinkedImage(image template.HTML, editmode bool, data LinkData) template.HTML {
	if editmode || data.Empty {
		return image
	}
	attrs := ` href="` + template.HTMLEscapeString(data.URL) + `"`
	if data.Target != "" {
		attrs += ` target="` + template.HTMLEscapeString(data.Target) + `"`
	}
	if data.Rel != "" {
		attrs += ` rel="` + template.HTMLEscapeString(data.Rel) + `"`
	}
	if data.Title != "" {
		attrs += ` title="` + template.HTMLEscapeString(data.Title) + `"`
	}
	return template.HTML("<a" + attrs + ">" + string(image) + "</a>")
}

// Input places a brick text field using the shared input renderer.
func (b *BrickDocumentView) input(name string, options ...Options) (template.HTML, error) {
	view, err := b.textView(name)
	if err != nil {
		return "", err
	}
	return view.input(name, options...), nil
}

// Textarea places a brick text field using the shared textarea renderer.
func (b *BrickDocumentView) textarea(name string, options ...Options) (template.HTML, error) {
	view, err := b.textView(name)
	if err != nil {
		return "", err
	}
	return view.textarea(name, options...), nil
}

// Wysiwyg places a brick text field using the shared WYSIWYG renderer.
func (b *BrickDocumentView) wysiwyg(name string, options ...Options) (template.HTML, error) {
	view, err := b.textView(name)
	if err != nil {
		return "", err
	}
	return view.wysiwyg(name, options...)
}

// Select places a choice editable using the same options as a page.
func (b *BrickDocumentView) selectBox(name string, options ...Options) (template.HTML, error) {
	view, err := b.textView(name)
	if err != nil {
		return "", err
	}
	return view.selectBox(name, options...), nil
}

// Value returns the value of a brick field.
func (b *BrickDocumentView) value(name string) any {
	return b.data[name]
}

// Custom places a registered editable with its own named data payload.
func (b *BrickDocumentView) custom(kind, name string, options ...Options) (template.HTML, error) {
	view := *b.view
	view.editables = make(map[string]core.DocumentEditable)
	storage := "object"
	if flat, _ := b.view.option(options, "flat").(bool); flat {
		// Flat bricks keep the editable's keys directly in the brick data
		// (like image bricks with asset_id), so the whole data is the value.
		storage = "flat"
		flatData := make(map[string]any, len(b.data))
		for key, value := range b.data {
			flatData[key] = value
		}
		// Bricks written before the studio kept flat keys stored the value
		// nested once ({asset_id: {asset_id: "20"}}); read it as the value.
		if nested, ok := flatData[name].(map[string]any); ok {
			if inner, found := nested[name]; found {
				flatData[name] = inner
			}
		}
		encoded, err := json.Marshal(flatData)
		if err != nil {
			return "", fmt.Errorf("brick editable %q: %w", name, err)
		}
		view.editables[name] = core.DocumentEditable{Name: name, Data: encoded}
		return brickStorageMarker(view.custom(kind, name, options...), storage, b.view.editmode), nil
	}
	if value, ok := b.data[name]; ok {
		data, isObject := value.(map[string]any)
		if !isObject {
			data = map[string]any{"text": value}
		}
		encoded, err := json.Marshal(data)
		if err != nil {
			return "", fmt.Errorf("brick editable %q: %w", name, err)
		}
		view.editables[name] = core.DocumentEditable{Name: name, Data: encoded}
	}
	return brickStorageMarker(view.custom(kind, name, options...), storage, b.view.editmode), nil
}

// Link places a link from the named brick field. The flat option supports
// existing bricks whose link properties are stored directly in brick data.
func (b *BrickDocumentView) link(name string, options ...Options) template.HTML {
	data, _ := b.data[name].(map[string]any)
	flat, _ := b.view.option(options, "flat").(bool)
	if flat {
		data = b.data
	}
	storage := "object"
	if flat {
		storage = "flat"
	}
	return brickStorageMarker(b.view.renderLink(name, data, options...), storage, b.view.editmode)
}

// Select places a choice editable: in editmode a native select built
// from the "store" option (list of [value, label] pairs, "defaultValue"
// preselected); in the frontend nothing is rendered — read the value
// with {{ .Doc.Editable.Value "name" }}.
func (v *DocumentView) selectBox(name string, options ...Options) template.HTML {
	if !v.editmode {
		return ""
	}
	data := v.stored(name)
	current := stringOf(data["text"])
	if current == "" {
		current = v.optionString(options, "defaultValue")
	}
	var builder strings.Builder
	builder.WriteString(`<select data-tonkago-editable="` + template.HTMLEscapeString(name) + `" data-tonkago-type="select" data-tonkago-value="` + template.HTMLEscapeString(current) + `">`)
	for _, choice := range v.storeChoices(options) {
		selected := ""
		if choice.Value == current {
			selected = " selected"
		}
		builder.WriteString(`<option value="` + template.HTMLEscapeString(choice.Value) + `"` + selected + `>` + template.HTMLEscapeString(choice.Label) + `</option>`)
	}
	builder.WriteString(`</select>`)
	return template.HTML(builder.String())
}

// Choice is one entry of a multiselect in edit mode.
type Choice struct {
	Value, Label string
	Selected     bool
}

// storeChoices reads the "store" option, a list of [value, label] pairs.
func (v *DocumentView) storeChoices(options []Options) []Choice {
	store, _ := v.option(options, "store").([]any)
	choices := make([]Choice, 0, len(store))
	for _, pair := range store {
		items, ok := pair.([]any)
		if !ok || len(items) == 0 {
			continue
		}
		choice := Choice{Value: stringOf(items[0])}
		choice.Label = choice.Value
		if len(items) > 1 {
			choice.Label = stringOf(items[1])
		}
		choices = append(choices, choice)
	}
	return choices
}

// choices marks the selected entries of the store. Stored values that the
// store no longer has stay selectable, so editing does not drop them.
func (v *DocumentView) choices(options []Options, values []string) []Choice {
	choices := v.storeChoices(options)
	known := make(map[string]bool, len(choices))
	for i := range choices {
		choices[i].Selected = slices.Contains(values, choices[i].Value)
		known[choices[i].Value] = true
	}
	for _, value := range values {
		if !known[value] {
			known[value] = true
			choices = append(choices, Choice{Value: value, Label: value, Selected: true})
		}
	}
	return choices
}

// withValue copies stored data with one replaced value.
func withValue(data map[string]any, key string, value any) map[string]any {
	copied := make(map[string]any, len(data)+2)
	for name, stored := range data {
		copied[name] = stored
	}
	copied[key] = value
	return copied
}

// textList reads a stored list of texts.
func textList(raw any) []string {
	items, _ := raw.([]any)
	texts := make([]string, 0, len(items))
	for _, item := range items {
		if text, ok := item.(string); ok {
			texts = append(texts, text)
		}
	}
	return texts
}

// tableRows reads the stored matrix of a table.
func tableRows(raw any) [][]string {
	items, _ := raw.([]any)
	rows := make([][]string, 0, len(items))
	for _, item := range items {
		rows = append(rows, textList(item))
	}
	return rows
}

// value returns the stored value of one editable for conditions and own
// markup: the text of text fields and selects, true or false of a
// checkbox, the date, the number or the list of a multiselect.
func (v *DocumentView) value(name string) any {
	data := v.stored(name)
	if text, ok := data["text"]; ok {
		return text
	}
	if checked, ok := data["checked"]; ok {
		return checked == true
	}
	switch value := data["value"].(type) {
	case string, float64:
		return value // a relation keeps its {type, id} for Relation
	}
	if texts := textList(data["values"]); len(texts) > 0 {
		return texts
	}
	return nil
}
