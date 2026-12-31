# Getting started: from an empty project to a news page

This guide builds a small news section in six steps. Afterwards you know the
four building blocks of TonkaGo: **template**, **brick**, **class** and
**route**.

| Building block | Purpose | Location |
|---|---|---|
| Template | structure of a page | `templates/site/documents/*.html` |
| Brick | content block that editors insert | `bricks/<key>/` |
| Class | fields for recurring data (news, products) | studio, database |
| Route | address for many pages with the same structure | studio, database |

You need a running project from the
[skeleton](https://github.com/TonkaGo/skeleton) with an admin user.

## 1. A page with its own template

`templates/site/documents/news.html`:

```html
{{ define "content" }}
<h1>{{ .Doc.Editable.Input "headline" (dict "placeholder" "Headline") }}</h1>
{{ .Doc.Editable.Area "content" }}
{{ end }}
```

- `Input` is a text field that editors fill in directly in the preview.
- `Area` is a section for bricks.
- The layout around it comes from `templates/site/layout.html`.

Restart the app (or clear the cache in the studio). Then create the page `news`
in the studio under **Documents** and choose the template `news` on the right
under **Content settings**.

All field types: [editables.md](editables.md).

## 2. Your own brick

A note block with title, text and color. `bricks/notice/brick.json`:

```json
{
  "key": "notice",
  "label": "Notice",
  "icon": "info",
  "category": "text",
  "description": "Highlighted note with a title.",
  "fields": [
    { "name": "title", "type": "input", "label": "Title" },
    { "name": "text", "type": "wysiwyg", "label": "Text" }
  ],
  "settings": [
    { "name": "tone", "type": "select", "label": "Tone", "options": [
      { "value": "info", "label": "Info" },
      { "value": "warning", "label": "Warning" }
    ] }
  ],
  "css": ["notice.css"],
  "translations": {
    "de": { "label": "Hinweis", "fields.title.label": "Titel" }
  }
}
```

`bricks/notice/render.html`:

```html
<aside class="notice notice--{{ or .tone "info" }}">
  <strong>{{ .Doc.Editable.Input "title" }}</strong>
  {{ .Doc.Editable.Wysiwyg "text" }}
</aside>
```

`bricks/notice/notice.css`:

```css
.notice { padding: 1rem; border-left: 4px solid #2563eb; }
.notice--warning { border-color: #d97706; }
```

After **Clear cache**, "Notice" appears in the block selection. The CSS only
loads on pages that use the brick. More: [bricks.md](bricks.md).

## 3. A class for the data

In the studio, create the class `News` under **Administration → Structure →
Classes**:

| Field | Type | |
|---|---|---|
| `title` | Single-line input | required |
| `date` | Date | |
| `teaser` | Multi-line text | |
| `text` | WYSIWYG editor | |
| `image` | Asset (single) | images only |

Then add two or three entries under **Objects** and **publish** them. Only
published objects appear on the website.

All field types: [data-objects.md](data-objects.md).

## 4. A list on the page

Add this to `news.html` before `{{ end }}`:

```html
{{ $news := .Doc.Object.List "news" (dict "per_page" 9 "order" "date desc") }}
{{ range $news.Items }}
<article>
  {{ $.Doc.Asset.Image .Data.image "card" (dict "alt" .Data.title) }}
  <h2><a href="{{ $.Doc.Route "news_detail" (dict "id" .ID) }}">{{ .Data.title }}</a></h2>
  <p>{{ .Data.teaser }}</p>
</article>
{{ else }}
<p>No news yet.</p>
{{ end }}
{{ $news.Pager.Render }}
```

- `news` is the **key** of the class: its name in lower case.
- `"order" "date desc"` shows the latest news first.
- `$.Doc` instead of `.Doc`: inside the loop the dot stands for the entry, `$`
  for the page.
- `card` is a thumbnail configuration, see [assets.md](assets.md). Visitors see
  the image because the page outputs it with a signed address, see
  [Who can open a file](assets.md#who-can-open-a-file).
- `Pager.Render` prints the page numbers as soon as there is more than one page.

## 5. A detail page through a route

`templates/site/documents/news-detail.html`:

```html
{{ define "content" }}
{{ with .Doc.Object.ByID (.Doc.RouteParam "id") }}
<article>
  <h1>{{ .Data.title }}</h1>
  <time>{{ .Data.date }}</time>
  {{ $.Doc.Asset.Image .Data.image "content" }}
  {{ richtext .Data.text }}
</article>
{{ else }}
<p>This news entry no longer exists.</p>
{{ end }}
{{ end }}
```

`richtext` is a template function of your own. Templates escape text from data
objects for safety, so `<p>` would be visible on the page. TonkaGo already
sanitizes WYSIWYG fields when they are saved, so their HTML may go onto the page
unchanged. `helpers/richtext.go`:

```go
package helpers

import "html/template"

// RichText outputs a sanitized WYSIWYG field of a data object as HTML.
// Never use it for other fields or for form input.
func RichText(value any) template.HTML {
	text, _ := value.(string)
	return template.HTML(text)
}
```

Add `"richtext": RichText,` to `Funcs()` in `helpers/helpers.go` and rebuild the
binary.

In the studio, create this route under **Administration → Maintenance → Routes**:

| Field | Value |
|---|---|
| Name | `news_detail` |
| URL pattern | `/news/{id:[0-9]+}` |
| Target | Controller / view (no document) |
| View (template) | `site/documents/news-detail.html` |

You do not need one document per news entry. More: [routes.md](routes.md).

## 6. Logic in Go

If an unknown news entry should return a real 404, add a controller.
`controllers/news.go`:

```go
package controllers

import "github.com/TonkaGo/TonkaGoCore/site"

type News struct{ site.Controller }

// Detail: key "news.detail".
func (News) Detail(c *site.Context) error {
	item, err := c.Objects.ByID(c, c.ParamInt("id"))
	if err != nil || item == nil || item.ClassKey != "news" {
		return c.NotFound()
	}
	return c.RenderView("site/documents/news-detail.html", site.Vars{"item": item})
}
```

Register it in `cmd/tonkago/main.go` and rebuild the binary:

```go
tonkago.WithActions(controllers.Default{}, controllers.Contact{}, controllers.News{}),
```

Now choose the controller `news.detail` in the route, and use
`{{ with .Controller.item }}` instead of `ByID` in the template.

## What takes effect when?

| Change | What you need to do |
|---|---|
| Content, classes, routes, thumbnails in the studio | nothing, takes effect at once |
| Templates, bricks | clear the cache in the studio or restart the app |
| Frontend (SASS, JS) | `bash scripts/build-layout.sh`, with Docker then `docker compose cp var/static/. tonkago:/data/static/` |
| Go code (controllers, helpers, bundles) | rebuild the binary or the image |
| Environment variables | recreate the container |

The image of the skeleton contains the templates and bricks. For development,
mount the folders, otherwise a change only takes effect after a new build:

```yaml
# docker-compose.override.yml
services:
  tonkago:
    volumes:
      - ./templates:/app/templates
      - ./bricks:/app/bricks
```

A new project has no bricks. `tonkago bricks add` copies the
[ready-made ones](https://github.com/TonkaGo/TonkaGoBricks) into the folder, see
[Bricks](bricks.md#install-a-project-brick).

## Next

- [Forms](forms.md) with validation, bot protection and e-mail
- [E-mails](emails.md), [translations](translations.md), [rights](permissions.md)
- [Bundles](bundles.md) for reusable extensions
