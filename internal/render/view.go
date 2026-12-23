// DocumentView is the template-facing API of a document render
// (ARCHITECTURE.md §6.2): page templates place editables and areas
// freely, editor-style — {{ .Doc.Editable.Input "headline" }}, {{ .Doc.Editable.Area
// "content" }} — with options (placeholder, class, thumbnail, store).
// In editmode (studio preview) every placement renders a marker the
// studio can attach inputs and drop targets to; the public render is
// one pass of plain HTML.
package render

import (
	"context"
	"fmt"
	"net/url"
	"reflect"
	"regexp"
	"strconv"
	"strings"

	"github.com/TonkaGo/TonkaGoCore/internal/core"
	"github.com/TonkaGo/TonkaGoCore/internal/editables"
	"github.com/TonkaGo/TonkaGoCore/site"
	"github.com/TonkaGo/TonkaGoCore/site/pager"
)

// AssetURL builds the URL for one asset, optionally through a named
// thumbnail config ("" = full size for the context).
type AssetURL func(assetID, thumbnail string) string

// DocumentView carries the document's editables plus the extension
// registries into the template.
type DocumentView struct {
	Tree                 site.Trees
	editables            map[string]core.DocumentEditable
	bricks               *editables.Registry
	types                *editables.Registry
	assetFor             AssetURL
	editmode             bool
	objects              ObjectLister
	ctx                  context.Context
	assetFolderImages    func(context.Context, int64) ([]int64, error)
	assetFolderAssets    func(context.Context, int64, bool, string) ([]core.Asset, error)
	propertyResolver     propertyResolver
	responsiveSources    func(context.Context, string, string) (AssetSources, error)
	imageRegion          ImageRegionSupport
	layoutAssets         LayoutAssetLookup
	videoThumbSources    func(context.Context, int64, string) ([]VideoSource, string, error)
	assetLookup          func(context.Context, int64) (*core.Asset, error)
	assetByPathLookup    func(context.Context, string) (*core.Asset, error)
	documentLookup       func(context.Context, int64) (*core.Document, error)
	documentByPath       func(context.Context, string) (*core.Document, error)
	documentTranslations func(context.Context) ([]core.Document, error)
	documentChildren     func(context.Context, int64) ([]core.Document, error)
	urlResolver          URLResolver
	siteURLBuilder       SiteURLBuilder
	websiteResolver      WebsiteResolver
	snippetResolver      SnippetResolver
	assetCache           map[int64]*core.Asset
	languageSupport      *LanguageSupport
	sourcedSelects       SourcedSelectResolver
	recordTranslation    func(context.Context, string, string, string) error
	recordedTranslations map[string]bool
	usedBricks           []string
	seenBricks           map[string]bool
	brickAssets          map[string]*core.BrickType
	seo                  *SeoInfo
	requestPath          string
	requestQuery         url.Values
	brickForm            *BrickFormState
	themeCSS, themeJS    []string
	routeBuilder         func(name string, values map[string]string) (string, error)
	routeName            string
	quantityLookup       QuantityLookup
	routeValues          map[string]string
	headContributors     []core.HeadContributor
}

// AssetContentURL is the thumbnail name that asks the asset URL function
// for the original file (the route differs for the public site and the
// protected preview).
const AssetContentURL = "content"

// NewDocumentView builds the view; editmode markers are only rendered
// when editmode is true.
func NewDocumentView(ctx context.Context, editables []core.DocumentEditable, bricksReg, typesReg *editables.Registry, assetFor AssetURL, editmode bool, objects ObjectLister) *DocumentView {
	byName := make(map[string]core.DocumentEditable, len(editables))
	for _, editable := range editables {
		byName[editable.Name] = editable
	}
	view := &DocumentView{
		editables: byName,
		bricks:    bricksReg,
		types:     typesReg,
		assetFor:  assetFor,
		editmode:  editmode,
		objects:   objects,
		ctx:       ctx,
	}
	// Collect the brick asset declarations of the used brick types up
	// front: theme layouts emit the lists in the <head>, before the
	// areas render.
	if bricksReg != nil {
		for name, editable := range byName {
			if !strings.HasPrefix(name, "areas:") {
				continue
			}
			if data := decodeEditableJSON(editable.Data); data != nil {
				if bricks, ok := data["bricks"].([]any); ok {
					for _, item := range bricks {
						brick, _ := item.(map[string]any)
						key, _ := brick["type"].(string)
						if definition, ok := bricksReg.Type(key); ok {
							view.trackBrick(definition)
						}
					}
				}
			}
		}
	}
	return view
}

// Options is the options dict passed by templates (dict "...").
type Options map[string]any

func (v *DocumentView) option(options []Options, key string) any {
	for _, set := range options {
		if value, ok := set[key]; ok {
			return value
		}
	}
	return nil
}

func (v *DocumentView) optionString(options []Options, key string) string {
	value, _ := v.option(options, key).(string)
	return value
}

// Editmode reports whether the render is a studio preview.
func (v *DocumentView) Editmode() bool { return v.editmode }

var (
	styleBlockPattern = regexp.MustCompile(`(?is)<style\b.*?</style>`)
	markupTagPattern  = regexp.MustCompile(`<[^>]*>`)
	mediaTagPattern   = regexp.MustCompile(`(?i)<(img|picture|video|audio|iframe|svg|embed|object|canvas|hr)\b`)
)

func stringOf(value any) string {
	switch typed := value.(type) {
	case string:
		return typed
	case float64:
		return strconv.FormatFloat(typed, 'f', -1, 64)
	default:
		return ""
	}
}

// --- object placements (editor-style listings in templates) ---

// SetRequest hands the request path and query to the view: object
// listings read ?page= from it and build their pager links on it.
func (v *DocumentView) SetRequest(path string, query url.Values) {
	v.requestPath = path
	v.requestQuery = query
}

// Query returns one query parameter of the current request
// ({{ .Doc.Query "q" }}); empty without a request.
func (v *DocumentView) Query(name string) string {
	if v.requestQuery == nil {
		return ""
	}
	return v.requestQuery.Get(name)
}

// SetRouteBuilder wires the named routes for {{ .Doc.Route }}.
func (v *DocumentView) SetRouteBuilder(builder func(name string, values map[string]string) (string, error)) {
	v.routeBuilder = builder
}

// Route builds the path of a named route (Admin → Weiterleitungen →
// Routen):
//
//	{{ .Doc.Route "news_detail" (dict "id" 5) }}
//	{{ .Doc.Route "news_detail" .Item }}        object: {id}, {key}, {path}
//	{{ .Doc.Route "news_detail" 5 }}            a plain value fills {id}
//
// A dict value that is an object contributes its ID. A missing value is
// an error so a wrong link is noticed during development.
func (v *DocumentView) Route(name string, args ...any) (string, error) {
	if v.routeBuilder == nil {
		return "", fmt.Errorf("route %q: routes are not available here", name)
	}
	values := map[string]string{}
	for _, arg := range args {
		switch typed := arg.(type) {
		case nil:
		case map[string]any:
			for key, value := range typed {
				values[key] = routeValue(value)
			}
		case Options:
			for key, value := range typed {
				values[key] = routeValue(value)
			}
		default:
			if fields := routeObjectFields(arg); len(fields) > 0 {
				for key, value := range fields {
					values[key] = value
				}
			} else {
				values["id"] = routeValue(arg)
			}
		}
	}
	return v.routeBuilder(name, values)
}

// routeObjectFields reads ID, Key and Path of an object, asset or
// document value (struct or pointer to one).
func routeObjectFields(value any) map[string]string {
	item := reflect.ValueOf(value)
	for item.IsValid() && (item.Kind() == reflect.Pointer || item.Kind() == reflect.Interface) {
		if item.IsNil() {
			return nil
		}
		item = item.Elem()
	}
	if !item.IsValid() || item.Kind() != reflect.Struct {
		return nil
	}
	fields := map[string]string{}
	for field, key := range map[string]string{"ID": "id", "Key": "key", "Path": "path"} {
		if f := item.FieldByName(field); f.IsValid() && f.CanInterface() && !f.IsZero() {
			fields[key] = fmt.Sprint(f.Interface())
		}
	}
	return fields
}

// routeValue turns one argument into its path text: an object is its ID.
func routeValue(value any) string {
	if fields := routeObjectFields(value); len(fields) > 0 {
		if id, ok := fields["id"]; ok {
			return id
		}
	}
	return strings.TrimSpace(fmt.Sprint(value))
}

// SetRoute records which named route matched the request.
func (v *DocumentView) SetRoute(name string, values map[string]string) {
	v.routeName, v.routeValues = name, values
}

// RouteName is the name of the route that matched the request ("" on a
// normal document URL): {{ if eq .Doc.RouteName "shop_product" }}.
func (v *DocumentView) RouteName() string { return v.routeName }

// RouteParams are the placeholder values of the matched route.
func (v *DocumentView) RouteParams() map[string]string {
	if v.routeValues == nil {
		return map[string]string{}
	}
	return v.routeValues
}

// RouteParam is one placeholder value of the matched route
// ({{ .Doc.RouteParam "id" }}); empty when unset.
func (v *DocumentView) RouteParam(name string) string { return v.routeValues[name] }

// RouteURL is like Route, but absolute (scheme + domain of the site).
func (v *DocumentView) RouteURL(name string, args ...any) (string, error) {
	path, err := v.Route(name, args...)
	if err != nil || v.siteURLBuilder == nil {
		return path, err
	}
	return v.siteURLBuilder(path, true), nil
}

// Page is one page of a slice with its pager.
type Page struct {
	// Items is the slice section of the current page (range over it).
	Items any
	Pager *pager.Pager
}

// Paginate cuts any slice into pages for the current request
// ({{ $p := .Doc.Paginate $items 12 }}): range over $p.Items and print
// {{ $p.Pager.Render }}. Options: page_param, pager_window.
func (v *DocumentView) Paginate(items any, perPage int, options ...Options) (*Page, error) {
	slice := reflect.ValueOf(items)
	for slice.IsValid() && (slice.Kind() == reflect.Pointer || slice.Kind() == reflect.Interface) && !slice.IsNil() {
		slice = slice.Elem()
	}
	if !slice.IsValid() || (slice.Kind() != reflect.Slice && slice.Kind() != reflect.Array) {
		return nil, fmt.Errorf("Paginate needs a list, got %T", items)
	}
	p := v.Pager(int64(slice.Len()), perPage, options...)
	end := p.Offset() + p.PerPage
	if end > slice.Len() {
		end = slice.Len()
	}
	return &Page{Items: slice.Slice(p.Offset(), end).Interface(), Pager: p}, nil
}

// Pager builds the page links for a total and page size of the current
// request ({{ $pager := .Doc.Pager 240 24 }}); the page comes from ?page=.
func (v *DocumentView) Pager(total int64, perPage int, options ...Options) *pager.Pager {
	param, window := "page", 2
	for _, set := range options {
		if name := stringOf(set["page_param"]); name != "" {
			param = name
		}
		if n := v.numberOf("pager_window", []Options{{"pager_window": set["pager_window"]}}); n > 0 {
			window = int(n)
		}
	}
	query := v.requestQuery
	if query == nil {
		query = url.Values{}
	}
	return pager.New(total, perPage, pager.PageFrom(query, param), v.requestPath, query, pager.Param(param), pager.Window(window))
}

type brickTreeKey struct{}

type brickLanguageKey struct{}

// BrickLanguage returns the language of the page around a brick action.
func BrickLanguage(ctx context.Context) string {
	language, _ := ctx.Value(brickLanguageKey{}).(string)
	return language
}

type brickResponseKey struct{}

// BrickResponse returns the response a brick action adds its form to.
func BrickResponse(ctx context.Context) *site.Response {
	response, _ := ctx.Value(brickResponseKey{}).(*site.Response)
	return response
}

// BrickTrees returns the page's scoped lookups for the brick action adapter.
func BrickTrees(ctx context.Context) site.Trees {
	t, _ := ctx.Value(brickTreeKey{}).(site.Trees)
	return t
}
