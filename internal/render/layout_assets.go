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
	var b strings.Builder
	if v.layoutAssets != nil {
		css, _ := v.layoutAssets(entry)
		for _, url := range css {
			b.WriteString(`<link rel="stylesheet" href="`)
			b.WriteString(template.HTMLEscapeString(url))
			b.WriteString(`">`)
		}
	}
	// Styles of the bricks placed on this page (brick.json "css"),
	// after the site build so the theme can still override them.
	for _, url := range v.BrickCSS() {
		b.WriteString(`<link rel="stylesheet" href="`)
		b.WriteString(template.HTMLEscapeString(url))
		b.WriteString(`">`)
	}
	return template.HTML(b.String())
}

// LayoutScripts renders the <script> tags of one build entry for the end
// of <body>, followed by the scripts of the bricks placed on the page.
func (v *DocumentView) LayoutScripts(entry string) template.HTML {
	var b strings.Builder
	if v.layoutAssets != nil {
		if _, js := v.layoutAssets(entry); js != "" {
			b.WriteString(`<script type="module" src="` + template.HTMLEscapeString(js) + `"></script>`)
		}
	}
	for _, url := range v.BrickScripts() {
		b.WriteString(`<script defer src="` + template.HTMLEscapeString(url) + `"></script>`)
	}
	return template.HTML(b.String())
}
