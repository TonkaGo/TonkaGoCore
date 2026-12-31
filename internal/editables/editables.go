// Package bricks loads brick and editable types as extensions
// (ARCHITECTURE.md §6.2). Two registries share one loader:
//
//   - Bricks are project extensions (editor-style area bricks): they
//     live on disk under TONKAGO_BRICKS_DIR/<key>/ (brick.json +
//     render.html; the TonkaGoBricks starter set) and bundles may ship
//     their own bricks inside the binary (BrickProvider). Precedence:
//     a disk folder with the same key overrides the bundle brick, so
//     projects restyle bundle bricks without forking the bundle.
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
	"context"
	"embed"
	"encoding/json"
	"fmt"
	"html/template"
	"io/fs"
	"log/slog"
	"maps"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"

	"github.com/TonkaGo/TonkaGoCore/internal/core"
	"github.com/TonkaGo/TonkaGoCore/internal/core/htmlsan"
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
	// Icon (Material Symbols name) and Category steer the studio
	// palette; Translations carry the texts per language (see
	// core.BrickType.Translations).
	Icon         string                       `json:"icon,omitempty"`
	Category     string                       `json:"category,omitempty"`
	Translations map[string]map[string]string `json:"translations,omitempty"`
}

// BrickAction prepares extra template values for one brick render
// (exposed to the brick template as .Action). Registered by the project
// (tonkago.WithBrickAction); data is a copy of the brick values.
type BrickAction func(ctx context.Context, brickType string, data map[string]any, editmode bool, translate func(string, ...any) (string, error)) (map[string]any, error)

var (
	iconPattern     = regexp.MustCompile(`^[a-z0-9_]{1,64}$`)
	categoryPattern = regexp.MustCompile(`^[a-z0-9_-]{1,32}$`)
	languagePattern = regexp.MustCompile(`^[a-z]{2,3}([_-][A-Za-z]{2,4})?$`)
)

// Registry holds loaded types with their parsed view templates. It is
// immutable after Load except for Reload, which replaces it atomically.
type Registry struct {
	mu        sync.RWMutex
	types     map[string]core.BrickType
	templates map[string]*template.Template
	// protected keys cannot be overridden from the data directory.
	protected map[string]bool
	// sources are the bundle brick FSs (already rooted at the bricks
	// folder) in registration order; disk folders override them.
	// Reload re-reads them, and BrickAsset falls back to them when a
	// declared css/js file is not on disk.
	sources []fs.FS
	// origins remembers which source provided each type ("" = disk).
	origins map[string]fs.FS
	// bases remembers the bundle source of a type even when a disk folder
	// overrides it: files that the folder leaves out come from there.
	bases map[string]fs.FS
	// funcs are the template functions of the site for brick templates.
	funcs template.FuncMap
	// actions are the project's brick actions by key (kept on Reload).
	actions map[string]BrickAction
}

// SetActions registers the brick actions (replaces earlier ones).
func (r *Registry) SetActions(actions map[string]BrickAction) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.actions = actions
}

// Action returns the action of a brick type (nil without one).
func (r *Registry) Action(key string) BrickAction {
	if r == nil {
		return nil
	}
	r.mu.RLock()
	defer r.mu.RUnlock()
	return r.actions[key]
}

// embedded holds only the core-protected editable types
// (editables/<type>/...); bricks are pure folder extensions on disk
// (TonkaGoBricks repository) and ship with the core.
//
//go:embed all:embedded
var embedded embed.FS

// keyPattern constrains keys to filesystem- and CSS-safe ids;
// segmented keys (core/video) allow one or more /-separated
// segments so the built-in media/element types can nest under
// their core/ namespace.
var keyPattern = regexp.MustCompile(`^[a-z][a-z0-9_-]*(/[a-z][a-z0-9_-]*)*$`)

// assetFilePattern constrains brick asset file names to simple
// lowercase css/js file names (no directories, no dotfiles).
var assetFilePattern = regexp.MustCompile(`^[a-z0-9][a-z0-9_.-]*\.(css|js)$`)

// LoadAreaBricks builds the brick registry: bundle sources first
// (each rooted at its bricks folder), then the project bricks
// directory, whose folders override bundle bricks with the same key, file
// by file. funcs are the template functions of the site.
func LoadAreaBricks(dir string, funcs template.FuncMap, sources ...fs.FS) (*Registry, error) {
	r := newRegistry(nil)
	r.sources = sources
	r.funcs = funcs
	r.loadSources()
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
	r.loadFS(editablesRoot{embedded}, "embedded/editables", false, nil)
	// Protection is by manifest key, not folder name: embedded
	// slash-keyed types (core/video from folder core_video) must be
	// protected under their registered key as well.
	for key := range r.types {
		protected[key] = true
	}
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
		origins:   map[string]fs.FS{},
		bases:     map[string]fs.FS{},
	}
}

// WithDir loads the same bricks with another project folder, for example to
// check changed files before they are saved.
func (r *Registry) WithDir(dir string) (*Registry, error) {
	return LoadAreaBricks(dir, r.funcs, r.sources...)
}

// FromProject reports whether a type comes from the project folder.
func (r *Registry) FromProject(key string) bool {
	r.mu.RLock()
	defer r.mu.RUnlock()
	_, ok := r.types[key]
	return ok && r.origins[key] == nil
}

// Reload rescans the bundle sources and the data directory and
// replaces the registry (the studio reload endpoint uses this). Core
// editables stay protected; disk folders still override bundle bricks.
func (r *Registry) Reload(dir string) error {
	next := newRegistry(r.protected)
	next.sources = r.sources
	next.funcs = r.funcs
	if r.protectsCore() {
		next.loadFS(editablesRoot{embedded}, "embedded/editables", false, nil)
	}
	next.loadSources()
	if err := next.loadDir(dir); err != nil {
		return err
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	r.types = next.types
	r.templates = next.templates
	r.origins = next.origins
	r.bases = next.bases
	return nil
}

// loadSources loads every bundle brick source (registration order;
// later sources override earlier ones on key collisions, disk last).
func (r *Registry) loadSources() {
	for _, source := range r.sources {
		if source == nil {
			continue
		}
		r.loadFS(source, ".", false, source)
	}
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

// PlainNumber writes a number without exponent ("25000000", not
// "2.5e+07") and "" for a missing value. Zero is a value.
func PlainNumber(value any) string {
	switch typed := value.(type) {
	case nil:
		return ""
	case float64:
		return strconv.FormatFloat(typed, 'f', -1, 64)
	default:
		return fmt.Sprint(typed)
	}
}

// TemplateSlice constructs lists for document and extension templates.
func TemplateSlice(items ...any) []any {
	return items
}

// derivedEditableKeys are computed by enrich and never taken from data.
var derivedEditableKeys = map[string]bool{
	"embed_type": true, "embed_id": true, "embed_src": true,
	"asset_url": true, "asset_urls": true, "asset_ids_csv": true,
}

// enrich copies the data map and derives URL keys from asset fields.
func enrich(data map[string]any, assets assetURL) map[string]any {
	enriched := map[string]any{}
	for key, value := range data {
		// Derived keys come only from this function: stored values
		// under these names (e.g. an embed_src pointing anywhere)
		// would otherwise reach templates as trusted URLs.
		if derivedEditableKeys[key] {
			continue
		}
		enriched[key] = value
	}
	if ids := AssetIDs(enriched["asset_ids"]); len(ids) > 0 {
		enriched["asset_ids_csv"] = strings.Join(ids, ",")
	}
	if rawURL := strings.TrimSpace(stringOf(enriched["url"])); rawURL != "" {
		if kind, id, src := parseEmbedURL(rawURL); src != "" {
			enriched["embed_type"] = kind
			enriched["embed_id"] = id
			enriched["embed_src"] = src
		}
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

// parseEmbedURL recognizes the providers the embed editable
// supports (YouTube, Vimeo, Dailymotion) and derives the
// privacy-enhanced player URL, like Embera-based embed
// rendering. Stored data stays {url} only; type/id/src are derived
// here at render time.
func parseEmbedURL(raw string) (kind, id, src string) {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || (u.Scheme != "https" && u.Scheme != "http") {
		return "", "", ""
	}
	host := strings.ToLower(u.Hostname())
	host = strings.TrimPrefix(host, "www.")
	host = strings.TrimPrefix(host, "m.")
	var seg []string
	for _, s := range strings.Split(u.Path, "/") {
		if s != "" {
			seg = append(seg, s)
		}
	}
	embed := func(k, v string) (string, string, string) {
		return k, v, embedSrc(k, v)
	}
	switch host {
	case "youtu.be":
		if len(seg) > 0 {
			return embed("youtube", seg[0])
		}
	case "youtube.com", "youtube-nocookie.com", "music.youtube.com":
		if u.Path == "/watch" {
			if v := u.Query().Get("v"); v != "" {
				return embed("youtube", v)
			}
		}
		if len(seg) >= 2 && (seg[0] == "shorts" || seg[0] == "embed" || seg[0] == "live") {
			return embed("youtube", seg[1])
		}
	case "vimeo.com":
		for i := len(seg) - 1; i >= 0; i-- {
			if isNumeric(seg[i]) {
				return embed("vimeo", seg[i])
			}
		}
	case "player.vimeo.com":
		if len(seg) >= 2 && seg[0] == "video" {
			return embed("vimeo", seg[1])
		}
	case "dailymotion.com", "dai.ly":
		var vid string
		switch {
		case len(seg) >= 3 && seg[0] == "embed":
			vid = seg[2]
		case len(seg) >= 2 && seg[0] == "video":
			vid = seg[1]
		case len(seg) >= 1:
			vid = seg[0]
		}
		if vid = strings.SplitN(vid, "_", 2)[0]; vid != "" {
			return embed("dailymotion", vid)
		}
	}
	return "", "", ""
}

func isNumeric(s string) bool {
	if s == "" {
		return false
	}
	for _, r := range s {
		if r < '0' || r > '9' {
			return false
		}
	}
	return true
}

func embedSrc(kind, id string) string {
	switch kind {
	case "youtube":
		return "https://www.youtube-nocookie.com/embed/" + id
	case "vimeo":
		return "https://player.vimeo.com/video/" + id
	case "dailymotion":
		return "https://www.dailymotion.com/embed/video/" + id
	}
	return ""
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
// and bundle sources bypass the protected check (they ARE the core).
// origin (nil for core editables) is remembered for BrickAsset.
func (r *Registry) loadFS(source fs.FS, root string, checkProtected bool, origin fs.FS) {
	// fs paths never start with "./": the "." root means the FS root.
	prefix := root
	if prefix != "." {
		prefix += "/"
	} else {
		prefix = ""
	}
	entries, err := fs.ReadDir(source, root)
	if err != nil {
		return
	}
	for _, entry := range entries {
		if !entry.IsDir() || strings.HasPrefix(entry.Name(), ".") {
			continue
		}
		manifestData, err := fs.ReadFile(source, prefix+entry.Name()+"/brick.json")
		if err != nil {
			slog.Warn("extension without manifest skipped", "type", entry.Name(), "err", err)
			continue
		}
		viewData, err := fs.ReadFile(source, prefix+entry.Name()+"/render.html")
		if err != nil {
			slog.Warn("extension without view template skipped", "type", entry.Name(), "err", err)
			continue
		}
		r.register(entry.Name(), manifestData, viewData, checkProtected, origin)
	}
}

// loadDir loads type folders from a directory on disk. A folder that
// overrides a bundle brick needs only the files it changes.
func (r *Registry) loadDir(dir string) error {
	entries, err := os.ReadDir(dir)
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return fmt.Errorf("read extension directory: %w", err)
	}
	for _, entry := range entries {
		if !entry.IsDir() || strings.HasPrefix(entry.Name(), ".") {
			continue
		}
		manifestData, err := r.readFile(dir, entry.Name(), "brick.json")
		if err != nil {
			slog.Warn("extension without manifest skipped", "type", entry.Name(), "err", err)
			continue
		}
		viewData, err := r.readFile(dir, entry.Name(), "render.html")
		if err != nil {
			slog.Warn("extension without view template skipped", "type", entry.Name(), "err", err)
			continue
		}
		r.register(entry.Name(), manifestData, viewData, true, nil)
	}
	return nil
}

// readFile reads a file of a disk folder, or the one of the bundle brick that
// the folder overrides.
func (r *Registry) readFile(dir, key, name string) ([]byte, error) {
	content, err := os.ReadFile(filepath.Join(dir, key, name))
	if base := r.bases[key]; base != nil && os.IsNotExist(err) {
		return fs.ReadFile(base, key+"/"+name)
	}
	return content, err
}

// register validates and adds one type; invalid or protected entries
// are skipped with a log line. origin is the bundle FS the type came
// from (nil for disk folders and core editables); a later folder with
// the same key overrides the earlier registration.
func (r *Registry) register(dirKey string, manifestData, viewData []byte, checkProtected bool, origin fs.FS) {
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
		case "asset_folder", "thumbnail", "element", "assetlist":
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
	funcs := template.FuncMap{
		"dict":     TemplateDict,
		"slice":    TemplateSlice,
		"contains": strings.Contains,
	}
	maps.Copy(funcs, r.funcs)
	// These two belong to bricks and keep their meaning.
	funcs["number"] = PlainNumber
	// html marks a value as safe HTML (richtext/wysiwyg);
	// everything else auto-escapes.
	funcs["html"] = func(value any) template.HTML {
		text, _ := value.(string)
		return template.HTML(text)
	}
	view, err := template.New(key).Funcs(funcs).Parse(string(viewData))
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
	if _, exists := r.types[key]; exists {
		slog.Info("brick type overridden by a later source", "key", key, "from_disk", origin == nil)
	}
	r.types[key] = core.BrickType{
		Key:          key,
		Label:        manifest.Label,
		Description:  manifest.Description,
		Fields:       manifest.Fields,
		Settings:     manifest.Settings,
		CSS:          manifest.CSS,
		Scripts:      manifest.Scripts,
		EditorKind:   manifest.EditorKind,
		Icon:         manifestIcon(key, manifest.Icon),
		Category:     manifestCategory(key, manifest.Category),
		Translations: manifestTranslations(key, manifest.Translations),
	}
	r.templates[key] = view
	if origin == nil {
		delete(r.origins, key)
	} else {
		r.origins[key] = origin
		r.bases[key] = origin
	}
}

// BrickAsset returns one declared css/js file of a registered brick
// type from its bundle source. The caller looks in the bricks directory
// first. It returns
// false for undeclared files, unknown types and missing content; the
// caller answers 404 (the /brick-assets whitelist stays in charge of
// the declaration check).
func (r *Registry) BrickAsset(key, file string) ([]byte, bool) {
	if !assetFilePattern.MatchString(file) {
		return nil, false
	}
	definition, ok := r.Type(key)
	if !ok {
		return nil, false
	}
	declared := false
	for _, list := range [][]string{definition.CSS, definition.Scripts} {
		for _, candidate := range list {
			if candidate == file {
				declared = true
			}
		}
	}
	if !declared {
		return nil, false
	}
	r.mu.RLock()
	origin := r.bases[key]
	r.mu.RUnlock()
	if origin != nil {
		if content, err := fs.ReadFile(origin, key+"/"+file); err == nil {
			return content, true
		}
	}
	return nil, false
}

// manifestIcon keeps a valid Material Symbols name ("" otherwise).
func manifestIcon(key, icon string) string {
	icon = strings.TrimSpace(icon)
	if icon != "" && !iconPattern.MatchString(icon) {
		slog.Warn("brick icon invalid, ignored", "type", key, "icon", icon)
		return ""
	}
	return icon
}

// manifestCategory keeps a valid palette category ("" otherwise).
func manifestCategory(key, category string) string {
	category = strings.TrimSpace(strings.ToLower(category))
	if category != "" && !categoryPattern.MatchString(category) {
		slog.Warn("brick category invalid, ignored", "type", key, "category", category)
		return ""
	}
	return category
}

// manifestTranslations keeps the per-language texts with valid language
// codes and non-empty values.
func manifestTranslations(key string, translations map[string]map[string]string) map[string]map[string]string {
	if len(translations) == 0 {
		return nil
	}
	out := make(map[string]map[string]string, len(translations))
	for language, texts := range translations {
		if !languagePattern.MatchString(language) {
			slog.Warn("brick translation language invalid, ignored", "type", key, "language", language)
			continue
		}
		clean := make(map[string]string, len(texts))
		for name, text := range texts {
			if strings.TrimSpace(name) != "" && strings.TrimSpace(text) != "" {
				clean[name] = text
			}
		}
		if len(clean) > 0 {
			out[strings.ToLower(strings.ReplaceAll(language, "_", "-"))] = clean
		}
	}
	return out
}
