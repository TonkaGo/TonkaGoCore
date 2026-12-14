package render

import (
	"encoding/json"
	"fmt"
	"html/template"
	"math"
	"strconv"
	"strings"
)

// VideoThumbnail is the template-facing representation of a named
// video rendition set (ReferenceCMS-style): a <video> element with
// responsive <source> children per media query, analogous to the
// picture markup for image thumbnails.
type VideoThumbnail struct {
	URL     string
	Poster  string
	Sources []VideoSource
}

// VideoSource is one responsive rendition.
type VideoSource struct {
	Media string
	URL   string
	Type  string
}

// VideoThumbnail resolves a video asset ID and a named video
// thumbnail config. Renditions are rendered in the background; until
// a rendition is ready the helper falls back to the original asset
// URL so the page never breaks.
func (v *DocumentView) videoThumbnail(assetID any, name string) (VideoThumbnail, error) {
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
			return VideoThumbnail{}, fmt.Errorf("invalid video thumbnail asset ID %v", value)
		}
		raw = strconv.FormatFloat(value, 'f', 0, 64)
	default:
		return VideoThumbnail{}, fmt.Errorf("invalid video thumbnail asset ID of type %T", assetID)
	}
	id, err := strconv.ParseInt(raw, 10, 64)
	if err != nil || id < 1 {
		return VideoThumbnail{}, fmt.Errorf("invalid video thumbnail asset ID %q", raw)
	}
	if name == "" {
		return VideoThumbnail{}, fmt.Errorf("video thumbnail configuration name is required")
	}
	result := VideoThumbnail{URL: v.assetFor(raw, "")}
	if v.videoThumbSources != nil {
		sources, poster, err := v.videoThumbSources(v.ctx, id, name)
		if err != nil {
			// Missing asset/config references (stale template data)
			// degrade to an empty rendition set instead of failing
			// the whole page render.
			return VideoThumbnail{}, nil
		}
		result.Sources = sources
		result.Poster = poster
		if len(sources) > 0 {
			// The base rendition (-1) is URL; variants live in Sources.
			result.URL = ""
		}
	}
	return result, nil
}

// videoThumbnailSources is wired by the caller when the video
// thumbnail service is available; it resolves the rendered
// renditions (base + responsive variants) for template use.
type videoThumbnailLookup func(assetID int64, configName string) ([]VideoSource, string, error)

var _ videoThumbnailLookup

// HTML generates a <video> element with responsive sources and an
// optional poster.
func (t VideoThumbnail) HTML(options ...Options) (template.HTML, error) {
	videoAttrs := map[string]string{}
	sourceAttrs := map[string]string{}
	for _, option := range options {
		for key, value := range option {
			switch key {
			case "videoAttributes":
				attrs, ok := value.(map[string]any)
				if !ok {
					return "", fmt.Errorf("videoAttributes must be a dict")
				}
				for name, val := range attrs {
					videoAttrs[name] = fmt.Sprint(val)
				}
			case "sourceAttributes":
				attrs, ok := value.(map[string]any)
				if !ok {
					return "", fmt.Errorf("sourceAttributes must be a dict")
				}
				for name, val := range attrs {
					sourceAttrs[name] = fmt.Sprint(val)
				}
			default:
				return "", fmt.Errorf("unknown video thumbnail HTML option %q", key)
			}
		}
	}
	var b strings.Builder
	b.WriteString("<video")
	if t.Poster != "" {
		videoAttrs["poster"] = t.Poster
	}
	if err := writeVideoAttrs(&b, videoAttrs); err != nil {
		return "", err
	}
	b.WriteString(">")
	for _, source := range t.Sources {
		b.WriteString("<source")
		if source.Media != "" {
			b.WriteString(" media=\"")
			b.WriteString(template.HTMLEscapeString(source.Media))
			b.WriteString("\"")
		}
		if source.Type != "" {
			b.WriteString(" type=\"")
			b.WriteString(template.HTMLEscapeString(source.Type))
			b.WriteString("\"")
		}
		b.WriteString(" src=\"")
		b.WriteString(template.HTMLEscapeString(source.URL))
		b.WriteString("\"")
		if err := writeVideoAttrs(&b, sourceAttrs); err != nil {
			return "", err
		}
		b.WriteString(">")
	}
	if t.URL != "" {
		b.WriteString("<a href=\"")
		b.WriteString(template.HTMLEscapeString(t.URL))
		b.WriteString("\">Video</a>")
	}
	b.WriteString("</video>")
	return template.HTML(b.String()), nil
}

func writeVideoAttrs(b *strings.Builder, attrs map[string]string) error {
	keys := make([]string, 0, len(attrs))
	for key := range attrs {
		keys = append(keys, key)
	}
	// stable order
	for i := 0; i < len(keys); i++ {
		for j := i + 1; j < len(keys); j++ {
			if keys[j] < keys[i] {
				keys[i], keys[j] = keys[j], keys[i]
			}
		}
	}
	for _, key := range keys {
		if !validVideoAttribute(key) {
			return fmt.Errorf("unsupported video HTML attribute %q", key)
		}
		if attrs[key] == "" {
			// boolean attributes (controls, autoplay, muted, loop)
			b.WriteString(" ")
			b.WriteString(key)
			continue
		}
		b.WriteString(" ")
		b.WriteString(key)
		b.WriteString("=\"")
		b.WriteString(template.HTMLEscapeString(attrs[key]))
		b.WriteString("\"")
	}
	return nil
}

func validVideoAttribute(name string) bool {
	switch name {
	case "id", "class", "width", "height", "controls", "autoplay", "muted", "loop", "playsinline", "preload", "poster", "title", "role":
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
