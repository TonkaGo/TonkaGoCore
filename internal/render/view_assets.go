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
	"html/template"
	"log/slog"
	"sort"
	"strconv"
	"strings"

	"github.com/TonkaGo/TonkaGoCore/internal/core"
	"github.com/TonkaGo/TonkaGoCore/internal/editables"
)

type AssetSources struct {
	SrcSet  string
	Sources []editables.AssetSource
}

// SetVideoThumbnailSources provides the rendered video renditions
// (base + responsive variants) and poster URL for a config.
func (v *DocumentView) SetVideoThumbnailSources(lookup func(context.Context, int64, string) ([]VideoSource, string, error)) {
	v.videoThumbSources = lookup
}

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

// assetTextSet holds the presentation texts of an image asset, already
// resolved to the language of the rendered document.
type assetTextSet struct {
	Alt         string
	Title       string
	Description string
	Copyright   string
}

// assetPresentation resolves alt/title for an asset reference. A
// reference to a deleted or unknown asset is reported as missing
// (not an error): a stale editable/brick reference must degrade to
// a placeholder instead of failing the whole page render. Genuine
// lookup failures still propagate.
func (v *DocumentView) assetPresentation(assetID string) (string, string, bool, error) {
	texts, missing, err := v.assetTexts(assetID)
	return texts.Alt, texts.Title, missing, err
}

// assetTexts resolves alt text, title, SEO description and copyright of
// an asset. Alt, title and description are localized: either a map
// language → text or (legacy) one plain string valid for every
// language; they resolve along the document's language chain, then the
// language-neutral value. The copyright is one text for all languages.
func (v *DocumentView) assetTexts(assetID string) (assetTextSet, bool, error) {
	id, err := strconv.ParseInt(assetID, 10, 64)
	if err != nil || id < 1 {
		return assetTextSet{}, true, nil
	}
	if v.assetLookup == nil {
		return assetTextSet{}, false, nil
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
				return assetTextSet{}, true, nil
			}
			return assetTextSet{}, false, fmt.Errorf("load image asset %d metadata: %w", id, err)
		}
		v.assetCache[id] = asset
	}
	if asset == nil {
		return assetTextSet{}, true, nil
	}
	var metadata struct {
		Alt            localizedText `json:"alt"`
		Title          localizedText `json:"title"`
		SEODescription localizedText `json:"seo_description"`
		Copyright      string        `json:"copyright"`
	}
	if len(asset.Metadata) > 0 {
		if err := json.Unmarshal(asset.Metadata, &metadata); err != nil {
			// A malformed text field must not take down every page
			// that shows the image: render without the texts.
			slog.Warn("asset metadata not decodable", "asset_id", id, "error", err)
			return assetTextSet{}, false, nil
		}
	}
	chain := v.assetLanguageChain()
	return assetTextSet{
		Alt:         metadata.Alt.resolve(chain, v.languageSupport != nil),
		Title:       metadata.Title.resolve(chain, v.languageSupport != nil),
		Description: metadata.SEODescription.resolve(chain, v.languageSupport != nil),
		Copyright:   strings.TrimSpace(metadata.Copyright),
	}, false, nil
}

// localizedText is a metadata text that is either one plain string
// (valid for every language, stored under "") or a map language → text.
type localizedText map[string]string

func (l *localizedText) UnmarshalJSON(data []byte) error {
	trimmed := strings.TrimSpace(string(data))
	if trimmed == "" || trimmed == "null" {
		*l = nil
		return nil
	}
	var plain string
	if err := json.Unmarshal(data, &plain); err == nil {
		*l = localizedText{"": plain}
		return nil
	}
	var byLanguage map[string]string
	if err := json.Unmarshal(data, &byLanguage); err != nil {
		return err
	}
	*l = byLanguage
	return nil
}

// resolve picks the text for the language chain (document language,
// then its fallbacks), then the language-neutral value. Without
// language support (single-language sites) the neutral value wins,
// otherwise the first filled language in code order.
func (l localizedText) resolve(chain []string, languageAware bool) string {
	if len(l) == 0 {
		return ""
	}
	if languageAware {
		for _, language := range chain {
			if value := strings.TrimSpace(l[language]); value != "" {
				return value
			}
		}
		return strings.TrimSpace(l[""])
	}
	if value := strings.TrimSpace(l[""]); value != "" {
		return value
	}
	languages := make([]string, 0, len(l))
	for language := range l {
		languages = append(languages, language)
	}
	sort.Strings(languages)
	for _, language := range languages {
		if value := strings.TrimSpace(l[language]); value != "" {
			return value
		}
	}
	return ""
}

func (v *DocumentView) assetLanguageChain() []string {
	if v.languageSupport == nil {
		return nil
	}
	return v.languageSupport.Chain(v.languageSupport.Language)
}

func (v *DocumentView) imageHTML(assetID, thumbnail, altOverride, altFallback, urlQuery string, options ...Options) (template.HTML, string, string, error) {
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
	if urlQuery != "" {
		image = image.withQuery(urlQuery)
	}
	imageOptions := []Options{{"imgAttributes": map[string]any{
		"alt": alt, "title": assetTitle, "style": "max-width:100%", "loading": "lazy",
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
		geometry, err := v.imageGeometryFor(assetID, thumbnail, data)
		if err != nil {
			return "", fmt.Errorf("render image editable %q features: %w", name, err)
		}
		markup, resolvedAssetAlt, assetTitle, err := v.imageHTML(assetID, thumbnail,
			stringOf(data["alt"]), stringOf(data["caption"]), geometry.query, htmlOptions)
		if err != nil {
			return "", fmt.Errorf("render image editable %q: %w", name, err)
		}
		renderData["asset_html"] = markup
		renderData["asset_alt"] = resolvedAssetAlt
		renderData["asset_title"] = assetTitle
		// Localized SEO description and the credit line for custom
		// image markup (figcaption, structured data); cached lookup.
		if texts, _, textErr := v.assetTexts(assetID); textErr == nil {
			renderData["asset_description"] = texts.Description
			renderData["asset_copyright"] = texts.Copyright
		}
		assetAlt = resolvedAssetAlt
		renderData["asset_html"], err = v.decorateImageMarkupWith(markup, assetID, data, geometry)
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
		picture, _, _, err := v.imageHTML(id, thumbnail, "", "", "")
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

// assetImage renders one asset (id, or an asset value) with a named
// thumbnail configuration as a complete image element. Options: alt,
// class, loading (default "lazy"), imgAttributes, pictureAttributes.
// Nothing renders for an empty value or a missing asset.
func (v *DocumentView) assetImage(value any, thumbnail string, options ...Options) (template.HTML, error) {
	if strings.TrimSpace(optionText(value)) == "" {
		return "", nil
	}
	id, err := assetTreeID(value)
	if err != nil {
		return "", nil
	}
	if thumbnail == "" {
		thumbnail = "thumb"
	}
	attrs := map[string]any{"loading": "lazy"}
	alt := ""
	passthrough := []Options{}
	for _, set := range options {
		for key, val := range set {
			switch key {
			case "alt":
				alt = optionText(val)
			case "class", "loading", "width", "height", "title", "id":
				attrs[key] = val
			default:
				passthrough = append(passthrough, Options{key: val})
			}
		}
	}
	markup, _, _, err := v.imageHTML(strconv.FormatInt(id, 10), thumbnail, alt, "", "", append([]Options{{"imgAttributes": attrs}}, passthrough...)...)
	return markup, err
}
