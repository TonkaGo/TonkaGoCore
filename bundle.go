package tonkago

import (
	"fmt"
	"html/template"
	"maps"
	"net/http"

	"github.com/TonkaGo/TonkaGoCore/bundle"
	"github.com/TonkaGo/TonkaGoCore/internal/admin"
	"github.com/TonkaGo/TonkaGoCore/internal/core"
	"github.com/TonkaGo/TonkaGoCore/internal/jobs"
	"github.com/TonkaGo/TonkaGoCore/internal/render"
	"github.com/TonkaGo/TonkaGoCore/internal/service"
	"github.com/TonkaGo/TonkaGoCore/site"
)

// BundleNavigationItem describes one Studio navigation entry supplied by a bundle.
type BundleNavigationItem struct {
	Key   string `json:"key"`
	Label string `json:"label"`
	// PageLabel names the entry's own page when the entry is also the
	// heading of a menu group (an entry with children); default Label.
	PageLabel string `json:"page_label,omitempty"`
	Icon      string `json:"icon,omitempty"`
	Parent    string `json:"parent,omitempty"`
	Route     string `json:"route"`
	Sidebar   bool   `json:"sidebar,omitempty"`
	// Group places the entry in a studio navigation group (for example
	// "seo") instead of the "Extensions" group. An unknown group falls
	// back to Extensions.
	Group string `json:"group,omitempty"`
	// Permission hides the entry from users without this global
	// permission (the bundle endpoint behind it checks it again).
	// Alternatives are separated by "|": "ai.images|ai.manage".
	Permission string `json:"permission,omitempty"`
}

// BundlePermission is one entry of a bundle's permission catalog: the
// roles editor shows it with label and description in the bundle's
// permission group.
type BundlePermission struct {
	Key         string `json:"key"`
	Label       string `json:"label"`
	Description string `json:"description,omitempty"`
}

func pluginNavigation(items []BundleNavigationItem) []admin.PluginNavigationItem {
	navigation := make([]admin.PluginNavigationItem, 0, len(items))
	for _, item := range items {
		navigation = append(navigation, admin.PluginNavigationItem{
			Key: item.Key, Label: item.Label, PageLabel: item.PageLabel, Icon: item.Icon,
			Parent: item.Parent, Route: item.Route, Sidebar: item.Sidebar, Group: item.Group,
			Permission: item.Permission,
		})
	}
	return navigation
}

func pluginPermissionCatalog(entries []BundlePermission) []admin.PluginPermission {
	catalog := make([]admin.PluginPermission, 0, len(entries))
	for _, entry := range entries {
		catalog = append(catalog, admin.PluginPermission{Key: entry.Key, Label: entry.Label, Description: entry.Description})
	}
	return catalog
}

// BundleRoute describes an HTTP route supplied by a bundle.
type BundleRoute struct {
	Method string `json:"method"`
	Path   string `json:"path"`
}

// BundleManifest describes a registered Go bundle.
type BundleManifest struct {
	Key         string `json:"key"`
	Name        string `json:"name"`
	Version     string `json:"version"`
	Description string `json:"description,omitempty"`
	// MinCore and MinStudio declare the lowest core and studio version
	// the bundle needs (such as 2026.12.0, optionally "-rc.N"; an
	// optional leading "v" is allowed). Both are optional and
	// backward compatible: empty means "no requirement". The core
	// compares them at startup, logs a warning and shows a notice on
	// the plugin page when the installed version is older; it never
	// refuses to start.
	MinCore    string                 `json:"min_core,omitempty"`
	MinStudio  string                 `json:"min_studio,omitempty"`
	Navigation []BundleNavigationItem `json:"navigation,omitempty"`
	Routes     []BundleRoute          `json:"routes,omitempty"`
	ClassKeys  []string               `json:"class_keys,omitempty"`
	BrickKeys  []string               `json:"brick_keys,omitempty"`
	// Permissions lists the global permission keys (e.g.
	// "newsletters.manage") a studio user needs for the plugin area.
	// Empty means any logged-in user may open it.
	Permissions []string `json:"permissions,omitempty"`
	// AnyPermissions opens the plugin area to users holding at least
	// one of these keys (in addition to all of Permissions). Bundles
	// with fine-grained rights list them here and check the specific
	// right in each endpoint themselves.
	AnyPermissions []string `json:"any_permissions,omitempty"`
	// PermissionGroup is the heading of the bundle's rights in the
	// roles editor (e.g. "KI"); empty uses the bundle name.
	PermissionGroup string `json:"permission_group,omitempty"`
	// PermissionCatalog describes the bundle's permission keys for the
	// roles editor. Keys listed here (and in Permissions or
	// AnyPermissions) are accepted when saving a role.
	PermissionCatalog []BundlePermission `json:"permission_catalog,omitempty"`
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

// TranslationCatalog and TranslationRow are the bundle SDK types,
// re-exported here so bundle manifests can implement the translation
// provider through the host package.
type (
	TranslationCatalog = bundle.TranslationCatalog
	TranslationRow     = bundle.TranslationRow
)

// ParseCatalogCSV parses one catalog CSV in the import dialect
// (domain;key;<language>) into catalog rows for translation providers.
func ParseCatalogCSV(data []byte) ([]TranslationRow, error) {
	rows, err := service.ParseTranslationCSV(data)
	if err != nil {
		return nil, err
	}
	result := make([]TranslationRow, len(rows))
	for i, row := range rows {
		result[i] = TranslationRow{Key: row.Key, Language: row.Language, Text: row.Text}
	}
	return result, nil
}

type runOptions struct {
	bundles     []Bundle
	controllers []site.Registration
	hooks       []HookRegistration
	// eventSubscriptions are the project's bus subscriptions.
	eventSubscriptions []EventSubscription
	templateFuncs      template.FuncMap
	scheduler          *jobs.Scheduler
	brickControllers   map[string]site.BrickController
	// translations are the texts of the project itself.
	translations []core.Translation
	// errs collects option errors (e.g. a malformed action
	// controller); Run reports them before any command runs.
	errs []error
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

// WithTranslations ships the texts of the project, usually an embedded
// translations.csv in the import dialect (domain;key;<language>;…).
// `translations install` adds missing texts and keeps edited ones.
func WithTranslations(csv []byte) RunOption {
	return func(options *runOptions) {
		rows, err := service.ParseTranslationCSV(csv)
		if err != nil {
			options.errs = append(options.errs, fmt.Errorf("project translations: %w", err))
			return
		}
		for _, row := range rows {
			if row.Domain == "" {
				row.Domain = "messages"
			}
			options.translations = append(options.translations, row)
		}
	}
}

// DocumentControllerOption customizes a document/form controller
// registration (fixed view, layout or parameters).
type DocumentControllerOption func(*site.Registration)

// WithView fixes the page template rendered for the registration
// instead of the document's own template.
func WithView(view string) DocumentControllerOption {
	return func(registration *site.Registration) { registration.View = view }
}

// WithLayout fixes the layout rendered around the page instead of
// site/layout.html.
func WithLayout(layout string) DocumentControllerOption {
	return func(registration *site.Registration) { registration.Layout = layout }
}

// WithParams fixes parameters handed to the controller as
// DocumentRequest.Params / DocumentFormRequest.Params.
func WithParams(params map[string]any) DocumentControllerOption {
	return func(registration *site.Registration) { registration.Params = params }
}

// WithControllerKey names the registration's controller key — the
// value a document selects in its settings; without it the template
// name is the key.
func WithControllerKey(key string) DocumentControllerOption {
	return func(registration *site.Registration) { registration.Key = key }
}

func applyDocumentControllerOptions(registration *site.Registration, opts []DocumentControllerOption) {
	for _, opt := range opts {
		if opt != nil {
			opt(registration)
		}
	}
}

// WithDocumentController registers read-only page data for a template.
func WithDocumentController(template string, controller site.DocumentController, opts ...DocumentControllerOption) RunOption {
	return func(options *runOptions) {
		registration := site.Registration{Template: template, Controller: controller}
		applyDocumentControllerOptions(&registration, opts)
		options.controllers = append(options.controllers, registration)
	}
}

// WithDocumentFormController registers page rendering and a protected POST handler.
func WithDocumentFormController(template string, controller site.DocumentController, form site.DocumentFormController, opts ...DocumentControllerOption) RunOption {
	return func(options *runOptions) {
		registration := site.Registration{Template: template, Controller: controller, Form: form}
		applyDocumentControllerOptions(&registration, opts)
		options.controllers = append(options.controllers, registration)
	}
}

// WithSiteDocumentController registers read-only page data for a template
// of one site only (the site key as in the sites table); other sites
// fall back to a global registration for the same template.
func WithSiteDocumentController(siteKey, template string, controller site.DocumentController, opts ...DocumentControllerOption) RunOption {
	return func(options *runOptions) {
		registration := site.Registration{SiteKey: siteKey, Template: template, Controller: controller}
		applyDocumentControllerOptions(&registration, opts)
		options.controllers = append(options.controllers, registration)
	}
}

// WithSiteDocumentFormController registers page rendering and a protected
// POST handler for one site only; see WithSiteDocumentController.
func WithSiteDocumentFormController(siteKey, template string, controller site.DocumentController, form site.DocumentFormController, opts ...DocumentControllerOption) RunOption {
	return func(options *runOptions) {
		registration := site.Registration{SiteKey: siteKey, Template: template, Controller: controller, Form: form}
		applyDocumentControllerOptions(&registration, opts)
		options.controllers = append(options.controllers, registration)
	}
}

// WithControllers registers a whole set of page/form controller
// registrations at once — the []site.Registration a controller
// package returns (one folder per template area in the project).
func WithControllers(registrations []site.Registration) RunOption {
	return func(options *runOptions) {
		options.controllers = append(options.controllers, registrations...)
	}
}

// WithActions registers action controllers (site.Actions): structs
// whose methods are page actions (func(c *site.Context) error) and
// form actions (func(c *site.FormContext) error, named <Action>Submit).
// A malformed controller stops the start with an error.
//
//	tonkago.Run(args, os.Stdout, tonkago.WithActions(controllers.News{}, controllers.Contact{}))
func WithActions(controllers ...any) RunOption {
	return func(options *runOptions) {
		registrations, err := site.Actions(controllers...)
		if err != nil {
			options.errs = append(options.errs, err)
			return
		}
		options.controllers = append(options.controllers, registrations...)
	}
}

// WithBrickAction registers Go logic for one brick type: it runs
// before the brick template and its values arrive there as .Action.
func WithBrickAction(brickKey string, action site.BrickAction) RunOption {
	return func(options *runOptions) {
		if brickKey == "" || action == nil {
			options.errs = append(options.errs, fmt.Errorf("WithBrickAction needs a brick key and an action"))
			return
		}
		if options.brickControllers == nil {
			options.brickControllers = map[string]site.BrickController{}
		}
		if _, exists := options.brickControllers[brickKey]; exists {
			options.errs = append(options.errs, fmt.Errorf("duplicate brick controller for %q", brickKey))
			return
		}
		options.brickControllers[brickKey] = site.BrickController{Action: action}
	}
}

// WithBrickController registers the Go logic of one brick type: Action
// (values for the template, .Action) and/or Submit (the POST of a form
// inside the brick, with the protections of page forms). See
// docs/controllers.md "Brick-Controller".
func WithBrickController(brickKey string, controller site.BrickController) RunOption {
	return func(options *runOptions) {
		if brickKey == "" || (controller.Action == nil && controller.Submit == nil) {
			options.errs = append(options.errs, fmt.Errorf("WithBrickController needs a brick key and an Action or Submit"))
			return
		}
		if options.brickControllers == nil {
			options.brickControllers = map[string]site.BrickController{}
		}
		if _, exists := options.brickControllers[brickKey]; exists {
			options.errs = append(options.errs, fmt.Errorf("duplicate brick controller for %q", brickKey))
			return
		}
		options.brickControllers[brickKey] = controller
	}
}

// WithSiteActions is WithActions scoped to one site key.
func WithSiteActions(siteKey string, controllers ...any) RunOption {
	return func(options *runOptions) {
		registrations, err := site.Actions(controllers...)
		if err != nil {
			options.errs = append(options.errs, err)
			return
		}
		WithSiteControllers(siteKey, registrations)(options)
	}
}

// WithSiteControllers registers a whole set for one site: every
// registration without a site key is stamped with siteKey;
// registrations that already carry one keep theirs.
func WithSiteControllers(siteKey string, registrations []site.Registration) RunOption {
	return func(options *runOptions) {
		for _, registration := range registrations {
			if registration.SiteKey == "" {
				registration.SiteKey = siteKey
			}
			options.controllers = append(options.controllers, registration)
		}
	}
}

// WithTemplateFuncs registers project-owned template functions and
// filters for the site templates (used like Twig helpers:
// {{ .Title | shout }} or {{ shout .Title }}), in pages, emails and
// bricks. They win over the built-in helpers and the ones of bundles; of
// two calls the later one wins.
func WithTemplateFuncs(funcs template.FuncMap) RunOption {
	return func(options *runOptions) {
		if options.templateFuncs == nil {
			options.templateFuncs = template.FuncMap{}
		}
		maps.Copy(options.templateFuncs, funcs)
	}
}

// WithScheduler installs the project-owned cron scheduler: register
// project jobs on it before Run, and read its Status (also from
// template helpers closing over the same instance). Without this
// option the core creates a scheduler for bundle jobs.
func WithScheduler(scheduler *jobs.Scheduler) RunOption {
	return func(options *runOptions) {
		options.scheduler = scheduler
	}
}

// SchedulerJob is a cron job registered directly on a Scheduler by
// project code (bundles declare bundle.CronJob via CronJobProvider).
type SchedulerJob = jobs.CronJob

// NewScheduler creates a cron scheduler for project jobs (see
// bundle.NewScheduler for the bundle-side constructor).
func NewScheduler() *jobs.Scheduler {
	return jobs.NewScheduler()
}

// TemplateFuncs exposes the built-in site template helper functions
// for project-owned template previews and tests. Projects register
// their own helpers with WithTemplateFuncs at Run time.
func TemplateFuncs() template.FuncMap { return render.TemplateFuncs() }
