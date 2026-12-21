# Reading documents, assets and objects

Use `.Doc.Tree.Documents`, `.Doc.Tree.Assets` or `.Doc.Tree.Objects` in a
page or brick template. The same readers are available on `c.Tree` in page
and brick actions and on `request.Tree` in a document controller. Bundles
can use these public `site` types without importing internal packages.
Readers belong to one render. Never store them in global variables.

## Build a menu from a property

Create a document reference property called `menu_root`. Select a published
page or folder on this site. Enable inheritance if pages below it should
use the same menu. This example sorts the first level alphabetically.

```html
{{ with .Doc.Tree.Documents.Property "menu_root" }}
  {{ $options := $.Doc.TreeOptions "label" false 20 "" true }}
  {{ with $.Doc.Tree.Documents.Children .ID $options }}
    <nav>
      {{ range . }}<a href="{{ .URL }}">{{ .Label }}</a>{{ end }}
    </nav>
  {{ end }}
{{ end }}
```

The menu is omitted for an unresolved root or empty list. Use `.URL` for
links. For a page mounted at `/sites/shop`, a child at `/sites/shop/about`
has the URL `/about`. `.Path` is always the internal tree path.
Use `.Navigation` for the built-in nested menu with active states.

## Reader methods

| Call | Result |
| --- | --- |
| `ByID(id)` | One visible node by positive int64 ID |
| `ByPath(path)` | One visible node by absolute internal path |
| `Property(key)` | Resolve a reference on the current document and check its type and visibility |
| `Parent(id)` | Visible parent inside the tree boundary |
| `Children(id)` | Direct children, including folders |
| `Descendants(id)` | Flat breadth-first traversal, excluding the starting node |
| `HasChildren(id)` | Whether at least one direct child matches |
| `Siblings(id)` | Other children of the same visible parent, excluding the selected node |

Single lookups return nil when unavailable. Use `with` in templates and
check for nil in Go. Lists are empty for unavailable roots. A failed read
inside a traversal can omit a branch. The traversal skips cycles and visits
at most 1,000 distinct child nodes, including rows excluded by type.
Top-level nodes without a parent have no siblings in this API.

Each `site.TreeNode` exposes `ID`, `ParentID` (zero at the root), `Key`,
`Path`, `Type`, `Label`, `URL`, `Published` and `NavHidden`. Document labels
prefer navigation name, SEO title, then key. Assets use the filename and
objects use the key. Assets have no publication flag. Object nodes expose
metadata only. Use `.Doc.Object.List` or `c.Objects.List` for class fields,
pagination and data filtering.

## Optional sorting and filtering

Children, Descendants, Siblings and HasChildren accept one optional
`site.TreeOptions`. In templates use `.Doc.TreeOptions order descending limit type navigation`.

| Option | Meaning |
| --- | --- |
| `Sort` | Empty preserves CMS order. Choose `key`, `label`, `path` or numeric `id`. Unknown names preserve order. |
| `Descending` | Set true for descending order or to reverse the default order with an empty sort key. |
| `Limit` | Maximum results, default and ceiling 1,000. |
| `Type` | Exact node type, e.g. `image`, `folder`, `document` or `object`. Empty accepts all. |
| `Navigation` | Documents only. Skip hidden and unpublished branches and return clickable nodes only. |

Sorting applies within each sibling group before taking results. Equal
values retain CMS order. Key and label comparisons ignore case and use
Unicode lowercase rather than locale-specific collation. Type filters
still descend through folders. Use Descendants to include their contents.

```html
{{ with .Doc.Tree.Assets.Property "gallery" }}
  {{ range $.Doc.Tree.Assets.Descendants .ID ($.Doc.TreeOptions "key" false 12 "image" false) }}
    <img src="{{ .URL }}" alt="{{ .Label }}" loading="lazy">
  {{ end }}
{{ end }}
{{ with .Doc.Tree.Objects.ByPath "/products" }}
  {{ range $.Doc.Tree.Objects.Children .ID }}
    <p>{{ .Label }}</p>
  {{ end }}
{{ end }}
```

## Page action

```go
func Menu(c *site.Context) error {
    docs := c.Tree.Documents
    if root := docs.Property("menu_root"); root != nil {
        c.Set("menu", docs.Children(root.ID, site.TreeOptions{
            Sort: "label", Limit: 20, Navigation: true,
        }))
    }
    return nil
}
```

Loop over `.Controller.menu` in the page template. A brick action can use
`c.Tree` the same way and return the list in `site.Vars` for `.Action`.
For a simple menu prefer the template example so the page remains eligible
for [HTML caching](deployment.md).

## Replacing project helpers

A project helper that simply lists children can usually be replaced by
`{{ .Doc.Tree.Documents.Children .ID }}` when the current template
scope provides both `.Doc` and the parent ID as `.ID`. For a custom menu use the property example
above. Check whether the old helper also applied business rules, active
states, language filters or a custom return format. Keep those rules in
the page action or a shared template. Migrate all callers before removing
a registered helper, including site overrides and brick templates.

Keep pure formatting functions and unrelated service lookups separate.
Never capture one visitor's tree reader in a global template function.

## Visibility and cost

Document lookups stay within the current site ID and configured root.
Public reads require published documents and objects. Asset folders and
object trees follow the existing shared CMS model. Public files require
a public reference. Preview uses the caller's workspace rights. Listing
requires list access and returned rows require view access. A preview may
include drafts, while navigation mode omits them. Internal document links
outside the site, unavailable targets and cycles have no clickable URL.

Only used readers perform lookups. Deep trees can still read each branch
and validate file references individually. The limit bounds output, not
the database work for one large folder. If you need the list itself, use
`with` on Children to avoid a separate HasChildren call. For static HTML,
[dependency checks](performance.md#html-cache-dependencies) cover tree
reads, including empty listings. A list can be invalidated by a change
elsewhere in the same collection.
