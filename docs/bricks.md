# Bricks

A **Brick** is a block of content that editors insert into a page: image, gallery, citation, registration form. It consists of a folder with a description and a template. Go code is not required.

This page runs through your own Brick. The full reference with all template values, Brick actions and forms is in [controllers.md](controllers.md#bricks).

## Install a project brick

Create `bricks/quote` in the project and add the manifest and template
below. Create `quote.css` or remove it from the manifest. In a Skeleton
Dockerfile copy the project folder after the line that adds the starter
bricks, before switching to the runtime user.

```dockerfile
COPY bricks/quote/ /app/bricks/quote/
```

Rebuild the application image. In Studio open a page with an editable
area, add Quote, save and preview it. If the entry is missing, check
the area whitelist, key, manifest and the configured `TONKAGO_BRICKS_DIR`.
Keep custom bricks in your project or an independent bundle so Core
updates leave them intact.

## Structure

```
bricks/                   # TONKAGO_BRICKS_DIR
  quote/
    brick.json            # Description, obligation
    render.html           # Template, Mandatory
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
```

## Reloading

After a change in the studio, empty the **cache** or:

```bash
tonkago extensions reload
```

If the brick does not appear, the reason is in log (`extension … skipped`), often it is an invalid JSON, an unknown field type or an error in the template.

A brick that fails while a page is rendered is left out, the rest of the page stays. See [error handling](error-handling.md#error-in-a-brick). Test a new brick with empty fields too: that is how it looks right after an editor places it.

## Brick sources

1. **Bundles** bring their own, for example `newsletter-signup`.
2. The **Project folder** comes after that. A folder with the same key replaces the brick of the bundle. Delete the folder, and the brick of the bundle is valid again.

Finished bricks for launch: [TonkaGoBricks](https://github.com/TonkaGo/TonkaGoBricks).

## Adding Go logic

| Objective | Away |
|---|---|
| Load data before the brick renders | [Brick Action](controllers.md#brick-action-go-logic-before-the-template) |
| Processing form in brick | [Brick-Controller](controllers.md#brick-controller-form-in-a-brick) |
