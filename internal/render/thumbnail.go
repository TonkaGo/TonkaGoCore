package render

import (
	"encoding/json"
	"fmt"
	"html/template"
	"math"
	"sort"
	"strconv"
	"strings"

	"github.com/TonkaGo/TonkaGoCore/internal/editables"
)

// Thumbnail is the template-facing representation of a named image preset.
type Thumbnail struct {
	URL     string
	SrcSet  string
	Sources []editables.AssetSource
}

// Thumbnail resolves an image asset ID and a named thumbnail configuration.
func (v *DocumentView) thumbnail(assetID any, name string) (Thumbnail, error) {
	var raw string
	switch value := assetID.(type) {
	case string:
		raw = value
	case json.Number:
		raw = string(value)
	case int:
		raw = strconv.Itoa(value)
	case int32:
		raw = strconv.FormatInt(int64(value), 10)
	case int64:
		raw = strconv.FormatInt(value, 10)
	case float64:
		if value < 1 || value > 1<<53 || math.Trunc(value) != value {
			return Thumbnail{}, fmt.Errorf("invalid thumbnail asset ID %v", value)
		}
		raw = strconv.FormatFloat(value, 'f', 0, 64)
	default:
		return Thumbnail{}, fmt.Errorf("invalid thumbnail asset ID of type %T", assetID)
	}
	id, err := strconv.ParseInt(raw, 10, 64)
	if err != nil || id < 1 {
		return Thumbnail{}, fmt.Errorf("invalid thumbnail asset ID %q", raw)
	}
	if name == "" {
		return Thumbnail{}, fmt.Errorf("thumbnail configuration name is required")
	}
	idString := strconv.FormatInt(id, 10)
	result := Thumbnail{URL: v.assetFor(idString, name)}
	if v.responsiveSources != nil {
		sources, err := v.responsiveSources(v.ctx, idString, name)
		if err != nil {
			return Thumbnail{}, fmt.Errorf("resolve thumbnail %q: %w", name, err)
		}
		result.SrcSet = sources.SrcSet
		result.Sources = sources.Sources
	}
	return result, nil
}

// Media returns the URL of a named media-query variant.
func (t Thumbnail) Media(media string) (string, error) {
	for _, source := range t.Sources {
		if source.Media == media {
			return source.URL, nil
		}
	}
	return "", fmt.Errorf("thumbnail media query %q not found", media)
}

// HTML generates an image or picture with validated custom attributes.
func (t Thumbnail) HTML(options ...Options) (template.HTML, error) {
	pictureAttrs := map[string]string{}
	sourceAttrs := map[string]string{}
	imgAttrs := map[string]string{"alt": ""}
	callbacks := map[string]func(map[string]string) map[string]string{}
	useDataSrc, disableImg := false, false
	var explicitAlt *string
	for _, option := range options {
		for key, value := range option {
			switch key {
			case "pictureAttributes", "sourceAttributes", "imgAttributes":
				attrs, ok := value.(map[string]any)
				if !ok {
					return "", fmt.Errorf("%s must be a dict", key)
				}
				target := imgAttrs
				switch key {
				case "pictureAttributes":
					target = pictureAttrs
				case "sourceAttributes":
					target = sourceAttrs
				}
				for name, val := range attrs {
					target[name] = fmt.Sprint(val)
				}
			case "alt":
				text, ok := value.(string)
				if !ok {
					return "", fmt.Errorf("alt must be a string")
				}
				explicitAlt = &text
			case "pictureCallback", "sourceCallback", "imgCallback":
				callback, ok := value.(func(map[string]string) map[string]string)
				if !ok {
					return "", fmt.Errorf("%s must be an attribute callback", key)
				}
				callbacks[key] = callback
			case "useDataSrc", "disableImgTag":
				flag, ok := value.(bool)
				if !ok {
					return "", fmt.Errorf("%s must be a boolean", key)
				}
				if key == "useDataSrc" {
					useDataSrc = flag
				} else {
					disableImg = flag
				}
			default:
				return "", fmt.Errorf("unknown thumbnail HTML option %q", key)
			}
		}
	}
	if explicitAlt != nil {
		imgAttrs["alt"] = *explicitAlt
	}
	if callback := callbacks["pictureCallback"]; callback != nil {
		pictureAttrs = callback(pictureAttrs)
	}
	if callback := callbacks["imgCallback"]; callback != nil {
		imgAttrs = callback(imgAttrs)
	}
	var b strings.Builder
	picture := len(t.Sources) > 0 || len(pictureAttrs) > 0 || disableImg
	if picture {
		b.WriteString("<picture")
		if err := writeThumbnailAttrs(&b, pictureAttrs); err != nil {
			return "", err
		}
		b.WriteString(">")
	}
	for _, source := range t.Sources {
		b.WriteString("<source media=\"")
		b.WriteString(template.HTMLEscapeString(source.Media))
		b.WriteString("\" ")
		if useDataSrc {
			b.WriteString("data-")
		}
		b.WriteString("srcset=\"")
		srcset := source.SrcSet
		if srcset == "" {
			srcset = source.URL
		}
		b.WriteString(template.HTMLEscapeString(srcset))
		b.WriteString("\"")
		attrs := sourceAttrs
		if callback := callbacks["sourceCallback"]; callback != nil {
			attrs = make(map[string]string, len(sourceAttrs))
			for key, value := range sourceAttrs {
				attrs[key] = value
			}
			attrs = callback(attrs)
		}
		if err := writeThumbnailAttrs(&b, attrs); err != nil {
			return "", err
		}
		b.WriteString(">")
	}
	if !disableImg {
		b.WriteString("<img ")
		if useDataSrc {
			b.WriteString("data-")
		}
		b.WriteString("src=\"")
		b.WriteString(template.HTMLEscapeString(t.URL))
		b.WriteString("\"")
		if t.SrcSet != "" {
			b.WriteString(" ")
			if useDataSrc {
				b.WriteString("data-")
			}
			b.WriteString("srcset=\"")
			b.WriteString(template.HTMLEscapeString(t.SrcSet))
			b.WriteString("\"")
		}
		if err := writeThumbnailAttrs(&b, imgAttrs); err != nil {
			return "", err
		}
		b.WriteString(">")
	}
	if picture {
		b.WriteString("</picture>")
	}
	return template.HTML(b.String()), nil
}

func writeThumbnailAttrs(b *strings.Builder, attrs map[string]string) error {
	keys := make([]string, 0, len(attrs))
	for key := range attrs {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	for _, key := range keys {
		if !validThumbnailAttribute(key) {
			return fmt.Errorf("unsupported thumbnail HTML attribute %q", key)
		}
		if key == "style" && attrs[key] != "max-width:100%" {
			return fmt.Errorf("unsupported thumbnail style %q", attrs[key])
		}
		b.WriteString(" ")
		b.WriteString(key)
		b.WriteString("=\"")
		b.WriteString(template.HTMLEscapeString(attrs[key]))
		b.WriteString("\"")
	}
	return nil
}

func validThumbnailAttribute(name string) bool {
	switch name {
	case "id", "class", "alt", "title", "width", "height", "loading", "decoding", "fetchpriority", "sizes", "role", "style":
		return true
	}
	if !strings.HasPrefix(name, "data-") && !strings.HasPrefix(name, "aria-") {
		return false
	}
	for _, c := range name {
		if (c < 'a' || c > 'z') && (c < '0' || c > '9') && c != '-' {
			return false
		}
	}
	return !strings.HasSuffix(name, "-")
}
