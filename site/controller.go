// Package site defines project-provided page controllers.
package site

import (
	"context"
	"fmt"
	"net/url"
	"path"
	"strings"
)

// PageRequest describes a page render. Preview requests must not modify data.
type PageRequest struct {
	DocumentID int64
	Path       string
	Language   string
	// SiteKey is the key of the site being rendered ("" when the
	// render has no site context); site-scoped registrations match
	// on it, global ones serve every other site.
	SiteKey string
	// Params carries the fixed parameters of the resolved
	// registration (site scope merged over global); runtime values
	// stay in Query, Editables and Bricks.
	Params  map[string]any
	Preview bool
	Query   url.Values
	Objects ObjectReader
	// Editables holds the decoded editable data of the rendered
	// document by name (JSON numbers preserved; areas included as
	// their decoded maps).
	Editables map[string]any
	// Bricks lists the placed area bricks in order (area, id, type
	// and decoded data incl. settings) for custom logic such as
	// redirects based on configured brick values.
	Bricks []BrickInstance
}

// BrickInstance is one placed area brick of the rendered document.
type BrickInstance struct {
	ID   string
	Type string
	Area string
	Data map[string]any
}

// Editable returns the decoded data of one editable by name.
func (r PageRequest) Editable(name string) (any, bool) {
	value, ok := r.Editables[name]
	return value, ok
}

// Brick returns the placed brick with the given id.
func (r PageRequest) Brick(id string) (BrickInstance, bool) {
	for _, brick := range r.Bricks {
		if brick.ID == id {
			return brick, true
		}
	}
	return BrickInstance{}, false
}

// PageController provides values under .Controller in the page template.
// It must only read data, including during preview.
type PageController func(context.Context, PageRequest) (map[string]any, error)

// FormRequest is supplied only after the public POST protections succeed.
type FormRequest struct {
	DocumentID  int64
	Path        string
	RequestPath string
	Language    string
	// SiteKey mirrors PageRequest.SiteKey.
	SiteKey string
	// Params carries the fixed parameters of the resolved
	// registration (see PageRequest.Params); submitted form values
	// stay in Values.
	Params     map[string]any
	Values     url.Values
	Objects    FormObjects
	Email      EmailSender
	Newsletter NewsletterSubscriber
	// Editables and Bricks carry the page's configured values (see
	// PageRequest) so form logic can branch on them.
	Editables map[string]any
	Bricks    []BrickInstance
}

// Editable returns the decoded data of one editable by name.
func (r FormRequest) Editable(name string) (any, bool) {
	value, ok := r.Editables[name]
	return value, ok
}

// Brick returns the placed brick with the given id.
func (r FormRequest) Brick(id string) (BrickInstance, bool) {
	for _, brick := range r.Bricks {
		if brick.ID == id {
			return brick, true
		}
	}
	return BrickInstance{}, false
}

// FormResult either returns field errors for redisplay or a local redirect.
// Flash stores a short success message; the host signs it into a cookie
// and the next page render shows it under .Form.Flash (then clears it).
type FormResult struct {
	Errors   map[string]string
	Redirect string
	Flash    string
}

type FormController func(context.Context, FormRequest) (FormResult, error)

type Registration struct {
	// SiteKey scopes the registration to one site ("" = all sites).
	SiteKey    string
	Template   string
	Controller PageController
	Form       FormController
	// View fixes the page template rendered for this registration
	// instead of the document's own template ("" = document's).
	View string
	// Layout fixes the layout rendered around the page
	// ("" = site/layout.html).
	Layout string
	// Params are fixed parameters handed to the controller as
	// PageRequest.Params / FormRequest.Params.
	Params map[string]any
}

// registryKey identifies one registration scope: a site key (""
// for the global registration) plus a page template.
type registryKey struct {
	site     string
	template string
}

// Registry is an immutable mapping from page templates (optionally
// scoped per site) to controllers. Site-scoped registrations win
// over the global registration for the same template.
type Registry struct {
	controllers map[registryKey]PageController
	forms       map[registryKey]FormController
	views       map[registryKey]string
	layouts     map[registryKey]string
	params      map[registryKey]map[string]any
}

func NewRegistry(registrations []Registration) (*Registry, error) {
	controllers := make(map[registryKey]PageController, len(registrations))
	forms := make(map[registryKey]FormController)
	views := make(map[registryKey]string)
	layouts := make(map[registryKey]string)
	params := make(map[registryKey]map[string]any)
	for _, entry := range registrations {
		siteKey := strings.TrimSpace(entry.SiteKey)
		if !validRegistrationSiteKey(siteKey) {
			return nil, fmt.Errorf("invalid page controller site key %q", entry.SiteKey)
		}
		if !strings.HasPrefix(entry.Template, "site/pages/") ||
			path.Clean(entry.Template) != entry.Template ||
			!strings.HasSuffix(entry.Template, ".html") || (entry.Controller == nil && entry.Form == nil) {
			return nil, fmt.Errorf("invalid page controller registration for %q", entry.Template)
		}
		if !validViewPath(entry.View) {
			return nil, fmt.Errorf("invalid page controller view %q", entry.View)
		}
		if !validViewPath(entry.Layout) {
			return nil, fmt.Errorf("invalid page controller layout %q", entry.Layout)
		}
		key := registryKey{site: siteKey, template: entry.Template}
		// Page and form controllers merge per (site, template): a
		// form-only registration next to a page-only one is valid,
		// two registrations for the same slot are not.
		if entry.Controller != nil {
			if _, exists := controllers[key]; exists {
				return nil, fmt.Errorf("duplicate page controller registration for site %q template %q", siteKey, entry.Template)
			}
			controllers[key] = entry.Controller
		}
		if entry.Form != nil {
			if _, exists := forms[key]; exists {
				return nil, fmt.Errorf("duplicate form controller registration for site %q template %q", siteKey, entry.Template)
			}
			forms[key] = entry.Form
		}
		if entry.View != "" {
			if existing, exists := views[key]; exists && existing != entry.View {
				return nil, fmt.Errorf("conflicting page controller views for site %q template %q", siteKey, entry.Template)
			}
			views[key] = entry.View
		}
		if entry.Layout != "" {
			if existing, exists := layouts[key]; exists && existing != entry.Layout {
				return nil, fmt.Errorf("conflicting page controller layouts for site %q template %q", siteKey, entry.Template)
			}
			layouts[key] = entry.Layout
		}
		if len(entry.Params) > 0 {
			merged := params[key]
			if merged == nil {
				merged = make(map[string]any, len(entry.Params))
				params[key] = merged
			}
			for name, value := range entry.Params {
				merged[name] = value
			}
		}
	}
	return &Registry{controllers: controllers, forms: forms, views: views, layouts: layouts, params: params}, nil
}

// validRegistrationSiteKey reports whether a registration site key
// is a plain key segment (no path separators or traversal).
func validRegistrationSiteKey(key string) bool {
	if key == "" {
		return true
	}
	if strings.ContainsAny(key, "/\\") || key == "." || key == ".." {
		return false
	}
	return path.Clean(key) == key
}

func (r *Registry) HasControllers() bool {
	return r != nil && len(r.controllers) > 0
}

func (r *Registry) HasForm(template string) bool {
	return r.HasFormFor("", template)
}

// HasFormFor reports whether a form controller exists for the
// template on the site (site-scoped registration first, then the
// global one).
func (r *Registry) HasFormFor(siteKey, template string) bool {
	return r.formFor(siteKey, template) != nil
}

func (r *Registry) HasForms() bool {
	return r != nil && len(r.forms) > 0
}

func (r *Registry) ExecuteForm(ctx context.Context, template string, request FormRequest) (FormResult, error) {
	return r.ExecuteFormFor(ctx, "", template, request)
}

// ExecuteFormFor runs the form controller for the site (falling back
// to the global registration).
func (r *Registry) ExecuteFormFor(ctx context.Context, siteKey, template string, request FormRequest) (FormResult, error) {
	form := r.formFor(siteKey, template)
	if form == nil {
		return FormResult{}, fmt.Errorf("no form controller for %s", template)
	}
	request.Params = mergeRequestParams(r.paramsFor(siteKey, template), request.Params)
	result, err := form(ctx, request)
	if err != nil {
		return FormResult{}, fmt.Errorf("form controller %s: %w", template, err)
	}
	return result, nil
}

func (r *Registry) Execute(ctx context.Context, template string, request PageRequest) (map[string]any, error) {
	return r.ExecuteFor(ctx, "", template, request)
}

// ExecuteFor runs the page controller for the site (falling back to
// the global registration). Without any registration it returns nil
// data without an error, like Execute.
func (r *Registry) ExecuteFor(ctx context.Context, siteKey, template string, request PageRequest) (map[string]any, error) {
	controller := r.controllerFor(siteKey, template)
	if controller == nil {
		return nil, nil
	}
	request.Params = mergeRequestParams(r.paramsFor(siteKey, template), request.Params)
	result, err := controller(ctx, request)
	if err != nil {
		return nil, fmt.Errorf("page controller %s: %w", template, err)
	}
	return result, nil
}

func (r *Registry) controllerFor(siteKey, template string) PageController {
	if r == nil {
		return nil
	}
	if controller := r.controllers[registryKey{site: strings.TrimSpace(siteKey), template: template}]; controller != nil {
		return controller
	}
	if strings.TrimSpace(siteKey) != "" {
		return r.controllers[registryKey{template: template}]
	}
	return nil
}

func (r *Registry) formFor(siteKey, template string) FormController {
	if r == nil {
		return nil
	}
	if form := r.forms[registryKey{site: strings.TrimSpace(siteKey), template: template}]; form != nil {
		return form
	}
	if strings.TrimSpace(siteKey) != "" {
		return r.forms[registryKey{template: template}]
	}
	return nil
}

// Resolution is the effective registration settings for one site and
// template: fixed view/layout and parameters with site-scoped values
// winning over the global ones.
type Resolution struct {
	View   string
	Layout string
	Params map[string]any
}

// Resolve returns the fixed view, layout and parameters for the
// site (falling back to the global registration). A zero Resolution
// means the document's own template and layout apply.
func (r *Registry) Resolve(siteKey, template string) Resolution {
	if r == nil {
		return Resolution{}
	}
	return Resolution{
		View:   r.stringFor(siteKey, template, r.views),
		Layout: r.stringFor(siteKey, template, r.layouts),
		Params: r.paramsFor(siteKey, template),
	}
}

func (r *Registry) stringFor(siteKey, template string, values map[registryKey]string) string {
	siteKey = strings.TrimSpace(siteKey)
	if value := values[registryKey{site: siteKey, template: template}]; value != "" {
		return value
	}
	if siteKey != "" {
		return values[registryKey{template: template}]
	}
	return ""
}

func (r *Registry) paramsFor(siteKey, template string) map[string]any {
	if r == nil {
		return nil
	}
	siteKey = strings.TrimSpace(siteKey)
	var merged map[string]any
	merge := func(from map[string]any) {
		if len(from) == 0 {
			return
		}
		if merged == nil {
			merged = make(map[string]any, len(from))
		}
		for name, value := range from {
			merged[name] = value
		}
	}
	merge(r.params[registryKey{template: template}])
	if siteKey != "" {
		merge(r.params[registryKey{site: siteKey, template: template}])
	}
	return merged
}

// mergeRequestParams layers runtime-provided parameters over the
// fixed registration parameters (runtime wins on collisions).
func mergeRequestParams(fixed, runtime map[string]any) map[string]any {
	if len(fixed) == 0 {
		return runtime
	}
	merged := make(map[string]any, len(fixed)+len(runtime))
	for name, value := range fixed {
		merged[name] = value
	}
	for name, value := range runtime {
		merged[name] = value
	}
	return merged
}

// validViewPath reports whether a fixed view or layout path is a
// clean relative .html template path.
func validViewPath(p string) bool {
	if p == "" {
		return true
	}
	if strings.HasPrefix(p, "/") || strings.Contains(p, "\\") || path.Clean(p) != p || !strings.HasSuffix(p, ".html") {
		return false
	}
	for _, segment := range strings.Split(p, "/") {
		if segment == "." || segment == ".." {
			return false
		}
	}
	return true
}
