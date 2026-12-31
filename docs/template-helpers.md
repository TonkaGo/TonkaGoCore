# Template helpers and page controllers

Looking for one function? The [function reference](function-reference.md) lists all of them with an example.

[Build a page, filter objects, paginate and process a form](template-cookbook.md)

Everything a project template needs is reachable through the document
view (`.Doc`), the template root data and a small set of global
functions. Your own [helpers](#your-own-helpers) and page controllers live in your
project.

## Template root data

| Key | Content |
| --- | --- |
| `.Document` | Current document (`ID`, `Path`, `Title`, `NavName`, `Published`, `Language`), also in emails |
| `.Doc` | The document view (namespaces below) |
| `.Navigation` | Site navigation tree for the current site (loopable, nested `Children`) |
| `.Controller` | Result map of the template's page controller (if registered) |
| `.Form` | Form state (`Token`, `Values`, `Errors`, `Flash`, `Preview`) |
| `.Data` | Free-form map filled by controllers |
| `.Subject` | E-mail subject for e-mail documents |
| `.SiteName` | Configured site name |
| `.Year` | Current year (4-digit) |

## Document view namespaces (`.Doc.*`)

### `.Doc.Editable.*` — placed editables

`Input`, `Textarea`, `Wysiwyg`, `Image`, `Link`, `Select`, `Custom`,
`Value`, `Relation`/`Relations` (resolved template references) and
`LinkData`/`LinkedImage` (custom link markup) place editables on
pages; `Area` places an area (bricks), `Brick` renders one brick
directly. In the editor preview every placement is an editable
marker; publicly only content renders.
See [editables.md](editables.md) for options and data shapes.

### `.Doc.Asset.*` — asset lookups and thumbnails

- `Thumbnail <id> "<config>"` → thumbnail URL/srcset/sources for a
  named thumbnail configuration.
- `URL <id>` → address of the original file, e.g. a PDF of an object
  (`""` for an empty value). Files of data objects get a signed
  address, see [assets.md](assets.md#files-of-data-objects).
- `VideoThumbnail <id> "<config>"` → responsive `<video>` sources
  plus poster for a video rendition configuration.
- `Children <folder-id> ["<type>"]` → direct children.
- `Descendants <folder-id> ["<type>"]` → the whole subtree.
- `List <ids>` → assets for an ID list.
- `ByID <id>` / `ByPath "<path>"` → one asset by id or path or nil.
- `Images <ids or folder>` → rendered `<picture>` markup per asset;
  with `dict "folderID" <id>` all images directly inside the folder
  are used instead.

Assets are returned as `TemplateAsset` (`ID`, `Filename`, `Path`,
`Type`, `Alt`, `Title`). Deleted assets degrade to empty results —
they never fail a page render.

### `.Doc.Object.*` — published object listings

- `List "<classKey>" (dict ...)` → an `ObjectList` with `Items`,
  `Page`, `PerPage`, `Total`, `Pages` and a ready `Pager`.
  Options: `id`, `parent_id`, `path`, `order`, `page`, `per_page`,
  `page_param` (query parameter, default `page`), `pager_window`
  (numbers beside the current page, default 2), plus arbitrary field
  conditions (`status` value equality, `title__like` substring search).
  Without `page` the list reads `?page=` of the request itself.
- `ByID <id>` / `ByPath "<path>"` → one published object or nil
  (guard with `{{ if . }}`).

Example (cards with thumbnail and automatic pager):

```
{{ $list := .Doc.Object.List "news" (dict "per_page" 9 "order" "updated_at desc") }}
{{ range $list.Items }}
  <article>
    {{ $.Doc.Asset.Image .Data.image "card" (dict "class" "card-img" "alt" .Data.title) }}
    <h3><a href="/news/{{ .Key }}">{{ .Data.title }}</a></h3>
  </article>
{{ end }}
{{ $list.Pager.Render }}
```

### Pager

`$list.Pager` (package `site/pager`) generates the page numbers with
gaps (`1 … 8 9 10 11 12 … 20`), previous/next and the URLs (other query
parameters stay, page 1 has no `?page=`).

- `{{ $list.Pager.Render }}` prints
  `<nav class="tonkago-pager"><ul><li class="is-prev">…</li>
  <li class="is-current">…</li><li class="is-gap">…</li>…</ul></nav>`
  (nothing for a single page).
- Own markup: `{{ if $list.Pager.Show }}` … `{{ range $list.Pager.Links }}`
  with `.Label`, `.Page`, `.URL`, `.Current`, `.Gap`; `.Pager.Prev` and
  `.Pager.Next` (nil at the ends, `.URL`/`.Label`), `.Pager.Page`,
  `.Pager.Pages`, `.Pager.Total`, `.Pager.URL <n>`.

```
{{ with $list.Pager }}{{ if .Show }}
<nav class="my-pager">
  {{ if .Prev }}<a rel="prev" href="{{ .Prev.URL }}">Previous</a>{{ end }}
  {{ range .Links }}{{ if .Gap }}<span>…</span>{{ else if .Current }}<b>{{ .Label }}</b>{{ else }}<a href="{{ .URL }}">{{ .Label }}</a>{{ end }}{{ end }}
  {{ if .Next }}<a rel="next" href="{{ .Next.URL }}">Next</a>{{ end }}
</nav>
{{ end }}{{ end }}
```

A page action builds the same for its own data:
`c.Pager(total, perPage)` (optionally `pager.Param("seite")`), then
`c.Set("pager", p)` and `{{ .Controller.pager.Render }}`. `.Doc.Query "q"`
reads one query parameter of the request. Pages with a query string are
never served from the static or output cache.

`ObjectEntry.Data` carries the field values; localized fields
resolve through the language support (`.Localized` on the entry).

### Routes, request values and pagination

Named routes (Admin → Routen, see [routes.md](routes.md)) build their links
from the template:

| Call | Result |
|---|---|
| `.Doc.Route "name" (dict "id" 5)` | path of the route; dict values, an object (`id`, `key`, `path`) or a single value (`id`) |
| `.Doc.RouteURL "name" …` | the same, absolute (scheme + site domain) |
| `.Doc.RouteName` / `.Doc.RouteParam "id"` / `.Doc.RouteParams` | the route that matched the request and its placeholder values |
| `.Doc.Query "q"` | one query parameter of the request |

A missing or non-matching value is a render error (a wrong link must not go unnoticed).

Pagination works for object lists (`$list.Pager`, above), for any slice and for
your own totals:

```gotemplate
{{ $p := .Doc.Paginate $items 12 }}            {{/* any slice; page from ?page= */}}
{{ range $p.Items }}…{{ end }}
{{ $p.Pager.Render }}

{{ $pager := .Doc.Pager 240 24 (dict "page_param" "seite" "pager_window" 3) }}
```

`Paginate` returns `Items` (the slice section of the page) and `Pager`; `Pager`
builds only the links for a total and a page size. Options: `page_param` (query
parameter, default `page`), `pager_window` (numbers next to the current page, default 2).

### `.Doc.Document.*` — other documents (loops and listings)

- `ByID <id>` / `ByPath "<path>"` → one `TemplateDocument` or nil.
- `Children <parent-id>` → direct child documents.
- `Descendants <parent-id>` → the whole subtree (breadth-first,
  capped at 1000 entries).

`TemplateDocument` fields: `ID`, `Key`, `Path`, `Type`, `Title`,
`NavName`, `Language`, `Published`, `Template`. Missing or
invisible documents resolve to nil (listings return empty), never
an error — the same degradation rule as assets.

### `.Doc.Translation.*` and `.Doc.Property`

- `.Doc.T "<key>" ["<domain>"] [dict]` (long form
  `.Doc.Translation.Translate`) resolves a text from the given domain,
  `messages` by default, with the configured fallback chain.
  The chain is the page's language, its configured fallbacks
  (see [translations.md](translations.md)) and finally the default
  language; texts are preloaded once per request.
- Pass a final `dict` to insert multiple values, for example
  `{{ .Doc.T "Page {page} of {total}" (dict "page" 2 "total" 6) }}`.
  See [named placeholders](translations.md#named-placeholders) for object fields.
- `Property "<key>"` returns the resolved element property (own and
  inherited). Reference properties carry `ID`, `Path`, `IsFolder`
  and, for folders, `Children` to loop over.

### Shared snippets

`{{ .Doc.Document.Snippet 42 }}` renders a snippet by ID. To select the footer
once per language, create and publish a snippet for each translation. On each
language root, set an inheritable property called `footer` of type `document`
to the matching snippet.

```gotemplate
{{ .Doc.Document.Snippet (.Doc.Property "footer") }}
```

A child can override the inherited property. In edit mode, clicking the marked fragment opens the referenced snippet in a Studio tab. Its assignment stays in the template or property. Read-only previews and public pages omit the editor wrapper.
Public pages use published content. Missing, hidden and non-snippet targets
return empty output. For a drop zone on each page use
`{{ .Doc.Editable.Snippet "footer" }}` instead.

### Custom navigation from a document property

For multisite menus use [Tree.Documents with navigation mode](trees.md#build-a-menu-from-a-property).
It supports sorting and site-relative URLs. The simpler example below
illustrates the original document reader.

Create a property named `menu_root` of type `document` and select a published
parent page. Enable inheritance if descendants should share the same menu.
The following example assumes a site whose public paths match its tree paths.
It also works with a published folder. Check the resolved path before using
the ID, since a missing target can leave its stored ID behind.

```html
{{ with .Doc.Property "menu_root" }}
  {{ if and (eq .Type "document") .Path }}
    <nav>
      {{ range $.Doc.Document.Children .ID }}
        {{ if and .Published (eq .Type "document") }}
          <a href="{{ .Path }}">{{ or .NavName .Title .Key }}</a>
        {{ end }}
      {{ end }}
    </nav>
  {{ end }}
{{ end }}
```

Use `Descendants` instead of `Children` for a flat breadth-first list of
up to 1,000 descendants. These methods read the tree. They do not apply
navigation visibility, link resolution or a site root prefix adjustment.
For a site mounted under a different tree path, use the public
`.Navigation` entries and their `.URL`, `.Label` and `.Children` fields.

For an asset folder property, use `$.Doc.Asset.Children .ID "image"` inside
the property block. For objects of a known class, use
`$.Doc.Object.List "product" (dict "parent_id" .ID "per_page" 20)` and
loop over `.Items`. Check the property type and resolved path first.

### `.Doc.Editmode`

Returns a boolean indicating whether the template is rendering editable
markers. Use it to [load editor-only CSS](template-cookbook.md#load-css-only-while-editing)
or display hints in the Studio editing frame.

### `.Doc.BrickCSS()` / `.Doc.BrickScripts()`

Collect CSS/JS of the brick types used on the page (declared in the
brick manifests) for the layout head.

## Global template functions

Built in: `dict`, `slice`, `contains`, `upper`, `lower`, `trim`,
`default` (fallback for nil/empty values), `join` (list joins with a
separator) and `add`/`sub` for integer arithmetic (e.g. pager math),
plus Go's built-in functions (`len`, `index`, `printf`, ...).

More helpers (pure functions; the piped value comes last, so they chain: `{{ .Data.price | round 2 }}`):

| Function | Result |
|---|---|
| `round 2 x`, `floor x`, `ceil x`, `abs x` | rounding and absolute value (numbers, numeric strings and JSON numbers work) |
| `mul a b`, `div d x`, `mod d x`, `min a b`, `max a b` | arithmetic on decimals (`div 4 .total` = total / 4; a division by 0 gives 0) |
| `replace "old" "new" s`, `split "," s`, `hasPrefix "p" s`, `hasSuffix "x" s` | text helpers |
| `regexMatch "^[A-Z]{2}[0-9]+$" s` | `true` when the expression matches (RE2; an invalid expression is `false`) |
| `regexReplace "[0-9]+" "#" s`, `regexFind "[0-9]+" s` | replace (`$1` groups) / first match |
| `truncate 80 s` | cuts at a word boundary and appends `…` |
| `slugify s` | `Größe & Übung` → `groesse-uebung` |
| `nl2br s` | escapes the text and turns line breaks into `<br>` |

### Number, money and unit formatting (`.Doc.*`)

These follow the **render language** (`1.234,50` in German, `1,234.50` in English, `1’234.50` for `de-CH`,
narrow space in French):

| Call | Example result |
|---|---|
| `.Doc.Number 1234.5 2` | `1.234,50` |
| `.Doc.Money .Data.price "CHF"` | `1.234,50 CHF` (English: `CHF 1,234.50`) |
| `.Doc.Percent 0.075 1` | `7,5 %` |
| `.Doc.Quantity .Data.weight` | `1,5 kg`: a `quantityvalue` field with the abbreviation of its unit (Admin → Einheiten) |
| `.Doc.Quantity .Data.weight "g"` | `1.500 g`: converted to a unit of the same base unit |
| `.Doc.Quantity 2.5 "kg" 2` | `2,50 kg`: value, unit, decimals |

An unknown unit is printed as given. Texts and translations: `.Doc.Translation.*` above.

## Your own helpers

A helper is a Go function that you call in templates of pages, layouts, emails and
bricks. Put it in the `helpers/` folder of your project:

```go
// helpers/helpers.go
func Funcs() template.FuncMap {
	return template.FuncMap{"shout": Shout}
}

func Shout(text string) string { return strings.ToUpper(text) + "!" }
```

`cmd/tonkago/main.go` registers all of them with
`tonkago.WithTemplateFuncs(helpers.Funcs())`. After that both forms work, because
a value before `|` becomes the last argument:

```html
{{ shout .Document.Title }}
{{ .Document.Title | shout }}
```

A controller calls the same function directly: `helpers.Shout(title)`. Return a `string`, so
that the page escapes it. `template.HTML` prints a value as it is: never use it for
text from visitors or editors. Helpers get
no access to the page or the visitor. What depends on them belongs in a
[controller](controllers.md).

### Helpers of bundles

A bundle can bring helpers too. Their names start with the key of the bundle, for
example `shopPrice`. A helper of the project with the same name wins, so you can
replace or extend it:

```go
"shopPrice": func(cents int64) string {
	return "from " + shop.Price(cents) // the function of the bundle
},
```

The order is: built-in helpers, then bundles, then your project. In bricks `html`
and `number` always keep their built-in meaning. How a bundle declares its helpers
is described in [bundles.md](bundles.md#template-functions).

## Relations and placed bricks in templates

Relation editables render **no markup of their own** (no backend
link list — only the editmode placeholder). Templates resolve the
targets themselves:

```gotemplate
{{/* single relation: direct access, no loop needed */}}
{{ with .Doc.Editable.Relation "teaser" }}
  <a href="{{ .Path }}">{{ .Label }}</a>
{{ end }}

{{/* multiple relations: loop the resolved targets */}}
<ul>
  {{ range .Doc.Editable.Relations "links" }}
    <li><a href="{{ .Path }}">{{ .Label }}</a> ({{ .Type }} #{{ .ID }})</li>
  {{ end }}
</ul>
```

Each `TemplateReference` carries `Type`, `ID`, `Key`, `Path`,
`Label`, `Published` plus the resolved payload of its kind
(`Document`/`Asset`/`Object`, e.g. `.Document.SeoTitle`,
`.Asset.Path`, `.Object.Data.title`). Missing or folder targets are
skipped. The same access exists inside bricks via
`.Doc.Editable.Relation(s)` on the brick field.

Placed bricks are addressable by id or per area:

```gotemplate
{{ $brick := .Doc.BrickByID "b1797262746333607" }}
{{ $brick.Type }} {{ $brick.Data.folder_id }}
{{ range .Doc.Bricks "content" }}…{{ end }}
```

Assets resolve by id and path (same published/reference gating as
thumbnails on the public path, caller rights in previews):

```gotemplate
{{ $asset := .Doc.Asset.ByID 42 }} {{ $asset.Path }}
{{ $hero := .Doc.Asset.ByPath "/Demo Gallery/hero.jpg" }}
```

One call renders an asset as a finished image (responsive `<picture>`
with `srcset` for the named thumbnail configuration, lazy loading, the
asset's alt text as fallback; nothing for an empty or missing asset):

```gotemplate
{{ .Doc.Asset.Image 42 "card" }}
{{ .Doc.Asset.Image .Data.image "card" (dict "class" "rounded" "alt" "Titel") }}
```

Options: `alt`, `class`, `loading` (default `lazy`), `width`, `height`,
`title`, `imgAttributes`, `pictureAttributes`. For bare URLs use
`{{ ($t := .Doc.Asset.Thumbnail 42 "card") }}{{ $t.URL }}`.

Listings paginate/filter where it matters: `.Doc.Object.List`
accepts `page`/`per_page`/`order` and field conditions,
`.Doc.Asset.Children` and `.Doc.Asset.Descendants` accept an optional type
and return up to 1,000 items. Document listings take only the parent ID.
Filter document types in the loop.

## Custom link markup (LinkData)

`.Doc.Editable.Link` renders the whole anchor. When templates need
their own markup — a button, an image wrapped in a link, custom
classes — read the resolved link data instead and build the element
in the template (editmode keeps using the standard link placement,
so editors keep editing there; use `LinkData` in the public branch):

```gotemplate
{{ $link := .Doc.Editable.LinkData "cta" }}
{{ if not $link.Empty }}
  <a href="{{ $link.URL }}"{{ if $link.Blank }} target="_blank" rel="noopener"{{ end }} class="btn">{{ $link.Text }}</a>
{{ end }}
```

`LinkData` carries `URL` (built incl. parameters/anchor, unsafe
targets dropped), `Text`, `Title`, `Target` (the link window, e.g.
`_blank`), `Blank`, `Rel`, `Params`, `Anchor`, `AccessKey`,
`TabIndex`, `Class` and `Empty`. The common image-as-link case is
`{{ .Doc.Editable.LinkedImage "hero" "cta" }}` (publicly the image
wrapped in the resolved anchor; in editmode the plain image
marker). Both are available on brick views as well.

## Inky email markup (optional)

Email templates may use [Inky](https://foundation.zurb.com/emails/docs/inky.html)
tags (`<container>`, `<row>`, `<columns>`, `<spacer>`, `<button>`,
`<callout>`, `<center>`, `<menu>`/`<item>`, `<wrapper>`). When a
rendered email contains such tags, TonkaGo converts them to
table-based HTML automatically at send and preview time; templates
without Inky tags render unchanged, so switching a layout to or
from Inky is just editing the template. Partial conversion is also
available in any template via `{{ inky .Body }}` (function `inky`).
The converter is intentionally minimal (grid widths from
`large`/`small`, spacer heights, button/menu/callout basics) — add
your own `<style>` block in the template for responsive behavior.

## Document controllers (project-owned)

Controllers provide data and protected form handling per page
template, registered in the project binary:

```go
tonkago.Run(os.Args[1:], os.Stdout,
    tonkago.WithDocumentController("site/documents/home.html",
        func(ctx context.Context, req site.DocumentRequest) (map[string]any, error) {
            return map[string]any{"Teaser": "..."}, nil
        }),
    tonkago.WithDocumentFormController("site/documents/contact.html",
        pageController, formController),
)
```

- `DocumentController` runs read-only (also in previews) and its result
  map is available under `.Controller`.
- `DocumentFormController` runs only after the public POST protections
  (CSRF, rate limit) succeeded and receives a `DocumentFormRequest` with the
  submitted values plus system-identity object/e-mail/newsletter
  helpers (create/publish objects, send mail, manage consents —
  see the `site` package contract). It returns field errors for
  redisplay or a local redirect with a one-time flash message.
- Both requests carry the page's configured values: `Editables`
  (decoded editable data by name) and `Bricks` (placed bricks with
  area, type and data) — helpers `Editable(name)` / `Brick(id)`
  included. Use them for redirects or custom logic driven by the
  values editors configured in the page (settings, relations,
  asset selections).

The skeleton ships working examples (contact form, newsletter signup,
shop pages) — copy their wiring instead of re-inventing it.
