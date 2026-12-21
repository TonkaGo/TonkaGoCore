package imaging

import (
	"bytes"
	"context"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

const maxSVGBytes = 8 * 1024 * 1024

var safeSVGElements = map[string]bool{
	"svg": true, "g": true, "path": true, "rect": true, "circle": true,
	"ellipse": true, "line": true, "polyline": true, "polygon": true,
	"text": true, "tspan": true, "defs": true, "lineargradient": true,
	"radialgradient": true, "stop": true, "clippath": true, "mask": true,
	"pattern": true, "marker": true, "title": true, "desc": true,
	"symbol": true, "use": true,
}

// SanitizeSVG removes active content and external references before storing
// an SVG asset, and returns bounded raster dimensions for its thumbnail.
func SanitizeSVG(data []byte) ([]byte, int32, int32, error) {
	if len(data) == 0 || len(data) > maxSVGBytes {
		return nil, 0, 0, fmt.Errorf("SVG exceeds size limit")
	}
	decoder := xml.NewDecoder(bytes.NewReader(data))
	decoder.Strict = true
	var output bytes.Buffer
	encoder := xml.NewEncoder(&output)
	stack := make([]bool, 0, 16)
	rootSeen := false
	depth := 0
	nodes := 0
	var width, height float64
	var viewBoxWidth, viewBoxHeight float64
	for {
		token, err := decoder.Token()
		if err != nil {
			if errors.Is(err, io.EOF) {
				break
			}
			return nil, 0, 0, fmt.Errorf("parse SVG: %w", err)
		}
		switch item := token.(type) {
		case xml.Directive:
			return nil, 0, 0, fmt.Errorf("SVG directives and DTDs are not allowed")
		case xml.StartElement:
			if depth == 0 && rootSeen {
				return nil, 0, 0, fmt.Errorf("multiple SVG roots")
			}
			depth++
			nodes++
			if depth > 64 || nodes > 100_000 {
				return nil, 0, 0, fmt.Errorf("SVG structure exceeds limits")
			}
			if !rootSeen {
				if strings.ToLower(item.Name.Local) != "svg" {
					return nil, 0, 0, fmt.Errorf("document root is not SVG")
				}
				rootSeen = true
			}
			parentAllowed := len(stack) == 0 || stack[len(stack)-1]
			name := strings.ToLower(item.Name.Local)
			allowed := parentAllowed && safeSVGElements[name]
			if !allowed {
				stack = append(stack, false)
				continue
			}
			attrs := make([]xml.Attr, 0, len(item.Attr))
			for _, attr := range item.Attr {
				attrName := strings.ToLower(attr.Name.Local)
				value := strings.TrimSpace(attr.Value)
				if attr.Name.Space != "" && attrName != "xmlns" {
					continue
				}
				if strings.HasPrefix(attrName, "on") || attrName == "style" || attrName == "src" {
					continue
				}
				if attrName == "href" && !strings.HasPrefix(value, "#") {
					continue
				}
				lowerValue := strings.ToLower(value)
				if strings.Contains(lowerValue, "url(") {
					if !strings.HasPrefix(lowerValue, "url(#") || !strings.HasSuffix(value, ")") || strings.Count(lowerValue, "url(") != 1 {
						continue
					}
				}
				if depth == 1 {
					switch attrName {
					case "width":
						width = svgLength(value)
					case "height":
						height = svgLength(value)
					case "viewbox":
						parts := strings.Fields(strings.ReplaceAll(value, ",", " "))
						if len(parts) == 4 {
							viewBoxWidth, _ = strconv.ParseFloat(parts[2], 64)
							viewBoxHeight, _ = strconv.ParseFloat(parts[3], 64)
						}
					}
				}
				attrs = append(attrs, attr)
			}
			if err := encoder.EncodeToken(xml.StartElement{Name: xml.Name{Local: item.Name.Local}, Attr: attrs}); err != nil {
				return nil, 0, 0, fmt.Errorf("write sanitized SVG: %w", err)
			}
			stack = append(stack, true)
		case xml.EndElement:
			if len(stack) == 0 {
				return nil, 0, 0, fmt.Errorf("malformed SVG structure")
			}
			allowed := stack[len(stack)-1]
			stack = stack[:len(stack)-1]
			depth--
			if allowed {
				if err := encoder.EncodeToken(xml.EndElement{Name: xml.Name{Local: item.Name.Local}}); err != nil {
					return nil, 0, 0, fmt.Errorf("write sanitized SVG: %w", err)
				}
			}
		case xml.CharData:
			if depth == 0 && len(bytes.TrimSpace(item)) != 0 {
				return nil, 0, 0, fmt.Errorf("text outside SVG root")
			}
			if len(stack) > 0 && stack[len(stack)-1] {
				if err := encoder.EncodeToken(item); err != nil {
					return nil, 0, 0, fmt.Errorf("write sanitized SVG text: %w", err)
				}
			}
		case xml.Comment, xml.ProcInst:
		default:
			return nil, 0, 0, fmt.Errorf("unsupported SVG XML token")
		}
	}
	if !rootSeen || len(stack) != 0 {
		return nil, 0, 0, fmt.Errorf("incomplete SVG document")
	}
	if width <= 0 {
		width = viewBoxWidth
	}
	if height <= 0 {
		height = viewBoxHeight
	}
	if width <= 0 {
		width = 300
	}
	if height <= 0 {
		height = 150
	}
	rasterWidth, rasterHeight := int(math.Ceil(width)), int(math.Ceil(height))
	if err := validThumbnailDimensions(rasterWidth, rasterHeight); err != nil {
		return nil, 0, 0, fmt.Errorf("SVG dimensions: %w", err)
	}
	if err := encoder.Flush(); err != nil {
		return nil, 0, 0, fmt.Errorf("flush sanitized SVG: %w", err)
	}
	return output.Bytes(), int32(rasterWidth), int32(rasterHeight), nil
}

func svgLength(value string) float64 {
	value = strings.TrimSpace(strings.TrimSuffix(strings.TrimSpace(value), "px"))
	length, err := strconv.ParseFloat(value, 64)
	if err != nil || math.IsNaN(length) || math.IsInf(length, 0) || length < 1 || length > maxThumbnailPixels {
		return 0
	}
	return length
}

func rasterizeSVG(ctx context.Context, data []byte, width, height int) (result []byte, resultErr error) {
	if err := validThumbnailDimensions(width, height); err != nil {
		return nil, fmt.Errorf("SVG raster dimensions: %w", err)
	}
	converter, err := exec.LookPath("rsvg-convert")
	if err != nil {
		return nil, fmt.Errorf("SVG rasterization requires librsvg2-bin: %w", err)
	}
	dir, err := os.MkdirTemp("", "tonkago-svg-")
	if err != nil {
		return nil, fmt.Errorf("create SVG raster directory: %w", err)
	}
	input := filepath.Join(dir, "source.svg")
	output := filepath.Join(dir, "raster.png")
	defer func() {
		for _, path := range []string{input, output, dir} {
			if err := os.Remove(path); err != nil && !errors.Is(err, os.ErrNotExist) {
				resultErr = errors.Join(resultErr, fmt.Errorf("remove SVG temporary path: %w", err))
			}
		}
	}()
	if err := os.WriteFile(input, data, 0600); err != nil {
		return nil, fmt.Errorf("write sanitized SVG: %w", err)
	}
	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, converter, "--format=png", fmt.Sprintf("--width=%d", width),
		fmt.Sprintf("--height=%d", height), "--output="+output, input)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		return nil, fmt.Errorf("rasterize SVG: %w: %s", err, stderr.String())
	}
	return readLimitedImage(output)
}

func looksLikeSVG(data []byte) bool {
	if len(data) > 512 {
		data = data[:512]
	}
	return strings.Contains(strings.ToLower(strings.TrimSpace(string(data))), "<svg")
}
