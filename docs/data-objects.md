# Data objects and classes

Recurring content such as products, people or events is stored as **objects**. A
**class** defines which fields they have. Objects live in their own tree, have
versions and are published like pages.

**Contents:** [Create a class](#create-a-class) · [Field types](#field-types) ·
[Field options](#field-options) · [In templates](#in-templates) ·
[In Go](#in-go) · [CSV](#csv-import-and-export) · [Limits](#good-to-know)

## Browsing large object lists

The Studio shows 25 entries per page by default and supports up to 100.
Both the total and the page contents respect workspace rights. An inherited
object also requires access to the parents that supply its values.

For fast browsing, use the folder, class and publication filters and sort by
key, ID, path, class, publication status or creation and modification time.
Without a text search, the Core selects the page before loading working
versions and inherited field values. Restricted accounts still require path
checks across candidate rows. Equal sort values use the object ID as a
stable tie-breaker.

Text search and sorting by a custom field can take longer because the
result depends on draft and inherited values. A child can match text
inherited from a parent outside the selected folder or with a different
publication status. Only matching objects within the selected scope appear.

## Create a class

**Administration → Structure → Classes**: enter a name, add fields with a right
click and drag them into order. You need the right **Klassen verwalten** (manage
classes).

The export of a class is JSON, and you can import it into another project. This is
what the definition looks like:

```json
{
  "fields": [
    { "name": "title", "type": "input", "title": "Title", "required": true, "localized": true },
    { "name": "sku", "type": "input", "title": "Article number", "locked": true },
    { "name": "tags", "type": "multiselect", "title": "Tags", "options": ["wood", "modern"] },
    { "name": "price", "type": "number", "title": "Price", "width": "half" },
    { "name": "status", "type": "select", "title": "Status", "options": ["new", "active", "archive"] },
    { "name": "image", "type": "asset", "title": "Image", "allowed_asset_types": ["image"] },
    { "name": "related", "type": "relations", "title": "Goes well with", "max_items": 4 }
  ]
}
```

- **Key:** templates and Go address a class by its key. That is the name in lower
  case: class `Product`, key `product`.
- **Names** start with a letter and contain only letters, digits and `_`.
- **Reserved** are `id`, `parent_id`, `key`, `path`, `type`, `class_id`,
  `published`, `data`, `sort_index`, `created_by`, `created_at`, `updated_at`.
- When you change a class, the studio warns you if existing data would be lost, for
  example when you remove a field.

## Field types

### Text

| Type | Content | Stored as |
|---|---|---|
| `input` | single line | text |
| `textarea` | multiple lines | text |
| `wysiwyg` | formatted, HTML is sanitized | HTML |
| `urlslug` | lower-case letters, digits, hyphens, up to 200 characters | `my-product` |
| `password` | hidden input | text, **not encrypted**; hashing is up to your code |

### Numbers

| Type | Content | Stored as |
|---|---|---|
| `number` | integer or decimal number | `12.5` |
| `slider` | value in a range, options `[min, max, step]` | `40` |
| `quantityvalue` | measured value with a unit | `{"value": 1.5, "unit": "kg"}` |

### Selection

| Type | Content | Stored as |
|---|---|---|
| `checkbox` | yes/no | `true` |
| `select` | one value from `options` | `"active"` |
| `multiselect` | several values from `options` | `["red", "blue"]` |

### Date and time

| Type | Stored as |
|---|---|
| `date` | `"2026-12-24"` |
| `datetime` | date with time |
| `time` | time |
| `daterange` | `{"from": "2026-01-01", "to": "2026-01-31"}` |

### Media, references, structure

| Type | Content | Stored as |
|---|---|---|
| `asset` | one file | ID |
| `assets` | several files | list of IDs |
| `relation` | an object, document or asset | reference |
| `relations` | several of them | list of references |
| `link` | URL, internal path, `mailto:` or `tel:` | text |
| `fieldcollection` | repeatable groups of fields, `options` names the allowed ones | `[{"type": "…", "data": {…}}]` |

### Places, languages, contacts, other

| Type | Content | Stored as |
|---|---|---|
| `country`, `countries` | country or countries | `"CH"`, `["CH", "DE"]` |
| `language`, `languages` | language or languages | `"de"` |
| `firstname`, `lastname`, `email`, `gender` | contact data | text |
| `newsletteractive`, `newsletterconfirmed` | newsletter status; only the confirmation link sets the confirmation | `true` |
| `color` | color with opacity | `"rgba(184, 104, 40, 1)"` |

Bundles can add their own types, see
[bundles.md](bundles.md#custom-object-field-types).

## Field options

| Option | Effect |
|---|---|
| `title`, `tooltip` | label and help text |
| `required` | required field |
| `localized` | separate value per language, stored as `{"de": "…", "en": "…"}` |
| `locked` | read-only in the studio, see [class-fields.md](class-fields.md) |
| `options` | values for `select`, `multiselect`, `slider`, `fieldcollection` |
| `options_provider` | central list instead of fixed `options` (**Structure → Select options**) |
| `allowed_classes`, `allowed`, `allowed_asset_types`, `allowed_document_types` | what can be chosen in relations and assets |
| `max_items` | at most this many entries in `assets` and `relations` |
| `min`, `max` | smallest and largest value of a `number` |
| `min_length`, `max_length` | number of characters in `input` and `textarea` |
| `pattern` | regular expression ([Go syntax](https://pkg.go.dev/regexp/syntax), at most 200 characters) that the whole text of an `input` or `textarea` must match |
| `completeness` | counts for the completeness, see below; required fields always count |
| `width` | `half` or `third` to put several fields side by side |

### Rules

`min`, `max`, `min_length`, `max_length` and `pattern` work like `required`: they
are checked when an object is published. Drafts can always be saved, so a new rule
does not block existing objects. An object that is already published stays online
until somebody publishes it again. Empty values break no rule; combine a rule with
`required` when the field must have a value. Localized fields are checked in every
language that has a value.

```json
{ "name": "sku", "type": "input", "required": true, "pattern": "[A-Z]{2}-[0-9]+" }
```

### Completeness

Open the status icon beside the language picker in the object footer. A green check means all scored languages are complete. A warning indicates missing or invalid fields. The panel shows saved values. Save changes to update the score. Press Escape or click outside to close. Objects without a language picker show the icon beside the path. Objects without a score omit it.

The object editor shows for each active language how many of the counted fields have
a valid value, and lists the fields that are empty or break a rule. The object list
has a **Completeness** column for the chosen language. Fields without languages count
in every language. Fields inside a field collection do not count separately. For
objects that inherit values, the inherited value counts.

The API returns the details as `completeness` in `GET /objects/{id}` and the percent
per language in `GET /objects/grid`.

## In templates

Only **published** objects appear.

```html
{{/* list with filter, sorting and page numbers */}}
{{ $list := .Doc.Object.List "product" (dict
     "status" "active" "title__like" "chair" "order" "title asc" "per_page" 12) }}
{{ range $list.Items }}
  <h3>{{ .Localized "title" }}</h3>
  <p>{{ $.Doc.Money .Data.price "CHF" }}</p>
{{ end }}
{{ $list.Pager.Render }}

{{/* a single object */}}
{{ with .Doc.Object.ByPath "/products/chair-1" }}{{ .Data.sku }}{{ end }}
```

- `field` filters by exactly this value, `field__like` searches in the text.
- `order` is a field with `asc` or `desc`. `id`, `key`, `path` and `updated_at` work
  too; `id desc` shows the most recently created objects first.
- Fields are sorted **as text**. Dates work, numbers do not: `1000` comes before
  `449`. Sort such lists in a [controller](controllers.md).
- At most 100 entries per page.
- Text is escaped. WYSIWYG fields need a function of your own to print them as HTML,
  see [Getting started](getting-started.md#5-a-detail-page-through-a-route).
- `.Localized "title"` uses the language of the page and, if needed, the fallback
  language. For localized fields, `.Data.title` is the whole list of languages.
- All options: [template-helpers.md](template-helpers.md).

## In Go

In a page controller, `c.Objects` is available for reading:

```go
page, err := c.Objects.List(c, site.ObjectFilter{
	ClassKey: "product",
	Fields:   []site.ObjectCondition{{Field: "status", Value: "active"}},
	Order:    "title asc",
	Page:     1,
	PerPage:  12,
})
```

In a form controller you can also write:

```go
folder, err := c.Objects.EnsureFolder(c, "/inquiries")
if err != nil {
	return err
}
key, err := c.Objects.UniqueKey(c, &folder, "inquiry")
if err != nil {
	return err
}
_, err = c.Objects.Create(c, site.NewObject{
	ParentID: &folder, Key: key, ClassKey: "inquiry",
	Data: map[string]any{"email": c.Field("email")},
})
```

Other methods: `ByID`, `ByPath`, `Update`, `Publish`, `Unpublish`, `Delete` (moves
to the recycle bin). Without `Published: true` a new object stays unpublished. The
core checks the values against the class. Which classes and entries your code
touches is your own responsibility.

[Forms](forms.md#create-an-object) are easier: there you only define which form
field belongs to which object field.

## Filter and edit several objects

**Filter** in the object list narrows the rows by class, publication state,
tag and up to ten field conditions. All criteria must match. Conditions on
a localized field apply to the chosen language. Inherited values count like
own values. Password fields cannot be filtered. The CSV export uses the
same filter.

Enter a name and choose **Save filter** to keep the criteria in your
profile, with up to 50 filters per list. Saving under an existing name
replaces that filter. A saved filter holds only criteria, so it never shows
more than your permissions allow.

Select rows and choose **Edit** to change them together: set a field, add
or remove a tag, publish or unpublish. Setting a field needs a class in the
list and covers text, number, checkbox, select and date fields. For a
localized field only the chosen language changes. Each object is checked
like a single edit, including permissions, write protection, locked fields,
class rules and hooks, and gets its own version. If some objects fail, the
others keep their change and the message names the failed ones.

The API offers the same functions:

| Request | Purpose |
| --- | --- |
| `GET /objects/grid?class=product&tag=4&conditions=[…]` | Filtered page. A condition is `{"field":"price","op":"min","value":"10"}`, with `language` for localized fields. |
| `POST /objects/bulk` | One change for up to 100 `ids`, with `action` `set`, `publish`, `unpublish`, `add_tag` or `remove_tag`. Answers `done` and `failures`. |
| `GET`, `POST /auth/me/grid-filters`, `DELETE /auth/me/grid-filters/{id}` | Your saved filters. |

Operators are `contains`, `equals`, `not_equals`, `min`, `max`, `empty` and
`not_empty`, depending on the field type. URL-encode `conditions`.

## CSV import and export

Both are in the toolbar of the object table. The export contains the filtered
entries with the chosen columns.

```csv
key;parent_path;published;title.de;title.en;price;tags
chair-1;/products;true;Stuhl;Chair;129.90;wood|modern
table-1;/products;false;Tisch;Table;449;wood
```

| Column | Meaning |
|---|---|
| `key` | key of the new object |
| `id` | changes the object with this ID; without `id` the row creates a new one |
| `parent_path`, `published` | optional; the folder must already exist |
| `field` | value of the field |
| `field.<language>` | value of a localized field |

The separator is a comma or a semicolon, the file is UTF-8. Multiple values of a
`multiselect` are separated by `|`. Empty cells are skipped. The export puts
an apostrophe before a text that a spreadsheet would run as a formula, the import
removes it. Every row goes through
the same checks as in the studio. Faulty rows are reported, the others are imported.

## Good to know

- **Images and files:** only what a template or controller outputs is public. The
  page then contains a signed link, for example from `.Doc.Asset.URL` or
  `c.AssetURL`. The other files of the object stay blocked. See
  [assets.md](assets.md#files-of-data-objects).
- **Versions:** every save creates one. Saving the same content does not create a
  new one. Retention: [documents.md](documents.md#versions).
- **Editing at the same time:** whoever saves an outdated state gets a conflict
  instead of overwriting the changes of others.
- **Inheritance** between objects is experimental and off by default. You turn it
  on per class with **Allow object inheritance** (`allow_inheritance`). An object
  that you create below an object of the same class then inherits its values.
