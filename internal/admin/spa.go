package admin

// CORS and SPA delivery for the studio API and the built TonkaGo-Studio
// (ARCHITECTURE.md §14, §15.1).

import (
	"net/http"
	"os"
	"path/filepath"
	"strings"

	"github.com/tonkago/tonkago/internal/service"
)

// WithCORS adds permissive CORS headers for the configured origins to
// requests; empty configuration leaves everything untouched. Allowed
// origins are listed explicitly (no wildcard), credentials stay enabled
// for the session cookie.
func WithCORS(state *service.AppState) func(http.Handler) http.Handler {
	if len(state.Config.AllowedOrigins) == 0 {
		return func(next http.Handler) http.Handler { return next }
	}
	allowed := make(map[string]bool, len(state.Config.AllowedOrigins))
	for _, origin := range state.Config.AllowedOrigins {
		allowed[origin] = true
	}
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			origin := r.Header.Get("Origin")
			if origin == "" {
				next.ServeHTTP(w, r)
				return
			}
			if !allowed[origin] {
				http.Error(w, "origin not allowed", http.StatusForbidden)
				return
			}
			w.Header().Set("Access-Control-Allow-Origin", origin)
			w.Header().Set("Access-Control-Allow-Credentials", "true")
			w.Header().Set("Vary", "Origin")
			if r.Method == http.MethodOptions && r.Header.Get("Access-Control-Request-Method") != "" {
				w.Header().Set("Access-Control-Allow-Methods", "GET, POST, PUT, DELETE, OPTIONS")
				w.Header().Set("Access-Control-Allow-Headers", "Content-Type, X-CSRF-Token")
				w.Header().Set("Access-Control-Max-Age", "600")
				w.WriteHeader(http.StatusNoContent)
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}

// SPAHandler serves the built TonkaGo-Studio: static assets from distDir
// and index.html for everything else (history fallback). It answers with
// a hint when the dist directory is not configured.
func SPAHandler(distDir string) http.Handler {
	fs := http.Dir(distDir)
	fileServer := http.StripPrefix("/admin", http.FileServer(fs))
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// The admin shell must not be framed (clickjacking).
		w.Header().Set("X-Frame-Options", "DENY")
		w.Header().Set("Referrer-Policy", "no-referrer")
		if distDir == "" {
			http.Error(w, "studio not built: set TONKAGO_ADMIN_DIST_DIR", http.StatusNotImplemented)
			return
		}
		info, err := os.Stat(filepath.Join(distDir, "index.html"))
		if err != nil || info.IsDir() {
			http.Error(w, "studio build missing (no index.html)", http.StatusNotImplemented)
			return
		}
		path := filepath.ToSlash(strings.TrimPrefix(r.URL.Path, "/admin"))
		// No path traversal outside dist; unknown paths fall back to
		// index so client-side routing works.
		if strings.Contains(path, "..") {
			http.NotFound(w, r)
			return
		}
		if _, err := os.Stat(filepath.Join(distDir, path)); err != nil {
			// index.html references hashed assets; always revalidate it
			// so a deploy reaches every browser on the next reload.
			w.Header().Set("Cache-Control", "no-cache")
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			http.ServeFile(w, r, filepath.Join(distDir, "index.html"))
			return
		}
		if path == "" || path == "/" || strings.HasSuffix(path, ".html") {
			w.Header().Set("Cache-Control", "no-cache")
		}
		fileServer.ServeHTTP(w, r)
	})
}
