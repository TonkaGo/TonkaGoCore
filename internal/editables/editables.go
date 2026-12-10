// Package bricks loads brick and editable types as extensions
// (ARCHITECTURE.md §6.2). Two registries share one loader:
//
//   - Bricks are project extensions (editor-style area bricks): they
//     live ONLY on disk under TONKAGO_BRICKS_DIR/<key>/ (brick.json +
//     render.html) and come from the separate TonkaGoBricks repository
//     (submodule in the skeleton, mounted into the container). The core
//     ships no bricks at all — operators edit, remove and add them
//     freely.
//   - Editable types are the engine's base vocabulary (input, textarea,
//     wysiwyg, image, link) and stay embedded in the core, protected
//     from overrides; TONKAGO_EDITABLES_DIR/<type>/ can add further
//     types.
//
// A broken external extension is skipped with a logged reason; it never
// takes the CMS down.
package editables

import (
	"bytes"
	"embed"
	"encoding/json"
	"fmt"
	"html/template"
	"io/fs"
	"log/slog"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"sync"

	"github.com/tonkago/tonkago/internal/core"
	"github.com/tonkago/tonkago/internal/core/htmlsan"
)

// Manifest is the brick.json file of an extension folder.
type Manifest struct {
	Key         string            `json:"key"`
	Label       string            `json:"label"`
	Description string            `json:"description,omitempty"`
	Fields      []core.BrickField `json:"fields"`
	Settings    []core.BrickField `json:"settings,omitempty"`
	CSS         []string          `json:"css,omitempty"`
	Scripts     []string          `json:"scripts,omitempty"`
	EditorKind  string            `json:"editor_kind,omitempty"`
}

// Registry holds loaded types with their parsed view templates. It is
// immutable after Load except for Reload, which replaces it atomically.
type Registry struct {
	mu        sync.RWMutex
	types     map[string]core.BrickType
	templates map[string]*template.Template
	// protected keys cannot be overridden from the data directory.
	protected map[string]bool
}

// embedded holds only the core-protected editable types
// (editables/<type>/...); bricks are pure folder extensions on disk
// (TonkaGoBricks repository) and ship with the core.
//
//go:embed all:embedded
var embedded embed.FS

// keyPattern constrains keys to filesystem- and CSS-safe ids.
var keyPattern = regexp.MustCompile(`^[a-z][a-z0-9_-]*$`)

// assetFilePattern constrains brick asset file names to simple
// lowercase css/js file names (no directories, no dotfiles).
var assetFilePattern = regexp.MustCompile(`^[a-z0-9][a-z0-9_.-]*\.(css|js)$`)

// LoadBricks builds the brick registry from the brick directory only.
// LoadAreaBricks builds the brick registry from the brick directory
// only (the customer-owned TonkaGoBricks folders).
func LoadAreaBricks(dir string) (*Registry, error) {
	r := newRegistry(nil)
	if err := r.loadDir(dir); err != nil {
		return r, err
	}
	return r, nil
}

// LoadEditables builds the editable registry: core types first
// (protected), then additions from dir — folder types with a core key
// are skipped with a warning.
func LoadEditables(dir string) (*Registry, error) {
	coreTypes, err := fs.ReadDir(embedded, "embedded/editables")
	if err != nil {
		return nil, fmt.Errorf("read embedded editables: %w", err)
	}
	protected := map[string]bool{}
	for _, entry := range coreTypes {
		if entry.IsDir() {
			protected[entry.Name()] = true
		}
	}
	r := newRegistry(protected)
	r.loadFS(editablesRoot{embedded}, "embedded/editables", false)
	if err := r.loadDir(dir); err != nil {
		return r, err
	}
	return r, nil
}

// editablesRoot adapts the embedded FS path layout for loadFS.
type editablesRoot struct{ inner fs.FS }

func (r editablesRoot) Open(name string) (fs.File, error) { return r.inner.Open(name) }
func (r editablesRoot) ReadDir(name string) ([]fs.DirEntry, error) {
	return fs.ReadDir(r.inner, name)
}
func (r editablesRoot) ReadFile(name string) ([]byte, error) {
	return fs.ReadFile(r.inner, name)
}

func newRegistry(protected map[string]bool) *Registry {
	if protected == nil {
		protected = map[string]bool{}
	}
	return &Registry{
		types:     map[string]core.BrickType{},
		templates: map[string]*template.Template{},
		protected: protected,
	}
}

// Reload rescans the data directory and replaces the registry (the
// studio reload endpoint uses this). Core editables stay protected.
func (r *Registry) Reload(dir string) error {
	next := newRegistry(r.protected)
	if r.protectsCore() {
		next.loadFS(editablesRoot{embedded}, "embedded/editables", false)
	}
	if err := next.loadDir(dir); err != nil {
		return err
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	r.types = next.types
	r.templates = next.templates
	return nil
}

func (r *Registry) protectsCore() bool { return len(r.protected) > 0 }

// Types returns all registered types sorted by key.
func (r *Registry) Types() []core.BrickType {
	r.mu.RLock()
	defer r.mu.RUnlock()
	types := make([]core.BrickType, 0, len(r.types))
	for _, brickType := range r.types {
		types = append(types, brickType)
	}
	sort.Slice(types, func(i, j int) bool { return types[i].Key < types[j].Key })
	return types
}

// Type returns one type.
func (r *Registry) Type(key string) (core.BrickType, bool) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	brickType, ok := r.types[key]
	return brickType, ok
}

// assetURL builds the URL for one asset; the caller injects the
// context (studio preview vs public thumbnail).
type assetURL func(assetID string) string

// AssetSource describes one media-specific URL for a picture element.
type AssetSource struct {
	Media  string
	URL    string
	SrcSet string
}

// Render renders one instance with the type's view template. data is
// enriched with derived keys so templates stay simple: asset_url for
// asset fields, asset_urls for asset lists. Unknown types render an
// empty string.
func (r *Registry) Render(key string, data map[string]any, assets assetURL) string {
	return r.RenderWithSources(key, data, assets, nil, false)
}

// RenderEditable is like Render but signals editmode to the brick template,
// enabling it to render data-tonkago-* attributes for studio editing.
func (r *Registry) RenderEditable(key string, data map[string]any, assets assetURL) string {
	return r.RenderWithSources(key, data, assets, nil, true)
}

// RenderWithSources renders an instance with optional responsive asset sources.
func (r *Registry) RenderWithSources(key string, data map[string]any, assets assetURL, sources []AssetSource, editmode bool) string {
	rendered, err := r.RenderWithSourcesError(key, data, assets, sources, editmode)
	if err != nil {
		slog.Error("extension template failed", "type", key, "err", err)
	}
	return rendered
}

// RenderWithSourcesError reports template failures to callers that can propagate them.
func (r *Registry) RenderWithSourcesError(key string, data map[string]any, assets assetURL, sources []AssetSource, editmode bool) (string, error) {
	enriched := enrich(data, assets)
	if len(sources) > 0 {
		enriched["asset_sources"] = sources
	}
	enriched["editmode"] = editmode
	return r.renderTemplate(key, enriched)
}

// RenderBrick executes a brick template without inferring data from field names.
func (r *Registry) RenderBrick(key string, data map[string]any, editmode bool) (string, error) {
	values := make(map[string]any, len(data)+1)
	for name, value := range data {
		values[name] = value
	}
	values["editmode"] = editmode
	return r.renderTemplate(key, values)
}

func (r *Registry) renderTemplate(key string, data map[string]any) (string, error) {
	r.mu.RLock()
	view, ok := r.templates[key]
	var wysiwygFields []string
	if ok && view != nil {
		if brickType, known := r.types[key]; known {
			for _, field := range brickType.Fields {
				if field.Type == "wysiwyg" {
					wysiwygFields = append(wysiwygFields, field.Name)
				}
			}
		}
	}
	r.mu.RUnlock()
	if !ok || view == nil {
		return "", nil
	}
	// Wysiwyg values reach templates raw (the html func); re-sanitize
	// them at render so even rows stored before the sanitizer existed
	// (or written by bundles) cannot carry markup.
	for _, name := range wysiwygFields {
		if text, isString := data[name].(string); isString {
			data[name] = htmlsan.Sanitize(text)
		}
	}
	var out bytes.Buffer
	if err := view.Execute(&out, data); err != nil {
		return "", fmt.Errorf("render extension %s: %w", key, err)
	}
	return out.String(), nil
}

// TemplateDict constructs option maps for document and extension templates.
func TemplateDict(values ...any) map[string]any {
	options := make(map[string]any, len(values)/2)
	for i := 0; i+1 < len(values); i += 2 {
		key, _ := values[i].(string)
		options[key] = values[i+1]
	}
	return options
}

// TemplateSlice constructs lists for document and extension templates.
func TemplateSlice(items ...any) []any {
	return items
}

// enrich copies the data map and derives URL keys from asset fields.
func enrich(data map[string]any, assets assetURL) map[string]any {
	enriched := map[string]any{}
	for key, value := range data {
		enriched[key] = value
	}
	if ids := AssetIDs(enriched["asset_ids"]); len(ids) > 0 {
		enriched["asset_ids_csv"] = strings.Join(ids, ",")
	}
	if assets == nil {
		return enriched
	}
	if id := strings.TrimSpace(stringOf(enriched["asset_id"])); id != "" {
		enriched["asset_url"] = assets(id)
	}
	if ids := AssetIDs(enriched["asset_ids"]); len(ids) > 0 {
		urls := make([]string, 0, len(ids))
		for _, id := range ids {
			if id = strings.TrimSpace(id); id != "" {
				urls = append(urls, assets(id))
			}
		}
		enriched["asset_urls"] = urls
	}
	return enriched
}

func stringOf(value any) string {
	switch typed := value.(type) {
	case string:
		return typed
	case float64:
		return fmt.Sprintf("%d", int64(typed))
	case json.Number:
		return typed.String()
	default:
		return ""
	}
}

// AssetIDs normalizes the asset-list representations used by brick fields.
func AssetIDs(value any) []string {
	switch typed := value.(type) {
	case []string:
		return typed
	case []any:
		ids := make([]string, 0, len(typed))
		for _, item := range typed {
			ids = append(ids, stringOf(item))
		}
		return ids
	case string:
		return strings.Split(typed, ",")
	default:
		return nil
	}
}

// loadFS loads type folders from any FS (<root>/<key>/...). Embedded
// sources bypass the protected check (they ARE the core).
func (r *Registry) loadFS(source fs.FS, root string, checkProtected bool) {
	entries, err := fs.ReadDir(source, root)
	if err != nil {
		return
	}
	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		manifestData, err := fs.ReadFile(source, root+"/"+entry.Name()+"/brick.json")
		if err != nil {
			slog.Warn("extension without manifest skipped", "type", entry.Name(), "err", err)
			continue
		}
		viewData, err := fs.ReadFile(source, root+"/"+entry.Name()+"/render.html")
		if err != nil {
			slog.Warn("extension without view template skipped", "type", entry.Name(), "err", err)
			continue
		}
		r.register(entry.Name(), manifestData, viewData, checkProtected)
	}
}

// loadDir loads type folders from a directory on disk.
func (r *Registry) loadDir(dir string) error {
	entries, err := os.ReadDir(dir)
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return fmt.Errorf("read extension directory: %w", err)
	}
	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		manifestData, err := os.ReadFile(filepath.Join(dir, entry.Name(), "brick.json"))
		if err != nil {
			slog.Warn("extension without manifest skipped", "type", entry.Name(), "err", err)
			continue
		}
		viewData, err := os.ReadFile(filepath.Join(dir, entry.Name(), "render.html"))
		if err != nil {
			slog.Warn("extension without view template skipped", "type", entry.Name(), "err", err)
			continue
		}
		r.register(entry.Name(), manifestData, viewData, true)
	}
	return nil
}

// register validates and adds one type; invalid or protected entries
// are skipped with a log line.
func (r *Registry) register(dirKey string, manifestData, viewData []byte, checkProtected bool) {
	var manifest Manifest
	if err := json.Unmarshal(manifestData, &manifest); err != nil {
		slog.Warn("extension manifest invalid, skipped", "type", dirKey, "err", err)
		return
	}
	key := manifest.Key
	if key == "" {
		key = dirKey
	}
	if !keyPattern.MatchString(key) {
		slog.Warn("extension key invalid, skipped", "type", dirKey, "key", key)
		return
	}
	if len(manifest.Fields) == 0 && len(manifest.Settings) == 0 {
		slog.Warn("extension without fields, skipped", "type", key)
		return
	}
	// Asset file names must be simple names next to render.html; the
	// site serves them under /brick-assets/{key}/{file} (no paths).
	for _, list := range [][]string{manifest.CSS, manifest.Scripts} {
		for _, file := range list {
			if !assetFilePattern.MatchString(file) {
				slog.Warn("extension asset file name invalid, skipped", "type", key, "file", file)
				return
			}
		}
	}
	names := make(map[string]bool, len(manifest.Fields)+len(manifest.Settings))
	for _, field := range manifest.Fields {
		names[field.Name] = true
		// Unknown field types would store unvalidated shapes; fail
		// closed like invalid settings.
		switch field.Type {
		case "input", "textarea", "wysiwyg", "asset", "assetlist",
			"asset_folder", "number", "select", "checkbox",
			"relation", "relations":
		default:
			slog.Warn("extension field type invalid, skipped", "type", key, "field", field.Name, "field_type", field.Type)
			return
		}
		if err := validateSelectorFilters(field); err != nil {
			slog.Warn("extension field filter invalid, skipped", "type", key, "field", field.Name, "err", err)
			return
		}
	}
	hasThumbnailSetting := false
	for _, setting := range manifest.Settings {
		if !keyPattern.MatchString(setting.Name) || names[setting.Name] {
			slog.Warn("extension setting name invalid or duplicated, skipped", "type", key, "field", setting.Name)
			return
		}
		names[setting.Name] = true
		if err := validateSelectorFilters(setting); err != nil {
			slog.Warn("extension setting filter invalid, skipped", "type", key, "field", setting.Name, "err", err)
			return
		}
		switch setting.Type {
		case "select":
			values := make(map[string]bool, len(setting.Options))
			if len(setting.Options) == 0 {
				slog.Warn("extension select without options, skipped", "type", key, "field", setting.Name)
				return
			}
			for _, option := range setting.Options {
				if option.Value == "" || option.Label == "" || values[option.Value] {
					slog.Warn("extension select option invalid or duplicated, skipped", "type", key, "field", setting.Name)
					return
				}
				values[option.Value] = true
			}
		case "asset_folder", "thumbnail", "element":
			if len(setting.Options) != 0 {
				slog.Warn("extension setting has unexpected options, skipped", "type", key, "field", setting.Name)
				return
			}
			if setting.Type == "thumbnail" {
				if hasThumbnailSetting {
					slog.Warn("extension has multiple thumbnail settings, skipped", "type", key)
					return
				}
				hasThumbnailSetting = true
			}
		default:
			slog.Warn("extension setting type invalid, skipped", "type", key, "field", setting.Name)
			return
		}
	}
	view, err := template.New(key).Funcs(template.FuncMap{
		"dict":  TemplateDict,
		"slice": TemplateSlice,
		// Same helper as the site engine: bricks compose small guards
		// (e.g. relative-only cart targets).
		"contains": func(haystack, needle string) bool {
			return strings.Contains(haystack, needle)
		},
		// html marks a value as safe HTML (richtext/wysiwyg);
		// everything else auto-escapes.
		"html": func(value any) template.HTML {
			text, _ := value.(string)
			return template.HTML(text)
		},
	}).Parse(string(viewData))
	if err != nil {
		slog.Warn("extension view template invalid, skipped", "type", key, "err", err)
		return
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if checkProtected && r.protected[key] {
		slog.Warn("extension key is protected by the core, skipped", "type", key)
		return
	}
	r.types[key] = core.BrickType{
		Key:         key,
		Label:       manifest.Label,
		Description: manifest.Description,
		Fields:      manifest.Fields,
		Settings:    manifest.Settings,
		CSS:         manifest.CSS,
		Scripts:     manifest.Scripts,
		EditorKind:  manifest.EditorKind,
	}
	r.templates[key] = view
}
