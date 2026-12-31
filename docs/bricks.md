# Bricks

A **Brick** is a block of content that editors insert into a page: image, gallery, citation, registration form. It consists of a folder with a description and a template. Go code is not required.

This page runs through your own Brick. The full reference with all template values, Brick actions and forms is in [controllers.md](controllers.md#bricks).

## Install a project brick

Ready-made bricks come from [TonkaGoBricks](https://github.com/TonkaGo/TonkaGoBricks).
The [project tool](project-tool.md#bricks) copies them to the `bricks/` folder of
your project and updates them later:

```bash
tonkago bricks add image gallery
bash scripts/update.sh
```

For a brick of your own, create a folder next to them, for example `bricks/quote`.
The image of the project contains the whole `bricks/` folder. If a brick is missing
in Studio, check the list of allowed bricks of the area and the [log](#reloading).

## Structure

```
bricks/                   # TONKAGO_BRICKS_DIR
  quote/
    brick.json            # Description, required
    render.html           # Template, required
    quote.css             # Optional
    quote.js              # Optional
```

The key (`key`) consists of lowercase letters, digits, `-` and `_` and corresponds to the folder name.

## Example brick

`brick.json`

```json
{
  "key": "quote",
  "label": "Quote",
  "icon": "format_quote",
  "category": "text",
  "description": "Quotation with author and portrait.",
  "fields": [
    { "name": "text", "type": "textarea", "label": "Text" },
    { "name": "author", "type": "input", "label": "Author" },
    { "name": "asset_id", "type": "asset", "label": "Portrait", "allowed_asset_types": ["image"] }
  ],
  "settings": [
    { "name": "align", "type": "select", "label": "Alignment", "options": [
      { "value": "left", "label": "Left" },
      { "value": "center", "label": "Center" }
    ] }
  ],
  "css": ["quote.css"],
  "translations": {
    "de": {
      "label": "Zitat",
      "fields.author.label": "Autor",
      "settings.align.label": "Ausrichtung",
      "settings.align.options.center.label": "Zentriert"
    }
  }
}
```

`render.html`

```html
<figure class="quote quote--{{ or .align "left" }}">
  {{ .Doc.Editable.Image "asset_id" (dict "thumbnail" "card") }}
  <blockquote>{{ .Doc.Editable.Textarea "text" }}</blockquote>
  <figcaption>{{ .Doc.Editable.Input "author" }}</figcaption>
</figure>
```

`quote.css`

```css
.quote { margin: 2rem 0; }
.quote--center { text-align: center; }
```

Fields output with `.Doc.Editable.…` can be edited directly in the preview. `.align` reads the stored value without making it editable.

> **Image fields are called `asset_id`, image lists `asset_ids`.** Only to this name
> The core detects that a page is using a file and gives it to
> Visitors free. With a different name you see the picture in the studio, visitors
> Get a 404.

## Manifest

| Field | Description |
|---|---|
| `key` | Keys |
| `label`, `description` | Texts in block selection, English |
| `icon` | Icon name from [Material Symbols](https://fonts.google.com/icons) |
| `category` | `text`, `media`, `layout`, `navigation`, `form`, `commerce` or own |
| `fields` | Fields in content |
| `settings` | Fields in the block settings dialog |
| `css`, `scripts` | Files next to `render.html`, load only if the brick is on the page |
| `translations` | Texts in other languages |

At least one field or setting is required.

| Type | Field | Recruitment |
|---|---|---|
| `input`, `textarea`, `wysiwyg`, `number`, `checkbox` | Yes | – |
| `select` | Yes | Yes |
| `asset`, `relation`, `relations` | Yes | – |
| `assetlist`, `asset_folder` | Yes | Yes |
| `thumbnail` (maximum one), `element` | – | Yes |

Options such as `allowed_asset_types`, `max_items` or `toolbar`: [controllers.md](controllers.md#field-options).

## Placing a brick in a template

Bricks stand in a **area** of the site:

```html
{{ .Doc.Editable.Area "content" }}

{{/* Allow up to three bricks of the listed types */}}
{{ .Doc.Editable.Area "sidebar" (dict "allowed" (slice "quote" "button") "limit" 3) }}

{{/* one fixed brick: editors fill it in, but cannot move or remove it */}}
{{ .Doc.Editable.AreaBrick "hero" "headline" }}
```

## Reloading

After a change in the studio, empty the **cache** or:

```bash
tonkago extensions reload
```

If the brick does not appear, the reason is in log (`extension … skipped`), often it is an invalid JSON, an unknown field type or an error in the template.

A brick that fails while a page is rendered is left out, the rest of the page stays. See [error handling](error-handling.md#error-in-a-brick). Test a new brick with empty fields too: that is how it looks right after an editor places it.

## Bricks of a bundle

Bundles bring their own bricks, for example `newsletter-signup`. To adapt one,
create a folder with the same name in `bricks/`. It needs only the files that you
change:

```
bricks/
  newsletter-signup/
    render.html           # yours; brick.json and the CSS come from the bundle
```

Copy the original file from `bricks/` in the repository of the bundle. Updates of
the bundle still reach the files you left out. Compare your copy with the
changelog of the bundle, because later corrections do not reach it. Without the
folder, the brick of the bundle is back.

If your version is faulty, the brick of the bundle stays in use and the log names
the reason.

## Adding Go logic

| Goal | Way |
|---|---|
| Load data before the brick renders | [Brick Action](controllers.md#brick-action-go-logic-before-the-template) |
| Processing form in brick | [Brick-Controller](controllers.md#brick-controller-form-in-a-brick) |
