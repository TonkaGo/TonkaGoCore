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
	"sort"
	"strconv"
	"strings"

	"github.com/tonkago/tonkago/internal/core"
	"github.com/tonkago/tonkago/internal/editables"
)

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

func brickStorageMarker(rendered template.HTML, storage string, editmode bool) template.HTML {
	if !editmode {
		return rendered
	}
	return template.HTML(strings.Replace(string(rendered), "data-tonkago-editable=", `data-tonkago-brick-storage="`+storage+`" data-tonkago-editable=`, 1))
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
