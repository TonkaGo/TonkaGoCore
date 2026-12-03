// Package render holds the template engine with a built-in / user-override
// split (ARCHITECTURE_GO.md §15.1): built-in templates ship inside the
// image, a deployment overrides any of them by placing a file with the same
// relative name under PATINA_DATA_DIR/templates.
package render

import (
	"bytes"
	"fmt"
	"html/template"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
)

// Error reports template loading or rendering failure.
type Error struct {
	Message string
	Err     error
}

func (e *Error) Error() string {
	if e.Err != nil {
		return e.Message + ": " + e.Err.Error()
	}
	return e.Message
}

func (e *Error) Unwrap() error {
	return e.Err
}

// TemplateEngine is a loaded set of templates.
type TemplateEngine struct {
	templates map[string]*template.Template
}

// LoadTemplateEngine loads built-in templates from builtinFS (for example
// the embedded filesystem) and applies user overrides: files under
// overrideDir with the same relative name win. Both may be empty.
func LoadTemplateEngine(builtinFS fs.FS, overrideDir string) (*TemplateEngine, error) {
	sources := make(map[string]string)
	if err := collectTemplatesFS(builtinFS, sources); err != nil {
		return nil, err
	}
	if err := collectTemplatesDir(overrideDir, sources); err != nil {
		return nil, err
	}

	templates := make(map[string]*template.Template, len(sources))
	for _, name := range sortedKeys(sources) {
		parsed, err := template.New(name).Parse(sources[name])
		if err != nil {
			return nil, &Error{Message: "template error", Err: fmt.Errorf("%s: %w", name, err)}
		}
		templates[name] = parsed
	}
	return &TemplateEngine{templates: templates}, nil
}

// Render executes a template with the given data.
func (e *TemplateEngine) Render(name string, data any) (string, error) {
	parsed, found := e.templates[name]
	if !found {
		return "", &Error{Message: fmt.Sprintf("template error: unknown template %q", name)}
	}
	var output bytes.Buffer
	if err := parsed.Execute(&output, data); err != nil {
		return "", &Error{Message: "template error", Err: err}
	}
	return output.String(), nil
}

func collectTemplatesFS(builtinFS fs.FS, out map[string]string) error {
	if builtinFS == nil {
		return nil
	}
	return fs.WalkDir(builtinFS, ".", func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return &Error{Message: "template directory error", Err: err}
		}
		if entry.IsDir() {
			return nil
		}
		if filepath.Ext(entry.Name()) != ".html" {
			return nil
		}
		source, err := fs.ReadFile(builtinFS, path)
		if err != nil {
			return &Error{Message: "template directory error", Err: err}
		}
		out[filepath.ToSlash(path)] = string(source)
		return nil
	})
}

func collectTemplatesDir(root string, out map[string]string) error {
	if root == "" {
		return nil
	}
	info, err := os.Stat(root)
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return &Error{Message: "template directory error", Err: err}
	}
	if !info.IsDir() {
		return nil
	}
	return filepath.WalkDir(root, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return &Error{Message: "template directory error", Err: err}
		}
		if entry.IsDir() {
			return nil
		}
		if filepath.Ext(entry.Name()) != ".html" {
			return nil
		}
		name, err := filepath.Rel(root, path)
		if err != nil {
			return &Error{Message: "template directory error", Err: err}
		}
		source, err := os.ReadFile(path)
		if err != nil {
			return &Error{Message: "template directory error", Err: err}
		}
		out[filepath.ToSlash(name)] = string(source)
		return nil
	})
}

func sortedKeys[V any](m map[string]V) []string {
	keys := make([]string, 0, len(m))
	for key := range m {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	return keys
}
