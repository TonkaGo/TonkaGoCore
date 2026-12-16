// DocumentView is the template-facing API of a document render
// (ARCHITECTURE.md §6.2): page templates place editables and areas
// freely, editor-style — {{ .Doc.Editable.Input "headline" }}, {{ .Doc.Editable.Area
// "content" }} — with options (placeholder, class, thumbnail, store).
// In editmode (studio preview) every placement renders a marker the
// studio can attach inputs and drop targets to; the public render is
// one pass of plain HTML.
package render

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"html/template"
	"net/url"
	"sort"
	"strconv"
	"strings"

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

// LanguageSupport carries the display-language resolution of one render
// (§5.2, system settings): the language of the document, the fallback
// chains of the language settings, the preloaded translation texts and
// the translation debug flag.
type LanguageSupport struct {
	Language string
	// Fallbacks maps every configured language to its ordered fallback
	// chain (languages table).
	Fallbacks map[string][]string
	// Texts maps language -> key -> text, preloaded for the render
	// language and its fallback chain.
	Texts             map[string]map[string]string
	DomainTexts       map[string]map[string]map[string]string
	DefaultLanguage   string
	DebugTranslations bool
	LoadError         error
}

// Chain returns the display chain of one language: the language itself,
// its fallbacks and finally the default language.
func (s LanguageSupport) Chain(language string) []string {
	chain := []string{}
	if language != "" {
		chain = append(chain, language)
	}
	seen := map[string]bool{}
	for _, code := range chain {
		seen[code] = true
	}
	for _, code := range s.Fallbacks[language] {
		if !seen[code] {
			seen[code] = true
			chain = append(chain, code)
		}
	}
	if s.DefaultLanguage != "" && !seen[s.DefaultLanguage] {
		chain = append(chain, s.DefaultLanguage)
	}
	return chain
}

// DocumentView carries the document's editables plus the extension
// registries into the template.
type DocumentView struct {
	editables            map[string]core.DocumentEditable
	bricks               *editables.Registry
	types                *editables.Registry
	assetFor             AssetURL
	editmode             bool
	objects              ObjectLister
	ctx                  context.Context
	assetFolderImages    func(context.Context, int64) ([]int64, error)
	assetFolderAssets    func(context.Context, int64, bool, string) ([]core.Asset, error)
	propertyResolver     propertyResolver
	responsiveSources    func(context.Context, string, string) (AssetSources, error)
	videoThumbSources    func(context.Context, int64, string) ([]VideoSource, string, error)
	assetLookup          func(context.Context, int64) (*core.Asset, error)
	assetByPathLookup    func(context.Context, string) (*core.Asset, error)
	documentLookup       func(context.Context, int64) (*core.Document, error)
	documentByPath       func(context.Context, string) (*core.Document, error)
	documentChildren     func(context.Context, int64) ([]core.Document, error)
	urlResolver          URLResolver
	siteURLBuilder       SiteURLBuilder
	websiteResolver      WebsiteResolver
	snippetResolver      SnippetResolver
	assetCache           map[int64]*core.Asset
	languageSupport      *LanguageSupport
	sourcedSelects       SourcedSelectResolver
	recordTranslation    func(context.Context, string, string, string) error
	recordedTranslations map[string]bool
	usedBricks           []string
	seenBricks           map[string]bool
	brickAssets          map[string]*core.BrickType
}

// SourcedSelectResolver replaces class-sourced select values
// (stored object IDs) with their resolved object summaries
// before the entry is built (one level deep).
type SourcedSelectResolver func(ctx context.Context, summary core.ObjectSummary, data map[string]any) map[string]any

// SetSourcedSelectResolver wires the sourced-select resolution
// (optional; without it stored IDs pass through unchanged).
func (v *DocumentView) SetSourcedSelectResolver(resolver SourcedSelectResolver) {
	v.sourcedSelects = resolver
}

// SetLanguageSupport wires the language fallback and translation
// resolution (optional; without it Translation.T resolves nothing and localized
// object values render raw).
func (v *DocumentView) SetLanguageSupport(support LanguageSupport) {
	v.languageSupport = &support
}

// SetTranslationRecorder enables registration of explicitly translated texts.
func (v *DocumentView) SetTranslationRecorder(record func(context.Context, string, string, string) error) {
	v.recordTranslation = record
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

// SetVideoThumbnailSources provides the rendered video renditions
// (base + responsive variants) and poster URL for a config.
func (v *DocumentView) SetVideoThumbnailSources(lookup func(context.Context, int64, string) ([]VideoSource, string, error)) {
	v.videoThumbSources = lookup
}

// AssetContentURL is the thumbnail name that asks the asset URL function
// for the original file (the route differs for the public site and the
// protected preview).
const AssetContentURL = "content"

// SetResponsiveAssetSources provides authorized responsive thumbnail URLs.
func (v *DocumentView) SetResponsiveAssetSources(lookup func(context.Context, string, string) (AssetSources, error)) {
	v.responsiveSources = lookup
}

// SetAssetLookup supplies the authorized asset metadata lookup for image
// editables and bricks.
func (v *DocumentView) SetAssetLookup(lookup func(context.Context, int64) (*core.Asset, error)) {
	v.assetLookup = lookup
}

// SetAssetByPath supplies the authorized asset lookup by path for
// template helpers (Asset.ByPath).
func (v *DocumentView) SetAssetByPath(lookup func(context.Context, string) (*core.Asset, error)) {
	v.assetByPathLookup = lookup
}

// SetDocumentLookup supplies the authorized document lookup for the
// .Doc.Document template namespace.
func (v *DocumentView) SetDocumentLookup(lookup func(context.Context, int64) (*core.Document, error)) {
	v.documentLookup = lookup
}

// URLResolver builds the URL of a document id (absolute includes
// scheme + main domain of the document's site).
type URLResolver func(ctx context.Context, documentID int64, absolute bool) (string, error)

// SiteURLBuilder turns a site-relative path into a URL of the site
// (absolute includes scheme + main domain).
type SiteURLBuilder func(path string, absolute bool) string

// WebsiteResolver reads one website setting server-side: the text
// value and whether it references a document id.
type WebsiteResolver func(ctx context.Context, name string) (value string, isDocument bool, err error)

// SetWebsiteResolver wires the website-settings read for the
// .Doc.Website/.Doc.WebsiteURL template methods (server-side only —
// values never reach JS or anonymous API responses).
func (v *DocumentView) SetWebsiteResolver(resolver WebsiteResolver) {
	v.websiteResolver = resolver
}

// Website reads a website setting: the text for text settings, the
// referenced document's path for document settings ("" when unset).
func (v *DocumentView) Website(name string) string {
	if v.websiteResolver == nil {
		return ""
	}
	value, isDocument, err := v.websiteResolver(v.ctx, name)
	if err != nil || value == "" {
		return ""
	}
	if !isDocument {
		return value
	}
	documentID, parseErr := strconv.ParseInt(strings.TrimSpace(value), 10, 64)
	if parseErr != nil || documentID <= 0 {
		return ""
	}
	path, err := v.urlResolver(v.ctx, documentID, false)
	if err != nil {
		return ""
	}
	return path
}

// WebsiteURL reads a website setting as an absolute URL (for
// document-type settings: the document's URL on its site).
func (v *DocumentView) WebsiteURL(name string) string {
	if v.websiteResolver == nil {
		return ""
	}
	value, isDocument, err := v.websiteResolver(v.ctx, name)
	if err != nil || value == "" {
		return ""
	}
	if !isDocument {
		return value
	}
	documentID, parseErr := strconv.ParseInt(strings.TrimSpace(value), 10, 64)
	if parseErr != nil || documentID <= 0 {
		return ""
	}
	url, err := v.urlResolver(v.ctx, documentID, true)
	if err != nil {
		return ""
	}
	return url
}

// SetURLResolver wires the URL building for the .Doc.Path/.Doc.URL
// template methods (the core URL service resolves id → path → URL
// with one source for scheme and domain rules).
func (v *DocumentView) SetURLResolver(resolver URLResolver) {
	v.urlResolver = resolver
}

// SetSiteURLBuilder wires absolute URL building for site-relative
// paths ({{ .Doc.SiteURL "/pfad" }}).
func (v *DocumentView) SetSiteURLBuilder(builder SiteURLBuilder) {
	v.siteURLBuilder = builder
}

// Path is the path() template function: the current URL path of a
// document id — moves and renames stay correct, the id is the
// stable reference ("" for unknown ids, never a broken link).
func (v *DocumentView) Path(documentID int64) string {
	if documentID <= 0 || v.urlResolver == nil {
		return ""
	}
	path, err := v.urlResolver(v.ctx, documentID, false)
	if err != nil {
		return ""
	}
	return path
}

// URL is the url() template function: like Path, but absolute
// (scheme + main domain of the document's site).
func (v *DocumentView) URL(documentID int64) string {
	if documentID <= 0 || v.urlResolver == nil {
		return ""
	}
	url, err := v.urlResolver(v.ctx, documentID, true)
	if err != nil {
		return ""
	}
	return url
}

// SiteURL turns a site-relative path into a URL of the current site
// (absolute includes scheme + main domain).
func (v *DocumentView) SiteURL(path string) string {
	if v.siteURLBuilder == nil {
		return path
	}
	return v.siteURLBuilder(path, true)
}

// SetDocumentByPath supplies the path lookup for .Doc.Document.ByPath.
func (v *DocumentView) SetDocumentByPath(lookup func(context.Context, string) (*core.Document, error)) {
	v.documentByPath = lookup
}

// SetDocumentChildren supplies the direct-children lookup for
// .Doc.Document.Children/Descendants.
func (v *DocumentView) SetDocumentChildren(lookup func(context.Context, int64) ([]core.Document, error)) {
	v.documentChildren = lookup
}

// SnippetResolver renders a referenced document/object (snippet and
// renderlet editables) to HTML. It reports found=false for missing
// or invisible targets so the editable degrades instead of failing
// the page; genuine lookup failures are returned as errors.
type SnippetResolver func(ctx context.Context, kind string, id int64) (html string, found bool, err error)

// SetSnippetResolver supplies the snippet/renderlet renderer used by
// the core/snippet and core/renderlet editables.
func (v *DocumentView) SetSnippetResolver(resolver SnippetResolver) {
	v.snippetResolver = resolver
}

// assetPresentation resolves alt/title for an asset reference. A
// reference to a deleted or unknown asset is reported as missing
// (not an error): a stale editable/brick reference must degrade to
// a placeholder instead of failing the whole page render. Genuine
// lookup failures still propagate.
func (v *DocumentView) assetPresentation(assetID string) (string, string, bool, error) {
	id, err := strconv.ParseInt(assetID, 10, 64)
	if err != nil || id < 1 {
		return "", "", true, nil
	}
	if v.assetLookup == nil {
		return "", "", false, nil
	}
	if v.assetCache == nil {
		v.assetCache = make(map[int64]*core.Asset)
	}
	asset, ok := v.assetCache[id]
	if !ok {
		asset, err = v.assetLookup(v.ctx, id)
		if err != nil {
			if errors.Is(err, core.ErrNotFound) {
				v.assetCache[id] = nil
				return "", "", true, nil
			}
			return "", "", false, fmt.Errorf("load image asset %d metadata: %w", id, err)
		}
		v.assetCache[id] = asset
		if asset == nil {
			return "", "", true, nil
		}
	}
	if asset == nil {
		return "", "", true, nil
	}
	var metadata struct {
		Alt   map[string]string `json:"alt"`
		Title string            `json:"title"`
	}
	if len(asset.Metadata) > 0 {
		if err := json.Unmarshal(asset.Metadata, &metadata); err != nil {
			return "", "", false, fmt.Errorf("decode image asset %d metadata: %w", id, err)
		}
	}
	alt := ""
	if v.languageSupport != nil {
		for _, language := range v.assetLanguageChain() {
			if value := strings.TrimSpace(metadata.Alt[language]); value != "" {
				alt = value
				break
			}
		}
	} else {
		languages := make([]string, 0, len(metadata.Alt))
		for language := range metadata.Alt {
			languages = append(languages, language)
		}
		sort.Strings(languages)
		for _, language := range languages {
			if value := strings.TrimSpace(metadata.Alt[language]); value != "" {
				alt = value
				break
			}
		}
	}
	return alt, metadata.Title, false, nil
}

func (v *DocumentView) assetLanguageChain() []string {
	if v.languageSupport == nil {
		return nil
	}
	return v.languageSupport.Chain(v.languageSupport.Language)
}

func (v *DocumentView) imageHTML(assetID, thumbnail, altOverride, altFallback string, options ...Options) (template.HTML, string, string, error) {
	assetAlt, assetTitle, missing, err := v.assetPresentation(assetID)
	if err != nil {
		return "", "", "", err
	}
	if missing {
		// Stale reference (asset deleted or never existed) behaves
		// like an empty editable: publicly it renders nothing at
		// all; in editmode it shows the usual empty dropzone plus
		// a hint, so the reference can be refilled like a new
		// editable instead of failing the whole page.
		if !v.editmode {
			return "", "", "", nil
		}
		return imagePlaceholderFor(assetID), "", "", nil
	}
	alt := strings.TrimSpace(altOverride)
	if alt == "" {
		alt = assetAlt
	}
	if alt == "" {
		alt = altFallback
	}
	var sources AssetSources
	if v.responsiveSources != nil {
		sources, err = v.responsiveSources(v.ctx, assetID, thumbnail)
		if err != nil {
			return "", "", "", fmt.Errorf("load image sources: %w", err)
		}
	}
	image := Thumbnail{URL: v.assetFor(assetID, thumbnail), SrcSet: sources.SrcSet, Sources: sources.Sources}
	imageOptions := []Options{{"imgAttributes": map[string]any{
		"alt": alt, "title": assetTitle, "style": "max-width:100%",
	}}}
	imageOptions = append(imageOptions, options...)
	markup, err := image.HTML(imageOptions...)
	if err != nil {
		return "", "", "", fmt.Errorf("render image HTML: %w", err)
	}
	return markup, assetAlt, assetTitle, nil
}

// SetAssetFolderImages supplies the context-specific, authorized asset lookup.
func (v *DocumentView) SetAssetFolderImages(lookup func(context.Context, int64) ([]int64, error)) {
	v.assetFolderImages = lookup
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
		attrs += ` data-tonkago-value="` + template.HTMLEscapeString(fmt.Sprint(value)) + `"`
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
	// A video plays its original file: its asset_url is the content URL,
	// not a thumbnail (public and preview alike).
	assetVariant := ""
	if typeOf(kind) == "core/video" {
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
	if !ok {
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

// BrickInstance is one placed area brick resolved for templates
// ({{ .Doc.BrickByID "b123" }}, {{ range .Doc.Bricks "content" }}).
type BrickInstance struct {
	ID   string         `json:"id"`
	Type string         `json:"type"`
	Area string         `json:"area"`
	Data map[string]any `json:"data"`
}

func (v *DocumentView) brickInstances(area string) []BrickInstance {
	names := make([]string, 0, len(v.editables))
	for name := range v.editables {
		if strings.HasPrefix(name, "areas:") {
			names = append(names, name)
		}
	}
	sort.Strings(names)
	var result []BrickInstance
	for _, name := range names {
		brickArea := strings.TrimPrefix(name, "areas:")
		if area != "" && brickArea != area {
			continue
		}
		data := decodeEditableJSON(v.editables[name].Data)
		if data == nil {
			continue
		}
		rawBricks, _ := data["bricks"].([]any)
		for _, raw := range rawBricks {
			brick, ok := raw.(map[string]any)
			if !ok {
				continue
			}
			brickData, _ := brick["data"].(map[string]any)
			if brickData == nil {
				brickData = map[string]any{}
			}
			result = append(result, BrickInstance{
				ID:   stringOf(brick["id"]),
				Type: stringOf(brick["type"]),
				Area: brickArea,
				Data: brickData,
			})
		}
	}
	return result
}

// BrickByID returns the placed brick with the given id (any area) or nil.
func (v *DocumentView) BrickByID(id string) (*BrickInstance, error) {
	for _, brick := range v.brickInstances("") {
		if brick.ID == id {
			found := brick
			return &found, nil
		}
	}
	return nil, nil
}

// Bricks lists the placed bricks of one area ("" = all areas).
func (v *DocumentView) Bricks(area string) ([]BrickInstance, error) {
	return v.brickInstances(area), nil
}

func (v *DocumentView) assetByID(value any) (*TemplateAsset, error) {
	id, err := assetTreeID(value)
	if err != nil {
		return nil, err
	}
	if v.assetLookup == nil {
		return nil, fmt.Errorf("asset lookup unavailable")
	}
	asset, err := v.assetLookup(v.ctx, id)
	if err != nil || asset == nil {
		return nil, err
	}
	item, err := v.templateAsset(*asset)
	if err != nil {
		return nil, err
	}
	return &item, nil
}

func (v *DocumentView) assetByPath(path string) (*TemplateAsset, error) {
	if v.assetByPathLookup == nil {
		return nil, fmt.Errorf("asset path lookup unavailable")
	}
	asset, err := v.assetByPathLookup(v.ctx, path)
	if err != nil || asset == nil {
		return nil, err
	}
	item, err := v.templateAsset(*asset)
	if err != nil {
		return nil, err
	}
	return &item, nil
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

// linkedImage renders an image editable wrapped in its link editable
// (public); in editmode the plain image marker renders so the image
// stays editable inline.
func (v *DocumentView) linkedImage(imageName, linkName string, options ...Options) (template.HTML, error) {
	image, err := v.image(imageName, options...)
	if err != nil {
		return image, err
	}
	return wrapLinkedImage(image, v.editmode, v.linkData(linkName)), nil
}

func (b *BrickDocumentView) linkedImage(imageName, linkName string, options ...Options) (template.HTML, error) {
	image, err := b.image(imageName, options...)
	if err != nil {
		return image, err
	}
	return wrapLinkedImage(image, b.view.editmode, b.linkData(linkName)), nil
}

// Image places an image editable; the "thumbnail" option picks a
// thumbnail config for the public render, "title" is the drop hint.
func (v *DocumentView) image(name string, options ...Options) (template.HTML, error) {
	return v.renderImage(name, v.stored(name), options...)
}

func (v *DocumentView) renderImage(name string, data map[string]any, options ...Options) (template.HTML, error) {
	thumbnail := v.optionString(options, "thumbnail")
	hints := `data-tonkago-thumbnail="` + template.HTMLEscapeString(thumbnail) + `"`
	if title := v.optionString(options, "title"); title != "" {
		hints += ` data-tonkago-hint="` + template.HTMLEscapeString(title) + `"`
	}
	if folderID := optionText(v.option(options, "uploadFolderID")); folderID != "" {
		hints += ` data-tonkago-upload-folder-id="` + template.HTMLEscapeString(folderID) + `"`
	}
	if uploadPath := optionText(v.option(options, "uploadPath")); uploadPath != "" {
		hints += ` data-tonkago-upload-path="` + template.HTMLEscapeString(uploadPath) + `"`
	}
	assetURL := func(assetID string) string {
		return v.assetFor(assetID, thumbnail)
	}
	htmlOptions := Options{}
	for _, option := range options {
		for _, key := range []string{"pictureAttributes", "sourceAttributes", "imgAttributes", "pictureCallback", "sourceCallback", "imgCallback", "useDataSrc", "disableImgTag", "alt"} {
			if value, ok := option[key]; ok {
				htmlOptions[key] = value
			}
		}
	}
	renderData := make(map[string]any, len(data))
	for key, value := range data {
		renderData[key] = value
	}
	assetID := stringOf(data["asset_id"])
	// A reference to a deleted/unknown asset behaves exactly like
	// an empty editable: publicly it renders nothing at all, and
	// in editmode the marker/payload below carry no asset id, so
	// the existing empty-editable flows (search, upload, drag &
	// drop) refill it without ever loading the gone asset.
	missing := false
	if assetID != "" {
		if _, _, isMissing, err := v.assetPresentation(assetID); err == nil && isMissing {
			missing = true
		}
	}
	effectiveAssetID := assetID
	if missing {
		effectiveAssetID = ""
		delete(renderData, "asset_id")
	}
	if v.editmode && effectiveAssetID == "" {
		missingID := ""
		if missing {
			missingID = assetID
		}
		renderData["asset_placeholder"] = imagePlaceholderFor(missingID)
	}
	assetAlt := ""
	if effectiveAssetID != "" {
		markup, resolvedAssetAlt, assetTitle, err := v.imageHTML(assetID, thumbnail,
			stringOf(data["alt"]), stringOf(data["caption"]), htmlOptions)
		if err != nil {
			return "", fmt.Errorf("render image editable %q: %w", name, err)
		}
		renderData["asset_html"] = markup
		renderData["asset_alt"] = resolvedAssetAlt
		renderData["asset_title"] = assetTitle
		assetAlt = resolvedAssetAlt
		renderData["asset_html"], err = v.decorateImageMarkup(markup, assetID, data)
		if err != nil {
			return "", fmt.Errorf("render image editable %q features: %w", name, err)
		}
	}
	rendered := v.types.RenderWithSources("image", renderData, assetURL, nil, v.editmode)
	if !v.editmode {
		return template.HTML(rendered), nil
	}
	attrs := `data-tonkago-editable="` + template.HTMLEscapeString(name) + `" data-tonkago-type="image" ` + hints
	if effectiveAssetID != "" {
		attrs += ` data-tonkago-value="` + template.HTMLEscapeString(effectiveAssetID) + `"`
		if assetAlt != "" {
			attrs += ` data-tonkago-asset-alt="` + template.HTMLEscapeString(assetAlt) + `"`
		}
	}
	if languages := v.assetLanguageChain(); len(languages) > 0 {
		attrs += ` data-tonkago-languages="` + template.HTMLEscapeString(strings.Join(languages, ",")) + `"`
	}
	// Preserve the stored editable payload while rendering derived asset
	// metadata separately. A missing asset is stripped from the
	// payload so the editor treats the editable as empty (the
	// stored data itself stays untouched until a refill patches it).
	payloadData := data
	if missing {
		cleaned := make(map[string]any, len(data))
		for key, value := range data {
			if key != "asset_id" {
				cleaned[key] = value
			}
		}
		payloadData = cleaned
	}
	if payload, err := json.Marshal(payloadData); err == nil {
		attrs += ` data-tonkago-data="` + template.HTMLEscapeString(string(payload)) + `"`
	}
	return template.HTML("<span " + attrs + ">" + rendered + "</span>"), nil
}

// BrickDocumentView uses the brick's stored data with the shared editable renderer.
type BrickDocumentView struct {
	view *DocumentView
	data map[string]any
}

// textView supplies a brick field to the same renderers used by page editables.
func (b *BrickDocumentView) textView(name string) (*DocumentView, error) {
	view := *b.view
	view.editables = make(map[string]core.DocumentEditable)
	if value, ok := b.data[name]; ok {
		if _, isList := value.([]any); isList {
			value = strings.Join(editables.AssetIDs(value), ",")
		}
		data, err := json.Marshal(map[string]any{"text": value})
		if err != nil {
			return nil, fmt.Errorf("brick editable %q: %w", name, err)
		}
		view.editables[name] = core.DocumentEditable{Name: name, Data: data}
	}
	return &view, nil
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

func brickStorageMarker(rendered template.HTML, storage string, editmode bool) template.HTML {
	if !editmode {
		return rendered
	}
	return template.HTML(strings.Replace(string(rendered), "data-tonkago-editable=", `data-tonkago-brick-storage="`+storage+`" data-tonkago-editable=`, 1))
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

// AssetImages renders the selected assets or the direct images in an explicitly
// supplied folder using the same image renderer as image editables.
func (v *DocumentView) assetImages(value any, options ...Options) ([]template.HTML, error) {
	thumbnail := v.optionString(options, "thumbnail")
	if thumbnail == "" {
		thumbnail = "thumb"
	}
	ids := editables.AssetIDs(value)
	folderValue := v.option(options, "folderID")
	switch folderValue.(type) {
	case nil, string, int, int32, int64, float64, json.Number:
	default:
		return nil, fmt.Errorf("invalid asset folder value of type %T", folderValue)
	}
	if folder := strings.TrimSpace(optionText(folderValue)); folder != "" {
		id, err := strconv.ParseInt(folder, 10, 64)
		if err != nil || id < 1 {
			return nil, fmt.Errorf("invalid asset folder %q", folder)
		}
		if v.assetFolderImages == nil {
			return nil, fmt.Errorf("asset folder lookup unavailable")
		}
		folderIDs, err := v.assetFolderImages(v.ctx, id)
		if err != nil {
			return nil, fmt.Errorf("load asset folder %s: %w", folder, err)
		}
		ids = make([]string, 0, len(folderIDs))
		for _, assetID := range folderIDs {
			ids = append(ids, strconv.FormatInt(assetID, 10))
		}
	}
	pictures := make([]template.HTML, 0, len(ids))
	for _, id := range ids {
		id = strings.TrimSpace(id)
		if id == "" {
			continue
		}
		picture, _, _, err := v.imageHTML(id, thumbnail, "", "")
		if err != nil {
			return nil, fmt.Errorf("render asset image %q: %w", id, err)
		}
		pictures = append(pictures, picture)
	}
	return pictures, nil
}

// AssetImages makes the document asset helper available to brick templates.
func (b *BrickDocumentView) assetImages(value any, options ...Options) ([]template.HTML, error) {
	return b.view.assetImages(value, options...)
}

// Image places the brick's image editable with explicit template options.
func (b *BrickDocumentView) image(name string, options ...Options) (template.HTML, error) {
	flat, _ := b.view.option(options, "flat").(bool)
	data := make(map[string]any)
	if flat {
		for key, value := range b.data {
			data[key] = value
		}
		data["asset_id"] = b.data[name]
	} else if field, ok := b.data[name].(map[string]any); ok {
		for key, value := range field {
			data[key] = value
		}
	} else {
		data["asset_id"] = b.data[name]
	}
	rendered, err := b.view.renderImage(name, data, options...)
	if err != nil {
		return "", err
	}
	storage := "object"
	if flat {
		storage = "flat"
	}
	return brickStorageMarker(rendered, storage, b.view.editmode), nil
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

// Value returns the raw stored value of one editable (for select and
// layout options).
func (v *DocumentView) value(name string) any {
	return v.stored(name)["text"]
}

// Area renders one brick area (areablock): editmode wraps it in the
// tonkago-area marker with per-brick markers, public renders plain HTML.
func (v *DocumentView) area(name string) (template.HTML, error) {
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
		builder.WriteString(`<div class="tonkago-area" data-area="` + template.HTMLEscapeString(name) + `">`)
	}
	if len(content.Bricks) == 0 && v.editmode {
		builder.WriteString(`<p class="tonkago-empty">Leer — im Studio Bricks hinzufügen.</p>`)
	}
	shown := 0
	for _, brick := range content.Bricks {
		brickType, _ := brick["type"].(string)
		data, _ := brick["data"].(map[string]any)
		rendered, err := v.brick(brickType, data)
		if err != nil {
			return "", err
		}
		if v.editmode {
			builder.WriteString(`<div class="tonkago-brick" data-brick-type="` + template.HTMLEscapeString(brickType) + `">`)
			builder.WriteString(string(rendered))
			builder.WriteString(`</div>`)
			continue
		}
		// Readers get only bricks with visible content: an empty button,
		// an unfilled image or a blank text leaves no wrapper behind.
		if !hasVisibleMarkup(string(rendered)) {
			continue
		}
		shown++
		builder.WriteString(`<div class="tonkago-brick-plain">`)
		builder.WriteString(string(rendered))
		builder.WriteString(`</div>`)
	}
	if !v.editmode {
		if shown == 0 {
			return "", nil
		}
		return template.HTML(`<div class="tonkago-area-plain">` + builder.String() + `</div>`), nil
	}
	builder.WriteString(`</div>`)
	return template.HTML(builder.String()), nil
}

var (
	styleBlockPattern = regexp.MustCompile(`(?is)<style\b.*?</style>`)
	markupTagPattern  = regexp.MustCompile(`<[^>]*>`)
	mediaTagPattern   = regexp.MustCompile(`(?i)<(img|picture|video|audio|iframe|svg|embed|object|canvas|hr)\b`)
)

// hasVisibleMarkup reports whether rendered brick markup shows anything:
// text after the tags are removed, or a media element. Style blocks alone
// do not count.
func hasVisibleMarkup(markup string) bool {
	if mediaTagPattern.MatchString(markup) {
		return true
	}
	text := markupTagPattern.ReplaceAllString(styleBlockPattern.ReplaceAllString(markup, ""), "")
	return strings.TrimSpace(strings.ReplaceAll(text, "&nbsp;", " ")) != ""
}

// dedupeClasses keeps the first occurrence of each class name.
func dedupeClasses(classes string) string {
	seen := make(map[string]bool)
	var kept []string
	for _, name := range strings.Fields(classes) {
		if !seen[name] {
			seen[name] = true
			kept = append(kept, name)
		}
	}
	return strings.Join(kept, " ")
}

// Brick renders one brick using the same view as an area placement.
func (v *DocumentView) brick(brickType string, source map[string]any) (template.HTML, error) {
	sourceData := make(map[string]any, len(source))
	for key, value := range source {
		sourceData[key] = value
	}
	if definition, ok := v.bricks.Type(brickType); ok {
		v.trackBrick(definition)
	}
	data := make(map[string]any, len(sourceData)+2)
	for key, value := range sourceData {
		data[key] = value
	}
	if v.editmode {
		payload, err := json.Marshal(sourceData)
		if err != nil {
			return "", fmt.Errorf("encode brick %s: %w", brickType, err)
		}
		data["tonkago_payload"] = string(payload)
	}
	data["Doc"] = &BrickDocumentView{view: v, data: sourceData}
	// Derived asset keys (mirrors editables.enrich): gallery/slider
	// templates range .asset_urls, asset bricks read .asset_url.
	assetExists := func(id string) bool {
		if v.assetLookup == nil {
			return true
		}
		numericID, err := strconv.ParseInt(id, 10, 64)
		if err != nil {
			return false
		}
		asset, err := v.assetLookup(v.ctx, numericID)
		return err == nil && asset != nil
	}
	if id := strings.TrimSpace(stringOf(sourceData["asset_id"])); id != "" && assetExists(id) {
		// Videos play their original file; other assets keep the default thumbnail.
		variant := ""
		if v.assetLookup != nil {
			if numericID, err := strconv.ParseInt(id, 10, 64); err == nil {
				if asset, err := v.assetLookup(v.ctx, numericID); err == nil && asset != nil && asset.Type == core.AssetTypeVideo {
					variant = AssetContentURL
				}
			}
		}
		data["asset_url"] = v.assetFor(id, variant)
	}
	if ids := editables.AssetIDs(sourceData["asset_ids"]); len(ids) > 0 {
		urls := make([]string, 0, len(ids))
		for _, id := range ids {
			if id = strings.TrimSpace(id); id != "" && assetExists(id) {
				urls = append(urls, v.assetFor(id, ""))
			}
		}
		data["asset_urls"] = urls
		data["asset_ids_csv"] = strings.Join(ids, ",")
	}
	rendered, err := v.bricks.RenderBrick(brickType, data, v.editmode)
	if err != nil {
		return "", fmt.Errorf("render brick %s: %w", brickType, err)
	}
	return template.HTML(rendered), nil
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
	// language carries the render language support for Localized.
	language *LanguageSupport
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
func entryOf(ctx context.Context, summary core.ObjectSummary, support *LanguageSupport, resolver SourcedSelectResolver, depth int) ObjectEntry {
	data := map[string]any{}
	_ = json.Unmarshal(summary.Data, &data)
	if resolver != nil && depth == 0 {
		data = resolver(ctx, summary, data)
		for name, value := range data {
			if nested, ok := value.(*core.ObjectSummary); ok && nested != nil {
				entry := entryOf(ctx, *nested, support, resolver, depth+1)
				data[name] = &entry
			}
		}
	}
	return ObjectEntry{
		ID:        summary.ID,
		Key:       summary.Key,
		Path:      summary.Path,
		ClassKey:  summary.ClassKey,
		Published: summary.Published,
		Data:      data,
		language:  support,
	}
}

// Localized resolves one object field for the render language with the
// configured fallback chain (display-only: stored values stay
// untouched). Non-localized values pass through. Empty values resolve
// through the chain; a value in an unlisted language is the last resort.
func (o ObjectEntry) Localized(name string) any {
	raw, ok := o.Data[name]
	if !ok {
		return ""
	}
	values, isMap := raw.(map[string]any)
	if !isMap {
		return raw
	}
	if o.language == nil {
		return firstNonEmptyLocalized(values)
	}
	for _, code := range o.language.Chain(o.language.Language) {
		if value, ok := values[code]; ok && !isEmptyLocalized(value) {
			return value
		}
	}
	return firstNonEmptyLocalized(values)
}

func isEmptyLocalized(value any) bool {
	text, isString := value.(string)
	return value == nil || (isString && strings.TrimSpace(text) == "")
}

func firstNonEmptyLocalized(values map[string]any) any {
	names := make([]string, 0, len(values))
	for name := range values {
		names = append(names, name)
	}
	sort.Strings(names)
	for _, name := range names {
		if value := values[name]; !isEmptyLocalized(value) {
			return value
		}
	}
	return ""
}

// translationText resolves one translation text for the render language through the
// fallback chain (§5.2). Unknown keys render empty; with the debug
// switch the key prefixes the text so missing translations are visible.
func (v *DocumentView) translationText(key string) string {
	if v.languageSupport == nil {
		return ""
	}

	for _, code := range v.languageSupport.Chain(v.languageSupport.Language) {
		if text, ok := v.languageSupport.Texts[code][key]; ok {
			return v.markTranslation(key, text)
		}
	}
	return v.markTranslation(key, "")
}

// translate resolves and records an explicitly requested source text.
func (v *DocumentView) translate(key string, domains ...string) (string, error) {
	if v.languageSupport == nil {
		return "", fmt.Errorf("translation support unavailable")
	}
	if v.languageSupport.LoadError != nil {
		return "", fmt.Errorf("load translations: %w", v.languageSupport.LoadError)
	}
	if len(domains) > 1 {
		return "", fmt.Errorf("translate accepts at most one domain")
	}
	domain := "messages"
	if len(domains) == 1 {
		domain = domains[0]
	}
	key = strings.TrimSpace(key)
	if key == "" || len(key) > 1024 || strings.ContainsRune(key, 0) || domain == "" {
		return "", fmt.Errorf("invalid translation key or domain")
	}
	for _, code := range v.languageSupport.Chain(v.languageSupport.Language) {
		if text, ok := v.languageSupport.DomainTexts[domain][code][key]; ok && text != "" {
			return v.markTranslation(key, text), nil
		}
	}
	if v.recordTranslation == nil {
		// No recorder wired (anonymous public rendering): fall back
		// to the key text instead of failing the render; recording
		// missing keys stays an authenticated-preview feature.
		return v.markTranslation(key, key), nil
	}
	language := v.languageSupport.DefaultLanguage
	if language == "" {
		return "", fmt.Errorf("default translation language unavailable")
	}
	recordKey := domain + "\x00" + key
	if !v.recordedTranslations[recordKey] {
		if len(v.recordedTranslations) >= 128 {
			return "", fmt.Errorf("too many missing translations in one render")
		}
		if err := v.recordTranslation(v.ctx, domain, key, language); err != nil {
			return "", fmt.Errorf("register translation: %w", err)
		}
		if v.recordedTranslations == nil {
			v.recordedTranslations = make(map[string]bool)
		}
		v.recordedTranslations[recordKey] = true
	}
	return v.markTranslation(key, key), nil
}

func (v *DocumentView) markTranslation(key, text string) string {
	if v.languageSupport == nil || !v.languageSupport.DebugTranslations {
		return text
	}
	if text == "" {
		return "[" + key + "]"
	}
	return "[" + key + "] " + text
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
func (v *DocumentView) objectList(classKey string, options ...Options) *ObjectList {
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
		list.Items = append(list.Items, entryOf(v.ctx, summary, v.languageSupport, v.sourcedSelects, 0))
	}
	return list
}

// ObjectByID returns one published object by id; nil when missing or
// unpublished (templates check with {{ if . }}).
func (v *DocumentView) objectByID(id any) *ObjectEntry {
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
	entry := entryOf(v.ctx, *summary, v.languageSupport, v.sourcedSelects, 0)
	return &entry
}

// ObjectByPath returns one published object by path; nil when missing
// or unpublished.
func (v *DocumentView) objectByPath(path string) *ObjectEntry {
	if v.objects == nil {
		return nil
	}
	summary, err := v.objects.ObjectForTemplate(v.ctx, nil, path)
	if err != nil || summary == nil {
		return nil
	}
	entry := entryOf(v.ctx, *summary, v.languageSupport, v.sourcedSelects, 0)
	return &entry
}
