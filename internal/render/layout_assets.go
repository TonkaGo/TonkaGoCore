package render

import (
	"html/template"
	"strings"
)

// LayoutAssetLookup resolves one entry of the site's frontend build
// (Vite manifest): the CSS files and the JS file of the entry, as URLs
// under /static/. Empty result when the layout has no build.
type LayoutAssetLookup func(entry string) (css []string, js string)

// SetLayoutAssets wires the layout asset lookup (site renderer).
func (v *DocumentView) SetLayoutAssets(fn LayoutAssetLookup) {
	v.layoutAssets = fn
}

// LayoutStyles renders the <link> tags of one build entry for the <head>
// (empty when the site has no frontend build).
func (v *DocumentView) LayoutStyles(entry string) template.HTML {
	if v.layoutAssets == nil {
		return ""
	}
	css, _ := v.layoutAssets(entry)
	var b strings.Builder
	for _, url := range css {
		b.WriteString(`<link rel="stylesheet" href="`)
		b.WriteString(template.HTMLEscapeString(url))
		b.WriteString(`">`)
	}
	return template.HTML(b.String())
}

// LayoutScripts renders the <script> tags of one build entry for the end
// of <body> (empty when the site has no frontend build).
func (v *DocumentView) LayoutScripts(entry string) template.HTML {
	if v.layoutAssets == nil {
		return ""
	}
	_, js := v.layoutAssets(entry)
	if js == "" {
		return ""
	}
	return template.HTML(`<script type="module" src="` + template.HTMLEscapeString(js) + `"></script>`)
}
