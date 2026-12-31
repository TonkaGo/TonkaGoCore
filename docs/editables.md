# Editables

Editables are named fields in a page or email template that editors fill in Studio.
A template places them, Studio shows a matching control in the page, and the public
page contains only the content.

```html
<h1>{{ .Doc.Editable.Input "headline" (dict "placeholder" "Headline") }}</h1>
{{ .Doc.Editable.Wysiwyg "body" }}
{{ .Doc.Editable.Image "hero" (dict "thumbnail" "hero") }}
```

- The first argument is the name. It is unique per page and keeps its content when the template changes.
- Options follow as a `dict`. Lists are written with `slice`. All options are optional.
- An empty editable prints nothing for visitors.
- Changing the type of a name hides the stored content until the type matches again.

Every other function for templates is listed in the [function reference](function-reference.md).

## Overview

| Editable | Call | Use |
|---|---|---|
| [Input](#input) | `.Doc.Editable.Input "name"` | Single-line text |
| [Textarea](#textarea) | `.Doc.Editable.Textarea "name"` | Multi-line text |
| [WYSIWYG](#wysiwyg) | `.Doc.Editable.Wysiwyg "name"` | Formatted text |
| [Image](#image) | `.Doc.Editable.Image "name"` | Image with crop and hotspots |
| [Link](#link) | `.Doc.Editable.Link "name"` | Link to a page, a file or an address |
| [Select](#select) | `.Doc.Editable.Select "name"` | One choice for the template |
| [Multiselect](#multiselect) | `.Doc.Editable.Multiselect "name"` | Several choices |
| [Checkbox](#checkbox) | `.Doc.Editable.Checkbox "name"` | Yes or no |
| [Date](#date) | `.Doc.Editable.Date "name"` | Calendar date |
| [Numeric](#numeric) | `.Doc.Editable.Numeric "name"` | Number |
| [Table](#table) | `.Doc.Editable.Custom "core/table" "name"` | Rows and columns |
| [Video](#video) | `.Doc.Editable.Video "name"` | Video from the assets |
| [PDF](#pdf) | `.Doc.Editable.PDF "name"` | PDF from the assets |
| [Embed](#embed) | `.Doc.Editable.Embed "name"` | YouTube, Vimeo or Dailymotion |
| [Snippet](#snippet) | `.Doc.Editable.Snippet "name"` | Shared content |
| [Renderlet](#renderlet) | `.Doc.Editable.Renderlet "name"` | Another document or object |
| [Relation](#relation) | `.Doc.Editable.Relation "name"` | Reference to one element |
| [Relations](#relations) | `.Doc.Editable.Relations "name"` | References to several elements |
| [Block](#block) | `.Doc.Editable.Block "name"` | Repeated group of fields |
| [Area](#area) | `.Doc.Editable.Area "name"` | Bricks chosen by the editor |
| [AreaBrick](#areabrick) | `.Doc.Editable.AreaBrick "name" "type"` | One fixed brick, filled by the editor |
| [Brick](#brick) | `.Doc.Editable.Brick "type" (dict …)` | One fixed brick |
| [Own types](#own-types) | `.Doc.Editable.Custom "type" "name"` | Types of the project or a bundle |

`.Doc.Editable.Value "name"` reads the stored value without markup, for conditions and
your own output: the text of an Input, Textarea, WYSIWYG or Select field, true or false
of a Checkbox, the text of a Date, the number of a Numeric field and the list of a
Multiselect. It returns nothing for an empty field and for the other types. A
[controller](#reading-values-in-a-controller) can read every type.

Bricks use the same calls for their own fields, except Area, Block and Brick. There
`Value` returns the stored value of every field, for example
`(.Doc.Editable.Value "featured").checked`. See [bricks.md](bricks.md).

## Text

### Input

Single-line text, edited directly in the page.

```html
<h1>{{ .Doc.Editable.Input "headline" (dict "placeholder" "Headline") }}</h1>
```

| Option | Meaning |
|---|---|
| `placeholder` | Hint shown in Studio while the field is empty |

Stored as `{ "text": "Welcome" }`. Visitors see the escaped text in a `<span class="tonkago-editable-input">`.
Use `Value` for the bare text, for example inside an attribute.

### Textarea

Multi-line text, edited directly in the page.

```html
{{ .Doc.Editable.Textarea "intro" (dict "placeholder" "Introduction") }}
```

| Option | Meaning |
|---|---|
| `placeholder` | Hint shown in Studio while the field is empty |

Stored as `{ "text": "First line\nSecond line" }`.

### WYSIWYG

Formatted text. The toolbar appears next to the active field and is reachable with
Alt+F10. Escape returns to the text.

```html
{{ .Doc.Editable.Wysiwyg "body" (dict "toolbar" (slice "bold" "italic" "link" "internalLink")) }}
```

| Option | Meaning |
|---|---|
| `toolbar` | Visible buttons. Without it all are shown, an empty `(slice)` hides the toolbar |
| `placeholder` | Hint shown in Studio while the field is empty |

Buttons: `undo`, `redo`, `format`, `bold`, `italic`, `underline`, `strike`,
`alignLeft`, `alignCenter`, `alignRight`, `alignJustify`, `orderedList`,
`bulletList`, `outdent`, `indent`, `link`, `internalLink`, `unlink`, `copy`, `cut`,
`paste` and `clear`. `link` asks for an address, `internalLink` opens the element
selection. The order is fixed. An unknown name shows an error in Studio and the field
cannot be edited.

The option limits the buttons, not keyboard input or pasted content. The server
removes HTML that is not allowed in every case.

Stored as `{ "text": "<p>…</p>" }`.

#### Format templates

Additional formats are defined in `templates/site/wysiwyg-styles.json`:

```json
{
  "styles": [
    { "label": "Introduction", "tag": "p", "class": "tonkago-rte-lead" }
  ]
}
```

The class must start with `tonkago-rte-`, its CSS belongs in the theme. Allowed tags
are `p`, `h1` to `h6`, `blockquote` and `pre`. The file is checked and loaded when the
server starts. Other classes and inline styles are removed from the text.

## Image

Image from the assets with upload, crop, markers and hotspots.

```html
{{ .Doc.Editable.Image "hero" (dict "thumbnail" "hero" "imgAttributes" (dict "class" "hero" "loading" "lazy")) }}
```

| Option | Meaning |
|---|---|
| `thumbnail` | [Thumbnail configuration](assets.md#thumbnails) for the output |
| `title` | Hint on the empty drop area in Studio |
| `uploadPath`, `uploadFolderID` | Asset folder for uploads, `uploads` by default |
| `alt` | Alternative text |
| `imgAttributes`, `pictureAttributes`, `sourceAttributes` | Attributes as a `dict`, including `data-*` and `aria-*`. Addresses and event handlers are refused |
| `useDataSrc`, `disableImgTag` | Output for own lazy loading scripts |
| `imgCallback`, `pictureCallback`, `sourceCallback` | Go functions that change the attributes |

Stored as `{ "asset_id": "7", "alt": "…", "crop": …, "hotspots": …, "marker": … }`.
The original file never changes. Alternative text and title come from the asset
unless the field has its own.

`LinkedImage` prints the image wrapped in the target of a link field. Studio shows only
the image there, so place the link field next to it in edit mode:

```html
{{ .Doc.Editable.LinkedImage "teaser" "teaser_link" (dict "thumbnail" "card") }}
{{ if .Doc.Editmode }}{{ .Doc.Editable.Link "teaser_link" }}{{ end }}
```

Images of an object or a controller need no editable, see
[Asset functions](function-reference.md#assets). How the output is built is described
in [image-editable-implementation.md](image-editable-implementation.md).

## Link

Link with text and target. Editors pick a document or an asset, drag it from the tree
or type an address.

```html
{{ .Doc.Editable.Link "cta" (dict "class" "button") }}
```

| Option | Meaning |
|---|---|
| `class` | CSS class added to the class chosen by the editor |

Stored as `{ "target": "/contact", "label": "Contact", "title": "", "window": "_blank", "rel": "", "parameters": "", "anchor": "", "accesskey": "", "tabindex": "", "class": "" }`.
Allowed targets are local paths, `http(s)`, `mailto:` and `tel:`. A link without a
valid target prints nothing. A new window gets `rel="noopener"` unless the field sets
its own value.

`LinkData` returns the parts for your own markup:

```gotemplate
{{ if .Doc.Editmode }}
  {{ .Doc.Editable.Link "cta" }}
{{ else }}
  {{ $link := .Doc.Editable.LinkData "cta" }}
  {{ if not $link.Empty }}<a class="button" href="{{ $link.URL }}"{{ if $link.Blank }} target="_blank" rel="noopener"{{ end }}>{{ $link.Text }}</a>{{ end }}
{{ end }}
```

`LinkData` has `URL`, `Text`, `Title`, `Target`, `Blank`, `Rel`, `Params`, `Anchor`,
`AccessKey`, `TabIndex`, `Class` and `Empty`.

## Choices and values

### Select

One choice that controls the template. Visitors never see the field itself.

```html
{{ .Doc.Editable.Select "color" (dict "store" (slice (slice "light" "Light") (slice "dark" "Dark")) "defaultValue" "light") }}
<section class="is-{{ default "light" (.Doc.Editable.Value "color") }}">…</section>
```

| Option | Meaning |
|---|---|
| `store` | Pairs of value and label |
| `defaultValue` | Selected in Studio while nothing is stored |

Stored as `{ "text": "dark" }`. The default is not stored, so repeat it when reading
the value as shown above.

### Multiselect

Several choices.

```html
{{ if .Doc.Editmode }}
  {{ .Doc.Editable.Multiselect "topics" (dict "store" (slice (slice "hiking" "Hiking") (slice "food" "Food"))) }}
{{ end }}
<ul>{{ range .Doc.Editable.Value "topics" }}<li>{{ . }}</li>{{ end }}</ul>
```

| Option | Meaning |
|---|---|
| `store` | Pairs of value and label |

Stored as `{ "values": ["hiking", "food"] }`. Without the condition in the example
visitors see the values separated by spaces. A stored value that is no longer in
`store` stays selected until the editor removes it.

### Checkbox

Yes or no.

```html
{{ if .Doc.Editmode }}{{ .Doc.Editable.Checkbox "featured" }}{{ end }}
{{ if .Doc.Editable.Value "featured" }}<p class="badge">Featured</p>{{ end }}
```

No options. Stored as `{ "checked": true }`. Without the condition in the example
visitors see a disabled checkbox once the field has been saved.

### Date

Calendar date without a time.

```html
<time>{{ .Doc.Editable.Date "event_date" }}</time>
```

No options. Stored as `{ "value": "2027-03-15" }`. Visitors see the date in this form.
`.Doc.Editable.Value "event_date"` returns the same text, for example for a `datetime`
attribute.

### Numeric

Number with or without decimals.

```html
{{ .Doc.Editable.Numeric "seats" }}
{{ .Doc.Number (.Doc.Editable.Value "price") 2 }}
```

No options. Stored as `{ "value": 24 }`. The number is printed without separators. The
second line formats it in the language of the page.

### Table

Rows and columns of text, up to 100 each.

```html
{{ .Doc.Editable.Custom "core/table" "prices" }}
```

No options. Stored as `{ "data": [["Size", "Price"], ["S", "10"]] }`. Visitors see a
`<table class="tonkago-table">` without header cells. For your own markup read the rows
in a [controller](#reading-values-in-a-controller).

### Reading values in a controller

`c.Editable` returns the stored data of every type, as shown under "Stored as":

```go
func (Event) Show(c *site.Context) error {
	field := func(name string) map[string]any {
		raw, _ := c.Editable(name)
		data, _ := raw.(map[string]any)
		return data
	}
	return c.Render(site.Vars{
		"featured": field("featured")["checked"] == true,
		"prices":   field("prices")["data"],
	})
}
```

```html
{{ if .Doc.Editmode }}{{ .Doc.Editable.Custom "core/table" "prices" }}{{ end }}
<table>{{ range .Controller.prices }}<tr>{{ range . }}<td>{{ . }}</td>{{ end }}</tr>{{ end }}</table>
```

Numbers arrive as `json.Number`. See [controllers.md](controllers.md) for registering
the action.

## Media

### Video

Video from the assets.

```html
{{ .Doc.Editable.Video "trailer" }}
```

No options. Stored as `{ "asset_id": "12" }`. Visitors see a `<video>` element with
controls. The video thumbnail configuration `poster` supplies the still image and the
smaller versions, the original file is the fallback. For another configuration see
[Asset functions](function-reference.md#assets).

### PDF

PDF from the assets, shown in the page.

```html
{{ .Doc.Editable.PDF "brochure" }}
```

No options. Stored as `{ "asset_id": "15" }`. Visitors see an `<object>` with a height
of 400 pixels. For a download link use a [Link](#link) field.

### Embed

Player of a video service.

```html
{{ .Doc.Editable.Embed "film" }}
```

No options. Stored as `{ "url": "https://youtu.be/…" }`. Addresses of YouTube, Vimeo
and Dailymotion become a responsive 16:9 player, YouTube through
`youtube-nocookie.com`. Other addresses print nothing.

## Other content

### Snippet

Snippet document chosen by the editor of the page.

```html
{{ .Doc.Editable.Snippet "footer" }}
```

No options. Stored as `{ "document_id": "42" }`. Visitors see the published snippet. For
a snippet set by the template or a property see
[Shared snippets](template-helpers.md#shared-snippets).

### Renderlet

Another document or an object, rendered in place. Folders are refused.

```html
{{ .Doc.Editable.Renderlet "product_teaser" }}
```

No options. Stored as `{ "document_id": "42" }` or `{ "object_id": "7" }`. Visitors see
only published content.

### Relation

Reference to one document, asset or object. The field prints nothing itself. Place it
in edit mode and use the target in your own markup:

```gotemplate
{{ if .Doc.Editmode }}{{ .Doc.Editable.Custom "core/relation" "teaser" }}{{ end }}
{{ with .Doc.Editable.Relation "teaser" }}
  <a href="{{ .Path }}">{{ .Label }}</a>
{{ end }}
```

No options. Stored as `{ "value": { "type": "document", "id": 42 } }`. The target has
`Type`, `ID`, `Key`, `Path`, `Label`, `Published` and, depending on its type,
`Document`, `Asset` or `Object`. Folders and missing elements give no target.

### Relations

References to several elements in the order of the editor.

```gotemplate
{{ if .Doc.Editmode }}{{ .Doc.Editable.Custom "core/relations" "links" }}{{ end }}
<ul>{{ range .Doc.Editable.Relations "links" }}<li><a href="{{ .Path }}">{{ .Label }}</a></li>{{ end }}</ul>
```

No options. Stored as `{ "values": [{ "type": "document", "id": 42 }] }`. Each entry has
the fields described under [Relation](#relation).

## Structure

### Block

Group of fields that editors repeat and sort.

```gotemplate
{{ $films := .Doc.Editable.Block "films" (dict "label" "Film" "min" 1 "max" 12) }}
{{ $films.Controls }}
{{ range $films.Items }}
  {{ .Start }}
  {{ .Editable.Input "title" }}
  {{ .Editable.Video "video" }}
  {{ .End }}
{{ end }}
```

| Option | Meaning |
|---|---|
| `label` | Name of one item in Studio |
| `min`, `max` | Number of items Studio accepts for publishing |

Stored as `{ "items": ["b1", "b2"] }`. The fields of an item are stored separately, for
example as `films.b1.title`. The ID of an item stays the same when it is moved.

- Use `.Editable` of the item with plain names. Fields outside the block remain available as `$.Doc.Editable`.
- Keep `Controls`, `Start` and `End` in the template. They are empty for visitors.
- Blocks can be nested with `.Editable.Block "scenes"`. Areas cannot be placed in a block.
- The bounds must be whole numbers from zero, with `min` not above `max`. Items above a lowered `max` remain visible, and writes through the API are not checked.

### Area

Place where editors add bricks.

```html
{{ .Doc.Editable.Area "content" (dict "allowed" (slice "headline" "wysiwyg") "limit" 5) }}
```

| Option | Meaning |
|---|---|
| `allowed` | Keys of the bricks that can be added, all by default |
| `limit` | Highest number of bricks |
| `label` | Caption in Studio |

Stored under the name `areas:content` as `{ "bricks": [{ "id": "…", "type": "headline", "data": { … } }] }`.
See [Areas with rules](controllers.md#areas-with-rules).

### AreaBrick

One brick at a fixed place, filled by the editor.

```html
{{ .Doc.Editable.AreaBrick "hero" "headline" (dict "label" "Page title") }}
```

| Option | Meaning |
|---|---|
| `label` | Caption in Studio, by default the name of the brick |

Stored like an area, under the name `areas:hero`.

The first value is the name of the place, the second the key of the brick. Editors change
the content and the settings of the brick. They cannot add, move, copy or remove it.

- Give each place its own name. An `Area` and an `AreaBrick` with the same name share their content.
- Visitors get the output of the brick without an extra wrapper, and nothing while it is empty.
- When the template names another brick, the content of the earlier one stays stored but is not shown.

### Brick

One brick at a fixed place, filled by the template.

```html
{{ .Doc.Editable.Brick "image" (dict "asset_id" "7") }}
```

The `dict` contains the fields of the brick. Nothing is stored and editors cannot
change it in the page.

## Own types

A project or a bundle adds types in folders below `TONKAGO_EDITABLES_DIR`:

```text
<editables>/gallery/brick.json    {"key": "gallery", "label": "Gallery", "fields": [{"name": "ids", "type": "input"}]}
<editables>/gallery/render.html   <div class="gallery">{{ .ids }}</div>
```

```html
{{ .Doc.Editable.Custom "gallery" "impressions" }}
```

- `editor_kind` in the manifest selects the control in Studio.
- The template receives the stored values and `.editmode`.
- A type with a key such as `core/video` replaces the built-in one. `input`, `textarea`, `wysiwyg`, `image` and `link` are protected.
- An unknown type prints nothing for visitors.

`Custom` also places every built-in type: `.Doc.Editable.Custom "core/video" "trailer"`
is the same as `.Doc.Editable.Video "trailer"`. See [bundles.md](bundles.md).

A replacement for `core/multiselect` or `core/checkbox` must keep the elements Studio
works with in edit mode: `<select multiple data-tonkago-values="[…]">` and
`<input type="checkbox">`.

## Editing in Studio

- Text fields appear in the design of the page. A dashed line and the name show up on hover and focus.
- The eye button "Show Editables" outlines all fields with their names.
- Empty image, video and PDF fields are drop areas. A click opens the selection, assets can be dragged from the tree.
- The menu at the top right of a filled field offers search and clear. Images also have upload, crop, markers and hotspots, open and "In the tree".
- Snippet and Renderlet fields accept elements from the trees as well.
- The selection offers only elements that fit the field, for example only videos for a Video field.

To load styles only in this view see
[Load CSS only while editing](template-cookbook.md#load-css-only-while-editing).
