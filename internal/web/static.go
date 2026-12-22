package web

// Layout frontend assets: a project builds its site assets with Vite
// (frontend/<layout>/, manifest output) and installs the result into the
// static dir (TONKAGO_STATIC_DIR). The core serves the files under
// /static/ and the manifest lookup resolves build entries to their
// hashed URLs for the layout templates ({{ .Doc.LayoutStyles "main" }}).

import (
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/TonkaGo/TonkaGoCore/internal/render"
	"github.com/go-chi/chi/v5"
)

// manifestEntry is one Vite manifest record (hashed output files).
type manifestEntry struct {
	File string   `json:"file"`
	CSS  []string `json:"css"`
}

// manifestCache keeps the parsed manifest per path; the file is re-read
// when its modification time moves (a new build swapped it).
var manifestCache = struct {
	sync.Mutex
	entries map[string]map[string]manifestEntry
	modTime map[string]time.Time
}{
	entries: map[string]map[string]manifestEntry{},
	modTime: map[string]time.Time{},
}

// manifestOf parses <staticDir>/manifest.json (or .vite/manifest.json);
// a missing manifest yields an empty map (templates render nothing).
func manifestOf(staticDir string) map[string]manifestEntry {
	for _, name := range []string{"manifest.json", ".vite/manifest.json"} {
		path := filepath.Join(staticDir, name)
		info, err := os.Stat(path)
		if err != nil {
			continue
		}
		manifestCache.Lock()
		defer manifestCache.Unlock()
		if cached, ok := manifestCache.entries[path]; ok && manifestCache.modTime[path].Equal(info.ModTime()) {
			return cached
		}
		raw, err := os.ReadFile(path)
		if err != nil {
			continue
		}
		entries := map[string]manifestEntry{}
		if err := json.Unmarshal(raw, &entries); err != nil {
			continue
		}
		manifestCache.entries[path] = entries
		manifestCache.modTime[path] = info.ModTime()
		return entries
	}
	return map[string]manifestEntry{}
}

// layoutAssets resolves build entries for one site: the layout folder is
// the site key; a folder named "default" is the fallback. The manifest is
// read from the static dir (Vite build output).
func (s *SiteRenderer) layoutAssets(themeKey string) render.LayoutAssetLookup {
	return func(entry string) ([]string, string) {
		staticDir := s.State.Config.StaticDir()
		if staticDir == "" {
			return nil, ""
		}
		entries := manifestOf(staticDir)
		layout := themeKey
		var found manifestEntry
		ok := false
		for _, candidate := range []string{layout, "default"} {
			// Manifest keys are the source files ("default/main.js"); the
			// template names the entry without the extension.
			for _, name := range []string{candidate + "/" + entry, candidate + "/" + entry + ".js"} {
				if found, ok = entries[name]; ok {
					break
				}
			}
			if ok {
				break
			}
		}
		if !ok {
			return nil, ""
		}
		css := make([]string, 0, len(found.CSS))
		for _, file := range found.CSS {
			css = append(css, "/static/"+file)
		}
		return css, "/static/" + found.File
	}
}

// staticFiles serves the built frontend assets from the static dir
// (read-only; hashed names make them cacheable).
func (s *SiteRenderer) staticFiles(w http.ResponseWriter, r *http.Request) {
	relative := chi.URLParam(r, "*")
	if relative == "" {
		http.NotFound(w, r)
		return
	}
	clean := filepath.Clean("/" + relative)
	if strings.Contains(clean, "..") {
		http.NotFound(w, r)
		return
	}
	staticDir := s.State.Config.StaticDir()
	if staticDir == "" {
		http.NotFound(w, r)
		return
	}
	path := filepath.Join(staticDir, clean)
	info, err := os.Stat(path)
	if err != nil || info.IsDir() {
		http.NotFound(w, r)
		return
	}
	if strings.HasPrefix(clean, "/assets/") {
		// Hashed build output: content-addressed, cache forever.
		w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
	} else {
		w.Header().Set("Cache-Control", "public, max-age=3600")
	}
	http.ServeFile(w, r, path)
}
