package admin

// Preview-side layout asset lookup: mirrors the public site renderer
// (internal/web/static.go) over the shared static dir.

import (
	"encoding/json"
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/TonkaGo/TonkaGoCore/internal/render"
	"github.com/TonkaGo/TonkaGoCore/internal/service"
)

type manifestEntry struct {
	File string   `json:"file"`
	CSS  []string `json:"css"`
}

var manifestCache = struct {
	sync.Mutex
	entries map[string]map[string]manifestEntry
	modTime map[string]time.Time
}{entries: map[string]map[string]manifestEntry{}, modTime: map[string]time.Time{}}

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

// layoutAssetsFor resolves build entries for a site key (folder
// <siteKey>, fallback "default") in the static dir.
func layoutAssetsFor(state *service.AppState, themeKey string) render.LayoutAssetLookup {
	return func(entry string) ([]string, string) {
		staticDir := state.Config.StaticDir()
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
