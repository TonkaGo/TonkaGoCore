package web

import (
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/go-chi/chi/v5"
)

// themeAssetFilePattern is the allowed shape of a theme asset name
// (same as the writable files of bundle.ProjectFilesHost).
var themeAssetFilePattern = regexp.MustCompile(`^[a-z0-9][a-z0-9_-]{0,63}\.(css|js)$`)

// themeAsset serves the theme's own CSS/JS from
// TONKAGO_THEMES_DIR/site/assets/ (render.ThemeAssets).
func (s *SiteRenderer) themeAsset(w http.ResponseWriter, r *http.Request) {
	file := chi.URLParam(r, "file")
	dir := s.State.Config.ThemesDir
	if dir == "" || !themeAssetFilePattern.MatchString(file) {
		http.NotFound(w, r)
		return
	}
	path := filepath.Join(dir, "site", "assets", file)
	info, err := os.Lstat(path)
	if err != nil || !info.Mode().IsRegular() {
		http.NotFound(w, r)
		return
	}
	handle, err := os.Open(path)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	defer func() { _ = handle.Close() }()
	if strings.HasSuffix(file, ".css") {
		w.Header().Set("Content-Type", "text/css; charset=utf-8")
	} else {
		w.Header().Set("Content-Type", "text/javascript; charset=utf-8")
	}
	w.Header().Set("X-Content-Type-Options", "nosniff")
	// Versioned URLs (?v=) change with every edit; revalidate anyway.
	w.Header().Set("Cache-Control", "no-cache")
	http.ServeContent(w, r, file, info.ModTime(), handle)
}
