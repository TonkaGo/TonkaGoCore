# Bricks

Ein **Brick** ist ein Inhaltsblock, den Redakteure in eine Seite einfügen: Bild,
Galerie, Zitat, Anmeldeformular. Er besteht aus einem Ordner mit einer
Beschreibung und einem Template. Go-Code ist nicht nötig.

Diese Seite führt durch den eigenen Brick. Die vollständige Referenz mit allen
Template-Werten, Brick-Actions und Formularen steht in
[controllers.md](controllers.md#bricks).

## Aufbau

```
bricks/                   # TONKAGO_BRICKS_DIR
  quote/
    brick.json            # Beschreibung, Pflicht
    render.html           # Template, Pflicht
    quote.css             # optional
    quote.js              # optional
```

Der Schlüssel (`key`) besteht aus Kleinbuchstaben, Ziffern, `-` und `_` und
entspricht dem Ordnernamen.

## Beispiel: Zitat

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

Mit `.Doc.Editable.…` ausgegebene Felder lassen sich direkt in der Vorschau
bearbeiten. `.align` liest den gespeicherten Wert, ohne ihn bearbeitbar zu
machen.

> **Bildfelder heissen `asset_id`, Bildlisten `asset_ids`.** Nur an diesen Namen
> erkennt der Core, dass eine Seite eine Datei verwendet, und gibt sie für
> Besucher frei. Mit einem anderen Namen siehst du das Bild im Studio, Besucher
> bekommen einen 404.

## Manifest

| Feld | Bedeutung |
|---|---|
| `key` | Schlüssel |
| `label`, `description` | Texte in der Block-Auswahl, englisch |
| `icon` | Name aus [Material Symbols](https://fonts.google.com/icons) |
| `category` | `text`, `media`, `layout`, `navigation`, `form`, `commerce` oder eigene |
| `fields` | Felder im Inhalt |
| `settings` | Felder im Einstellungsdialog des Blocks |
| `css`, `scripts` | Dateien neben `render.html`, laden nur, wenn der Brick auf der Seite steht |
| `translations` | Texte in weiteren Sprachen |

Mindestens ein Feld oder eine Einstellung ist nötig.

| Typ | Feld | Einstellung |
|---|---|---|
| `input`, `textarea`, `wysiwyg`, `number`, `checkbox` | ja | – |
| `select` | ja | ja |
| `asset`, `relation`, `relations` | ja | – |
| `assetlist`, `asset_folder` | ja | ja |
| `thumbnail` (höchstens eine), `element` | – | ja |

Optionen wie `allowed_asset_types`, `max_items` oder `toolbar`:
[controllers.md](controllers.md#feldoptionen).

## Im Template platzieren

Bricks stehen in einer **Area** der Seite:

```html
{{ .Doc.Editable.Area "content" }}

{{/* nur bestimmte Bricks, höchstens drei */}}
{{ .Doc.Editable.Area "sidebar" (dict "allowed" (slice "quote" "button") "limit" 3) }}
```

## Neu laden

Nach einer Änderung im Studio den **Cache leeren** oder:

```bash
tonkago extensions reload
```

Erscheint der Brick nicht, steht der Grund im Log (`extension … skipped`).
Häufig sind es ungültiges JSON, ein unbekannter Feldtyp oder ein Fehler im
Template. Die übrigen Bricks laden trotzdem.

## Woher Bricks kommen

1. **Bundles** bringen eigene mit, zum Beispiel `newsletter-signup`.
2. Der **Projektordner** kommt danach. Ein Ordner mit demselben Schlüssel ersetzt
   den Brick des Bundles. Ordner löschen, und der Brick des Bundles gilt wieder.

Fertige Bricks für den Start: [TonkaGoBricks](https://github.com/TonkaGo/TonkaGoBricks).

## Mit Logik

| Ziel | Weg |
|---|---|
| Daten laden, bevor der Brick rendert | [Brick-Action](controllers.md#brick-action-go-logik-vor-dem-template) |
| Formular im Brick verarbeiten | [Brick-Controller](controllers.md#brick-controller-formular-im-brick) |
