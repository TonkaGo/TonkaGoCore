package render

import (
	"context"
	"encoding/json"
	"fmt"
	"html/template"
	"math"
	"net/url"
	"strconv"
	"strings"

	"github.com/TonkaGo/TonkaGoCore/internal/core"
	"github.com/TonkaGo/TonkaGoCore/internal/editables"
	"github.com/TonkaGo/TonkaGoCore/internal/imaging"
)

type imageCrop struct {
	left   float64
	top    float64
	width  float64
	height float64
}

// imagePlaceholderHTML marks an empty image editable in the editor. It
// carries no text: the studio editor writes the translated drop zone into
// it, and the public site never renders it.
const imagePlaceholderHTML template.HTML = `<div class="tonkago-image-placeholder tonkago-media-dropzone" role="img" data-placeholder="image" style="box-sizing:border-box;display:flex;flex-direction:column;align-items:center;justify-content:center;gap:6px;width:100%;min-height:118px;padding:20px 16px;border:1px dashed #b9c0c7;border-radius:4px;background:#f5f5f4;color:#6b7280;text-align:center;font:13px/1.4 system-ui,sans-serif;"></div>`

// imagePlaceholderFor returns the empty-image marker. A stale asset
// reference adds its id, so the editor can explain the missing file.
func imagePlaceholderFor(missingAssetID string) template.HTML {
	if missingAssetID == "" {
		return imagePlaceholderHTML
	}
	return template.HTML(strings.Replace(string(imagePlaceholderHTML), `data-placeholder="image"`,
		`data-placeholder="image" data-missing-asset="`+template.HTMLEscapeString(missingAssetID)+`"`, 1))
}

// ImageRegionSupport resolves how an image editable with a crop or
// overlays renders for one thumbnail config: query is appended to every
// rendition URL (the signed server-side crop; empty when the rendition
// cannot crop, e.g. the original file), frame is the part of the
// original image (percent) the rendition shows.
type ImageRegionSupport func(ctx context.Context, assetID, thumbnail string, region *imaging.Region) (query string, frame imaging.Region, err error)

// SetImageRegionSupport enables server-side crops and frame-aware
// overlays for image editables.
func (v *DocumentView) SetImageRegionSupport(support ImageRegionSupport) {
	v.imageRegion = support
}

// imageGeometry is the resolved crop/overlay placement of one image.
type imageGeometry struct {
	query      string         // appended to the rendition URLs
	frame      imaging.Region // visible part of the original
	serverCrop bool           // the rendition itself is cropped
}

var fullImageFrame = imaging.Region{X: 0, Y: 0, W: 100, H: 100}

func (v *DocumentView) imageGeometryFor(assetID, thumbnail string, data map[string]any) (imageGeometry, error) {
	geometry := imageGeometry{frame: fullImageFrame}
	crop, hasCrop, err := parseImageCrop(data["crop"])
	if err != nil {
		return geometry, err
	}
	hotspots, _ := data["hotspots"].([]any)
	markers, _ := data["marker"].([]any)
	if v.imageRegion == nil || (!hasCrop && len(hotspots) == 0 && len(markers) == 0) {
		return geometry, nil
	}
	var region *imaging.Region
	if hasCrop {
		region = &imaging.Region{X: crop.left, Y: crop.top, W: crop.width, H: crop.height}
	}
	query, frame, err := v.imageRegion(v.ctx, assetID, thumbnail, region)
	if err != nil {
		return geometry, err
	}
	if frame.Valid() {
		geometry.frame = frame
	}
	geometry.query = query
	geometry.serverCrop = hasCrop && query != ""
	return geometry, nil
}

// withQuery appends a query to every rendition URL of the thumbnail.
func (t Thumbnail) withQuery(query string) Thumbnail {
	add := func(raw string) string {
		if raw == "" {
			return raw
		}
		if strings.Contains(raw, "?") {
			return raw + "&" + query
		}
		return raw + "?" + query
	}
	srcset := func(raw string) string {
		if raw == "" {
			return raw
		}
		entries := strings.Split(raw, ", ")
		for index, entry := range entries {
			parts := strings.SplitN(strings.TrimSpace(entry), " ", 2)
			parts[0] = add(parts[0])
			entries[index] = strings.Join(parts, " ")
		}
		return strings.Join(entries, ", ")
	}
	result := Thumbnail{URL: add(t.URL), SrcSet: srcset(t.SrcSet)}
	if len(t.Sources) > 0 {
		result.Sources = make([]editables.AssetSource, len(t.Sources))
		for index, source := range t.Sources {
			source.URL = add(source.URL)
			source.SrcSet = srcset(source.SrcSet)
			result.Sources[index] = source
		}
	}
	return result
}

func (v *DocumentView) decorateImageMarkup(markup template.HTML, assetID string, data map[string]any) (template.HTML, error) {
	return v.decorateImageMarkupWith(markup, assetID, data, imageGeometry{frame: fullImageFrame})
}

// decorateImageMarkupWith wraps the image for its crop and overlays.
// A server-side crop (geometry.serverCrop) needs no CSS; without it the
// crop is drawn with CSS on the full image (original file renditions).
// Overlays are stored on the original and placed on the visible frame;
// the parts outside the rendition are dropped.
func (v *DocumentView) decorateImageMarkupWith(markup template.HTML, assetID string, data map[string]any, geometry imageGeometry) (template.HTML, error) {
	crop, hasCrop, err := parseImageCrop(data["crop"])
	if err != nil {
		return "", err
	}
	hotspots, err := imageOverlays(data["hotspots"], true)
	if err != nil {
		return "", fmt.Errorf("invalid image hotspots: %w", err)
	}
	markers, err := imageOverlays(data["marker"], false)
	if err != nil {
		return "", fmt.Errorf("invalid image markers: %w", err)
	}
	cssCrop := hasCrop && !geometry.serverCrop
	if !cssCrop && len(hotspots) == 0 && len(markers) == 0 {
		return markup, nil
	}
	// Missing asset (stale reference): the markup is already the
	// placeholder from imageHTML — decoration (crop math needs the
	// asset dimensions) must not fail the page over it.
	if _, _, missing, err := v.assetPresentation(assetID); err != nil {
		return "", err
	} else if missing {
		return markup, nil
	}

	frame := geometry.frame
	if !frame.Valid() {
		frame = fullImageFrame
	}
	var style strings.Builder
	style.WriteString("position:relative;display:inline-block;overflow:hidden;max-width:100%;vertical-align:top;")
	if cssCrop {
		width, height, err := v.imageDimensions(assetID)
		if err != nil {
			return "", err
		}
		cropAspect := width * crop.width / (height * crop.height)
		style.WriteString("aspect-ratio:")
		style.WriteString(numberText(cropAspect))
		style.WriteString(";display:block;width:100%;")
		frame = imaging.Region{X: crop.left, Y: crop.top, W: crop.width, H: crop.height}
	}
	var b strings.Builder
	b.WriteString(`<span class="tonkago-image-stage" style="`)
	b.WriteString(template.HTMLEscapeString(style.String()))
	b.WriteString(`">`)
	if cssCrop {
		pictureStyle := fmt.Sprintf(
			"position:absolute;left:%s%%;top:%s%%;width:%s%%;height:%s%%;max-width:none;",
			numberText(-crop.left/crop.width*100),
			numberText(-crop.top/crop.height*100),
			numberText(10000/crop.width),
			numberText(10000/crop.height),
		)
		imageStyle := "display:block;width:100%;height:100%;max-width:none;object-fit:fill;"
		b.WriteString(`<span class="tonkago-image-crop" style="`)
		b.WriteString(template.HTMLEscapeString(pictureStyle))
		b.WriteString(`">`)
		b.WriteString(rewriteImageStyle(markup, imageStyle))
		b.WriteString(`</span>`)
	} else {
		b.WriteString(string(markup))
	}
	for _, overlay := range append(hotspots, markers...) {
		left := (overlay.left - frame.X) / frame.W * 100
		top := (overlay.top - frame.Y) / frame.H * 100
		width := overlay.width / frame.W * 100
		height := overlay.height / frame.H * 100
		if overlay.marker {
			if left < 0 || top < 0 || left > 100 || top > 100 {
				continue // outside the visible part of the image
			}
		} else {
			right, bottom := math.Min(100, left+width), math.Min(100, top+height)
			left, top = math.Max(0, left), math.Max(0, top)
			width, height = right-left, bottom-top
			if width <= 0 || height <= 0 {
				continue
			}
		}
		b.WriteString(overlayHTML(overlay, overlayStyle(overlay.marker, left, top, width, height, v.editmode)))
	}
	b.WriteString(`</span>`)
	return template.HTML(b.String()), nil
}

// overlayHTML renders one marker or hotspot: a link when it has a
// target, otherwise a plain element carrying the title as tooltip.
// Classes (tonkago-image-marker / tonkago-image-hotspot) and data-name
// let themes restyle them.
func overlayHTML(overlay imageOverlay, style string) string {
	kind := "tonkago-image-hotspot"
	if overlay.marker {
		kind = "tonkago-image-marker"
	}
	label := overlay.title
	if label == "" {
		label = overlay.name
	}
	var b strings.Builder
	tag := "span"
	if overlay.href != "" {
		tag = "a"
	}
	b.WriteString("<" + tag + ` class="tonkago-image-overlay ` + kind + `"`)
	if overlay.href != "" {
		b.WriteString(` href="` + template.HTMLEscapeString(overlay.href) + `"`)
		if label == "" {
			label = overlay.href
		}
		b.WriteString(` aria-label="` + template.HTMLEscapeString(label) + `"`)
	} else {
		b.WriteString(` aria-hidden="true"`)
	}
	if overlay.title != "" {
		b.WriteString(` title="` + template.HTMLEscapeString(overlay.title) + `"`)
	}
	if overlay.name != "" {
		b.WriteString(` data-name="` + template.HTMLEscapeString(overlay.name) + `"`)
	}
	b.WriteString(` style="` + template.HTMLEscapeString(style) + `"></` + tag + `>`)
	return b.String()
}

type imageOverlay struct {
	left, top, width, height float64
	name, title, href        string
	marker                   bool
}

func parseImageCrop(value any) (imageCrop, bool, error) {
	if value == nil || value == "" {
		return imageCrop{}, false, nil
	}
	fields, ok := value.(map[string]any)
	if !ok {
		return imageCrop{}, false, fmt.Errorf("crop must be an object")
	}
	if percent, ok := fields["cropPercent"].(bool); !ok || !percent {
		return imageCrop{}, false, fmt.Errorf("crop coordinates must be percentages")
	}
	left, err := imagePercent(fields["cropLeft"], "crop X")
	if err != nil {
		return imageCrop{}, false, err
	}
	top, err := imagePercent(fields["cropTop"], "crop Y")
	if err != nil {
		return imageCrop{}, false, err
	}
	width, err := imagePercent(fields["cropWidth"], "crop width")
	if err != nil {
		return imageCrop{}, false, err
	}
	height, err := imagePercent(fields["cropHeight"], "crop height")
	if err != nil {
		return imageCrop{}, false, err
	}
	if width == 0 || height == 0 || left+width > 100 || top+height > 100 {
		return imageCrop{}, false, fmt.Errorf("crop is outside the image")
	}
	return imageCrop{left: left, top: top, width: width, height: height}, true, nil
}

func imagePercent(value any, label string) (float64, error) {
	number, ok := imageNumber(value)
	if !ok || math.IsNaN(number) || math.IsInf(number, 0) || number < 0 || number > 100 {
		return 0, fmt.Errorf("%s must be between 0 and 100", label)
	}
	return number, nil
}

func imageNumber(value any) (float64, bool) {
	switch number := value.(type) {
	case float64:
		return number, true
	case float32:
		return float64(number), true
	case int:
		return float64(number), true
	case int32:
		return float64(number), true
	case int64:
		return float64(number), true
	case json.Number:
		parsed, err := strconv.ParseFloat(string(number), 64)
		return parsed, err == nil
	case string:
		parsed, err := strconv.ParseFloat(number, 64)
		return parsed, err == nil
	default:
		return 0, false
	}
}

func imageOverlays(value any, hotspot bool) ([]imageOverlay, error) {
	if value == nil {
		return nil, nil
	}
	items, ok := value.([]any)
	if !ok {
		return nil, fmt.Errorf("must be an array")
	}
	result := make([]imageOverlay, 0, len(items))
	for i, item := range items {
		fields, ok := item.(map[string]any)
		if !ok {
			return nil, fmt.Errorf("item %d must be an object", i+1)
		}
		left, err := imagePercent(fields["left"], fmt.Sprintf("item %d X", i+1))
		if err != nil {
			return nil, err
		}
		top, err := imagePercent(fields["top"], fmt.Sprintf("item %d Y", i+1))
		if err != nil {
			return nil, err
		}
		width, height := 0.0, 0.0
		if hotspot {
			width, err = imagePercent(fields["width"], fmt.Sprintf("item %d width", i+1))
			if err != nil {
				return nil, err
			}
			height, err = imagePercent(fields["height"], fmt.Sprintf("item %d height", i+1))
			if err != nil {
				return nil, err
			}
			if width == 0 || height == 0 || left+width > 100 || top+height > 100 {
				return nil, fmt.Errorf("item %d is outside the image", i+1)
			}
		}
		name, err := overlayText(fields["name"], "name", i)
		if err != nil {
			return nil, err
		}
		title, err := overlayText(fields["title"], "title", i)
		if err != nil {
			return nil, err
		}
		rawHref, err := overlayText(fields["url"], "url", i)
		if err != nil {
			return nil, err
		}
		href := safeImageHref(rawHref)
		if strings.TrimSpace(rawHref) != "" && href == "" {
			return nil, fmt.Errorf("item %d has an unsafe link URL", i+1)
		}
		result = append(result, imageOverlay{
			left: left, top: top, width: width, height: height,
			name: name, title: title, href: href, marker: !hotspot,
		})
	}
	return result, nil
}

func overlayText(value any, field string, index int) (string, error) {
	if value == nil {
		return "", nil
	}
	text, ok := value.(string)
	if !ok {
		return "", fmt.Errorf("item %d %s must be text", index+1, field)
	}
	return text, nil
}

func safeImageHref(raw string) string {
	raw = strings.TrimSpace(raw)
	if raw == "" || strings.ContainsAny(raw, "\\") {
		return ""
	}
	for _, char := range raw {
		if char < 0x20 || char == 0x7f {
			return ""
		}
	}
	parsed, err := url.Parse(raw)
	if err != nil {
		return ""
	}
	switch strings.ToLower(parsed.Scheme) {
	case "", "http", "https", "mailto", "tel":
		if parsed.Scheme == "" && strings.HasPrefix(raw, "//") {
			return ""
		}
		return raw
	default:
		return ""
	}
}

func (v *DocumentView) imageDimensions(assetID string) (float64, float64, error) {
	id, err := strconv.ParseInt(assetID, 10, 64)
	if err != nil || id < 1 {
		return 0, 0, fmt.Errorf("invalid image asset ID %q", assetID)
	}
	asset := v.assetCache[id]
	if asset == nil && v.assetLookup != nil {
		asset, err = v.assetLookup(v.ctx, id)
		if err != nil {
			return 0, 0, fmt.Errorf("load image asset %d dimensions: %w", id, err)
		}
		if asset == nil {
			return 0, 0, fmt.Errorf("load image asset %d dimensions: asset not found", id)
		}
		if v.assetCache == nil {
			v.assetCache = make(map[int64]*core.Asset)
		}
		v.assetCache[id] = asset
	}
	if asset == nil || asset.Width == nil || asset.Height == nil || *asset.Width < 1 || *asset.Height < 1 {
		return 0, 0, fmt.Errorf("image crop requires asset dimensions")
	}
	return float64(*asset.Width), float64(*asset.Height), nil
}

func overlayStyle(marker bool, left, top, width, height float64, editmode bool) string {
	base := fmt.Sprintf("position:absolute;display:block;left:%s%%;top:%s%%;text-decoration:none;color:inherit;z-index:2;", numberText(left), numberText(top))
	pointer := ""
	if editmode {
		pointer = "pointer-events:none;"
	}
	if marker {
		return base + "width:18px;height:18px;transform:translate(-50%,-50%);box-sizing:border-box;border:2px solid #fff;border-radius:50%;background:#df4b32;box-shadow:0 1px 5px #0008;" + pointer
	}
	style := base + fmt.Sprintf("width:%s%%;height:%s%%;box-sizing:border-box;", numberText(width), numberText(height))
	if editmode {
		// Visible to editors only: on the site a hotspot is an invisible
		// click area (tooltip from its title) the theme may style.
		style += "border:2px dashed #df4b32;background:rgba(223,75,50,.12);"
	}
	return style + pointer
}

func numberText(value float64) string {
	return strconv.FormatFloat(value, 'f', -1, 64)
}

func optionText(value any) string {
	switch typed := value.(type) {
	case string:
		return strings.TrimSpace(typed)
	case int, int32, int64, float64, json.Number:
		return fmt.Sprint(typed)
	default:
		return ""
	}
}

func rewriteImageStyle(markup template.HTML, imageStyle string) string {
	raw := string(markup)
	raw = strings.Replace(raw, "<picture", `<picture style="position:relative;width:100%;height:100%;max-width:none;"`, 1)
	if strings.Contains(raw, "<img ") {
		raw = strings.Replace(raw, `style="max-width:100%"`, `style="`+imageStyle+`"`, 1)
	}
	return raw
}
