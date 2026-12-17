// Package pager builds the page links of a paginated listing: the page
// numbers with gaps, previous/next, the URLs (keeping the other query
// parameters) and a default markup. Templates either loop Links and
// lay them out themselves or print {{ .Render }}.
//
//	{{ $list := .Doc.Object.List "news" (dict "per_page" 9) }}
//	{{ range $list.Items }}…{{ end }}
//	{{ $list.Pager.Render }}
package pager

import (
	"html/template"
	"net/url"
	"strconv"
	"strings"
)

// Link is one entry of the pager.
type Link struct {
	Label   string
	Page    int // 0 for a gap
	URL     string
	Current bool
	Gap     bool // the "…" between number groups
}

// Pager is the state of one paginated listing.
type Pager struct {
	Page    int
	Pages   int
	PerPage int
	Total   int64
	// Prev and Next are nil on the first and last page.
	Prev *Link
	Next *Link
	// Links are the page numbers (first, last and a window around the
	// current page, gaps in between).
	Links []Link

	path  string
	query url.Values
	param string
}

type config struct {
	param      string
	window     int
	prev, next string
}

// Option adjusts New.
type Option func(*config)

// Param sets the query parameter of the page number (default "page").
func Param(name string) Option {
	return func(c *config) {
		if strings.TrimSpace(name) != "" {
			c.param = name
		}
	}
}

// Window sets how many page numbers show on each side of the current
// page (default 2).
func Window(n int) Option { return func(c *config) { c.window = n } }

// Labels sets the text of the previous and next links.
func Labels(prev, next string) Option {
	return func(c *config) { c.prev, c.next = prev, next }
}

// PageFrom reads the page number from the query (1 when missing or invalid).
func PageFrom(query url.Values, param string) int {
	if param == "" {
		param = "page"
	}
	n, err := strconv.Atoi(strings.TrimSpace(query.Get(param)))
	if err != nil || n < 1 {
		return 1
	}
	return n
}

// ForRequest builds the pager of the current request: the page number
// is read from the query parameter (see Param).
func ForRequest(total int64, perPage int, path string, query url.Values, options ...Option) *Pager {
	cfg := config{param: "page"}
	for _, option := range options {
		option(&cfg)
	}
	return New(total, perPage, PageFrom(query, cfg.param), path, query, options...)
}

// New builds the pager. path and query describe the current request so
// the links keep every other parameter; the page is clamped into range.
func New(total int64, perPage, page int, path string, query url.Values, options ...Option) *Pager {
	cfg := config{param: "page", window: 2, prev: "‹", next: "›"}
	for _, option := range options {
		option(&cfg)
	}
	if cfg.window < 0 {
		cfg.window = 0
	}
	if perPage < 1 {
		perPage = 10
	}
	if total < 0 {
		total = 0
	}
	pages := int((total + int64(perPage) - 1) / int64(perPage))
	if pages < 1 {
		pages = 1
	}
	if page < 1 {
		page = 1
	}
	if page > pages {
		page = pages
	}
	p := &Pager{Page: page, Pages: pages, PerPage: perPage, Total: total, path: path, query: query, param: cfg.param}
	if page > 1 {
		p.Prev = &Link{Label: cfg.prev, Page: page - 1, URL: p.URL(page - 1)}
	}
	if page < pages {
		p.Next = &Link{Label: cfg.next, Page: page + 1, URL: p.URL(page + 1)}
	}
	last := 0
	for n := 1; n <= pages; n++ {
		if n != 1 && n != pages && (n < page-cfg.window || n > page+cfg.window) {
			continue
		}
		if last != 0 && n-last > 1 {
			if n-last == 2 {
				// A single skipped page is shown instead of a gap.
				p.Links = append(p.Links, p.numberLink(last+1))
			} else {
				p.Links = append(p.Links, Link{Label: "…", Gap: true})
			}
		}
		p.Links = append(p.Links, p.numberLink(n))
		last = n
	}
	return p
}

func (p *Pager) numberLink(n int) Link {
	return Link{Label: strconv.Itoa(n), Page: n, URL: p.URL(n), Current: n == p.Page}
}

// URL is the address of one page: the current path and query with the
// page parameter set (dropped for page 1).
func (p *Pager) URL(page int) string {
	values := url.Values{}
	for key, list := range p.query {
		if key != p.param {
			values[key] = append([]string(nil), list...)
		}
	}
	if page > 1 {
		values.Set(p.param, strconv.Itoa(page))
	}
	if encoded := values.Encode(); encoded != "" {
		return p.path + "?" + encoded
	}
	if p.path == "" {
		return "?"
	}
	return p.path
}

// Show reports whether there is more than one page.
func (p *Pager) Show() bool { return p != nil && p.Pages > 1 }

// HasPrev and HasNext tell whether the neighbouring page exists.
func (p *Pager) HasPrev() bool { return p != nil && p.Prev != nil }
func (p *Pager) HasNext() bool { return p != nil && p.Next != nil }

// Offset is the number of entries before the current page.
func (p *Pager) Offset() int { return (p.Page - 1) * p.PerPage }

// Render is the default markup (empty with a single page):
//
//	<nav class="tonkago-pager" aria-label="Pagination"><ul>
//	  <li class="is-prev"><a rel="prev" href="…">‹</a></li>
//	  <li class="is-current"><a aria-current="page" href="…">2</a></li>
//	  <li class="is-gap"><span>…</span></li> …
func (p *Pager) Render() template.HTML {
	if !p.Show() {
		return ""
	}
	var b strings.Builder
	esc := template.HTMLEscapeString
	b.WriteString(`<nav class="tonkago-pager" aria-label="Pagination"><ul>`)
	if p.Prev != nil {
		b.WriteString(`<li class="is-prev"><a rel="prev" href="` + esc(p.Prev.URL) + `">` + esc(p.Prev.Label) + `</a></li>`)
	}
	for _, link := range p.Links {
		switch {
		case link.Gap:
			b.WriteString(`<li class="is-gap"><span>` + esc(link.Label) + `</span></li>`)
		case link.Current:
			b.WriteString(`<li class="is-current"><a aria-current="page" href="` + esc(link.URL) + `">` + esc(link.Label) + `</a></li>`)
		default:
			b.WriteString(`<li><a href="` + esc(link.URL) + `">` + esc(link.Label) + `</a></li>`)
		}
	}
	if p.Next != nil {
		b.WriteString(`<li class="is-next"><a rel="next" href="` + esc(p.Next.URL) + `">` + esc(p.Next.Label) + `</a></li>`)
	}
	b.WriteString(`</ul></nav>`)
	return template.HTML(b.String())
}
