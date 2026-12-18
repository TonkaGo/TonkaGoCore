# Bricks (Area-Erweiterungen)

Ein Brick ist eine Wiederverwendbarkeits-Einheit für Seiteninhalte: ein
Ordner mit Manifest (`brick.json`) und Render-Template (`render.html`),
ohne eigenen Code. Redakteure setzen Bricks in Areas; der Core speichert
sie als Daten, das Render-Template erzeugt das HTML.

## Ordner und Ablage

```
templates/areas/          # TONKAGO_BRICKS_DIR (Skeleton-Standard)
  button/
    brick.json            # Manifest, Pflicht
    render.html           # Go-HTML-Template, Pflicht
    button.css            # optionale Assets: einfache Dateinamen
    button.js             # neben render.html, kein Unterverzeichnis
```

- Der Ordnername ist der Brick-Key und muss mit `key` im Manifest
  übereinstimmen.
- Bundles können Bricks mitliefern (`fs.FS`-Quelle); Bundle-Bricks haben
  Vorrang vor der Ablage auf der Platte.
- Der Core überschreibt vorhandene Brick-Ordner nie (wichtig bei
  Updates von `TonkaGoBricks` per Submodule/Kopie).
- Änderungen werden vor dem Übernehmen validiert (Key-Konsistenz,
  mindestens ein Feld, gültige Feldtypen, `render.html` vorhanden) und
  danach ohne Neustart wirksam: `tonkago extensions reload` oder im
  Studio Verwaltung → Erweiterungen neu laden.

## Manifest (`brick.json`)

| Feld | Typ | Bedeutung |
|---|---|---|
| `key` | string | Brick-Key, muss dem Ordnernamen entsprechen (Pflicht) |
| `label` | string | Anzeigename in der Studio-Palette |
| `description` | string | Beschreibung in der Palette |
| `fields` | array | Editor-Felder, mindestens eines (Pflicht) |
| `settings` | array | Gleiche Feldstruktur wie `fields`, für Brick-Optionen im Editor |
| `css` | array | CSS-Dateinamen neben `render.html` |
| `scripts` | array | JS-Dateinamen neben `render.html` |
| `editor_kind` | string | Steuert das Studio-Widget für dieses Feld |
| `icon` | string | Material-Symbols-Name für die Palette |
| `category` | string | Kategorie/Gruppierung in der Palette |
| `translations` | object | `{"<lang>": {"label": …, "description": …}}`, optional |

### Feldtypen

`input` | `textarea` | `wysiwyg` | `asset` | `assetlist` | `link`

### Feld-Optionen

| Option | Gilt für | Bedeutung |
|---|---|---|
| `label` | alle | Feldbeschriftung |
| `options` | input, link | Auswahl als `{"value", "label"}`-Liste |
| `toolbar` | wysiwyg | Whitelist der Toolbar-Aktionen |
| `allowed` | wysiwyg | Erlaubte HTML-Bausteine |
| `allowed_asset_types` | asset, assetlist | Erlaubte Asset-Typen (z. B. `image`) |
| `allowed_document_types` | asset, assetlist | Erlaubte Dokument-Typen |
| `allowed_object_types` | asset, assetlist | Erlaubte Objekt-Typen |
| `allowed_classes` | asset, assetlist | Erlaubene CSS-Klassen |
| `recursive` | assetlist | Unterordner einbeziehen |
| `max_items` | assetlist | Maximale Anzahl |

## `render.html`

Go-HTML-Template. Der Kontext enthält:

- jeden Feldwert **beim Namen** (`{{ .label }}`, `{{ .target }}`),
- `.editmode` (bool): true in der Studio-Vorschau, false live,
- `.Action`: zusätzliche Template-Werte, wenn das Projekt per
  `tonkago.WithBrickAction` eine Action für den Brick registriert hat.

Wysiwyg-Werte werden beim Render neu bereinigt (Sanitizer), auch wenn
sie vorher ohne Sanitizer gespeichert wurden.

## Areas in Seiten-Templates

Seitentemplates platzieren Areas frei (Style wie Editables):

```html
<div>{{ .Doc.Editable.Area "content" }}</div>
```

Gespeichert wird pro Area eine Liste von Instanzen
(`{"id", "type", "data"}`); im Backend erscheinen sie als Editable
`areas:<name>` vom Typ `block`.

## Beispiel (minimal)

`brick.json`:

```json
{
  "key": "button",
  "label": "Button",
  "description": "Einzelner Schaltflächen-Link mit Beschriftung und Ziel.",
  "fields": [
    { "name": "label", "type": "input", "label": "Beschriftung" },
    { "name": "target", "type": "input", "label": "Ziel-URL" }
  ]
}
```

`render.html`:

```html
<a class="button" href="{{ .target }}">{{ .label }}</a>
```

Starter-Set: `TonkaGoBricks` (button, gallery, grid, headline, image,
link, richtext, slider, video, wysiwyg).