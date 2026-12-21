# Routes (named URLs)

A **route** is a fixed URL with placeholders, for example
`/shop/{category}/{id}`. You create it in the studio under
**Maintenance → Routes** (`/admin/routes`). It points to

- a **document** (its template and controller render the page) or
- a **controller and/or a view**, with **no document** in the backend at all.

Use routes for shops, lists and detail pages, where a thousand pages look the
same and only the data changes. You do not need to create a dynamic document
per product. The template builds links with the **name** of the route. When the URL changes, you change it in one place.

## Create a route

| Field | Meaning |
|---|---|
| Name | Key of the route (`a-z 0-9 _ . -`), unique per site. The template builds the link with it. |
| URL pattern | Path with placeholders (see below). |
| Variables | Optional, comma separated, **capture groups**: the pattern is then a regular expression, and each group `( … )` gets a name in order. |
| Reverse pattern | Only with variables: the template that links are built from, e.g. `/shop/%category/%id`. |
| Target | **Controller / view (no document)** or **Document**. |
| Controller | Key of a registered page controller (`<controller>.<action>`, see [controllers.md](controllers.md)), e.g. `shop.product`. Empty = only the view. |
| View (template) | Relative path of the template, e.g. `site/shop/product.html`. Empty = the default of the controller (`site/documents/<action>.html`). A view set here wins over the controller. |
| Site | One site or **All sites**. A route of the current site beats a global route with the same name. |
| Priority | Higher first. On a tie the route of the site wins, then the older one. |

### Patterns with placeholders (default)

```
/news/{id}                       one segment, everything except /
/shop/{category}/{id:[0-9]+}     with its own expression for the placeholder
/archive/{year:[0-9]{4}}/{slug}
```

- A placeholder matches **one** path segment, unless an expression says otherwise
  (`{path:.+}` also accepts slashes).
- Each name occurs once. A trailing `/` in the request does not matter.
- The same pattern serves to **match** the URL and to **build** links. A value that does not match the
  expression (`{id:[0-9]+}` with `abc`) causes an error while building instead of a broken link.

### Regular expression, variables and reverse pattern

```
URL pattern:     /shop/([a-z-]+)/(\d+)
Variables:       category,id
Reverse pattern: /shop/%category/%id
```

The pattern is read as a regular expression (without `^`/`$` it is anchored to the whole path). The
number of groups must match the list of variables. `%name` and `{name}` are equivalent in the reverse
pattern. Without a reverse pattern the route matches requests, but `Route` cannot build links for it.

## In the controller: the placeholder values

The values arrive like query parameters: `?id=5` and `/shop/shoes/5` are the same for the controller.
Visitors cannot override them with the query, the URL values win.

```go
type Shop struct{ site.Controller }

// key "shop.product", view site/documents/product.html (or the view of the route)
func (Shop) Product(c *site.Context) error {
	id := c.ParamInt("id")          // int64, 0 when missing or invalid
	if id == 0 {
		return c.NotFound()
	}
	item, err := c.Objects.ByID(c, id) // load the object
	if err != nil || item == nil {
		return c.NotFound()
	}
	return c.Render(site.Vars{
		"product":  item,
		"category": c.Param("category"),
	})
}
```

Register it like any action controller: `tonkago.WithActions(controllers.Shop{})`. Everything in
`c.Render(site.Vars{…})` is available in the template as `.Controller.<name>`. With
`c.Status(…)`, `c.Redirect(…)` or `c.NotFound()` the controller decides about the response, as with a
document.

## In the template

```gotemplate
{{/* link to a route: dict, object or single value */}}
<a href="{{ .Doc.Route "shop_product" (dict "category" "shoes" "id" 42) }}">…</a>
<a href="{{ .Doc.Route "shop_product" $product }}">…</a>   {{/* object: {id}, {key}, {path} */}}
<a href="{{ .Doc.Route "news_detail" 5 }}">…</a>            {{/* single value → {id} */}}
{{ .Doc.RouteURL "shop_product" (dict "category" "shoes" "id" 42) }} {{/* absolute, with domain */}}
```

- When a value in the dict is an **object** (`ObjectEntry`, asset, document), its ID counts.
- When the second parameter is an object instead of a dict, it fills `{id}`, `{key}` and `{path}`.
- When a value is missing or does not match the expression, rendering stops with a clear error. This way you
  notice a wrong link during development.

On the page itself (view of the route or document template):

| Call | Result |
|---|---|
| `.Doc.RouteName` | name of the matching route, `""` for a normal document URL |
| `.Doc.RouteParam "id"` | one placeholder value |
| `.Doc.RouteParams` | all values (map) |
| `.Doc.Query "q"` | one query parameter of the request |
| `.Controller.<name>` | values from `c.Render(site.Vars{…})` |

You can also load the objects in the template: `{{ with .Doc.Object.ByID (.Doc.RouteParam "id") }}{{ .Data.title }}{{ end }}`.
Images of the object: `{{ .Doc.Asset.Image .Data.image "card" }}` ([template-helpers.md](template-helpers.md)).

## Example: a shop without documents

1. Create the controller `shop.product` and the view `site/documents/product.html` (see above).
2. Create the route: name `shop_product`, pattern `/shop/{category}/{id:[0-9]+}`, controller `shop.product`.
3. The list (on a normal document):

```gotemplate
{{ $list := .Doc.Object.List "product" (dict "per_page" 12) }}
{{ range $list.Items }}
  <a href="{{ $.Doc.Route "shop_product" (dict "category" .Data.category "id" .ID) }}">
    {{ $.Doc.Asset.Image .Data.image "card" (dict "alt" .Data.title) }}
    <h3>{{ .Data.title }}</h3>
  </a>
{{ end }}
{{ $list.Pager.Render }}
```

`/shop/shoes/42` renders the controller `shop.product` with the layout of the site. There is no document for
it in the backend.

## Behavior

- **Order:** redirects first, then routes, then documents. A route covers a document at the same URL.
- **Without a document** the page is a virtual, published page with the path of the request. Its language is
  the default language of the site; navigation and layout come from the site. There are no editables, the
  content comes from the controller.
- **With a document**, its template and controller render under the URL of the route. The placeholders are
  also available as query parameters.
- **Cache:** responses of routes are stored neither in the SSR cache nor as a static file (the request carries
  the values as a query).
- **Several sites:** a route applies to the chosen site or to all sites. Links use the route of the current
  site, otherwise the global one.
- **Rights:** the studio requires `settings.manage`. Saving checks the pattern, the names, the view path (only
  relative `.html` paths, no `..`) and whether the target document exists. A duplicate name returns `409`.
- Routes are cached for up to 15 seconds. Changes made in the studio apply immediately.

## API

`GET/POST /admin/api/v1/routes`, `PUT/DELETE /admin/api/v1/routes/{id}` (right `settings.manage`). Fields:
`site_id`, `name`, `pattern`, `variables`, `reverse`, `document_id`, `controller`, `view`, `priority`.
