// Package render holds the template engine of the active theme
// (TONKAGO_THEMES_DIR, customer-owned). The core ships no templates:
// a missing template or layout answers with ErrTemplateMissing, which
// the public router turns into a 404.
package render

import (
	"bytes"
	"fmt"
	"html/template"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"github.com/TonkaGo/TonkaGoCore/internal/editables"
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

// ErrTemplateMissing reports a layout or page template that the
// theme does not provide (the public router answers 404).
var ErrTemplateMissing = fmt.Errorf("template missing")

// TemplateEngine is a loaded set of templates.
type TemplateEngine struct {
	templates map[string]*template.Template
	sources   map[string]string
	extras    template.FuncMap
}

// Option customizes a TemplateEngine at load time.
type Option func(*TemplateEngine)

// WithFuncs registers additional template functions/filters for
// project templates (developer-owned helpers live outside the core:
// the project passes them at engine construction). Custom entries
// win over the built-in defaults on name collisions.
func WithFuncs(funcs template.FuncMap) Option {
	return func(e *TemplateEngine) {
		e.extras = funcs
	}
}

func (e *TemplateEngine) funcs() template.FuncMap { return SiteFuncs(e.extras) }

// SiteFuncs are the functions of all site templates: the built-in ones and
// extras, which win on name collisions.
func SiteFuncs(extras template.FuncMap) template.FuncMap {
	merged := templateFuncs()
	maps.Copy(merged, extras)
	return merged
}

// TemplateFuncs exposes the helper functions for callers outside the
// render package (project template previews).
func TemplateFuncs() template.FuncMap { return templateFuncs() }

// templateFuncs are available to every template in the engine: dict
// and slice build option maps for the document view ({{ .Doc.Editable.Input
// "headline" (dict "placeholder" "…") }}).
func templateFuncs() template.FuncMap {
	funcs := template.FuncMap{
		"dict":  editables.TemplateDict,
		"slice": editables.TemplateSlice,
		"contains": func(haystack, needle string) bool {
			return strings.Contains(haystack, needle)
		},
		"upper": strings.ToUpper,
		"lower": strings.ToLower,
		"trim":  strings.TrimSpace,
		"default": func(def, given any) any {
			if given == nil {
				return def
			}
			if s, ok := given.(string); ok && s == "" {
				return def
			}
			return given
		},
		"join": func(sep string, values any) string {
			switch typed := values.(type) {
			case []string:
				return strings.Join(typed, sep)
			case []any:
				parts := make([]string, 0, len(typed))
				for _, entry := range typed {
					parts = append(parts, fmt.Sprint(entry))
				}
				return strings.Join(parts, sep)
			default:
				return fmt.Sprint(values)
			}
		},
		"add": func(a, b int64) int64 { return a + b },
		"sub": func(a, b int64) int64 { return a - b },
		"inky": func(s string) template.HTML {
			return template.HTML(ConvertInky(s))
		},
	}
	for name, fn := range helperFuncs() {
		funcs[name] = fn
	}
	return funcs
}

// LoadTemplateEngine loads built-in templates from builtinFS (for example
// the embedded filesystem) and applies user overrides: files under
// overrideDir with the same relative name win. Both may be empty.
func LoadTemplateEngine(builtinFS fs.FS, overrideDir string, opts ...Option) (*TemplateEngine, error) {
	return loadTemplateLayers([]fs.FS{builtinFS}, []string{overrideDir}, opts...)
}

// loadTemplateLayers reads the built-in sets, then the directories; a
// later layer replaces templates of the same name.
func loadTemplateLayers(builtins []fs.FS, dirs []string, opts ...Option) (*TemplateEngine, error) {
	sources := make(map[string]string)
	for _, builtin := range builtins {
		if err := collectTemplatesFS(builtin, sources); err != nil {
			return nil, err
		}
	}
	for _, dir := range dirs {
		if err := collectTemplatesDir(dir, sources); err != nil {
			return nil, err
		}
	}

	engine := &TemplateEngine{templates: make(map[string]*template.Template, len(sources)), sources: sources}
	for _, opt := range opts {
		opt(engine)
	}
	for _, name := range sortedKeys(sources) {
		funcs := engine.funcs()
		source, err := prepareEmail(name, sources[name], funcs)
		if err != nil {
			return nil, err
		}
		parsed, err := template.New(name).Funcs(funcs).Parse(source)
		if err != nil {
			return nil, &Error{Message: "template error", Err: fmt.Errorf("%s: %w", name, err)}
		}
		engine.templates[name] = parsed
	}
	return engine, nil
}

// Render executes a template with the given data.
func (e *TemplateEngine) Render(name string, data any) (string, error) {
	parsed, found := e.templates[name]
	if !found {
		return "", &Error{Message: fmt.Sprintf("template error: unknown template %q", name), Err: ErrTemplateMissing}
	}
	var output bytes.Buffer
	if err := parsed.Execute(&output, data); err != nil {
		return "", &Error{Message: "template error", Err: err}
	}
	return output.String(), nil
}

// RenderLayout renders a page template inside a layout: both files are
// parsed into one template set so the page fills the layout's blocks
// (ARCHITECTURE.md §6.1). Sources come from the engine's stored set
// (built-in or override); unknown files answer with an error.
func (e *TemplateEngine) RenderLayout(layoutName, pageName string, data any) (string, error) {
	layoutSource, ok := e.source(layoutName)
	if !ok {
		return "", &Error{Message: fmt.Sprintf("template error: unknown layout %q", layoutName), Err: ErrTemplateMissing}
	}
	pageSource, ok := e.source(pageName)
	if !ok {
		return "", &Error{Message: fmt.Sprintf("template error: unknown page %q", pageName), Err: ErrTemplateMissing}
	}
	set, err := template.New("layout").Funcs(e.funcs()).Parse(layoutSource)
	if err != nil {
		return "", &Error{Message: "template error", Err: fmt.Errorf("%s: %w", layoutName, err)}
	}
	if _, err := set.New("page").Funcs(e.funcs()).Parse(pageSource); err != nil {
		return "", &Error{Message: "template error", Err: fmt.Errorf("%s: %w", pageName, err)}
	}
	var output bytes.Buffer
	if err := set.Execute(&output, data); err != nil {
		return "", &Error{Message: "template error", Err: err}
	}
	return output.String(), nil
}

// extendsPattern finds a page's layout choice:
// {{ define "extends" }}site/layouts/landing.html{{ end }}.
var extendsPattern = regexp.MustCompile(`\{\{-?\s*define\s+"extends"\s*-?\}\}\s*([^{}\s]+)\s*\{\{-?\s*end\s*-?\}\}`)

// PageLayout returns the layout a page template declares for itself
// ({{ define "extends" }}…{{ end }}, like extends in other template
// languages), "" when it declares none or names an unknown/unsafe
// file. A layout fixed by a controller registration still wins.
func (e *TemplateEngine) PageLayout(pageName string) string {
	source, ok := e.source(pageName)
	if !ok {
		return ""
	}
	match := extendsPattern.FindStringSubmatch(source)
	if match == nil {
		return ""
	}
	layout := match[1]
	if strings.HasPrefix(layout, "/") || strings.Contains(layout, "..") || !strings.HasSuffix(layout, ".html") {
		return ""
	}
	if _, ok := e.source(layout); !ok {
		return ""
	}
	return layout
}

// LayoutFor returns the layout of a page: one fixed by its controller
// wins, then the one the page declares, then the default.
func (e *TemplateEngine) LayoutFor(layout, page string) string {
	if layout == "site/layout.html" {
		if declared := e.PageLayout(page); declared != "" {
			return declared
		}
	}
	return layout
}

// PageTemplate describes one selectable page template of the theme.
type PageTemplate struct {
	// Name is the engine key (site/documents/<name>.html).
	Name string `json:"name"`
	// Label is the human readable name derived from the file name.
	Label string `json:"label"`
}

// DocumentTemplates lists the theme-provided page templates
// (site/documents/*.html, editor-style selection in the studio).
func (e *TemplateEngine) DocumentTemplates() []PageTemplate {
	return e.templatesIn("site/documents/")
}

// EmailTemplates lists separately maintained email templates.
func (e *TemplateEngine) EmailTemplates() []PageTemplate {
	return e.templatesIn("site/emails/")
}

func (e *TemplateEngine) templatesIn(prefix string) []PageTemplate {
	result := []PageTemplate{}
	for name := range e.sources {
		if !strings.HasPrefix(name, prefix) || !strings.HasSuffix(name, ".html") {
			continue
		}
		base := strings.TrimSuffix(strings.TrimPrefix(name, prefix), ".html")
		if base == "" {
			continue
		}
		label := strings.ToUpper(base[:1]) + base[1:]
		label = strings.NewReplacer("-", " ", "_", " ").Replace(label)
		result = append(result, PageTemplate{Name: name, Label: label})
	}
	sort.Slice(result, func(i, j int) bool { return result[i].Name < result[j].Name })
	return result
}

// source returns the stored template source by name.
func (e *TemplateEngine) source(name string) (string, bool) {
	source, ok := e.sources[name]
	return source, ok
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
