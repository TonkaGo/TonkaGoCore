// Package site defines the contract for project-provided document
// controllers: request/response types, registrations and the
// registry that resolves them. Concrete controllers (page logic,
// form handling, fixed views) are implemented by the developer in
// the project binary or in bundles and registered through the
// tonkago.With…Controller options — this package contains no
// template-specific controllers itself.
package site

import (
	"context"
	"encoding/json"
	"fmt"
	"mime/multipart"
	"net/url"
	"path"
	"sort"
	"strconv"
	"strings"
)

// DocumentRequest describes a page render. Preview requests must not modify data.
type DocumentRequest struct {
	Tree Trees
	// Translate uses the current template language and accepts an optional
	// domain followed by a Vars dictionary of named placeholders.
	Translate  func(key string, args ...any) (string, error)
	DocumentID int64
	Path       string
	Language   string
	// Document carries title, description, navigation name and the
	// properties of the rendered document.
	Document DocumentInfo
	// Response steers the HTTP answer (redirect, 404, status, headers,
	// view override); set by the host, nil-safe.
	Response *Response
	// SiteKey is the key of the site being rendered ("" when the
	// render has no site context); site-scoped registrations match
	// on it, global ones serve every other site.
	SiteKey string
	// Params carries the fixed parameters of the resolved
	// registration (site scope merged over global); runtime values
	// stay in Query, Editables and Bricks.
	Params map[string]any
	// ControllerKey is the effective controller key of the render
	// (the document's selected key, or its template).
	ControllerKey string
	Preview       bool
	Query         url.Values
	Objects       ObjectReader
	// Flows are the running form flows of the visitor (flow name →
	// object), read from the host's signed flow cookie.
	Flows map[string]FlowObject
	// Editables holds the decoded editable data of the rendered
	// document by name (JSON numbers preserved; areas included as
	// their decoded maps).
	Editables map[string]any
	// Bricks lists the placed area bricks in order (area, id, type
	// and decoded data incl. settings) for custom logic such as
	// redirects based on configured brick values.
	Bricks []BrickInstance
	// AssetLink builds file addresses (set by the host); use AssetURL
	// and ThumbnailURL.
	AssetLink func(assetID, thumbnail string) string
}

// AssetURL is the public address of a file, e.g. a PDF of a data object:
// c.AssetURL(object.Data["manual"]). Only files that get an address here
// or in the template can be downloaded; a file of an object stays
// reachable while a published object uses it. "" without a valid id.
func (r DocumentRequest) AssetURL(assetID any) string { return r.assetLink(assetID, "content") }

// ThumbnailURL is the public address of an image in a named thumbnail
// configuration.
func (r DocumentRequest) ThumbnailURL(assetID any, name string) string {
	if name == "" {
		return ""
	}
	return r.assetLink(assetID, name)
}

func (r DocumentRequest) assetLink(assetID any, thumbnail string) string {
	if r.AssetLink == nil {
		return ""
	}
	var id int64
	switch value := assetID.(type) {
	case int:
		id = int64(value)
	case int64:
		id = value
	case float64:
		if value == float64(int64(value)) {
			id = int64(value)
		}
	case string, json.Number:
		id, _ = strconv.ParseInt(strings.TrimSpace(fmt.Sprint(value)), 10, 64)
	}
	if id < 1 {
		return ""
	}
	return r.AssetLink(strconv.FormatInt(id, 10), thumbnail)
}

// BrickInstance is one placed area brick of the rendered document.
type BrickInstance struct {
	ID   string
	Type string
	Area string
	Data map[string]any
}

// Editable returns the decoded data of one editable by name.
func (r DocumentRequest) Editable(name string) (any, bool) {
	value, ok := r.Editables[name]
	return value, ok
}

// Brick returns the placed brick with the given id.
func (r DocumentRequest) Brick(id string) (BrickInstance, bool) {
	for _, brick := range r.Bricks {
		if brick.ID == id {
			return brick, true
		}
	}
	return BrickInstance{}, false
}

// DocumentController provides values under .Controller in the page template.
// It must only read data, including during preview.
type DocumentController func(context.Context, DocumentRequest) (map[string]any, error)

// DocumentFormRequest is supplied only after the public POST protections succeed.
type DocumentFormRequest struct {
	DocumentID  int64
	Path        string
	RequestPath string
	Language    string
	// Document mirrors DocumentRequest.Document.
	Document DocumentInfo
	// SiteKey mirrors DocumentRequest.SiteKey.
	SiteKey string
	// Params carries the fixed parameters of the resolved
	// registration (see DocumentRequest.Params); submitted form values
	// stay in Values.
	Params        map[string]any
	ControllerKey string
	Values        url.Values
	// Files are the uploads of a multipart form (form.File fields).
	Files      map[string][]*multipart.FileHeader
	Objects    FormObjects
	Assets     FormAssets
	Email      EmailSender
	Newsletter NewsletterSubscriber
	// Guard runs the bot checks of form definitions (Handle).
	Guard FormGuard
	// Translate looks up a site translation ("" when missing).
	Translate func(key string) string
	// TranslateIn looks up a translation in another domain.
	TranslateIn func(domain, key string) string
	// Flows are the running form flows of the visitor (see
	// DocumentRequest.Flows).
	Flows map[string]FlowObject
	// Editables and Bricks carry the page's configured values (see
	// DocumentRequest) so form logic can branch on them.
	Editables map[string]any
	Bricks    []BrickInstance
}

// Editable returns the decoded data of one editable by name.
func (r DocumentFormRequest) Editable(name string) (any, bool) {
	value, ok := r.Editables[name]
	return value, ok
}

// Brick returns the placed brick with the given id.
func (r DocumentFormRequest) Brick(id string) (BrickInstance, bool) {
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
	// Flows updates the visitor's flow cookie: flow name → object id
	// (0 ends the flow).
	Flows map[string]int64
}

// FlowObject is the object of a running form flow: the working data
// (unpublished drafts included), not localized. Only the visitor who
// started the flow holds its signed cookie entry.
type FlowObject struct {
	ID   int64
	Path string
	Data map[string]any
}

type DocumentFormController func(context.Context, DocumentFormRequest) (FormResult, error)

type Registration struct {
	// SiteKey scopes the registration to one site ("" = all sites).
	SiteKey string
	// Key names the controller for document-level selection in the
	// page settings ("" = the template name is the key).
	Key        string
	Template   string
	Controller DocumentController
	Form       DocumentFormController
	// View fixes the page template rendered for this registration.
	// Without it a document that selects the Key shows Template when
	// the theme has that file, otherwise the document's own template.
	View string
	// Layout fixes the layout rendered around the page
	// ("" = site/layout.html).
	Layout string
	// Params are fixed parameters handed to the controller as
	// DocumentRequest.Params / DocumentFormRequest.Params.
	Params map[string]any
}

// registryKey identifies one registration scope: a site key (""
// for the global registration) plus a controller key (the
// registration's Key, or its template when no key is set).
type registryKey struct {
	site string
	key  string
}

// registryEntry is the merged registration for one scope + key:
// page/form slots, fixed view/layout and fixed parameters.
type registryEntry struct {
	template string
	page     DocumentController
	form     DocumentFormController
	view     string
	layout   string
	params   map[string]any
}

// Registry is an immutable mapping from controller keys (by default
// the page template) to controllers, optionally scoped per site.
// Site-scoped registrations win over the global ones.
type Registry struct {
	entries map[registryKey]registryEntry
}

func NewRegistry(registrations []Registration) (*Registry, error) {
	entries := make(map[registryKey]registryEntry, len(registrations))
	for _, entry := range registrations {
		siteKey := strings.TrimSpace(entry.SiteKey)
		if !validRegistrationSiteKey(siteKey) {
			return nil, fmt.Errorf("invalid page controller site key %q", entry.SiteKey)
		}
		controllerKey := strings.TrimSpace(entry.Key)
		if controllerKey != "" && !validRegistrationSiteKey(controllerKey) {
			return nil, fmt.Errorf("invalid page controller key %q", entry.Key)
		}
		if !strings.HasPrefix(entry.Template, "site/documents/") ||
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
		if controllerKey == "" {
			controllerKey = entry.Template
		}
		key := registryKey{site: siteKey, key: controllerKey}
		merged := entries[key]
		if merged.template == "" {
			merged.template = entry.Template
		} else if merged.template != entry.Template {
			return nil, fmt.Errorf("conflicting templates for controller key %q (site %q): %q vs %q", controllerKey, siteKey, merged.template, entry.Template)
		}
		// Page and form controllers merge per (site, key): a
		// form-only registration next to a page-only one is valid,
		// two registrations for the same slot are not.
		if entry.Controller != nil {
			if merged.page != nil {
				return nil, fmt.Errorf("duplicate page controller registration for site %q key %q", siteKey, controllerKey)
			}
			merged.page = entry.Controller
		}
		if entry.Form != nil {
			if merged.form != nil {
				return nil, fmt.Errorf("duplicate form controller registration for site %q key %q", siteKey, controllerKey)
			}
			merged.form = entry.Form
		}
		if entry.View != "" {
			if merged.view != "" && merged.view != entry.View {
				return nil, fmt.Errorf("conflicting page controller views for site %q key %q", siteKey, controllerKey)
			}
			merged.view = entry.View
		}
		if entry.Layout != "" {
			if merged.layout != "" && merged.layout != entry.Layout {
				return nil, fmt.Errorf("conflicting page controller layouts for site %q key %q", siteKey, controllerKey)
			}
			merged.layout = entry.Layout
		}
		if len(entry.Params) > 0 {
			if merged.params == nil {
				merged.params = make(map[string]any, len(entry.Params))
			}
			for name, value := range entry.Params {
				merged.params[name] = value
			}
		}
		entries[key] = merged
	}
	return &Registry{entries: entries}, nil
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
	if r == nil {
		return false
	}
	for _, entry := range r.entries {
		if entry.page != nil {
			return true
		}
	}
	return false
}

func (r *Registry) HasForm(template string) bool {
	return r.HasFormFor("", template)
}

// HasFormFor reports whether a form controller exists for the
// template on the site (site-scoped registration first, then the
// global one).
func (r *Registry) HasFormFor(siteKey, template string) bool {
	return r.HasFormResolved(siteKey, template, "")
}

// HasFormResolved is HasFormFor for a document-level controller key
// (strict: only registrations under that key count).
func (r *Registry) HasFormResolved(siteKey, template, controllerKey string) bool {
	entry, _ := r.resolveEntry(siteKey, template, controllerKey)
	return entry.form != nil
}

func (r *Registry) HasForms() bool {
	if r == nil {
		return false
	}
	for _, entry := range r.entries {
		if entry.form != nil {
			return true
		}
	}
	return false
}

func (r *Registry) ExecuteForm(ctx context.Context, template string, request DocumentFormRequest) (FormResult, error) {
	return r.ExecuteFormFor(ctx, "", template, request)
}

// ExecuteFormFor runs the form controller for the site's template
// registration (falling back to the global one).
func (r *Registry) ExecuteFormFor(ctx context.Context, siteKey, template string, request DocumentFormRequest) (FormResult, error) {
	return r.ExecuteFormResolved(ctx, siteKey, template, "", request)
}

// ExecuteFormResolved runs the form controller of the resolved
// registration: with a controller key set, only registrations under
// that key apply.
func (r *Registry) ExecuteFormResolved(ctx context.Context, siteKey, template, controllerKey string, request DocumentFormRequest) (FormResult, error) {
	entry, _ := r.resolveEntry(siteKey, template, controllerKey)
	if entry.form == nil {
		return FormResult{}, fmt.Errorf("no form controller for %s", template)
	}
	request.ControllerKey = effectiveControllerKey(controllerKey, template)
	request.Params = mergeRequestParams(entry.params, request.Params)
	result, err := entry.form(ctx, request)
	if err != nil {
		return FormResult{}, fmt.Errorf("form controller %s: %w", template, err)
	}
	return result, nil
}

func (r *Registry) Execute(ctx context.Context, template string, request DocumentRequest) (map[string]any, error) {
	return r.ExecuteFor(ctx, "", template, request)
}

// ExecuteFor runs the page controller for the site's template
// registration (falling back to the global one). Without any
// registration it returns nil data without an error, like Execute.
func (r *Registry) ExecuteFor(ctx context.Context, siteKey, template string, request DocumentRequest) (map[string]any, error) {
	return r.ExecuteResolved(ctx, siteKey, template, "", request)
}

// ExecuteResolved runs the page controller of the resolved
// registration: with a controller key set, only registrations under
// that key apply.
func (r *Registry) ExecuteResolved(ctx context.Context, siteKey, template, controllerKey string, request DocumentRequest) (map[string]any, error) {
	entry, _ := r.resolveEntry(siteKey, template, controllerKey)
	if entry.page == nil {
		return nil, nil
	}
	request.ControllerKey = effectiveControllerKey(controllerKey, template)
	request.Params = mergeRequestParams(entry.params, request.Params)
	result, err := entry.page(ctx, request)
	if err != nil {
		return nil, fmt.Errorf("page controller %s: %w", template, err)
	}
	return result, nil
}

// HasPageController reports whether the resolved registration runs a
// page controller (the host then loads the extra request data, such as
// the document properties, only when it is used).
func (r *Registry) HasPageController(siteKey, template, controllerKey string) bool {
	entry, _ := r.resolveEntry(siteKey, template, controllerKey)
	return entry.page != nil
}

// resolveEntry merges the site-scoped and global entries for the
// effective controller key (the document's selected key, strict, or
// the template name). Site values win per slot; params merge global
// under site.
func (r *Registry) resolveEntry(siteKey, template, controllerKey string) (registryEntry, bool) {
	if r == nil {
		return registryEntry{}, false
	}
	siteKey = strings.TrimSpace(siteKey)
	key := strings.TrimSpace(controllerKey)
	strict := key != ""
	if !strict {
		key = template
	}
	var siteEntry, globalEntry registryEntry
	var siteOK, globalOK bool
	if siteKey != "" {
		siteEntry, siteOK = r.entries[registryKey{site: siteKey, key: key}]
	}
	globalEntry, globalOK = r.entries[registryKey{key: key}]
	if strict && !siteOK && !globalOK {
		return registryEntry{}, false
	}
	merged := registryEntry{template: template}
	if siteOK {
		merged.template = siteEntry.template
	} else if globalOK {
		merged.template = globalEntry.template
	}
	merged.page = firstPage(siteEntry.page, globalEntry.page)
	merged.form = firstForm(siteEntry.form, globalEntry.form)
	merged.view = firstString(siteEntry.view, globalEntry.view)
	merged.layout = firstString(siteEntry.layout, globalEntry.layout)
	merged.params = mergeParams(globalEntry.params, siteEntry.params)
	return merged, siteOK || globalOK
}

func firstPage(a, b DocumentController) DocumentController {
	if a != nil {
		return a
	}
	return b
}

func firstForm(a, b DocumentFormController) DocumentFormController {
	if a != nil {
		return a
	}
	return b
}

func firstString(a, b string) string {
	if a != "" {
		return a
	}
	return b
}

func mergeParams(global, site map[string]any) map[string]any {
	if len(global) == 0 && len(site) == 0 {
		return nil
	}
	merged := make(map[string]any, len(global)+len(site))
	for name, value := range global {
		merged[name] = value
	}
	for name, value := range site {
		merged[name] = value
	}
	return merged
}

// effectiveControllerKey is the key a render runs under: the
// document's selected key, or its template.
func effectiveControllerKey(controllerKey, template string) string {
	if key := strings.TrimSpace(controllerKey); key != "" {
		return key
	}
	return template
}

// Resolution is the effective registration settings for one site and
// template: fixed view/layout and parameters with site-scoped values
// winning over the global ones.
type Resolution struct {
	View   string
	Layout string
	// Template is the own template of a controller that the document
	// selects by key ("" without a selected key). The host renders it
	// when the theme has the file, otherwise the document's template.
	Template string
	Params   map[string]any
}

// Resolve returns the fixed view, layout and parameters for the
// site's template registration (falling back to the global one). A
// zero Resolution means the document's own template and layout
// apply.
func (r *Registry) Resolve(siteKey, template string) Resolution {
	return r.ResolveFor(siteKey, template, "")
}

// ResolveFor is Resolve for a document-level controller key: with a
// key set, only registrations under that key apply (strict — no
// fallback to the template registration). An unknown key resolves
// to the zero value.
func (r *Registry) ResolveFor(siteKey, template, controllerKey string) Resolution {
	entry, found := r.resolveEntry(siteKey, template, controllerKey)
	resolution := Resolution{View: entry.view, Layout: entry.layout, Params: entry.params}
	if found && strings.TrimSpace(controllerKey) != "" {
		resolution.Template = entry.template
	}
	return resolution
}

// HasControllerKey reports whether a controller key is registered
// for the site (independent of the document's template — like
// assigning a controller action to a document; used to validate
// document settings).
func (r *Registry) HasControllerKey(siteKey, key string) bool {
	if strings.TrimSpace(key) == "" {
		return false
	}
	_, found := r.resolveEntry(siteKey, "", key)
	return found
}

// ControllerInfo describes one selectable controller registration
// for the studio's document settings.
type ControllerInfo struct {
	Key      string `json:"key"`
	Template string `json:"template"`
	SiteKey  string `json:"site_key,omitempty"`
	HasPage  bool   `json:"has_page"`
	HasForm  bool   `json:"has_form"`
	// Default marks the registration keyed by its template name
	// (the standard template-based resolution).
	Default bool `json:"default"`
}

// ControllersFor lists the controller registrations applicable to a
// site (and template, when set): site-scoped entries replace global
// ones with the same key. The result is sorted by key.
func (r *Registry) ControllersFor(siteKey, template string) []ControllerInfo {
	result := []ControllerInfo{}
	if r == nil {
		return result
	}
	siteKey = strings.TrimSpace(siteKey)
	byKey := make(map[string]ControllerInfo)
	scopes := []string{""}
	if siteKey != "" {
		scopes = append(scopes, siteKey)
	}
	for _, scope := range scopes {
		for key, entry := range r.entries {
			if key.site != scope {
				continue
			}
			if template != "" && entry.template != template {
				continue
			}
			byKey[key.key] = ControllerInfo{
				Key:      key.key,
				Template: entry.template,
				SiteKey:  scope,
				HasPage:  entry.page != nil,
				HasForm:  entry.form != nil,
				Default:  key.key == entry.template,
			}
		}
	}
	for _, info := range byKey {
		result = append(result, info)
	}
	sort.Slice(result, func(i, j int) bool { return result[i].Key < result[j].Key })
	return result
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
