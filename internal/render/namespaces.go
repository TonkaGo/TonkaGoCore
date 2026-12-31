package render

import (
	"context"
	"fmt"
	"html/template"

	"github.com/TonkaGo/TonkaGoCore/i18n"
	"github.com/TonkaGo/TonkaGoCore/internal/core"
	"github.com/TonkaGo/TonkaGoCore/site"
)

// Template namespaces group the document view by purpose. The only flat
// alias is .Doc.T, the short form of .Doc.Translation.Translate:
//
//	.Doc.Editable.*  editable placement (Input, Image, Link, ...)
//	.Doc.Asset.*     asset lookups and thumbnails
//	.Doc.Object.*    object lookups
//	.Doc.Document.*  document lookups and listings
//	.Doc.Translation.* translation lookup and registration

// Editable returns the editable namespace of the page view.
func (v *DocumentView) Editable() DocumentEditables { return DocumentEditables{v: v} }

// Asset returns the asset namespace of the page view.
func (v *DocumentView) Asset() DocumentAssets { return DocumentAssets{v: v} }

// Object returns the object namespace of the page view.
func (v *DocumentView) Object() DocumentObjects { return DocumentObjects{v: v} }

// Document resolves other documents for templates (loops, listings).
func (v *DocumentView) Document() DocumentDocuments { return DocumentDocuments{v: v} }

// Translation returns the translation namespace of the page view.
func (v *DocumentView) Translation() DocumentTranslations { return DocumentTranslations{v: v} }

// T is the short form of Translation.Translate:
// {{ .Doc.T "films.label" "shop" (dict "count" 3) }}.
func (v *DocumentView) T(key string, args ...any) (string, error) {
	return v.Translation().Translate(key, args...)
}

// Property returns the resolved element property of the page view
// ({{ .Doc.Property "key" }}), with reference targets and folder
// children resolved for looping.
func (v *DocumentView) Property(key string) (*PropertyValue, error) {
	return v.property(key)
}

// Editable returns the editable namespace of a brick view.
func (b *BrickDocumentView) Editable() BrickEditables { return BrickEditables{b: b} }

// Asset returns the asset namespace of a brick view.
func (b *BrickDocumentView) Asset() BrickAssets { return BrickAssets{b: b} }

// Object returns the object namespace of a brick view.
func (b *BrickDocumentView) Object() DocumentObjects { return DocumentObjects{v: b.view} }

// Property returns the resolved element property (brick view
// shares the owning document's resolver).
func (b *BrickDocumentView) Property(key string) (*PropertyValue, error) {
	return b.view.property(key)
}

// Translation returns the translation namespace of a brick view.
func (b *BrickDocumentView) Translation() DocumentTranslations {
	return DocumentTranslations{v: b.view}
}

// T is the short form of Translation.Translate, see DocumentView.T.
func (b *BrickDocumentView) T(key string, args ...any) (string, error) {
	return b.Translation().Translate(key, args...)
}

// DocumentTranslations resolves translated text for pages and bricks.
type DocumentTranslations struct{ v *DocumentView }

// Translate accepts an optional domain followed by an optional dict.
// Lookup and registration always use the unexpanded, stable source key.
func (t DocumentTranslations) Translate(key string, args ...any) (string, error) {
	var domain []string
	if len(args) > 0 {
		if name, ok := args[0].(string); ok {
			domain = []string{name}
			args = args[1:]
		}
	}
	if len(args) == 0 {
		return t.v.translate(key, domain...)
	}
	values, ok := args[0].(map[string]any)
	if !ok || len(args) != 1 {
		return "", fmt.Errorf("Translate expects an optional domain followed by a dict")
	}
	text, err := t.v.translate(key, domain...)
	if err != nil {
		return "", err
	}
	return i18n.Format(text, values), nil
}

// T is the same as Translate. New templates use the shorter .Doc.T.
func (t DocumentTranslations) T(key string, args ...any) (string, error) {
	return t.Translate(key, args...)
}

// DocumentEditables places page editables. Inside a repeated block the
// scope makes every name unique per item ("films.b2."), so templates
// use plain names there; depth counts the enclosing blocks.
type DocumentEditables struct {
	v     *DocumentView
	scope string
	depth int
}

func (e DocumentEditables) Input(name string, options ...Options) template.HTML {
	return e.v.input(e.scope+name, options...)
}

func (e DocumentEditables) Textarea(name string, options ...Options) template.HTML {
	return e.v.textarea(e.scope+name, options...)
}

func (e DocumentEditables) Wysiwyg(name string, options ...Options) (template.HTML, error) {
	return e.v.wysiwyg(e.scope+name, options...)
}

func (e DocumentEditables) Image(name string, options ...Options) (template.HTML, error) {
	return e.v.image(e.scope+name, options...)
}

func (e DocumentEditables) Link(name string, options ...Options) template.HTML {
	return e.v.link(e.scope+name, options...)
}

// LinkData resolves a link editable's payload (URL, text, title,
// target/blank, rel, params, anchor) for custom template markup
// such as buttons or linked images.
func (e DocumentEditables) LinkData(name string) LinkData {
	return e.v.linkData(e.scope + name)
}

// LinkedImage renders an image editable wrapped in the resolved
// anchor of a link editable (public); editmode renders the plain
// image marker.
func (e DocumentEditables) LinkedImage(imageName, linkName string, options ...Options) (template.HTML, error) {
	return e.v.linkedImage(e.scope+imageName, e.scope+linkName, options...)
}

func (e DocumentEditables) Select(name string, options ...Options) template.HTML {
	return e.v.selectBox(e.scope+name, options...)
}

func (e DocumentEditables) Custom(kind, name string, options ...Options) template.HTML {
	return e.v.custom(kind, e.scope+name, options...)
}

// Video places a video editable (core/video): the video element with the
// video thumbnail as poster, nothing for readers when no video is chosen.
func (e DocumentEditables) Video(name string, options ...Options) template.HTML {
	return e.v.custom("core/video", e.scope+name, options...)
}

// Named core editables: the same as Custom("core/…", name), spelled out.
func (e DocumentEditables) PDF(name string, options ...Options) template.HTML {
	return e.v.custom("core/pdf", e.scope+name, options...)
}

func (e DocumentEditables) Snippet(name string, options ...Options) template.HTML {
	return e.v.custom("core/snippet", e.scope+name, options...)
}

func (e DocumentEditables) Renderlet(name string, options ...Options) template.HTML {
	return e.v.custom("core/renderlet", e.scope+name, options...)
}

func (e DocumentEditables) Embed(name string, options ...Options) template.HTML {
	return e.v.custom("core/embed", e.scope+name, options...)
}

func (e DocumentEditables) Checkbox(name string, options ...Options) template.HTML {
	return e.v.custom("core/checkbox", e.scope+name, options...)
}

func (e DocumentEditables) Date(name string, options ...Options) template.HTML {
	return e.v.custom("core/date", e.scope+name, options...)
}

func (e DocumentEditables) Numeric(name string, options ...Options) template.HTML {
	return e.v.custom("core/numeric", e.scope+name, options...)
}

func (e DocumentEditables) Multiselect(name string, options ...Options) template.HTML {
	return e.v.custom("core/multiselect", e.scope+name, options...)
}

func (e DocumentEditables) Value(name string) any { return e.v.value(e.scope + name) }

// Relation resolves the single target of a relation editable for
// direct template use (no loop needed); nil when unset/unresolved.
func (e DocumentEditables) Relation(name string) (*TemplateReference, error) {
	return e.v.relationRef(e.scope + name)
}

// Relations resolves all targets of a relations editable for looping.
func (e DocumentEditables) Relations(name string) ([]TemplateReference, error) {
	return e.v.relationRefs(e.scope + name)
}

// Area places a brick area. Options (all optional):
//
//	allowed  brick keys the area accepts (slice or "a,b" string)
//	limit    maximum number of bricks
//	label    caption shown in the editor
//
//	{{ .Doc.Editable.Area "sidebar" (dict "allowed" (slice "button" "image") "limit" 3) }}
func (e DocumentEditables) Area(name string, options ...Options) (template.HTML, error) {
	if e.scope != "" {
		return "", fmt.Errorf("area %q: brick areas cannot be placed inside a block", name)
	}
	return e.v.area(name, options...)
}

// AreaBrick places one fixed brick that editors fill in: its content and its
// settings are editable, but it cannot be added, moved or removed.
//
//	label    caption shown in the editor
//
//	{{ .Doc.Editable.AreaBrick "hero" "headline" }}
func (e DocumentEditables) AreaBrick(name, brickType string, options ...Options) (template.HTML, error) {
	if e.scope != "" {
		return "", fmt.Errorf("area brick %q: bricks cannot be placed inside a block", name)
	}
	return e.v.areaBrick(name, brickType, options...)
}

// Brick places one brick filled by the template; editors cannot change it.
func (e DocumentEditables) Brick(brickType string, source map[string]any) (template.HTML, error) {
	return e.v.brick(brickType, source)
}

// BrickEditables places brick editables.
type BrickEditables struct{ b *BrickDocumentView }

func (e BrickEditables) Input(name string, options ...Options) (template.HTML, error) {
	return e.b.input(name, options...)
}

func (e BrickEditables) Textarea(name string, options ...Options) (template.HTML, error) {
	return e.b.textarea(name, options...)
}

func (e BrickEditables) Wysiwyg(name string, options ...Options) (template.HTML, error) {
	return e.b.wysiwyg(name, options...)
}

func (e BrickEditables) Image(name string, options ...Options) (template.HTML, error) {
	return e.b.image(name, options...)
}

func (e BrickEditables) Link(name string, options ...Options) template.HTML {
	return e.b.link(name, options...)
}

// LinkData resolves a brick link field's payload for custom markup.
func (e BrickEditables) LinkData(name string) LinkData {
	return e.b.linkData(name)
}

// LinkedImage renders a brick image field wrapped in its link field.
func (e BrickEditables) LinkedImage(imageName, linkName string, options ...Options) (template.HTML, error) {
	return e.b.linkedImage(imageName, linkName, options...)
}

func (e BrickEditables) Select(name string, options ...Options) (template.HTML, error) {
	return e.b.selectBox(name, options...)
}

func (e BrickEditables) Custom(kind, name string, options ...Options) (template.HTML, error) {
	return e.b.custom(kind, name, options...)
}

// Video places a video editable of a brick (core/video); see DocumentEditables.Video.
func (e BrickEditables) Video(name string, options ...Options) (template.HTML, error) {
	return e.b.custom("core/video", name, options...)
}

// Named core editables for bricks, see DocumentEditables.
func (e BrickEditables) PDF(name string, options ...Options) (template.HTML, error) {
	return e.b.custom("core/pdf", name, options...)
}

func (e BrickEditables) Snippet(name string, options ...Options) (template.HTML, error) {
	return e.b.custom("core/snippet", name, options...)
}

func (e BrickEditables) Renderlet(name string, options ...Options) (template.HTML, error) {
	return e.b.custom("core/renderlet", name, options...)
}

func (e BrickEditables) Embed(name string, options ...Options) (template.HTML, error) {
	return e.b.custom("core/embed", name, options...)
}

func (e BrickEditables) Checkbox(name string, options ...Options) (template.HTML, error) {
	return e.b.custom("core/checkbox", name, options...)
}

func (e BrickEditables) Date(name string, options ...Options) (template.HTML, error) {
	return e.b.custom("core/date", name, options...)
}

func (e BrickEditables) Numeric(name string, options ...Options) (template.HTML, error) {
	return e.b.custom("core/numeric", name, options...)
}

func (e BrickEditables) Multiselect(name string, options ...Options) (template.HTML, error) {
	return e.b.custom("core/multiselect", name, options...)
}

func (e BrickEditables) Value(name string) any { return e.b.value(name) }

// Relation resolves the single target of a brick relation field.
func (e BrickEditables) Relation(name string) (*TemplateReference, error) {
	return e.b.relationRef(name)
}

// Relations resolves the targets of a brick relations field.
func (e BrickEditables) Relations(name string) ([]TemplateReference, error) {
	return e.b.relationRefs(name)
}

// DocumentAssets resolves assets for page templates.
type DocumentAssets struct{ v *DocumentView }

func (a DocumentAssets) Thumbnail(assetID any, name string) (Thumbnail, error) {
	return a.v.thumbnail(assetID, name)
}

// Image renders one asset as a ready <img>/<picture> for a named
// thumbnail configuration: {{ .Doc.Asset.Image .Data.image "card" }}.
// Options: alt, class, loading (default "lazy"), imgAttributes,
// pictureAttributes. An empty or missing asset renders nothing.
func (a DocumentAssets) Image(asset any, thumbnail string, options ...Options) (template.HTML, error) {
	return a.v.assetImage(asset, thumbnail, options...)
}

// URL is the address of the original file, e.g. a PDF of an object:
// <a href="{{ .Doc.Asset.URL .Data.manual }}">. "" for an empty value or
// a missing file.
func (a DocumentAssets) URL(asset any) (string, error) { return a.v.assetOriginalURL(asset) }

func (a DocumentAssets) VideoThumbnail(assetID any, name string) (VideoThumbnail, error) {
	return a.v.videoThumbnail(assetID, name)
}

// ByID resolves one asset by id for templates (nil when missing).
func (a DocumentAssets) ByID(value any) (*TemplateAsset, error) {
	return a.v.assetByID(value)
}

// ByPath resolves one asset by its path for templates.
func (a DocumentAssets) ByPath(path string) (*TemplateAsset, error) {
	return a.v.assetByPath(path)
}

func (a DocumentAssets) Children(folder any, types ...string) ([]TemplateAsset, error) {
	return a.v.assetChildren(folder, types...)
}

func (a DocumentAssets) Descendants(folder any, types ...string) ([]TemplateAsset, error) {
	return a.v.assetDescendants(folder, types...)
}

func (a DocumentAssets) List(value any) ([]TemplateAsset, error) { return a.v.assets(value) }

func (a DocumentAssets) Images(value any, options ...Options) ([]template.HTML, error) {
	return a.v.assetImages(value, options...)
}

// BrickAssets resolves assets for brick templates.
type BrickAssets struct{ b *BrickDocumentView }

func (a BrickAssets) Thumbnail(assetID any, name string) (Thumbnail, error) {
	return a.b.thumbnail(assetID, name)
}

// ByID resolves one asset by id for brick templates.
func (a BrickAssets) ByID(value any) (*TemplateAsset, error) {
	return a.b.view.assetByID(value)
}

// ByPath resolves one asset by path for brick templates.
func (a BrickAssets) ByPath(path string) (*TemplateAsset, error) {
	return a.b.view.assetByPath(path)
}

// Image renders one asset as a ready image for brick templates.
func (a BrickAssets) Image(asset any, thumbnail string, options ...Options) (template.HTML, error) {
	return a.b.view.assetImage(asset, thumbnail, options...)
}

// URL is the address of the original file (see DocumentAssets.URL).
func (a BrickAssets) URL(asset any) (string, error) { return a.b.view.assetOriginalURL(asset) }

func (a BrickAssets) VideoThumbnail(assetID any, name string) (VideoThumbnail, error) {
	return a.b.view.videoThumbnail(assetID, name)
}

func (a BrickAssets) Children(folder any, types ...string) ([]TemplateAsset, error) {
	return a.b.assetChildren(folder, types...)
}

func (a BrickAssets) Descendants(folder any, types ...string) ([]TemplateAsset, error) {
	return a.b.assetDescendants(folder, types...)
}

func (a BrickAssets) List(value any) ([]TemplateAsset, error) { return a.b.assets(value) }

func (a BrickAssets) Images(value any, options ...Options) ([]template.HTML, error) {
	return a.b.assetImages(value, options...)
}

// DocumentObjects looks up published objects.
type DocumentObjects struct{ v *DocumentView }

func (o DocumentObjects) List(classKey string, options ...Options) *ObjectList {
	return o.v.objectList(classKey, options...)
}

func (o DocumentObjects) ByID(id any) *ObjectEntry { return o.v.objectByID(id) }

func (o DocumentObjects) ByPath(path string) *ObjectEntry { return o.v.objectByPath(path) }

// TemplateDocument is the safe, template-facing subset of a document.
type TemplateDocument struct {
	ID        int64
	Key       string
	Path      string
	Type      string
	Title     string
	NavName   string
	Language  string
	Published bool
	Template  string
}

func (v *DocumentView) templateDocument(document *core.Document) TemplateDocument {
	return TemplateDocument{
		ID: document.ID, Key: document.Key, Path: document.Path, Type: document.Type,
		Title: document.SeoTitle, NavName: document.NavName, Language: document.Language,
		Published: document.Published, Template: document.Template,
	}
}

// DocumentDocuments looks up documents for templates.
type DocumentDocuments struct{ v *DocumentView }

// ByID resolves one document by ID (nil when missing or not visible).
func (d DocumentDocuments) ByID(id any) *TemplateDocument {
	numericID, err := assetTreeID(id)
	if err != nil || d.v.documentLookup == nil {
		return nil
	}
	document, err := d.v.documentLookup(d.v.ctx, numericID)
	if err != nil || document == nil {
		return nil
	}
	result := d.v.templateDocument(document)
	return &result
}

// Snippet renders a visible snippet from a document property or a fixed ID.
// Use the same scoped document lookup and recursion budget as other embeds.
func (d DocumentDocuments) Snippet(target any) template.HTML {
	if d.v.snippetResolver == nil {
		return ""
	}
	name := ""
	if property, ok := target.(*PropertyValue); ok {
		if property == nil || property.Type != "document" {
			return ""
		}
		name = property.Key
		target = property.ID
	}
	doc := d.ByID(target)
	if doc == nil || doc.Type != core.DocumentTypeSnippet {
		return ""
	}
	html, found, err := d.v.snippetResolver(d.v.ctx, "document", doc.ID)
	if err != nil || !found {
		return ""
	}
	if !d.v.editmode {
		return template.HTML(html)
	}
	// The page only exposes an open action. The snippet owns its fields.
	if name == "" {
		name = doc.Key
	}
	return template.HTML(fmt.Sprintf(`<div data-tonkago-editable="%s" data-tonkago-type="core/snippet" data-tonkago-fixed-snippet="true" data-tonkago-value="%d">%s</div>`, template.HTMLEscapeString(name), doc.ID, html))
}

// ByPath resolves one document by its path (nil when missing).
func (d DocumentDocuments) ByPath(path string) *TemplateDocument {
	if d.v.documentByPath == nil {
		return nil
	}
	document, err := d.v.documentByPath(d.v.ctx, path)
	if err != nil || document == nil {
		return nil
	}
	result := d.v.templateDocument(document)
	return &result
}

// Children lists the direct children of a document or folder.
func (d DocumentDocuments) Children(parent any) []TemplateDocument {
	id, err := assetTreeID(parent)
	if err != nil || d.v.documentChildren == nil {
		return nil
	}
	children, err := d.v.documentChildren(d.v.ctx, id)
	if err != nil {
		return nil
	}
	result := make([]TemplateDocument, 0, len(children))
	for i := range children {
		result = append(result, d.v.templateDocument(&children[i]))
	}
	return result
}

// Descendants lists a whole subtree breadth-first (capped).
func (d DocumentDocuments) Descendants(parent any) []TemplateDocument {
	rootID, err := assetTreeID(parent)
	if err != nil || d.v.documentChildren == nil {
		return nil
	}
	seen := map[int64]bool{rootID: true}
	queue := []int64{rootID}
	var result []TemplateDocument
	for len(queue) > 0 && len(result) < 1000 {
		current := queue[0]
		queue = queue[1:]
		children, err := d.v.documentChildren(d.v.ctx, current)
		if err != nil {
			continue
		}
		for i := range children {
			child := children[i]
			if seen[child.ID] {
				continue
			}
			seen[child.ID] = true
			queue = append(queue, child.ID)
			result = append(result, d.v.templateDocument(&child))
			if len(result) >= 1000 {
				break
			}
		}
	}
	return result
}

func (b *BrickDocumentView) Tree() site.Trees { return b.view.Tree }
func (v *DocumentView) TreeOptions(order string, descending bool, limit int, kind string, menu bool) site.TreeOptions {
	return site.TreeOptions{Sort: order, Descending: descending, Limit: limit, Type: kind, Navigation: menu}
}
func (b *BrickDocumentView) TreeOptions(order string, descending bool, limit int, kind string, menu bool) site.TreeOptions {
	return b.view.TreeOptions(order, descending, limit, kind, menu)
}

// SetDocumentTranslations binds the current document in the rendering scope.
func (v *DocumentView) SetDocumentTranslations(load func(context.Context) ([]core.Document, error)) {
	v.documentTranslations = load
}

// Translations lists the visible language versions including the current page.
func (d DocumentDocuments) Translations() ([]TemplateDocument, error) {
	if d.v.documentTranslations == nil {
		return nil, nil
	}
	rows, err := d.v.documentTranslations(d.v.ctx)
	if err != nil {
		return nil, err
	}
	result := make([]TemplateDocument, 0, len(rows))
	for i := range rows {
		result = append(result, d.v.templateDocument(&rows[i]))
	}
	return result, nil
}
