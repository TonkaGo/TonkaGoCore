package service

// Brick and area registry (ARCHITECTURE.md §6.2): templates define the
// areas, the studio manages brick instances per area. v1 ships a built-in
// brick set; additional brick types can be registered at startup.

import (
	"sort"
	"sync"

	"github.com/patina-cms/patina/internal/core"
)

var (
	brickMu       sync.RWMutex
	brickRegistry = map[string]core.BrickType{
		"headline": {
			Key:   "headline",
			Label: "Überschrift",
			Fields: []core.BrickField{
				{Name: "text", Type: "input"},
			},
		},
		"richtext": {
			Key:   "richtext",
			Label: "Text (Rich)",
			Fields: []core.BrickField{
				{Name: "text", Type: "wysiwyg"},
			},
		},
		"image": {
			Key:   "image",
			Label: "Bild",
			Fields: []core.BrickField{
				{Name: "asset_id", Type: "asset"},
				{Name: "caption", Type: "input"},
			},
		},
		"link": {
			Key:   "link",
			Label: "Link",
			Fields: []core.BrickField{
				{Name: "label", Type: "input"},
				{Name: "target", Type: "input"},
			},
		},
		"gallery": {
			Key:   "gallery",
			Label: "Bildergalerie",
			Fields: []core.BrickField{
				{Name: "asset_ids", Type: "asset"},
			},
		},
	}
)

// areaRegistry maps a template name to its editable areas.
var (
	areaMu       sync.RWMutex
	areaRegistry = map[string][]string{
		"site/pages/default.html": {"content", "sidebar"},
		"site/pages/home.html":    {"hero", "content", "sidebar"},
	}
)

// RegisterBrickType adds a brick type (startup wiring for template
// bundles).
func RegisterBrickType(brickType core.BrickType) {
	brickMu.Lock()
	defer brickMu.Unlock()
	brickRegistry[brickType.Key] = brickType
}

// BrickTypes returns all registered brick types sorted by key.
func BrickTypes() []core.BrickType {
	brickMu.RLock()
	defer brickMu.RUnlock()
	types := make([]core.BrickType, 0, len(brickRegistry))
	for _, brickType := range brickRegistry {
		types = append(types, brickType)
	}
	sort.Slice(types, func(i, j int) bool { return types[i].Key < types[j].Key })
	return types
}

// RegisterTemplateAreas defines the editable areas of a template
// (startup wiring).
func RegisterTemplateAreas(template string, areas []string) {
	areaMu.Lock()
	defer areaMu.Unlock()
	areaRegistry[template] = areas
}

// TemplateAreas returns the editable areas of a template; unknown
// templates get the default area.
func TemplateAreas(template string) []string {
	areaMu.RLock()
	defer areaMu.RUnlock()
	if areas, ok := areaRegistry[template]; ok {
		return append([]string(nil), areas...)
	}
	return []string{"content"}
}
