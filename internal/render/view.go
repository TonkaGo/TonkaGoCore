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
	"net/url"
	"regexp"
	"strconv"
	"strings"

	"github.com/tonkago/tonkago/internal/core"
	"github.com/tonkago/tonkago/internal/editables"
)

// AssetURL builds the URL for one asset, optionally through a named
// thumbnail config ("" = full size for the context).
type AssetURL func(assetID, thumbnail string) string

// DocumentView carries the document's editables plus the extension
// registries into the template.
type DocumentView struct {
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
