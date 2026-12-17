# Template helpers and page controllers

Everything a project template needs is reachable through the document
view (`.Doc`), the template root data and a small set of global
functions. Project-owned helpers (custom functions/filters and page
controllers) are registered by the **project** binary — they never
live in the core or the studio.

## Template root data

| Key | Content |
| --- | --- |
| `.Document` | Current document (`ID`, `Path`, `Title`, `NavName`, `Published`) |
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
- `VideoThumbnail <id> "<config>"` → responsive `<video>` sources
  plus poster for a video rendition configuration.
- `Children <folder-id or path> ["<type>"]` → direct children.
- `Descendants <folder-id or path> ["<type>"]` → the whole subtree.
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
{{ $list := .Doc.Object.List "news" (dict "per_page" 9 "order" "created_at desc") }}
{{ range $list.Items }}
  <article>
    {{ .Doc.Asset.Image .Data.image "card" (dict "class" "card-img" "alt" .Data.title) }}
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
  {{ if .Prev }}<a rel="prev" href="{{ .Prev.URL }}">Zurück</a>{{ end }}
  {{ range .Links }}{{ if .Gap }}<span>…</span>{{ else if .Current }}<b>{{ .Label }}</b>{{ else }}<a href="{{ .URL }}">{{ .Label }}</a>{{ end }}{{ end }}
  {{ if .Next }}<a rel="next" href="{{ .Next.URL }}">Weiter</a>{{ end }}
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

- `Translation.Translate "<key>"` / `Translation.T` resolve texts
  from the `messages` catalog with the configured fallback chain.
  The chain is the page's language, its configured fallbacks
  (see [translations.md](translations.md)) and finally the default
  language; texts are preloaded once per request.
- `Property "<key>"` returns the resolved element property (own and
  inherited). Reference properties carry `ID`, `Path`, `IsFolder`
  and, for folders, `Children` to loop over.

### `.Doc.BrickCSS()` / `.Doc.BrickScripts()`

Collect CSS/JS of the brick types used on the page (declared in the
brick manifests) for the layout head.

## Global template functions

Built in: `dict`, `slice`, `contains`, `upper`, `lower`, `trim`,
`default` (fallback for nil/empty values), `join` (list joins with a
separator) and `add`/`sub` for integer arithmetic (e.g. pager math),
plus Go's built-in functions (`len`, `index`, `printf`, ...).

## Custom project helpers (outside core/studio)

Projects register their own functions/filters at startup — Twig-style,
usable as filters via pipelines because Go template pipelines pass the
piped value as the last argument:

```go
// in the project main (e.g. skeleton/cmd/tonkago/main.go)
tonkago.Run(os.Args[1:], os.Stdout,
    tonkago.WithTemplateFuncs(template.FuncMap{
        "shout": func(s string) string { return strings.ToUpper(s) + "!" },
        "price": func(cents int64) string { return fmt.Sprintf("%.2f", float64(cents)/100) },
    }),
)
```

Custom entries win over built-in helpers on name collisions. Helpers
are plain Go functions in the project repository; keep them free of
studio/core internals and unit-test them in the project.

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
`.Doc.Document.Children/Descendants` and `.Doc.Asset.Children/
Descendants` take type filters (results are capped).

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
