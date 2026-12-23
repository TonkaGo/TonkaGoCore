package site

import (
	"context"
	"net/http"
	"strconv"
	"strings"

	"github.com/TonkaGo/TonkaGoCore/site/pager"
)

// DocumentInfo describes the rendered document for controllers: the
// SEO and navigation fields plus the document properties (inherited
// ones included, raw stored values by key).
type DocumentInfo struct {
	ID          int64
	Key         string
	Path        string
	Type        string
	Template    string
	Language    string
	Title       string
	Description string
	NavName     string
	Properties  map[string]string
}

// Property returns one document property ("" when unset).
func (d DocumentInfo) Property(key string) string {
	return d.Properties[key]
}

// Vars are the values an action hands to its view (.Controller).
type Vars = map[string]any

// Response lets a page action steer the HTTP answer: status code,
// headers, a redirect, a 404 or another view/layout. The host creates
// one per request (DocumentRequest.Response) and applies it after the
// action ran; a response with custom state is never cached.
type Response struct {
	status         int
	header         http.Header
	redirect       string
	redirectStatus int
	notFound       bool
	view           string
	layout         string
	forms          []FormUse
}

// NewResponse creates an empty response (host side).
func NewResponse() *Response {
	return &Response{header: http.Header{}}
}

// SetStatus sets the HTTP status of the rendered page.
func (r *Response) SetStatus(code int) {
	if r != nil && code >= 200 && code <= 599 {
		r.status = code
	}
}

// Header is the header set added to the page response.
func (r *Response) Header() http.Header {
	if r == nil {
		return http.Header{}
	}
	if r.header == nil {
		r.header = http.Header{}
	}
	return r.header
}

// Redirect answers with a redirect instead of the page. Targets are
// local paths ("/de/kontakt") or absolute http(s) URLs.
func (r *Response) Redirect(target string, status int) {
	if r == nil {
		return
	}
	if status < 300 || status > 399 {
		status = http.StatusFound
	}
	r.redirect, r.redirectStatus = target, status
}

// NotFound answers with the site's 404 page instead of this page.
func (r *Response) NotFound() {
	if r != nil {
		r.notFound = true
	}
}

// SetView renders another page template (site/documents/… .html).
func (r *Response) SetView(view string) {
	if r != nil {
		r.view = strings.TrimSpace(view)
	}
}

// SetLayout renders the page inside another layout.
func (r *Response) SetLayout(layout string) {
	if r != nil {
		r.layout = strings.TrimSpace(layout)
	}
}

// Host-side readers.

// StatusCode is the page status (200 unless set).
func (r *Response) StatusCode() int {
	if r == nil || r.status == 0 {
		return http.StatusOK
	}
	return r.status
}

// RedirectTarget reports a requested redirect.
func (r *Response) RedirectTarget() (string, int, bool) {
	if r == nil || r.redirect == "" {
		return "", 0, false
	}
	return r.redirect, r.redirectStatus, true
}

// IsNotFound reports a requested 404.
func (r *Response) IsNotFound() bool { return r != nil && r.notFound }

// Handled reports a response that replaces the page (redirect or 404).
func (r *Response) Handled() bool {
	_, _, redirect := r.RedirectTarget()
	return redirect || r.IsNotFound()
}

// View and Layout are the requested overrides ("" = unchanged).
func (r *Response) View() string {
	if r == nil {
		return ""
	}
	return r.view
}

func (r *Response) Layout() string {
	if r == nil {
		return ""
	}
	return r.layout
}

// Custom reports state that makes the rendering visitor-specific
// (status, headers, overrides): such pages are not cached.
func (r *Response) Custom() bool {
	return r != nil && (r.status != 0 || len(r.header) > 0 || r.view != "" || r.layout != "" || r.Handled())
}

// ValidRedirect accepts local paths and absolute http(s) URLs.
func ValidRedirect(target string) bool {
	switch {
	case strings.HasPrefix(target, "//"), strings.ContainsAny(target, "\r\n\\"):
		return false
	case strings.HasPrefix(target, "/"):
		return true
	case strings.HasPrefix(target, "https://"), strings.HasPrefix(target, "http://"):
		return len(target) > len("https://")
	}
	return false
}

// ValidView reports whether a view or layout path is a clean relative
// .html template path (no traversal).
func ValidView(p string) bool {
	return p != "" && validViewPath(p)
}

// Context is the request context of a page action: the document, the
// site and language, editables, query parameters and objects, plus the
// response controls. One value per request, never shared.
//
//	func (News) Detail(c *site.Context) error {
//	    item := c.Objects.ByPath(c.Language, "/news/"+c.Param("slug"))
//	    if item == nil {
//	        return c.NotFound()
//	    }
//	    return c.Render(site.Vars{"news": item})
//	}
type Context struct {
	context.Context
	DocumentRequest
	vars Vars
}

// NewContext wraps a page request (used by the action adapter).
func NewContext(ctx context.Context, request DocumentRequest) *Context {
	if request.Response == nil {
		request.Response = NewResponse()
	}
	return &Context{Context: ctx, DocumentRequest: request, vars: Vars{}}
}

// Vars returns the values collected for the view.
func (c *Context) Vars() Vars { return c.vars }

// Set hands one value to the view (.Controller.<key>).
func (c *Context) Set(key string, value any) { c.vars[key] = value }

// Render hands values to the view (merged with Set values).
func (c *Context) Render(vars ...Vars) error {
	for _, set := range vars {
		for key, value := range set {
			c.vars[key] = value
		}
	}
	return nil
}

// RenderView renders another view than the action's own.
func (c *Context) RenderView(view string, vars ...Vars) error {
	c.Response.SetView(view)
	return c.Render(vars...)
}

// Redirect answers with a temporary redirect (302).
func (c *Context) Redirect(target string) error {
	c.Response.Redirect(target, http.StatusFound)
	return nil
}

// RedirectPermanent answers with a permanent redirect (301).
func (c *Context) RedirectPermanent(target string) error {
	c.Response.Redirect(target, http.StatusMovedPermanently)
	return nil
}

// NotFound answers with the site's 404 page.
func (c *Context) NotFound() error {
	c.Response.NotFound()
	return nil
}

// Status sets the HTTP status of the page (e.g. 410).
func (c *Context) Status(code int) { c.Response.SetStatus(code) }

// Header sets a response header.
func (c *Context) Header(key, value string) { c.Response.Header().Set(key, value) }

// Layout renders the page inside another layout template.
func (c *Context) Layout(layout string) { c.Response.SetLayout(layout) }

// Param returns a query parameter, falling back to the fixed
// registration params.
func (c *Context) Param(name string) string {
	if value := c.Query.Get(name); value != "" {
		return value
	}
	if value, ok := c.Params[name]; ok && value != nil {
		if text, ok := value.(string); ok {
			return text
		}
	}
	return ""
}

// Text returns the plain value of a text-like editable (input,
// textarea, wysiwyg, select …): the stored "text"/"value" field or a
// plain string payload.
func (c *Context) Text(name string) string {
	return editableText(c.Editables[name])
}

func editableText(value any) string {
	switch typed := value.(type) {
	case string:
		return typed
	case map[string]any:
		for _, key := range []string{"text", "value"} {
			if text, ok := typed[key].(string); ok {
				return text
			}
		}
	}
	return ""
}

// FormContext is the context of a form action (the POST of a page
// action, after CSRF and spam protection passed). Field errors
// redisplay the form; otherwise the visitor is redirected (to the page
// itself unless RedirectTo was called) with an optional flash text.
//
//	func (Contact) ContactSubmit(c *site.FormContext) error {
//	    if c.Field("email") == "" {
//	        c.Fail("email", "Bitte eine E-Mail-Adresse angeben.")
//	    }
//	    if c.Failed() {
//	        return nil
//	    }
//	    c.Flash("Danke für Ihre Nachricht.")
//	    return nil
//	}
type FormContext struct {
	context.Context
	DocumentFormRequest
	result FormResult
}

// NewFormContext wraps a form request (used by the action adapter).
func NewFormContext(ctx context.Context, request DocumentFormRequest) *FormContext {
	return &FormContext{Context: ctx, DocumentFormRequest: request}
}

// Field returns the trimmed submitted value of one field.
func (c *FormContext) Field(name string) string {
	return strings.TrimSpace(c.Values.Get(name))
}

// Fail records a field error (the form is shown again).
func (c *FormContext) Fail(field, message string) {
	if c.result.Errors == nil {
		c.result.Errors = map[string]string{}
	}
	c.result.Errors[field] = message
}

// Failed reports recorded field errors.
func (c *FormContext) Failed() bool { return len(c.result.Errors) > 0 }

// Flash sets the success message shown after the redirect.
func (c *FormContext) Flash(message string) { c.result.Flash = message }

// RedirectTo sends the visitor to a local path after success.
func (c *FormContext) RedirectTo(path string) { c.result.Redirect = path }

// Text returns the plain value of a text-like page editable.
func (c *FormContext) Text(name string) string {
	return editableText(c.Editables[name])
}

// Result is the collected form outcome.
func (c *FormContext) Result() FormResult { return c.result }

// BrickContext is the context of a brick action: the brick type, its
// stored values (fields and settings) and whether the studio editor
// renders it. Values returned by the action reach the brick template
// as .Action.
type BrickContext struct {
	Tree Trees
	// Language is the language of the surrounding page.
	Language string
	// Translate shares the surrounding document's language and catalog.
	Translate func(key string, args ...any) (string, error)
	context.Context
	Type     string
	Data     map[string]any
	Editmode bool
	// Response collects the form of this brick (see Form).
	Response *Response
}

// Text returns the plain value of a text-like brick field.
func (c *BrickContext) Text(name string) string {
	return editableText(c.Data[name])
}

// BrickAction prepares template values for a brick (like an areabrick
// action): query objects, compute values, read settings.
//
//	tonkago.WithBrickAction("news-teaser", func(c *site.BrickContext) (site.Vars, error) {
//	    return site.Vars{"limit": c.Text("limit")}, nil
//	})
type BrickAction func(c *BrickContext) (Vars, error)

// Pager builds the page links of a listing for this request: the page
// number comes from ?page= (option pager.Param changes the name) and
// the links keep the other query parameters. Hand it to the view with
// c.Set("pager", pager) and print {{ .Controller.pager.Render }}.
func (c *Context) Pager(total int64, perPage int, options ...pager.Option) *pager.Pager {
	return pager.ForRequest(total, perPage, c.Path, c.Query, options...)
}

// ParamInt returns a parameter as integer (0 when missing or invalid):
// c.ParamInt("id") for a route like /shop/{category}/{id}.
func (c *Context) ParamInt(name string) int64 {
	n, err := strconv.ParseInt(strings.TrimSpace(c.Param(name)), 10, 64)
	if err != nil {
		return 0
	}
	return n
}
