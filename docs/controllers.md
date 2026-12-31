# Controllers, layouts and areas

[Build a page, filter objects, paginate and process a form](template-cookbook.md)

How a page gets its HTML: document → (optional) controller action → page
template → layout. A page **without** logic needs no controller. The document
renders its template directly, and editables and areas are available in the
template.

Pages without a document in the backend (shop, lists, detail pages) use **routes**
with a fixed URL pattern, see [routes.md](routes.md). The placeholders arrive as
`c.Param(...)`.

## Reading children from a property

Use `c.Tree.Documents.Property("menu_root")` to resolve a document
reference and `c.Tree.Documents.Children(root.ID)` after a nil check.
Page and brick actions share the [tree readers and sorting options](trees.md).
`c.Document.Property` reads the raw stored value on public pages.
For object fields use `c.Objects.List` with a class and parent filter.

## Translated object values

`c.T` translates a text in page, form and brick actions with the same arguments
as `.Doc.T` in the template: the key, an optional domain and optional
placeholders. The host supplies the current document language, fallback chain and domains
for public rendering, Studio previews and email controllers.

```go
func (Catalog) Detail(c *site.Context) error {
    product, err := c.Objects.ByPath(c.Context, "/products/chair-1")
    if err != nil {
        return err
    }
    if product == nil {
        return c.NotFound()
    }
    return c.Render(site.Vars{"label": c.T("product.label", "shop", site.Vars{
        "name": product.Data["title"],
        "sku":  product.Data["sku"],
    })})
}
```

Define `type Catalog struct{ site.Controller }` and register the action as
described below. Set `product.label` to `{name} (SKU {sku})` in the `shop`
domain. Display `{{ .Controller.label }}` in the view. The page object reader
returns published objects and resolves localized fields. Use only fields the
visitor should see. To use the default domain, call
`c.T("Item {sku}", site.Vars{"sku": product.Data["sku"]})`.

`c.T` always returns a text: the key when the text is missing, and also when the
lookup fails, which is logged. Page and brick actions can call `c.Translate`
instead to get the error. Form actions only read texts and never register a
missing one.
See [named placeholders](translations.md#named-placeholders) for formatting
prices directly in a template.

## Action controllers (`site.Actions`)

A controller is a named struct. Every exported method with an action signature is
an action:

```go
package controllers

import "github.com/TonkaGo/TonkaGoCore/site"

type News struct{ site.Controller }

// GET: key "news.detail", view site/documents/detail.html
func (News) Detail(c *site.Context) error {
	if c.Param("id") == "" {
		return c.NotFound()
	}
	return c.Render(site.Vars{"id": c.Param("id"), "title": c.Document.Title})
}

// POST of the same page (the core checks CSRF and spam first)
func (News) DetailSubmit(c *site.FormContext) error {
	if c.Field("email") == "" {
		c.Fail("email", c.Text("error_email"))
		return nil
	}
	c.Flash("Thank you!")
	return nil
}
```

Register it in `cmd/tonkago/main.go`:

```go
tonkago.Run(os.Args[1:], os.Stdout,
	tonkago.WithActions(controllers.News{}, controllers.Contact{}),
	tonkago.WithSiteActions("shop", shopcontrollers.Cart{}), // only site "shop"
)
```

Conventions:

| | |
|---|---|
| Key | `<controller>.<action>` in kebab case (`EditablesTest` → `editables-test`). In the studio you select it in the page settings (field "Controller"). |
| View | `site/documents/<action>.html`. For another view, use `ViewFor(action)` on the controller (`site.ViewNamer`) or `c.RenderView(...)`. See [who chooses the view](#who-chooses-the-view). |
| Form | `<Action>Submit(c *site.FormContext)` is the POST of the same page. |
| Errors | A faulty controller (wrong signature, duplicate key) aborts the start. |

The previous signatures remain valid:
`Name(ctx, site.DocumentRequest) (map[string]any, error)` and
`NameForm(ctx, site.DocumentFormRequest) (site.FormResult, error)`.
The same applies to the `Registration` API (`WithControllers`,
`WithDocumentController`, …).

### Who chooses the view

A selected controller comes before the template of the page. The first match wins, on the
public page and in the preview of the Studio:

1. `c.RenderView(...)` in the action
2. the view that a [route](routes.md) names
3. a fixed view of the registration (`WithView`)
4. the own view of the controller, `site/documents/<action>.html` or `ViewFor(action)`, when the file exists
5. the template of the page

Without a selected controller the template of the page decides, and a controller registered for
exactly this template runs with it. The own view of a selected controller needs Core 2026.12.6;
older versions skip step 4.

### `site.Context` (GET)

All calls and fields: [page action](function-reference.md#page-action).

| Call | Effect |
|---|---|
| `c.Document` | `DocumentInfo`: ID, Key, Path, Type, Template, Language, Title, Description, NavName, `Property("key")` (document properties including inherited ones) |
| `c.Param("x")` | query parameter, otherwise the fixed registration parameter |
| `c.ParamInt("id")` | like `Param`, as `int64` (0 if missing or invalid) |
| `c.Pager(total, perPage)` | page numbers and links for this request (`pager.Param("seite")` changes the parameter); in the template `{{ .Controller.pager.Render }}` after `c.Set("pager", p)` |
| `c.Text("headline")` | plain text of a text editable of the page |
| `c.Set(k, v)` / `c.Render(site.Vars{…})` | values for the template (`.Controller.<k>`) |
| `c.RenderView("site/documents/x.html", …)` | another view |
| `c.Layout("site/layouts/landing.html")` | another layout |
| `c.Redirect(url)` / `c.RedirectPermanent(url)` | 302/301; only local paths (`/…`, not `//`) or http(s) URLs |
| `c.NotFound()` | 404 page of the site |
| `c.AssetURL(id)` / `c.ThumbnailURL(id, "card")` | public address of a file, see [below](#files-of-objects) |
| `c.Status(410)`, `c.Header(k, v)` | status and headers of the response |

The Core resolves the controller for the current site and published document
before looking up cached HTML. A matching page or form controller keeps
the response dynamic even when it only supplies template variables.
The same applies to a placed form brick or a brick action that runs
during rendering, including inside snippets. This also applies to bundle
registrations. No additional cache API is needed.

Dynamic pages bypass the static page generator and default to
`Cache-Control: no-store`. Keep that default for personalized responses.
Registering a controller for one site or template leaves unrelated pages
eligible for [output caching](deployment.md#cache-redis).

### Files of objects

The controller may read all data of an object. Visitors can only open the files for
which the controller or the template creates an address:

```go
func (Product) Show(c *site.Context) error {
	product, err := c.Objects.ByID(c, c.ParamInt("id"))
	if err != nil {
		return err
	}
	if product == nil {
		return c.NotFound()
	}
	// Only the manual gets a link, the other files stay blocked.
	return c.Render(site.Vars{
		"title":  product.Data["title"],
		"manual": c.AssetURL(product.Data["manual"]),
	})
}
```

Do not pass the whole object to the template if it has internal fields. Pass only
the values that the page needs. If the field is empty, `AssetURL` returns `""`.
Rules and limits: [assets.md](assets.md#files-of-data-objects).

### `site.FormContext` (POST)

All calls and fields: [form action](function-reference.md#form-action).

`Field(name)` (trimmed), `Fail(field, msg)` (shows the form again with the entered
values), `Failed()`, `Flash(msg)` (message after the redirect),
`RedirectTo("/thanks")` (only local paths), `Text(name)`.
Mails: `c.Email.Send(c, site.EmailMessage{DocumentID: …})` with an e-mail document
from the studio.

- **Recipients:** without `Recipients` the mail goes to the "To" address of the
  document, for example for system mails to the team. Values in the controller
  (`Recipients`, `Cc`, `Bcc`, `ReplyTo`) replace the corresponding value of the
  document.
- **Sender:** first the sender of the document, then the sender of the website
  (website dialog or system settings), finally `TONKAGO_SMTP_FROM`.
- **Log:** every mail is in the e-mail log with parameters and preview. Passwords,
  tokens and one-time links are replaced there.

For forms with fields, validation, bot protection, uploads, saved objects and
mails, use `c.Form(def)` (GET) and `c.Handle(def)` (POST) with a
`form.Definition`, see [forms.md](forms.md).

## Extend a page of a bundle

A bundle can supply templates together with their controllers. A template of the project with the
same path takes precedence, and so does a controller that the project registers for the same
template. To keep the functions of the bundle, call its controller and add your values:

```go
for _, page := range shop.Registrations() {
	if page.Template != "site/documents/shop-cart.html" {
		continue
	}
	original := page.Controller
	page.Controller = func(ctx context.Context, request site.DocumentRequest) (map[string]any, error) {
		data, err := original(ctx, request)
		if err != nil {
			return nil, err
		}
		data["Hint"] = "Delivered in two days"
		return data, nil
	}
	pages = append(pages, page) // later: tonkago.WithControllers(pages)
}
```

Wrap `page.Form` in the same way to check additional fields. This only works for bundles that
export their registrations. The manual builds a complete shop this way: [Build the whole shop
yourself](https://docs.tonkago.com/Shop/build-your-shop).

## Layout per page

The default is `site/layout.html`. A page template can choose its own layout:

```html
{{ define "extends" }}site/layouts/landing.html{{ end }}
{{ define "content" }} … {{ end }}
```

The path is relative to the template directory (no leading `/`, no `..`) and must
exist. A layout set by the registration (`WithLayout`) or by the action
(`c.Layout`) takes precedence.

## Areas with rules

```html
{{ .Doc.Editable.Area "sidebar" (dict
     "allowed" (slice "headline" "wysiwyg" "button")
     "limit" 3
     "label" "Sidebar") }}
```

| Option | Meaning |
|---|---|
| `allowed` (also `bricks`) | allowed brick keys as a list or `"a,b,c"`; empty = all |
| `limit` (also `max`) | at most this many bricks; `0` = unlimited |
| `label` | display name in the studio |

In the studio the palette shows only the allowed bricks and blocks further entries
as soon as the limit is reached. Inserting, dragging and copying are refused with a
message. The public page does not render stored bricks that are no longer allowed or
that exceed the limit. In the editor they stay visible and marked
(`tonkago-brick-rejected`) so that you can remove them.

## Bricks

A brick is a folder under `TONKAGO_BRICKS_DIR` with `brick.json`, `render.html` and
optional CSS/JS:

```json
{
  "key": "button",
  "label": "Button",
  "icon": "smart_button",
  "category": "navigation",
  "description": "Call-to-action link styled as a button.",
  "fields": [{ "name": "label", "type": "input", "label": "Link" }],
  "settings": [{ "name": "style", "type": "select", "label": "Style",
                 "options": [{ "value": "primary", "label": "Primary" }] }],
  "css": ["button.css"],
  "translations": {
    "de": { "label": "Button", "fields.label.label": "Link",
            "settings.style.options.primary.label": "Primär" }
  }
}
```

- **Texts** in the manifest are English (base). `translations` contains them per
  language with relative keys: `label`, `description`, `fields.<name>.label`,
  `settings.<name>.label`,
  `<fields|settings>.<name>.options.<value>.label`. Order: translation edited in
  the studio (`brick.<key>.…`) → manifest language (or its base language, `de-CH` →
  `de`) → English base text. `translations install` only creates missing English
  rows. Older installations can therefore have English rows with old text that cover
  the new manifest texts. Correct or delete these rows in the studio.
- **`icon`**: Material Symbols name for the palette. **`category`** groups the
  palette: `text`, `media`, `layout`, `navigation`, `form` and `commerce` are
  translated, other values appear as given.
- **CSS/JS** (`css`, `scripts`): files next to `render.html`. They are served under
  `/brick-assets/<key>/<file>` and included automatically by `.Doc.LayoutStyles` /
  `.Doc.LayoutScripts` when the brick is on the page. Brick styles come before the
  site build and in the cascade layer `tonkago-bricks`, so every rule of the theme
  wins over them. No inline styles in `render.html`.
- **Field types**: `input`, `textarea`, `wysiwyg`, `asset`, `assetlist`,
  `asset_folder`, `number`, `select`, `checkbox`, `relation`, `relations`.
  **Settings** (settings dialog): `select`, `asset_folder`, `thumbnail`, `element`,
  `assetlist`. Fields and settings share one set of values (`.name` in the
  template).
- There are no **nested areas** in bricks. Column bricks work with separate fields
  per column (example `grid`: `col_1`…`col_3`).

### Load, override, reload

Order: bundle bricks (`bundle.BrickProvider`, in the binary) → project folder
`TONKAGO_BRICKS_DIR/<key>/`. A project folder with the same `key` overrides the
bundle brick file by file. The built-in editable types of the core are protected and cannot be
overridden. A faulty brick (invalid JSON, unknown field type, template error) is
skipped with a warning in the log. The other bricks still load.

Changes to `brick.json` or `render.html` take effect after an app restart or with
studio → **Clear cache** (reloads bricks, editables and templates).

### Field options

| Option | Effect |
|---|---|
| `options` | values of a `select` (`value`, `label`) |
| `toolbar` | toolbar of a `wysiwyg` field |
| `allowed` | `element` setting: `asset`, `document`, `object` |
| `allowed_asset_types` | `image`, `document`, `video`, `audio`, `other` (for `element` settings also `folder`) |
| `allowed_document_types` | `folder`, `document`, `snippet`, `link`, `email` |
| `allowed_object_types`, `allowed_classes` | restrict the choice of objects (`folder`/`object`, class keys) |
| `display` | `"select"` on an `element` setting shows all objects of the `allowed_classes` in a searchable list. Needs `"allowed": ["object"]` and at least one class |
| `recursive` | `asset_folder` settings: include subfolders |
| `max_items` | upper limit for `assetlist` and `relations` |

The selection filters work only for `element` settings. `allowed_asset_types` also
works for `asset` and `assetlist`. A wrong value, or a filter on another type,
prevents the brick from loading.

### Data in the brick template

| Value | Content |
|---|---|
| `.<field>` | stored value of a field or setting (for example `.heading`). An `element` setting is `{"type":"document","id":12}` |
| `.Doc.Editable.*` | as on the page, but for brick fields: `Input`, `Textarea`, `Wysiwyg`, `Image`, `Link`, `LinkData`, `LinkedImage`, `Select`, `Checkbox`, `Multiselect`, `Date`, `Numeric`, `Video`, `PDF`, `Snippet`, `Renderlet`, `Embed`, `Custom`, `Relation(s)`, `Value`. In edit mode they can be edited inline |
| `.Doc.Asset.*` | `ByID`, `ByPath`, `Image`, `Images`, `Thumbnail`, `VideoThumbnail`, `URL`, `Children`, `Descendants`, `List` |
| `.Doc.Object.*` | published objects: `List "class" (dict …)`, `ByID`, `ByPath` |
| `.Doc.T "Key" "domain"`, `.Doc.Property "name"` | translations and document properties |
| `.asset_url`, `.asset_urls`, `.asset_ids_csv` | resolved URLs of `asset_id`/`asset_ids`. `.asset_url` is the default thumbnail of an image and the original file of every other type (video, PDF) |
| `.Action` | values of the brick action |
| `.Form` | form state of the brick (see brick controllers) |
| `.BrickID` | ID of the placed brick, for example for anchors or `id` attributes |

A brick can use all [global functions](function-reference.md#global-functions), your
[own helpers](template-helpers.md#your-own-helpers) and two more: `number` (a number
without exponent) and `html` (prints a value as HTML; only for sanitized WYSIWYG
content). Everything else is escaped automatically.

For visitors a brick renders only if it has visible content (text or a media
element). An empty button or an image without an asset leaves no wrapper behind. In
edit mode every brick stays visible.

### Create your own brick (short guide)

1. Create the folder `bricks/<key>/`; `key` in lower-case letters, digits, `-` and
   `_`, starting with a letter.
2. `brick.json` with `key`, `label`, `icon`, `category`, `fields` (optional
   `settings`, `css`, `scripts`, `translations`).
3. `render.html` with the markup. Print fields with `.Doc.Editable.*` so that they
   can be edited inline in the editor.
4. Put styles into a file of their own (for example `<key>.css`) and list it in
   `css`.
5. If you need logic, write it in Go: a brick action for data, a brick controller
   for a form (see below).
6. Restart the app or clear the cache in the studio. The brick appears in the
   palette if the area allows it.

### Brick action (Go logic before the template)

```go
tonkago.WithBrickAction("news-teaser", func(c *site.BrickContext) (site.Vars, error) {
	items, err := loadNews(c, c.Text("limit"))
	return site.Vars{"items": items}, err
})
```

The action receives the type, a copy of the brick values, the `Language` of the page
and `Editmode`. Its values
are available in the template as `.Action.items`. If it returns an error, the render
of the page fails. Return empty values for expected empty cases.

### Brick controller (form in a brick)

A brick can process its own form without a form controller on the page: sign-up,
contact, create an object, confirmation e-mail. `site.BrickController` combines
`Action` (GET, as above) and `Submit` (POST):

```go
tonkago.WithBrickController("callback", site.BrickController{
	Submit: func(c *site.BrickFormContext) error {
		if c.Field("phone") == "" {
			c.Fail("phone", "Please enter a phone number.")
			return nil
		}
		_, err := c.Objects.Create(c, site.NewObject{
			Key: "callback-" + c.Field("phone"), ClassKey: "callback",
			Data: map[string]any{"phone": c.Field("phone"), "topic": c.Setting("topic")},
		})
		if err != nil {
			return err
		}
		c.Flash("Thank you, we will call you back.")
		return nil
	},
})
```

Template of the brick (`bricks/callback/render.html`):

```html
<form method="post">
  {{ .Form.Hidden }}
  {{ with .Form.Error "_form" }}<p role="alert">{{ . }}</p>{{ end }}
  <input name="phone" value="{{ .Form.Value "phone" }}"> {{ .Form.Error "phone" }}
  <button>Send</button>
</form>
{{ with .Form.Flash }}<p role="status">{{ . }}</p>{{ end }}
```

- `{{ .Form.Hidden }}` prints the CSRF token and `_brick` (the brick ID). Before the
  handler runs, the core checks the same as for page forms: CSRF, form cookie, rate
  limit and body limits. A `_brick` ID that does not belong to a brick with a submit
  handler on the published page is rejected with 400.
- `BrickFormContext` has everything of `site.FormContext` (`Field`, `Fail`, `Flash`,
  `RedirectTo`, `Handle`, `Objects`, `Assets`, `Email`, `Newsletter`, `Language`)
  and also `Brick` (ID, type, stored values). `Setting("name")` reads a field or
  setting of the brick, `SettingElement("name")` an `element` setting (`kind`, `id`,
  `ok`), for example the confirmation e-mail chosen in the studio.
- For labels, validation in the browser, spam protection, CAPTCHA and file fields use a
  [form definition](forms.md). The action shows it, the submit handles it:

  ```go
  tonkago.WithBrickController("callback", site.BrickController{
  	Action: func(c *site.BrickContext) (site.Vars, error) { return nil, c.Form(callbackForm) },
  	Submit: func(c *site.BrickFormContext) error { return c.Handle(callbackForm) },
  })
  ```

  The template then only needs `{{ .Form.Render }}`, or `Start`, `Field`, `Parts`,
  `Submit` and `End` for its own layout. `Start` already prints the hidden fields.
  A form in a snippet is not shown, because the page does not own that brick.
- Values, errors and flash appear only in the submitted brick. Two bricks of the
  same type on one page do not interfere with each other.
- Bundles supply brick controllers through `bundle.BrickControllerProvider`.
  Example: `newsletter-signup` in the newsletter bundle (double opt-in).
