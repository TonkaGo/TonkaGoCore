package tonkago

import (
	"context"
	"fmt"
	"html/template"
	"io/fs"
	"log/slog"
	"maps"
	"net/http"
	"reflect"
	"strings"
	"time"

	"github.com/TonkaGo/TonkaGoCore/bundle"
	"github.com/TonkaGo/TonkaGoCore/internal/core"
	"github.com/TonkaGo/TonkaGoCore/internal/hooks"
	"github.com/TonkaGo/TonkaGoCore/internal/store"
	"github.com/TonkaGo/TonkaGoCore/site"
)

// publicRoutePattern builds the ServeMux pattern of one bundle public
// route ("/b/<key><path>").
func publicRoutePattern(bundleKey string, route bundle.PublicRoute) string {
	return "/b/" + bundleKey + route.Path
}

// publicMethodGuard enforces the declared method of a bundle public
// route (empty allows every method).

// publicMethodGuard enforces the declared method of a bundle public
// route (empty allows every method).
func publicMethodGuard(method string, handler http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if method != "" && !strings.EqualFold(r.Method, method) {
			w.Header().Set("Allow", strings.ToUpper(method))
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		handler.ServeHTTP(w, r)
	})
}

// stopBundleWorkers stops the bundle workers with a bounded context.

// stopBundleWorkers stops the bundle workers with a bounded context.
func stopBundleWorkers(workers []bundle.Worker) {
	if len(workers) == 0 {
		return
	}
	timeout, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	for _, worker := range workers {
		if err := worker.Stop(timeout); err != nil {
			slog.Warn("bundle worker stop failed", "error", err)
		}
	}
}

// registerHooks adds host/bundle hook registrations to the registry
// (before by default, after with Observe); duplicate names abort the
// startup.
func registerHooks(registry *hooks.Registry, registrations []HookRegistration) error {
	for _, registration := range registrations {
		entry := hooks.Registration{Name: registration.Name, Hook: registration.Hook}
		var err error
		if registration.Observe {
			err = registry.RegisterAfter(entry)
		} else {
			err = registry.RegisterBefore(entry)
		}
		if err != nil {
			return fmt.Errorf("registering hook %s: %w", registration.Name, err)
		}
	}
	return nil
}

// collectBundleBricks returns the brick FSs of bundle brick
// providers, rooted at each bundle's bricks folder. They load before
// the project bricks directory, so a disk folder with the same key
// overrides the bundle brick.
func collectBundleBricks(bundles []Bundle) []fs.FS {
	sources := make([]fs.FS, 0, len(bundles))
	for _, bundleImpl := range bundles {
		provider, ok := bundleImpl.(bundle.BrickProvider)
		if !ok {
			continue
		}
		source := provider.Bricks()
		if source.FS == nil {
			continue
		}
		root := source.Root
		if root == "" {
			root = "."
		}
		sub, err := fs.Sub(source.FS, root)
		if err != nil {
			slog.Warn("bundle brick root invalid, skipped", "err", err)
			continue
		}
		sources = append(sources, sub)
	}
	return sources
}

// collectBundleTemplates returns the template sets of the bundles; the
// project templates replace them by name.
func collectBundleTemplates(bundles []Bundle) []fs.FS {
	var sources []fs.FS
	for _, bundleImpl := range bundles {
		if provider, ok := bundleImpl.(bundle.TemplateProvider); ok {
			sources = append(sources, provider.Templates())
		}
	}
	return sources
}

// collectTemplateFuncs puts the template functions of the bundles below the
// ones of the project. The names of a bundle start with its key.
func collectTemplateFuncs(project template.FuncMap, bundles []Bundle) (template.FuncMap, error) {
	merged := template.FuncMap{}
	add := func(owner string, funcs template.FuncMap) (err error) {
		// html/template panics on a value that is no usable function.
		defer func() {
			if reason := recover(); reason != nil {
				err = fmt.Errorf("%s: invalid template function: %v", owner, reason)
			}
		}()
		template.New("").Funcs(funcs)
		maps.Copy(merged, funcs)
		return nil
	}
	for _, bundleImpl := range bundles {
		provider, ok := bundleImpl.(bundle.TemplateFuncProvider)
		if !ok {
			continue
		}
		key := bundleImpl.Manifest().Key
		prefix := templateFuncPrefix(key)
		funcs := provider.TemplateFuncs()
		for name, function := range funcs {
			rest, ok := strings.CutPrefix(name, prefix)
			if !ok || rest == "" || rest[0] < 'A' || rest[0] > 'Z' {
				return nil, fmt.Errorf("bundle %s: the template function %q must have a name such as %sPrice", key, name, prefix)
			}
			if _, taken := merged[name]; taken {
				return nil, fmt.Errorf("bundle %s: the template function %q belongs to another bundle", key, name)
			}
			if trusted := unescapedResult(function); trusted != "" {
				return nil, fmt.Errorf("bundle %s: the template function %q returns %s, which skips the escaping of the page; return a string", key, name, trusted)
			}
		}
		if err := add("bundle "+key, funcs); err != nil {
			return nil, err
		}
	}
	if err := add("project", project); err != nil {
		return nil, err
	}
	return merged, nil
}

// unescapedResult names the result type that html/template prints as it is.
// A template author cannot see that in the name of a function, so functions
// of bundles must not do it. Markup belongs in a template or a brick.
func unescapedResult(function any) string {
	result := reflect.TypeOf(function)
	if result == nil || result.Kind() != reflect.Func || result.NumOut() == 0 {
		return ""
	}
	switch reflect.Zero(result.Out(0)).Interface().(type) {
	case template.HTML, template.HTMLAttr, template.CSS, template.JS, template.JSStr, template.URL, template.Srcset:
		return result.Out(0).String()
	}
	return ""
}

// templateFuncPrefix turns a bundle key into the start of a function name:
// my-shop becomes myShop.
func templateFuncPrefix(key string) string {
	parts := strings.FieldsFunc(key, func(r rune) bool { return r == '-' || r == '_' })
	for i := 1; i < len(parts); i++ {
		parts[i] = strings.ToUpper(parts[i][:1]) + parts[i][1:]
	}
	return strings.Join(parts, "")
}

// mergePageControllers puts the page controllers of the bundles below the
// ones of the project. Two bundles with the same page are an error.
func mergePageControllers(bundles []Bundle, project []site.Registration) ([]site.Registration, error) {
	name := func(entry site.Registration) string {
		key := strings.TrimSpace(entry.Key)
		if key == "" {
			key = entry.Template
		}
		return strings.TrimSpace(entry.SiteKey) + "\x00" + key
	}
	taken := map[string]bool{}
	for _, entry := range project {
		taken[name(entry)] = true
	}
	owners := map[string]string{}
	var merged []site.Registration
	for _, bundleImpl := range bundles {
		provider, ok := bundleImpl.(bundle.PageControllerProvider)
		if !ok {
			continue
		}
		for _, entry := range provider.PageControllers() {
			key := name(entry)
			if owner, exists := owners[key]; exists {
				return nil, fmt.Errorf("page controller %q registered by bundles %s and %s", entry.Template, owner, bundleImpl.Manifest().Key)
			}
			owners[key] = bundleImpl.Manifest().Key
			if !taken[key] {
				merged = append(merged, entry)
			}
		}
	}
	return append(merged, project...), nil
}

// collectBundleCatalogs flattens the translation catalog rows of bundle
// translation providers.
func collectBundleCatalogs(bundles []Bundle) []core.Translation {
	rows := make([]core.Translation, 0)
	for _, bundleImpl := range bundles {
		rows = append(rows, bundleLabelRows(bundleImpl)...)
		provider, ok := bundleImpl.(bundle.TranslationProvider)
		if !ok {
			continue
		}
		for _, catalog := range provider.Translations() {
			for _, row := range catalog.Rows {
				rows = append(rows, core.Translation{
					Domain: catalog.Domain, Key: row.Key,
					Language: row.Language, Text: row.Text,
				})
			}
		}
	}
	return rows
}

// collectBrickControllers merges the brick controllers of the bundles
// and the project: two bundles must not claim the same brick key, a
// project registration replaces the bundle one.
func collectBrickControllers(project map[string]site.BrickController, bundles []Bundle) (map[string]site.BrickController, error) {
	merged := map[string]site.BrickController{}
	owners := map[string]string{}
	for _, bundleImpl := range bundles {
		provider, ok := bundleImpl.(bundle.BrickControllerProvider)
		if !ok {
			continue
		}
		for key, controller := range provider.BrickControllers() {
			if key == "" || (controller.Action == nil && controller.Submit == nil) {
				return nil, fmt.Errorf("bundle %s: invalid brick controller %q", bundleImpl.Manifest().Key, key)
			}
			if owner, exists := owners[key]; exists {
				return nil, fmt.Errorf("brick controller %q registered by bundles %s and %s", key, owner, bundleImpl.Manifest().Key)
			}
			owners[key] = bundleImpl.Manifest().Key
			merged[key] = controller
		}
	}
	for key, controller := range project {
		merged[key] = controller
	}
	return merged, nil
}

// migrationSets returns the core set plus one set per bundle that
// ships migrations.
func migrationSets(bundles []Bundle) []store.MigrationSet {
	sets := []store.MigrationSet{{Name: "core", FS: MigrationsFS}}
	for _, bundleImpl := range bundles {
		provider, ok := bundleImpl.(bundle.MigrationProvider)
		if !ok {
			continue
		}
		sets = append(sets, store.MigrationSet{Name: bundleImpl.Manifest().Key, Bundle: true, FS: provider.Migrations()})
	}
	return sets
}
