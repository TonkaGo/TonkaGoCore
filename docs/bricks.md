# Bricks und Editables als Erweiterungen

Bricks und Editable-Typen sind **Ordner-Erweiterungen** (vorbildlich wie
bei klassischen CMS-Plattformen): Der Server lädt beim Start alles, was
in den Datenordnern liegt — ohne Code-Änderung, ohne Neubau. Ein
kaputter Ordner wird mit Log-Warnung übersprungen und legt nie den
Betrieb lahm.

## Ordnerlayout

```
data/
├── bricks/                  # Bricks — ausschließlich hier (nicht im Core)
│   └── <key>/
│       ├── brick.json       # Manifest: key, label, description, fields
│       └── render.html      # View-Template (html/template)
└── editables/               # Zusätzliche Editable-Typen
    └── <type>/
        ├── brick.json
        └── render.html
```

Beim ersten Start schreibt der Server die mitgelieferten Bricks
(headline, richtext, image, link, gallery) als **Seeds** nach
`data/bricks/` — bestehende Dateien werden nie überschrieben, Betreiber
können sie frei ändern, löschen und ergänzen.

Die **Grund-Editables** (input, textarea, wysiwyg, image, link) bleiben
im Core eingebettet und sind vor Überschreibungen geschützt;
`data/editables/` kann sie nur ergänzen.

## Manifest (`brick.json`)

```json
{
  "key": "teaser",
  "label": "Teaser",
  "description": "Kurzer Teaser mit Link",
  "fields": [
    { "name": "text", "type": "input", "label": "Text" },
    { "name": "target", "type": "input", "label": "Ziel-URL" }
  ]
}
```

- `key`: Kleinbuchstaben/Ziffern/`-`/`_`, einmalig (Ordnername ist
  Fallback)
- `fields[].type`: `input` (Studio-Input), `textarea` (Studio-Textarea),
  `wysiwyg` (Textarea, HTML wird beim Rendern zugelassen), `asset`
  (Drop-Ziel für Asset-Drag&Drop), `assetlist`, `link`

## View-Template (`render.html`)

`html/template` mit `{{ . }}` = Brick-Daten plus abgeleitete Schlüssel:

- `{{ .text }}` — Feldwert, automatisch HTML-escaped
- `{{ html .text }}` — Feldwert als rohes HTML (für wysiwyg)
- `{{ .asset_url }}` — Asset-URL aus `asset_id` (Studio: volles Bild
  hinter der Session, öffentlich: Thumbnail mit Cache)
- `{{ .asset_urls }}` — Liste aus `asset_ids`

```html
{{ if .asset_url }}
<figure><img src="{{ .asset_url }}" alt="{{ .caption }}"></figure>
{{ else }}
<p class="patina-empty">Kein Bild gewählt.</p>
{{ end }}
```

## Editables im Layout platzieren

Seitentemplates rendern benannte Editables über den Kontext
(`internal/web` öffentlich, `/documents/{id}/preview` im Studio):

```html
{{ if index .Editables "headline" }}{{ index .Editables "headline" }}{{ else }}<h1>Fallback</h1>{{ end }}
```

Im Studio-Preview umschließt ein Marker die Ausgabe, an dem der
Layout-Editor die Eingabefelder ansetzt; gespeichert werden die Werte
als flache Editable-Zeilen (Name, Typ, JSON-Daten).

## Laden und Neuladen

- **Start:** Seeds → `LoadBricks(data/bricks)`, `LoadEditables(data/editables)`
- **Ohne Neustart:** Studio → Verwaltung → Erweiterungen neu laden
  (`POST /admin/api/v1/extensions/reload`, Recht `settings.manage`)
- **API:** `GET /admin/api/v1/bricks`, `GET /admin/api/v1/editables`
