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
	"strconv"
	"strings"

	"github.com/TonkaGo/TonkaGoCore/internal/core"
)

// SetDocumentLookup supplies the authorized document lookup for the
// .Doc.Document template namespace.
func (v *DocumentView) SetDocumentLookup(lookup func(context.Context, int64) (*core.Document, error)) {
	v.documentLookup = lookup
}

// URLResolver builds the URL of a document id (absolute includes
// scheme + main domain of the document's site).
type URLResolver func(ctx context.Context, documentID int64, absolute bool) (string, error)

// SiteURLBuilder turns a site-relative path into a URL of the site
// (absolute includes scheme + main domain).
type SiteURLBuilder func(path string, absolute bool) string

// WebsiteResolver reads one website setting server-side: the stored
// value and its type ("text", or "document"/"asset"/"object" when the
// value is the id of the linked element).
type WebsiteResolver func(ctx context.Context, name string) (value string, kind string, err error)

// SetWebsiteResolver wires the website-settings read for the
// .Doc.Website/.Doc.WebsiteURL template methods (server-side only —
// values never reach JS or anonymous API responses).
func (v *DocumentView) SetWebsiteResolver(resolver WebsiteResolver) {
	v.websiteResolver = resolver
}

// websiteValue resolves a setting: text as is; document → path (or
// absolute URL), asset → its /asset/<id> link (or absolute URL);
// object → "" (objects have no URL, use WebsiteID).
func (v *DocumentView) websiteValue(name string, absolute bool) string {
	if v.websiteResolver == nil {
		return ""
	}
	value, kind, err := v.websiteResolver(v.ctx, name)
	if err != nil || value == "" {
		return ""
	}
	if kind == "" || kind == "text" {
		return value
	}
	id, parseErr := strconv.ParseInt(strings.TrimSpace(value), 10, 64)
	if parseErr != nil || id <= 0 {
		return ""
	}
	switch kind {
	case "document":
		if v.urlResolver == nil {
			return ""
		}
		url, err := v.urlResolver(v.ctx, id, absolute)
		if err != nil {
			return ""
		}
		return url
	case "asset":
		path := "/asset/" + strconv.FormatInt(id, 10)
		if v.assetFor != nil {
			path = v.assetFor(strconv.FormatInt(id, 10), AssetContentURL)
		}
		if absolute && v.siteURLBuilder != nil {
			return v.siteURLBuilder(path, true)
		}
		return path
	}
	return ""
}

// Website reads a website setting: the text for text settings, the
// referenced document's path or the asset link for linked settings
// ("" when unset).
func (v *DocumentView) Website(name string) string {
	return v.websiteValue(name, false)
}

// WebsiteURL reads a website setting as an absolute URL (for linked
// settings: the document's URL on its site or the asset link).
func (v *DocumentView) WebsiteURL(name string) string {
	return v.websiteValue(name, true)
}

// WebsiteID returns the element id of a document, asset or object
// setting (0 when unset or a text setting), e.g. to load the asset or
// object in a template.
func (v *DocumentView) WebsiteID(name string) int64 {
	if v.websiteResolver == nil {
		return 0
	}
	value, kind, err := v.websiteResolver(v.ctx, name)
	if err != nil || kind == "" || kind == "text" {
		return 0
	}
	id, parseErr := strconv.ParseInt(strings.TrimSpace(value), 10, 64)
	if parseErr != nil || id <= 0 {
		return 0
	}
	return id
}

// SetURLResolver wires the URL building for the .Doc.Path/.Doc.URL
// template methods (the core URL service resolves id → path → URL
// with one source for scheme and domain rules).
func (v *DocumentView) SetURLResolver(resolver URLResolver) {
	v.urlResolver = resolver
}

// SetSiteURLBuilder wires absolute URL building for site-relative
// paths ({{ .Doc.SiteURL "/pfad" }}).
func (v *DocumentView) SetSiteURLBuilder(builder SiteURLBuilder) {
	v.siteURLBuilder = builder
}

// Path is the path() template function: the current URL path of a
// document id — moves and renames stay correct, the id is the
// stable reference ("" for unknown ids, never a broken link).
func (v *DocumentView) Path(documentID int64) string {
	if documentID <= 0 || v.urlResolver == nil {
		return ""
	}
	path, err := v.urlResolver(v.ctx, documentID, false)
	if err != nil {
		return ""
	}
	return path
}

// URL is the url() template function: like Path, but absolute
// (scheme + main domain of the document's site).
func (v *DocumentView) URL(documentID int64) string {
	if documentID <= 0 || v.urlResolver == nil {
		return ""
	}
	url, err := v.urlResolver(v.ctx, documentID, true)
	if err != nil {
		return ""
	}
	return url
}

// SiteURL turns a site-relative path into a URL of the current site
// (absolute includes scheme + main domain).
func (v *DocumentView) SiteURL(path string) string {
	if v.siteURLBuilder == nil {
		return path
	}
	return v.siteURLBuilder(path, true)
}

// SetDocumentByPath supplies the path lookup for .Doc.Document.ByPath.
func (v *DocumentView) SetDocumentByPath(lookup func(context.Context, string) (*core.Document, error)) {
	v.documentByPath = lookup
}

// SetDocumentChildren supplies the direct-children lookup for
// .Doc.Document.Children/Descendants.
func (v *DocumentView) SetDocumentChildren(lookup func(context.Context, int64) ([]core.Document, error)) {
	v.documentChildren = lookup
}

// SnippetResolver renders a referenced document/object (snippet and
// renderlet editables) to HTML. It reports found=false for missing
// or invisible targets so the editable degrades instead of failing
// the page; genuine lookup failures are returned as errors.
type SnippetResolver func(ctx context.Context, kind string, id int64) (html string, found bool, err error)

// SetSnippetResolver supplies the snippet/renderlet renderer used by
// the core/snippet and core/renderlet editables.
func (v *DocumentView) SetSnippetResolver(resolver SnippetResolver) {
	v.snippetResolver = resolver
}
