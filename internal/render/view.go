// DocumentView is the template-facing API of a document render
// (ARCHITECTURE.md §6.2): page templates place editables and areas
// freely, editor-style — {{ .Doc.Input "headline" }}, {{ .Doc.Area
// "content" }} — with options (placeholder, class, thumbnail, store).
// In editmode (studio preview) every placement renders a marker the
// studio can attach inputs and drop targets to; the public render is
// one pass of plain HTML.
package render

import (
	"context"
	"encoding/json"
	"fmt"
	"html/template"
	"strconv"
	"strings"
	"time"

	"github.com/tonkago/tonkago/internal/core"
	"github.com/tonkago/tonkago/internal/editables"
)

// AssetURL builds the URL for one asset, optionally through a named
// thumbnail config ("" = full size for the context).
type AssetURL func(assetID, thumbnail string) string

// ObjectLister is the read API the template object placements use
// (implemented by the object service).
type ObjectLister interface {
	ListForTemplate(ctx context.Context, filter core.ObjectListFilter) (core.ObjectListPage, error)
	ObjectForTemplate(ctx context.Context, id *int64, path string) (*core.ObjectSummary, error)
}

// DocumentView carries the document's editables plus the extension
// registries into the template.
type DocumentView struct {
	editables         map[string]core.DocumentEditable
	bricks            *editables.Registry
	types             *editables.Registry
	assetFor          AssetURL
	editmode          bool
	objects           ObjectLister
	ctx               context.Context
	assetFolderImages func(context.Context, int64) ([]int64, error)
	responsiveSources func(context.Context, string, string) (AssetSources, error)
	usedBricks        []string
	seenBricks        map[string]bool
	brickAssets       map[string]*core.BrickType
	snippetRenderer   func(string) (template.HTML, error)
	renderletRenderer func(string, map[string]any) (template.HTML, error)
}

// trackBrick records one used brick type for the asset collection.
func (v *DocumentView) trackBrick(definition core.BrickType) {
	if len(definition.CSS) == 0 && len(definition.Scripts) == 0 {
		return
	}
	if v.seenBricks == nil {
		v.seenBricks = map[string]bool{}
		v.brickAssets = map[string]*core.BrickType{}
	}
	if v.seenBricks[definition.Key] {
		return
	}
	v.seenBricks[definition.Key] = true
	v.usedBricks = append(v.usedBricks, definition.Key)
	v.brickAssets[definition.Key] = &definition
}

// brickAssetURLs collects one asset list in order of use.
func (v *DocumentView) brickAssetURLs(files func(core.BrickType) []string) []string {
	if v.brickAssets == nil {
		return nil
	}
	urls := make([]string, 0, len(v.usedBricks))
	seen := map[string]bool{}
	for _, key := range v.usedBricks {
		definition := v.brickAssets[key]
		for _, file := range files(*definition) {
			url := "/brick-assets/" + key + "/" + file
			if !seen[url] {
				seen[url] = true
				urls = append(urls, url)
			}
		}
	}
	return urls
}

// BrickCSS returns the /brick-assets/{key}/{file} URLs of the css files
// declared by the brick types used on this page (order of use).
func (v *DocumentView) BrickCSS() []string {
	return v.brickAssetURLs(func(t core.BrickType) []string { return t.CSS })
}

// BrickScripts returns the script URLs declared by the used brick types.
func (v *DocumentView) BrickScripts() []string {
	return v.brickAssetURLs(func(t core.BrickType) []string { return t.Scripts })
}

type AssetSources struct {
	SrcSet  string
	Sources []editables.AssetSource
}

// SetResponsiveAssetSources provides authorized responsive thumbnail URLs.
func (v *DocumentView) SetResponsiveAssetSources(lookup func(context.Context, string, string) (AssetSources, error)) {
	v.responsiveSources = lookup
}

// SetAssetFolderImages supplies the context-specific, authorized asset lookup.
func (v *DocumentView) SetAssetFolderImages(lookup func(context.Context, int64) ([]int64, error)) {
	v.assetFolderImages = lookup
}

func (v *DocumentView) SetRenderletRenderer(renderer func(string, map[string]any) (template.HTML, error)) {
	v.renderletRenderer = renderer
}

// NewDocumentView builds the view; editmode markers are only rendered
// when editmode is true.
func NewDocumentView(ctx context.Context, editables []core.DocumentEditable, bricksReg, typesReg *editables.Registry, assetFor AssetURL, editmode bool, objects ObjectLister) *DocumentView {
	byName := make(map[string]core.DocumentEditable, len(editables))
	for _, editable := range editables {
		byName[editable.Name] = editable
	}
	view := &DocumentView{
		editables: byName,
		bricks:    bricksReg,
		types:     typesReg,
		assetFor:  assetFor,
		editmode:  editmode,
		objects:   objects,
		ctx:       ctx,
	}
	// Collect the brick asset declarations of the used brick types up
	// front: theme layouts emit the lists in the <head>, before the
	// areas render.
	if bricksReg != nil {
		for name, editable := range byName {
			if !strings.HasPrefix(name, "areas:") {
				continue
			}
			if data := decodeEditableJSON(editable.Data); data != nil {
				if bricks, ok := data["bricks"].([]any); ok {
					for _, item := range bricks {
						brick, _ := item.(map[string]any)
						key, _ := brick["type"].(string)
						if definition, ok := bricksReg.Type(key); ok {
							view.trackBrick(definition)
						}
					}
				}
			}
		}
	}
	return view
}

// Options is the options dict passed by templates (dict "...").
type Options map[string]any

func (v *DocumentView) option(options []Options, key string) any {
	for _, set := range options {
		if value, ok := set[key]; ok {
			return value
		}
	}
	return nil
}

func (v *DocumentView) optionString(options []Options, key string) string {
	value, _ := v.option(options, key).(string)
	return value
}

// Editmode reports whether the render is a studio preview.
func (v *DocumentView) Editmode() bool { return v.editmode }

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
	_, stored := v.editables[name]
	if !stored && !v.editmode {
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
	}
	if placeholder := v.optionString(options, "placeholder"); placeholder != "" {
		attrs += ` data-tonkago-placeholder="` + template.HTMLEscapeString(placeholder) + `"`
	}
	if typeOf(kind) == "wysiwyg" {
		delete(data, "tonkago_marker")
		if v.editmode {
			data["tonkago_marker"] = template.HTMLAttr(attrs)
		}
	}
	rendered := v.types.Render(typeOf(kind), data, func(assetID string) string {
		return v.assetFor(assetID, "")
	})
	if !v.editmode {
		return template.HTML(rendered)
	}
	if typeOf(kind) == "wysiwyg" {
		return template.HTML(rendered)
	}
	if typeOf(kind) == "textarea" {
		text, _ := data["text"].(string)
		rendered = `<span class="tonkago-editable-textarea">` + template.HTMLEscapeString(text) + `</span>`
	}
	return template.HTML("<span " + attrs + ">" + rendered + "</span>")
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
func (v *DocumentView) Custom(kind, name string, options ...Options) template.HTML {
	return v.renderTyped(strings.ToLower(kind), name, options)
}

// Input places a one-line text editable.
func (v *DocumentView) Input(name string, options ...Options) template.HTML {
	return v.renderTyped("Input", name, options)
}

// Textarea places a multi-line text editable.
func (v *DocumentView) Textarea(name string, options ...Options) template.HTML {
	return v.renderTyped("Textarea", name, options)
}

// Wysiwyg places a formatted-text editable (HTML allowed).
func (v *DocumentView) Wysiwyg(name string, options ...Options) template.HTML {
	return v.renderTyped("Wysiwyg", name, options)
}

// Link places a link editable: frontend renders the anchor with the
// option's class.
func (v *DocumentView) Link(name string, options ...Options) template.HTML {
	data := v.stored(name)
	attributes := ` data-tonkago-class="` + template.HTMLEscapeString(v.optionString(options, "class")) + `"`
	rendered := v.types.Render("link", data, func(assetID string) string {
		return v.assetFor(assetID, "")
	})
	// Apply the class option to the first anchor.
	if class := v.optionString(options, "class"); class != "" && strings.Contains(rendered, "<a ") {
		rendered = strings.Replace(rendered, "<a ", `<a class="`+template.HTMLEscapeString(class)+`" `, 1)
	}
	if !v.editmode {
		return template.HTML(rendered)
	}
	name0 := template.HTMLEscapeString(name)
	value := template.HTMLEscapeString(stringOf(data["label"]))
	target := template.HTMLEscapeString(stringOf(data["target"]))
	return template.HTML(`<span data-tonkago-editable="` + name0 + `" data-tonkago-type="link" data-tonkago-value="` + value + `" data-tonkago-target="` + target + `"` + attributes + `>` + rendered + `</span>`)
}

// Image places an image editable; the "thumbnail" option picks a
// thumbnail config for the public render, "title" is the drop hint.
func (v *DocumentView) Image(name string, options ...Options) (template.HTML, error) {
	thumbnail := v.optionString(options, "thumbnail")
	data := v.stored(name)
	hints := `data-tonkago-thumbnail="` + template.HTMLEscapeString(thumbnail) + `"`
	if title := v.optionString(options, "title"); title != "" {
		hints += ` data-tonkago-hint="` + template.HTMLEscapeString(title) + `"`
	}
	assetURL := func(assetID string) string {
		return v.assetFor(assetID, thumbnail)
	}
	var sources AssetSources
	if assetID := stringOf(data["asset_id"]); v.responsiveSources != nil && assetID != "" {
		var err error
		sources, err = v.responsiveSources(v.ctx, assetID, thumbnail)
		if err != nil {
			return "", fmt.Errorf("load image editable %q: %w", name, err)
		}
	}
	data["asset_srcset"] = sources.SrcSet
	htmlOptions := Options{}
	for _, option := range options {
		for _, key := range []string{"pictureAttributes", "sourceAttributes", "imgAttributes", "pictureCallback", "sourceCallback", "imgCallback", "useDataSrc", "disableImgTag", "alt"} {
			if value, ok := option[key]; ok {
				htmlOptions[key] = value
			}
		}
	}
	if len(htmlOptions) > 0 {
		if assetID := stringOf(data["asset_id"]); assetID != "" {
			alt := stringOf(data["alt"])
			if alt == "" {
				alt = stringOf(data["caption"])
			}
			image := Thumbnail{URL: assetURL(assetID), SrcSet: sources.SrcSet, Sources: sources.Sources}
			markup, err := image.HTML(Options{"imgAttributes": map[string]any{"alt": alt, "title": stringOf(data["title"])}}, htmlOptions)
			if err != nil {
				return "", fmt.Errorf("render image editable %q: %w", name, err)
			}
			data["asset_html"] = markup
		}
	}
	rendered := v.types.RenderWithSources("image", data, assetURL, sources.Sources)
	if !v.editmode {
		return template.HTML(rendered), nil
	}
	attrs := `data-tonkago-editable="` + template.HTMLEscapeString(name) + `" data-tonkago-type="image" ` + hints
	if assetID := stringOf(data["asset_id"]); assetID != "" {
		attrs += ` data-tonkago-value="` + template.HTMLEscapeString(assetID) + `"`
	}
	// The full payload (alt, title, link) rides along for the studio
	// editor; unknown keys render as the empty object.
	if payload, err := json.Marshal(data); err == nil {
		attrs += ` data-tonkago-data="` + template.HTMLEscapeString(string(payload)) + `"`
	}
	return template.HTML("<span " + attrs + ">" + rendered + "</span>"), nil
}

// Select places a choice editable: in editmode a native select built
// from the "store" option (list of [value, label] pairs, "defaultValue"
// preselected); in the frontend nothing is rendered — read the value
// with {{ .Doc.Value "name" }}.
func (v *DocumentView) Select(name string, options ...Options) template.HTML {
	if !v.editmode {
		return ""
	}
	data := v.stored(name)
	current := stringOf(data["text"])
	if _, exists := data["text"]; !exists {
		current = v.optionString(options, "defaultValue")
	}
	var builder strings.Builder
	builder.WriteString(`<select data-tonkago-editable="` + template.HTMLEscapeString(name) + `" data-tonkago-type="select" data-tonkago-value="` + template.HTMLEscapeString(current) + `">`)
	if store, ok := v.option(options, "store").([]any); ok {
		for _, pair := range store {
			items, ok := pair.([]any)
			if !ok || len(items) == 0 {
				continue
			}
			value := stringOf(items[0])
			label := value
			if len(items) > 1 {
				label = stringOf(items[1])
			}
			selected := ""
			if value == current {
				selected = " selected"
			}
			builder.WriteString(`<option value="` + template.HTMLEscapeString(value) + `"` + selected + `>` + template.HTMLEscapeString(label) + `</option>`)
		}
	}
	builder.WriteString(`</select>`)
	return template.HTML(builder.String())
}

// Checkbox places a boolean setting in edit mode; Checked reads its value.
func (v *DocumentView) Checkbox(name string, options ...Options) (template.HTML, error) {
	if reload, ok := v.option(options, "reload").(bool); ok && reload {
		return "", fmt.Errorf("checkbox %q: reload is not supported", name)
	}
	if !v.editmode {
		return "", nil
	}
	class := template.HTMLEscapeString(v.optionString(options, "class"))
	label := v.optionString(options, "label")
	checked := ""
	if v.Checked(name) {
		checked = " checked"
	}
	accessible := ""
	if label == "" {
		accessible = ` aria-label="` + template.HTMLEscapeString(name) + `"`
	}
	return template.HTML(`<label class="` + class + `"><input type="checkbox" data-tonkago-editable="` +
		template.HTMLEscapeString(name) + `" data-tonkago-type="` + core.EditableTypeCheckbox + `"` +
		accessible + checked + `> ` + template.HTMLEscapeString(label) + `</label>`), nil
}

// Checked returns the value of a core checkbox; an unset checkbox is false.
func (v *DocumentView) Checked(name string) bool {
	editable, exists := v.editables[name]
	if !exists || editable.Type != core.EditableTypeCheckbox {
		return false
	}
	checked, _ := v.stored(name)["checked"].(bool)
	return checked
}

// Value returns the raw stored value of one editable (for select and
// layout options).
func (v *DocumentView) Value(name string) any {
	return v.stored(name)["text"]
}

// Area renders one brick area (areablock): editmode wraps it in the
// tonkago-area marker with per-brick markers, public renders plain HTML.
func (v *DocumentView) Area(name string) (template.HTML, error) {
	return v.area(name, false)
}

func (v *DocumentView) ScheduledBlock(name string) (template.HTML, error) {
	return v.area(name, true)
}

func (v *DocumentView) area(name string, scheduled bool) (template.HTML, error) {
	editable, ok := v.editables["areas:"+name]
	if !ok {
		editable = core.DocumentEditable{Name: "areas:" + name, Type: "block"}
	}
	var content struct {
		Bricks []map[string]any `json:"bricks"`
	}
	if data := decodeEditableJSON(editable.Data); data != nil {
		if bricks_, ok := data["bricks"].([]any); ok {
			content.Bricks = make([]map[string]any, 0, len(bricks_))
			for _, item := range bricks_ {
				if brick, ok := item.(map[string]any); ok {
					content.Bricks = append(content.Bricks, brick)
				}
			}
		}
	}
	var builder strings.Builder
	if v.editmode {
		builder.WriteString(`<div class="tonkago-area" data-area="` + template.HTMLEscapeString(name) + `"`)
		if scheduled {
			builder.WriteString(` data-tonkago-scheduled-block="true"`)
		}
		builder.WriteString(`>`)
	} else {
		builder.WriteString(`<div class="tonkago-area-plain">`)
	}
	if len(content.Bricks) == 0 && v.editmode {
		builder.WriteString(`<p class="tonkago-empty">Leer — im Studio Bricks hinzufügen.</p>`)
	}
	now := time.Now()
	for _, brick := range content.Bricks {
		brickType, _ := brick["type"].(string)
		data, _ := brick["data"].(map[string]any)
		var visibleFrom, visibleUntil *string
		if scheduled {
			var err error
			visibleFrom, err = scheduleBoundary(brick, "visible_from")
			if err != nil {
				return "", fmt.Errorf("scheduled block %s: %w", name, err)
			}
			visibleUntil, err = scheduleBoundary(brick, "visible_until")
			if err != nil {
				return "", fmt.Errorf("scheduled block %s: %w", name, err)
			}
			schedule, err := core.NewBlockSchedule(visibleFrom, visibleUntil)
			if err != nil {
				return "", fmt.Errorf("scheduled block %s: %w", name, err)
			}
			if !v.editmode && !schedule.VisibleAt(now) {
				continue
			}
		}
		thumbnail := ""
		var thumbnailSetting bool
		var folderImageIDs []int64
		folderSelected := false
		if definition, ok := v.bricks.Type(brickType); ok {
			v.trackBrick(definition)
			copyData := make(map[string]any, len(data))
			for key, value := range data {
				copyData[key] = value
			}
			data = copyData
			for _, setting := range definition.Settings {
				if setting.Type == "thumbnail" {
					thumbnailSetting = true
					if value, ok := data[setting.Name].(string); ok {
						thumbnail = value
					}
				}
			}
			for _, setting := range definition.Settings {
				if setting.Type != "asset_folder" {
					continue
				}
				value, exists := data[setting.Name]
				if !exists || value == nil {
					continue
				}
				raw, ok := value.(string)
				if !ok {
					return "", fmt.Errorf("brick %s: invalid asset folder %s", brickType, setting.Name)
				}
				raw = strings.TrimSpace(raw)
				if raw == "" {
					continue
				}
				id, err := strconv.ParseInt(raw, 10, 64)
				if err != nil || id < 1 {
					return "", fmt.Errorf("brick %s: invalid asset folder %s", brickType, setting.Name)
				}
				if v.assetFolderImages == nil {
					return "", fmt.Errorf("brick %s: asset folder lookup unavailable", brickType)
				}
				ids, err := v.assetFolderImages(v.ctx, id)
				if err != nil {
					return "", fmt.Errorf("brick %s asset folder %s: %w", brickType, setting.Name, err)
				}
				folderImageIDs = ids
				folderSelected = true
				urls := make([]string, 0, len(ids))
				for _, assetID := range ids {
					urls = append(urls, v.assetFor(strconv.FormatInt(assetID, 10), thumbnail))
				}
				data[setting.Name+"_urls"] = urls
			}
		}
		if thumbnailSetting {
			if thumbnail == "" {
				thumbnail = "thumb"
			}
			makePicture := func(id, alt string) (template.HTML, error) {
				image, err := v.Thumbnail(id, thumbnail)
				if err != nil {
					return "", err
				}
				return image.HTML(Options{"alt": alt})
			}
			if id := strings.TrimSpace(stringOf(data["asset_id"])); id != "" {
				picture, err := makePicture(id, stringOf(data["caption"]))
				if err != nil {
					return "", fmt.Errorf("brick %s image: %w", brickType, err)
				}
				data["asset_thumbnail"] = picture
			}
			ids := editables.AssetIDs(data["asset_ids"])
			if folderSelected {
				ids = ids[:0]
				for _, id := range folderImageIDs {
					ids = append(ids, strconv.FormatInt(id, 10))
				}
			}
			var pictures []template.HTML
			for _, id := range ids {
				id = strings.TrimSpace(id)
				if id == "" {
					continue
				}
				picture, err := makePicture(id, "")
				if err != nil {
					return "", fmt.Errorf("brick %s image: %w", brickType, err)
				}
				pictures = append(pictures, picture)
			}
			data["asset_thumbnails"] = pictures
		}
		if v.editmode {
			id, _ := brick["id"].(string)
			builder.WriteString(`<div class="tonkago-brick" data-brick-type="` +
				template.HTMLEscapeString(brickType) + `" data-brick-id="` + template.HTMLEscapeString(id) + `"`)
			if scheduled {
				if visibleFrom != nil {
					builder.WriteString(` data-visible-from="` + template.HTMLEscapeString(*visibleFrom) + `"`)
				}
				if visibleUntil != nil {
					builder.WriteString(` data-visible-until="` + template.HTMLEscapeString(*visibleUntil) + `"`)
				}
			}
			builder.WriteString(`>`)
		} else {
			builder.WriteString(`<div class="tonkago-brick-plain">`)
		}
		builder.WriteString(v.bricks.Render(brickType, data, func(assetID string) string {
			return v.assetFor(assetID, thumbnail)
		}))
		builder.WriteString(`</div>`)
	}
	builder.WriteString(`</div>`)
	return template.HTML(builder.String()), nil
}

func scheduleBoundary(block map[string]any, key string) (*string, error) {
	raw, exists := block[key]
	if !exists || raw == nil {
		return nil, nil
	}
	value, ok := raw.(string)
	if !ok {
		return nil, fmt.Errorf("%s must be an RFC3339 string", key)
	}
	if value == "" {
		return nil, nil
	}
	return &value, nil
}

func stringOf(value any) string {
	switch typed := value.(type) {
	case string:
		return typed
	case float64:
		return strconv.FormatFloat(typed, 'f', -1, 64)
	default:
		return ""
	}
}

// --- object placements (editor-style listings in templates) ---

// ObjectEntry is one object as the template sees it: identity plus the
// field data as a map ({{ .Data.title }}).
type ObjectEntry struct {
	ID        int64
	Key       string
	Path      string
	ClassKey  string
	Published bool
	Data      map[string]any
}

// ObjectList is one page of objects with pagination metadata.
type ObjectList struct {
	Items   []ObjectEntry
	Page    int
	PerPage int
	Total   int64
	Pages   int
}

// entryOf maps a summary into the template shape.
func entryOf(summary core.ObjectSummary) ObjectEntry {
	data := map[string]any{}
	_ = json.Unmarshal(summary.Data, &data)
	return ObjectEntry{
		ID:        summary.ID,
		Key:       summary.Key,
		Path:      summary.Path,
		ClassKey:  summary.ClassKey,
		Published: summary.Published,
		Data:      data,
	}
}

func (v *DocumentView) numberOf(key string, options []Options) int64 {
	value := v.option(options, key)
	switch typed := value.(type) {
	case int:
		return int64(typed)
	case int64:
		return typed
	case float64:
		return int64(typed)
	case string:
		var parsed int64
		_, _ = fmt.Sscanf(typed, "%d", &parsed)
		return parsed
	default:
		return 0
	}
}

// Objects lists published objects of one class for the template
// (editor-style listing): conditions on class fields with
// {{ .Objects "artikel" (dict "title" "Hans" "title__like" "han"
// "page" 2 "per_page" 5 "order" "title asc") }} — plain keys compare
// equal, a "__like" suffix compares case-insensitively; "id",
// "parent_id" and "path" filter identity columns; "order" is
// "<field> asc|desc". Returns an empty list on errors so a broken
// placement never takes the page down.
func (v *DocumentView) Objects(classKey string, options ...Options) *ObjectList {
	if v.objects == nil {
		return &ObjectList{Items: []ObjectEntry{}}
	}
	filter := core.ObjectListFilter{ClassKey: classKey}
	fieldOptions := []Options{}
	for _, set := range options {
		for key, value := range set {
			switch key {
			case "id":
				if id := v.numberOf(key, []Options{{key: value}}); id > 0 {
					filter.ID = &id
				}
			case "parent_id":
				if id := v.numberOf(key, []Options{{key: value}}); id > 0 {
					filter.ParentID = &id
				}
			case "path":
				filter.Path = stringOf(value)
			case "order":
				filter.Order = stringOf(value)
			case "page":
				if page := v.numberOf(key, []Options{{key: value}}); page > 0 {
					filter.Page = int(page)
				}
			case "per_page":
				if perPage := v.numberOf(key, []Options{{key: value}}); perPage > 0 {
					filter.PerPage = int(perPage)
				}
			default:
				fieldOptions = append(fieldOptions, Options{key: value})
			}
		}
	}
	for _, set := range fieldOptions {
		for key, value := range set {
			condition := core.ListCondition{Field: key, Value: stringOf(value)}
			if strings.HasSuffix(key, "__like") {
				condition.Field = strings.TrimSuffix(key, "__like")
				condition.Like = true
			}
			if condition.Field != "" {
				filter.Fields = append(filter.Fields, condition)
			}
		}
	}
	page, err := v.objects.ListForTemplate(v.ctx, filter)
	if err != nil {
		return &ObjectList{Items: []ObjectEntry{}}
	}
	list := &ObjectList{
		Items:   make([]ObjectEntry, 0, len(page.Items)),
		Page:    page.Page,
		PerPage: page.PerPage,
		Total:   page.Total,
		Pages:   page.Pages,
	}
	for _, summary := range page.Items {
		list.Items = append(list.Items, entryOf(summary))
	}
	return list
}

// ObjectByID returns one published object by id; nil when missing or
// unpublished (templates check with {{ if . }}).
func (v *DocumentView) ObjectByID(id any) *ObjectEntry {
	if v.objects == nil {
		return nil
	}
	objectID := v.numberOf("id", []Options{{"id": id}})
	if objectID <= 0 {
		return nil
	}
	summary, err := v.objects.ObjectForTemplate(v.ctx, &objectID, "")
	if err != nil || summary == nil {
		return nil
	}
	entry := entryOf(*summary)
	return &entry
}

// ObjectByPath returns one published object by path; nil when missing
// or unpublished.
func (v *DocumentView) ObjectByPath(path string) *ObjectEntry {
	if v.objects == nil {
		return nil
	}
	summary, err := v.objects.ObjectForTemplate(v.ctx, nil, path)
	if err != nil || summary == nil {
		return nil
	}
	entry := entryOf(*summary)
	return &entry
}
