package render

import (
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"sync"
)

// ThemeResolver serves one template engine per site: the engine for
// a site key layers the site theme (TONKAGO_THEMES_DIR/sites/<key>/)
// over the default theme (TONKAGO_THEMES_DIR itself), so a site can
// override individual templates and layouts while inheriting the
// rest. The empty key resolves the default theme only. Engines are
// built lazily on first use and cached; themes do not change at
// runtime (same lifecycle as the single engine before).
type ThemeResolver struct {
	builtinFS fs.FS
	baseDir   string
	opts      []Option
	// single, when set, is served for every site key (tests and
	// embedded themes without a directory layout).
	single *TemplateEngine

	mu      sync.Mutex
	engines map[string]themeEntry
}

type themeEntry struct {
	engine *TemplateEngine
	err    error
}

// NewThemeResolver creates a resolver over a base theme directory
// (TONKAGO_THEMES_DIR); builtinFS may be nil (the core ships no
// templates). Site themes live in <baseDir>/sites/<site-key>/.
func NewThemeResolver(builtinFS fs.FS, baseDir string, opts ...Option) *ThemeResolver {
	return &ThemeResolver{builtinFS: builtinFS, baseDir: baseDir, opts: opts, engines: make(map[string]themeEntry)}
}

// NewThemeResolverFromEngine wraps one already-loaded engine as the
// theme for every site.
func NewThemeResolverFromEngine(engine *TemplateEngine) *ThemeResolver {
	return &ThemeResolver{single: engine, engines: make(map[string]themeEntry)}
}

// Engine returns the template engine for a site key ("" = default
// theme). Unknown or invalid keys fall back to the default theme; a
// missing sites/<key> directory simply serves the default theme.
func (r *ThemeResolver) Engine(siteKey string) (*TemplateEngine, error) {
	if r.single != nil {
		return r.single, nil
	}
	key := strings.TrimSpace(siteKey)
	if !validThemeSiteKey(key) {
		key = ""
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if entry, ok := r.engines[key]; ok {
		return entry.engine, entry.err
	}
	engine, err := r.load(key)
	r.engines[key] = themeEntry{engine: engine, err: err}
	return engine, err
}

// Default returns the engine of the default theme.
func (r *ThemeResolver) Default() (*TemplateEngine, error) { return r.Engine("") }

// Reload drops all cached engines; the next Engine call rebuilds
// them from disk.
func (r *ThemeResolver) Reload() {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.engines = make(map[string]themeEntry)
}

func (r *ThemeResolver) load(key string) (*TemplateEngine, error) {
	if key == "" {
		return LoadTemplateEngine(r.builtinFS, r.baseDir, r.opts...)
	}
	if r.baseDir == "" {
		// No directory theme: every site shares the built-in set.
		return LoadTemplateEngine(r.builtinFS, "", r.opts...)
	}
	siteDir := filepath.Join(r.baseDir, "sites", key)
	return LoadTemplateEngine(os.DirFS(r.baseDir), siteDir, r.opts...)
}

// validThemeSiteKey reports whether key is usable as a directory
// segment below sites/. Site keys come from the sites table
// (validated at creation); this is defense in depth against path
// traversal through crafted keys.
func validThemeSiteKey(key string) bool {
	if key == "" {
		return true
	}
	if strings.ContainsAny(key, "/\\") || key == "." || key == ".." {
		return false
	}
	return filepath.Clean(key) == key
}
