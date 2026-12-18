package render

import (
	"html/template"
	"os"
	"path/filepath"
	"strconv"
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

// ThemeAssetPrefix is the URL prefix of the theme's own CSS/JS files
// (TONKAGO_THEMES_DIR/site/assets/).
const ThemeAssetPrefix = "/theme-assets/"

// ThemeAssets returns the theme stylesheet and script that load on every
// page after the frontend build (site/assets/theme.css and theme.js),
// versioned by modification time. Missing files are left out.
func ThemeAssets(themesDir string) (css, js []string) {
	if themesDir == "" {
		return nil, nil
	}
	url := func(name string) string {
		info, err := os.Stat(filepath.Join(themesDir, "site", "assets", name))
		if err != nil || !info.Mode().IsRegular() {
			return ""
		}
		return ThemeAssetPrefix + name + "?v=" + strconv.FormatInt(info.ModTime().Unix(), 36)
	}
	if u := url("theme.css"); u != "" {
		css = append(css, u)
	}
	if u := url("theme.js"); u != "" {
		js = append(js, u)
	}
	return css, js
}

// SetThemeAssets adds the theme's own stylesheets and scripts (see
// ThemeAssets) after the frontend build in LayoutStyles/LayoutScripts.
func (v *DocumentView) SetThemeAssets(css, js []string) {
	v.themeCSS, v.themeJS = css, js
}

// LayoutStyles renders the <link> tags of one build entry for the <head>
// (empty when the site has no frontend build), preceded by the styles of
// the bricks placed on the page (brick.json "css").
//
// Brick styles are served in the cascade layer BrickCSSLayer, so every
// rule of the site build wins over them (see WrapBrickCSS). A site that
// styles bricks entirely in its own frontend drops them per layout:
//
//	{{ .Doc.LayoutStyles "main" "no-brick-css" }}               all bricks
//	{{ .Doc.LayoutStyles "main" "no-brick-css:slider,grid" }}   these bricks
func (v *DocumentView) LayoutStyles(entry string, options ...string) template.HTML {
	var b strings.Builder
	link := func(url string) {
		b.WriteString(`<link rel="stylesheet" href="`)
		b.WriteString(template.HTMLEscapeString(url))
		b.WriteString(`">`)
	}
	skipAll, skip := brickCSSOptions(options)
	if !skipAll {
		for _, url := range v.BrickCSS() {
			if !skip[brickKeyOfAssetURL(url)] {
				link(url)
			}
		}
	}
	if v.layoutAssets != nil {
		css, _ := v.layoutAssets(entry)
		for _, url := range css {
			link(url)
		}
	}
	for _, url := range v.themeCSS {
		link(url)
	}
	return template.HTML(b.String())
}

// brickCSSOptions reads the LayoutStyles options: "no-brick-css" skips
// all brick styles, "no-brick-css:a,b" those of the listed brick keys.
// Unknown options are ignored.
func brickCSSOptions(options []string) (bool, map[string]bool) {
	skip := map[string]bool{}
	for _, option := range options {
		option = strings.TrimSpace(option)
		if option == "no-brick-css" {
			return true, nil
		}
		if keys, ok := strings.CutPrefix(option, "no-brick-css:"); ok {
			for _, key := range strings.Split(keys, ",") {
				if key = strings.TrimSpace(key); key != "" {
					skip[key] = true
				}
			}
		}
	}
	return false, skip
}

// brickKeyOfAssetURL returns the brick key of a /brick-assets/{key}/{file} URL.
func brickKeyOfAssetURL(url string) string {
	rest := strings.TrimPrefix(url, "/brick-assets/")
	key, _, _ := strings.Cut(rest, "/")
	return key
}

// BrickCSSLayer is the cascade layer brick stylesheets are served in.
const BrickCSSLayer = "tonkago-bricks"

// WrapBrickCSS puts a brick stylesheet into the cascade layer
// BrickCSSLayer: unlayered site rules then win over brick rules whatever
// their specificity or order, so a theme restyles a brick without
// !important or selector battles. Bricks keep structural rules (layout,
// mechanics) and expose look-and-feel as custom properties.
//
// Files that use @import, @charset or @layer themselves cannot be
// nested and are served as written.
func WrapBrickCSS(css []byte) []byte {
	lower := strings.ToLower(string(css))
	if strings.Contains(lower, "@import") || strings.Contains(lower, "@charset") || strings.Contains(lower, "@layer") {
		return css
	}
	out := make([]byte, 0, len(css)+32)
	out = append(out, "@layer "+BrickCSSLayer+" {\n"...)
	out = append(out, css...)
	out = append(out, "\n}\n"...)
	return out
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
	for _, url := range v.themeJS {
		b.WriteString(`<script defer src="` + template.HTMLEscapeString(url) + `"></script>`)
	}
	for _, url := range v.BrickScripts() {
		b.WriteString(`<script defer src="` + template.HTMLEscapeString(url) + `"></script>`)
	}
	return template.HTML(b.String())
}
