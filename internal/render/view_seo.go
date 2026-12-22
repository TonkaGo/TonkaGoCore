package render

// Head markup for public pages: {{ .Doc.SeoHead }} prints the search
// and sharing tags of the document (description, canonical, robots,
// Open Graph, Twitter card) plus whatever bundles contribute (analytics
// snippets, site verification). Without it a layout only has its own
// <title>.

import (
	"html/template"
	"strings"

	"github.com/TonkaGo/TonkaGoCore/internal/core"
)

// SeoInfo is the search/sharing data of the page being rendered.
type SeoInfo struct {
	Title       string
	Description string
	// Canonical is the explicit canonical of the document; the page URL
	// is used when empty.
	Canonical string
	// Robots is the robots directive (e.g. "noindex,follow"); empty
	// leaves the default.
	Robots string
	// URL is the absolute URL of the page.
	URL string
	// ImageURL is the absolute URL of the Open Graph image.
	ImageURL string
	SiteName string
	Language string
	Page     core.HeadPage
}

// SetSeo wires the SEO data for {{ .Doc.SeoHead }}.
func (v *DocumentView) SetSeo(info SeoInfo) {
	v.seo = &info
}

// SetHeadContributors wires the bundle head contributions that
// {{ .Doc.SeoHead }} appends (never in edit mode).
func (v *DocumentView) SetHeadContributors(contributors []core.HeadContributor) {
	v.headContributors = contributors
}

// SeoHead renders the head tags of the page. Empty values print
// nothing; in edit mode only the static tags are printed, never the
// bundle snippets (no analytics hits from the editor preview).
func (v *DocumentView) SeoHead() template.HTML {
	if v.seo == nil {
		return ""
	}
	info := v.seo
	var out strings.Builder
	meta := func(attr, name, content string) {
		if strings.TrimSpace(content) == "" {
			return
		}
		out.WriteString("<meta " + attr + "=\"" + template.HTMLEscapeString(name) + "\" content=\"" + template.HTMLEscapeString(content) + "\">\n  ")
	}
	meta("name", "description", info.Description)
	canonical := info.Canonical
	if strings.TrimSpace(canonical) == "" {
		canonical = info.URL
	}
	if canonical != "" {
		out.WriteString("<link rel=\"canonical\" href=\"" + template.HTMLEscapeString(canonical) + "\">\n  ")
	}
	meta("name", "robots", info.Robots)
	meta("property", "og:type", "website")
	meta("property", "og:title", info.Title)
	meta("property", "og:description", info.Description)
	meta("property", "og:url", canonical)
	meta("property", "og:site_name", info.SiteName)
	meta("property", "og:locale", info.Language)
	if info.ImageURL != "" {
		meta("property", "og:image", info.ImageURL)
		meta("name", "twitter:card", "summary_large_image")
		meta("name", "twitter:image", info.ImageURL)
	} else {
		meta("name", "twitter:card", "summary")
	}
	meta("name", "twitter:title", info.Title)
	meta("name", "twitter:description", info.Description)
	if !v.editmode {
		for _, contribute := range v.headContributors {
			if snippet := contribute(v.ctx, info.Page); snippet != "" {
				out.WriteString(string(snippet) + "\n  ")
			}
		}
	}
	return template.HTML(strings.TrimRight(out.String(), " \n"))
}
