package service

// Area registry (ARCHITECTURE.md §6.2): templates define the editable
// areas, the studio manages brick instances per area. Brick and
// editable TYPES come from the bricks extension package (disk-based);
// only the area registry lives here because areas belong to the site
// templates.

import (
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

var templateAreaPattern = regexp.MustCompile(`\.Editable\.Area\s+"([^"]+)"`)

// ParseTemplateAreas extracts the editable area names a template
// places, in first-use order, duplicates dropped. Names that are
// not plain identifiers are ignored.
func ParseTemplateAreas(content []byte) []string {
	var areas []string
	seen := map[string]bool{}
	for _, match := range templateAreaPattern.FindAllSubmatch(content, -1) {
		name := string(match[1])
		if seen[name] || !validAreaName(name) {
			continue
		}
		seen[name] = true
		areas = append(areas, name)
	}
	return areas
}

func validAreaName(name string) bool {
	if name == "" {
		return false
	}
	for _, r := range name {
		if (r < 'a' || r > 'z') && (r < '0' || r > '9') && r != '_' && r != '-' {
			return false
		}
	}
	return true
}

// TemplateAreasFromFS is TemplateAreasFromDirs for the templates that
// ship inside bundles.
func TemplateAreasFromFS(sources []fs.FS, template string) []string {
	for _, source := range sources {
		if content, err := fs.ReadFile(source, template); err == nil {
			return ParseTemplateAreas(content)
		}
	}
	return nil
}

// TemplateAreasFromDirs derives a template's areas by scanning its
// source for .Editable.Area placements (first dir containing the
// file wins). Paths escaping the roots are rejected.
func TemplateAreasFromDirs(dirs []string, template string) []string {
	if template == "" || strings.Contains(template, "..") {
		return nil
	}
	clean := filepath.Clean("/" + template)
	for _, dir := range dirs {
		if dir == "" {
			continue
		}
		root := filepath.Clean(dir)
		full := filepath.Join(root, clean)
		rel, err := filepath.Rel(root, full)
		if err != nil || strings.HasPrefix(rel, "..") {
			continue
		}
		content, err := os.ReadFile(full)
		if err != nil {
			continue
		}
		return ParseTemplateAreas(content)
	}
	return nil
}
