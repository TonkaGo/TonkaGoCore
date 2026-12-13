package render

import "html/template"

// Template namespaces group the document view by purpose; there are no
// flat aliases:
//
//	.Doc.Editable.*  editable placement (Input, Image, Link, ...)
//	.Doc.Asset.*     asset lookups and thumbnails
//	.Doc.Object.*    object lookups
//	.Doc.Translation.* translation lookup and registration

// Editable returns the editable namespace of the page view.
func (v *DocumentView) Editable() DocumentEditables { return DocumentEditables{v: v} }

// Asset returns the asset namespace of the page view.
func (v *DocumentView) Asset() DocumentAssets { return DocumentAssets{v: v} }

// Object returns the object namespace of the page view.
func (v *DocumentView) Object() DocumentObjects { return DocumentObjects{v: v} }

// Translation returns the translation namespace of the page view.
func (v *DocumentView) Translation() DocumentTranslations { return DocumentTranslations{v: v} }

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

// DocumentTranslations resolves translated text for pages and bricks.
type DocumentTranslations struct{ v *DocumentView }

func (t DocumentTranslations) Translate(key string, domains ...string) (string, error) {
	return t.v.translate(key, domains...)
}

func (t DocumentTranslations) T(key string) string { return t.v.translationText(key) }

// DocumentEditables places page editables.
type DocumentEditables struct{ v *DocumentView }

func (e DocumentEditables) Input(name string, options ...Options) template.HTML {
	return e.v.input(name, options...)
}

func (e DocumentEditables) Textarea(name string, options ...Options) template.HTML {
	return e.v.textarea(name, options...)
}

func (e DocumentEditables) Wysiwyg(name string, options ...Options) (template.HTML, error) {
	return e.v.wysiwyg(name, options...)
}

func (e DocumentEditables) Image(name string, options ...Options) (template.HTML, error) {
	return e.v.image(name, options...)
}

func (e DocumentEditables) Link(name string, options ...Options) template.HTML {
	return e.v.link(name, options...)
}

func (e DocumentEditables) Select(name string, options ...Options) template.HTML {
	return e.v.selectBox(name, options...)
}

func (e DocumentEditables) Custom(kind, name string, options ...Options) template.HTML {
	return e.v.custom(kind, name, options...)
}

func (e DocumentEditables) Value(name string) any { return e.v.value(name) }

func (e DocumentEditables) Area(name string) (template.HTML, error) { return e.v.area(name) }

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

func (e BrickEditables) Select(name string, options ...Options) (template.HTML, error) {
	return e.b.selectBox(name, options...)
}

func (e BrickEditables) Custom(kind, name string, options ...Options) (template.HTML, error) {
	return e.b.custom(kind, name, options...)
}

func (e BrickEditables) Value(name string) any { return e.b.value(name) }

// DocumentAssets resolves assets for page templates.
type DocumentAssets struct{ v *DocumentView }

func (a DocumentAssets) Thumbnail(assetID any, name string) (Thumbnail, error) {
	return a.v.thumbnail(assetID, name)
}

func (a DocumentAssets) VideoThumbnail(assetID any, name string) (VideoThumbnail, error) {
	return a.v.videoThumbnail(assetID, name)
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
