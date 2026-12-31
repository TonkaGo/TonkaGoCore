# Build a catalog and contact page

Work in the project checkout. A controller selects the data, the template
presents it and Studio editors fill in the editables and publish the page.

## Load CSS only while editing

Use `.Doc.Editmode` in the head of `templates/site/layout.html` to load
extra styles inside the Studio page editor. Place the conditional link
after your normal styles so the editor rules can override them.

```html
{{ .Doc.LayoutStyles "main" }}
{{ if .Doc.Editmode }}
  {{ .Doc.LayoutStyles "editables" "no-brick-css" }}
{{ end }}
```

The Skeleton has separate SCSS sources in `frontend/default`. The Vite
entry `main.js` imports `template.scss` for public pages and previews.
`editables.js` imports `editables.scss` for Studio. `email.scss` is a
standalone input consumed by the [email build](emails.md#optional-foundation-inky-v2-templates).
Only the first two entries use layout helpers. The extra helper skips
brick styles already emitted by the main entry. Keep secrets out of all
frontend files since an editor-only link still has a public URL.

Run `bun run build:layout` in `frontend/` and restart a local
server, or rebuild the installed Compose service. Vite writes
`frontend/dist/.vite/manifest.json`. The server copies the hashed
assets when it starts and activates `manifest.json` under the data directory's `static`
folder. The renderer resolves the active site key first, then `default`.
See the [Skeleton frontend guide](https://github.com/TonkaGo/skeleton/blob/master/docs/frontend.md).

For example, make a header image editable fill its container when the
image inside it is absolutely positioned. The cover needs a defined
height, minimum height or aspect ratio.

```css
.cover {
  display: grid;
  grid-template: minmax(0, 1fr) / minmax(0, 1fr);
}
.cover > [data-tonkago-editable="cover"] {
  outline: 2px dashed #986118;
  outline-offset: -2px;
}
```

Replace `cover` with your own class and editable name. These rules
affect the page inside the editor. They do not style the Studio sidebar
or the administration menus.

If the theme also has `site/assets/theme.css`, both helpers include it.
Use the SCSS entry for shared styles to avoid duplicate links.

Check the network panel in the editor and in a public tab. Only the
editor should request the dedicated CSS file.

## Lists, loops and conditions

Start in `templates/site/documents/catalog.html`. Build a list with `slice`
and a map with `dict`. In `range` the index starts at zero and the dot
becomes the current item. `$` still points to the original page.

```html
{{ $labels := dict "new" "New arrivals" "sale" "Special offers" }}
{{ $keys := slice "new" "sale" "all" }}
<ul>
{{ range $i, $key := $keys }}
  <li>Item {{ $i }}.
    {{ if eq $key "new" }}{{ index $labels $key }}
    {{ else if eq $key "sale" }}{{ index $labels $key }}
    {{ else }}All products{{ end }}
  </li>
{{ else }}<li>No categories</li>{{ end }}
</ul>
```

Go templates have no `switch` action. Use the `if`, `else if`, `else` chain
above or a Go `switch` in the controller. `with` changes the dot when a
value is present. Combine tests with `and`, `or` and `not`. Compare with
`eq`, `ne`, `lt`, `le`, `gt` and `ge`. Check `len` before indexing a list.
`break` stops a loop and `continue` skips an item.
See [global functions](template-helpers.md#global-template-functions)
and [editables](editables.md).

## Create a controller

Create `controllers/catalog.go`. Prepare a product class with `category`
and `name` fields. Replace 42 with the product folder ID for this site.
Keep that scope in project configuration. Only direct children match this filter.

```go
package controllers

import (
    "github.com/TonkaGo/TonkaGoCore/site"
    "github.com/TonkaGo/TonkaGoCore/site/pager"
)

type Store struct{ site.Controller }

func (Store) Catalog(c *site.Context) error {
    if c.Objects == nil { return c.NotFound() }
    folder := int64(42)
    filter := site.ObjectFilter{
        ClassKey: "product", ParentID: &folder,
        Page: pager.PageFrom(c.Query, "page"), PerPage: 12,
    }
    switch category := c.Query.Get("category"); category {
    case "new", "sale":
        filter.Fields = []site.ObjectCondition{{Field: "category", Value: category}}
    case "":
        // All categories in this folder.
    default:
        return c.NotFound()
    }
    result, err := c.Objects.List(c.Context, filter)
    if err != nil { return err }
    if filter.Page > 1 && filter.Page > result.Pages { return c.NotFound() }
    if root := c.Tree.Documents.Property("menu_root"); root != nil {
        c.Set("links", c.Tree.Documents.Children(root.ID, site.TreeOptions{Navigation: true}))
    }
    return c.Render(site.Vars{
        "products": result.Items,
        "pages": c.Pager(result.Total, filter.PerPage),
    })
}
```

Import your controllers package in `cmd/tonkago/main.go`. Pass
`tonkago.WithSiteActions("shop", controllers.Store{})` to `tonkago.Run`,
replacing `shop` with the site's key. Rebuild and select `store.catalog`
in the page settings. Choose a document for [the menu_root property](properties.md).
A missing reference leaves the menu empty. For one product use
`c.Objects.ByPath(c.Context, "/products/chair")` or `c.Objects.ByID(c.Context, id)`.
Handle errors and missing results. Check class and site folder before displaying
a visitor-selected ID. See [controllers](controllers.md) and [sorting](trees.md).

## Render the result

Replace the fixed list in `catalog.html` with this template. For a shared
layout see [layout per page](controllers.md#layout-per-page).

```html
<h1>{{ .Doc.Editable.Input "headline" }}</h1>
{{ with .Controller.links }}
<nav>{{ range . }}{{ if .URL }}<a href="{{ .URL }}">{{ .Label }}</a>{{ end }}{{ end }}</nav>
{{ end }}
<form method="get">
  <button name="category" value="new">New arrivals</button>
  <button name="category" value="sale">Special offers</button>
</form>
<ul>
{{ range .Controller.products }}
  <li>{{ index .Data "name" | default .Key }}</li>
{{ else }}<li>No products found</li>{{ end }}
</ul>
{{ with .Controller.pages }}{{ if .Show }}{{ .Render }}{{ end }}{{ end }}
```

Try `?category=new&page=2` with 13 published matches. The pager retains
the category. A new filter starts at page one. Use the same page size for
the listing and pager. Keep personalized results out of shared caches.

## Create a draft object and send a receipt

Create a `lead` class with text fields `name` and `email`. Create a published
Email document at `/emails/receipt` and a page at `/thanks`. Use a
[test mailbox](emails.md). Save this as `controllers/contact.go`.

```go
package controllers

import (
    "github.com/TonkaGo/TonkaGoCore/site"
    "github.com/TonkaGo/TonkaGoCore/site/form"
)

type Contact struct{ site.Controller }

func inquiry() *form.Definition {
    return form.New("inquiry").
        Text("name", form.Required(), form.MaxLen(100)).
        Email("email", form.Required()).
        Captcha().
        SaveObject("lead", "/Shop/Leads/{year}").
        Mail(form.Mail{Document: "/emails/receipt", ToField: "email"}).
        Redirect("/thanks")
}

func (Contact) Contact(c *site.Context) error { return c.Form(inquiry()) }
func (Contact) ContactSubmit(c *site.FormContext) error { return c.Handle(inquiry()) }
```

Register both with `tonkago.WithSiteActions("shop", controllers.Store{}, controllers.Contact{})`.
Use `{{ .Form.Render }}` in `templates/site/documents/contact.html` and
select `contact.contact`. Set `TONKAGO_CAPTCHA_PROVIDER=recaptcha-v3`
and the matching site key and server secret in [CAPTCHA settings](forms.md#captcha).
Keep the secret on the server. When rendering fields individually include
`.Form.Start` and `.Form.End`. Restrict the lead folder to authorized staff.
Form writes use system access. Set class, folder and publication policy in trusted code.

Create `templates/site/emails/receipt.html` and assign it to the Email document.

```html
<h1>{{ .Doc.Editable.Input "heading" }}</h1>
<p>Thank you, {{ .Data.name }}.</p>
{{ .Doc.Editable.Wysiwyg "message" }}
```

In Studio enter a subject and sender, fill both editables and publish.
In editor text use `{{ name }}`. In the template use `{{ .Data.name }}`.
Try an invalid address and then a valid submission. Check the draft,
[email log](emails.md#email-log) and test mailbox separately.
For attachments and multi-step processing see [forms](forms.md).
