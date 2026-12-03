package service

// Area registry (ARCHITECTURE.md §6.2): templates define the editable
// areas, the studio manages brick instances per area. Brick and
// editable TYPES come from the bricks extension package (disk-based);
// only the area registry lives here because areas belong to the site
// templates.

import "sync"

// areaRegistry maps a template name to its editable areas.
var (
	areaMu       sync.RWMutex
	areaRegistry = map[string][]string{
		"site/pages/default.html": {"content", "sidebar"},
		"site/pages/home.html":    {"hero", "content", "sidebar"},
	}
)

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
