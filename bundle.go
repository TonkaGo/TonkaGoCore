package tonkago

import (
	"html/template"
	"net/http"

	"github.com/tonkago/tonkago/internal/admin"
	"github.com/tonkago/tonkago/internal/render"
	"github.com/tonkago/tonkago/site"
)

// BundleNavigationItem describes one Studio navigation entry supplied by a bundle.
type BundleNavigationItem struct {
	Key     string `json:"key"`
	Label   string `json:"label"`
	Icon    string `json:"icon,omitempty"`
	Parent  string `json:"parent,omitempty"`
	Route   string `json:"route"`
	Sidebar bool   `json:"sidebar,omitempty"`
}

func pluginNavigation(items []BundleNavigationItem) []admin.PluginNavigationItem {
	navigation := make([]admin.PluginNavigationItem, 0, len(items))
	for _, item := range items {
		navigation = append(navigation, admin.PluginNavigationItem{
			Key: item.Key, Label: item.Label, Icon: item.Icon,
			Parent: item.Parent, Route: item.Route, Sidebar: item.Sidebar,
		})
	}
	return navigation
}

// BundleRoute describes an HTTP route supplied by a bundle.
type BundleRoute struct {
	Method string `json:"method"`
	Path   string `json:"path"`
}

// BundleManifest describes a registered Go bundle.
type BundleManifest struct {
	Key         string                 `json:"key"`
	Name        string                 `json:"name"`
	Version     string                 `json:"version"`
	Description string                 `json:"description,omitempty"`
	Navigation  []BundleNavigationItem `json:"navigation,omitempty"`
	Routes      []BundleRoute          `json:"routes,omitempty"`
	ClassKeys   []string               `json:"class_keys,omitempty"`
	BrickKeys   []string               `json:"brick_keys,omitempty"`
	// Permissions lists the global permission keys (e.g.
	// "newsletters.manage") a studio user needs for the plugin area.
	// Empty means any logged-in user may open it.
	Permissions []string `json:"permissions,omitempty"`
	// StudioModule is the path of the bundle's native studio module JS
	// (relative to the plugin prefix, e.g. "/studio-module.js"); the
	// studio imports it at startup and runs init(sdk) (ARCHITECTURE.md
	// §Erweiterbarkeit, D4). The bundle serves the file itself.
	StudioModule string `json:"studio_module,omitempty"`
}

// Bundle is implemented by Go modules that extend TonkaGo from the host
// application. A bundle is compiled into the binary; it does not get loaded
// from mutable data directories or execute dynamically.
type Bundle interface {
	Manifest() BundleManifest
	AdminHandler() http.Handler
}

type runOptions struct {
	bundles     []Bundle
	controllers []site.Registration
	renderlets  []site.RenderletRegistration
	hooks       []HookRegistration
}

// RunOption configures the public TonkaGo CLI host.
type RunOption func(*runOptions)

// WithBundle registers a compiled Go bundle.
func WithBundle(bundle Bundle) RunOption {
	return func(options *runOptions) {
		if bundle != nil {
			options.bundles = append(options.bundles, bundle)
		}
	}
}

// WithPageController registers read-only page data for a template.
func WithPageController(template string, controller site.PageController) RunOption {
	return func(options *runOptions) {
		options.controllers = append(options.controllers, site.Registration{Template: template, Controller: controller})
	}
}

// WithPageFormController registers page rendering and a protected POST handler.
func WithPageFormController(template string, controller site.PageController, form site.FormController) RunOption {
	return func(options *runOptions) {
		options.controllers = append(options.controllers, site.Registration{Template: template, Controller: controller, Form: form})
	}
}

// WithRenderlet registers a named, read-only template renderer. Renderlets
// are selected by registered name, never by a user-controlled URL or action.
func WithRenderlet(name string, controller site.RenderletController) RunOption {
	return func(options *runOptions) {
		options.renderlets = append(options.renderlets, site.RenderletRegistration{Name: name, Controller: controller})
	}
}

// TemplateFuncs exposes the site template helper functions (dict,
// slice, contains) for project-owned template previews and tests.
func TemplateFuncs() template.FuncMap { return render.TemplateFuncs() }
