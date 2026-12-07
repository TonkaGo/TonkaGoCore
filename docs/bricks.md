# Bricks und Editables als Erweiterungen

Bricks und Editable-Typen sind **Ordner-Erweiterungen** (vorbildlich wie
bei klassischen CMS-Plattformen): Der Server lädt beim Start alles, was
in den Datenordnern liegt — ohne Code-Änderung, ohne Neubau. Ein
kaputter Ordner wird mit Log-Warnung übersprungen und legt nie den
Betrieb lahm.

## Ordnerlayout

Bricks und Editables sind Projekterweiterungen — editor-artig liegt das
Brick-Set im Kundenprojekt unter `templates/areas/` (Starter-Set:
github.com/TonkaGo/TonkaGoBricks). Die Ordner sind konfigurierbar:

```
templates/
├── areas/                     # Bricks (TONKAGO_BRICKS_DIR)
│   └── <key>/
│       ├── brick.json         # Manifest: key, label, description, fields
│       └── render.html        # View-Template (html/template)
└── ...                        # Site-Theme (TONKAGO_THEMES_DIR)
var/
└── editables/                 # Zusätzliche Editable-Typen (TONKAGO_EDITABLES_DIR)
    └── <type>/
        ├── brick.json
        └── render.html
```

Das Brick-Starterset wird separat bereitgestellt; der Core schreibt keine
Bricks in `TONKAGO_BRICKS_DIR`. Betreiber können die Erweiterungen frei
ändern, löschen und ergänzen.

Die **Grund-Editables** (input, textarea, wysiwyg, image, link) bleiben
im Core eingebettet und sind vor Überschreibungen geschützt;
`TONKAGO_EDITABLES_DIR` kann sie nur ergänzen.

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

### Brick-Einstellungen

Optional deklariert `settings` Felder für den Einstellungsdialog des
jeweiligen Blocks. Die Werte werden zusammen mit den anderen Brick-Daten
gespeichert und sind im Template unter ihrem Namen verfügbar:

```json
{
  "key": "gallery",
  "label": "Galerie",
  "fields": [{ "name": "asset_ids", "type": "assetlist" }],
  "settings": [
    { "name": "folder_id", "label": "Bilderordner", "type": "asset_folder" },
    { "name": "color", "label": "Hintergrund", "type": "select", "options": [
      { "value": "light", "label": "Hell" },
      { "value": "dark", "label": "Dunkel" }
    ] }
  ]
}
```

`select` speichert den gewählten Optionswert als String; `asset_folder`
speichert die Asset-Ordner-ID als String. Bei einem gewählten Ordner stellt
der Renderer unter `<name>_urls` die URLs der direkt enthaltenen Bilder
bereit, ohne Unterordner. Ordner, seine Bildinhalte und die Auswahlwerte
werden beim Speichern, Veröffentlichen und Wiederherstellen geprüft.
Beim Speichern sind Listen- und Leserechte auf den Ordner sowie Leserechte
auf seine direkten Bilder erforderlich. Veröffentlichte Galerien zeigen
die aktuellen direkten Bilder; spätere Änderungen am Ordnerinhalt wirken
sich somit auf die öffentliche Seite aus. Die Vorschau zeigt nur Bilder,
die der angemeldete Benutzer lesen darf. Ein fehlender Ordner führt zu
einem Renderfehler statt zu einer stillschweigend leeren Galerie.
Ordnerreferenzen registrierter Brick-Typen erscheinen in der
Abhängigkeitsanzeige; der Löschschutz berücksichtigt veröffentlichte
Inhalte und Entwürfe. Erzwungenes Löschen kann trotzdem zu einem
Renderfehler führen. Wird eine Brick-Erweiterung entfernt, können ihre
Einstellungen nicht mehr als Ordnerreferenzen erkannt werden.
Nicht mehr verfügbare Select-Werte müssen vor dem Speichern korrigiert
werden. Ohne gewählten Ordner bleibt die bestehende manuelle Bilderliste
der Beispielgalerie erhalten. Die Vorschau aktualisiert sich nach dem
manuellen Speichern des Dokuments.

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
<p class="tonkago-empty">Kein Bild gewählt.</p>
{{ end }}
```

## Editables im Layout platzieren (editor-artig)

Seitentemplates platzieren Editables und Areas frei über die `Doc`-View
(`internal/render`); der öffentliche Render und die Studio-Vorschau
teilen denselben Code-Pfad:

```html
{{ define "content" }}
<h1>{{ .Doc.Input "headline" (dict "placeholder" "Überschrift eingeben...") }}</h1>
<div class="content">{{ .Doc.Wysiwyg "text" (dict "placeholder" "Fließtext...") }}</div>
{{ .Doc.Image "teaser_image" (dict "thumbnail" "content" "title" "Bild hierher ziehen") }}
{{ .Doc.Link "cta_link" (dict "class" "btn btn-primary") }}
{{ if .Doc.Editmode }}
  <div>Hintergrund: {{ .Doc.Select "bg_color" (dict "store" (slice (slice "white" "Weiß") (slice "gray" "Grau")) "defaultValue" "white") }}</div>
{{ end }}
<p>Wert: {{ .Doc.Value "bg_color" }}</p>
{{ .Doc.Area "content" }}
{{ end }}
```

- Im **Frontend** rendert nur der gespeicherte Inhalt; nicht gesetzte
  Editables geben nichts aus — die Seite bleibt ein einziges
  HTML-Dokument (kein Nachladen pro Brick/Area).
- Im **Editmode** (Studio-Preview) umschließt ein Marker jede
  Platzierung, an dem der Layout-Editor Eingabefelder und Drop-Ziele
  ansetzt; `Select` rendert eine echte Auswahl, der Wert liegt auf
  `{{ .Doc.Value "name" }}`.

## WYSIWYG-Formatvorlagen

Das Studio bietet sichere Standardformate und lädt zusätzliche
Projektvorlagen aus `templates/site/wysiwyg-styles.json`:

```json
{
  "styles": [
    { "label": "Einleitung", "tag": "p", "class": "tonkago-rte-lead" },
    { "label": "Hinweis", "tag": "p", "class": "tonkago-rte-note" }
  ]
}
```

Die `class` muss mit `tonkago-rte-` beginnen. Definiere die zugehörigen
CSS-Regeln im Site-Theme. Erlaubte Tags sind Absätze, Überschriften,
Zitat und Code (`p`, `h1`–`h6`, `blockquote`, `pre`). Die Datei wird beim
Serverstart validiert und geladen; nach Änderungen den Server neu starten.
Der HTML-Sanitizer erhält nur diese sichere Klassenfamilie und
Textausrichtung; andere Klassen und Inline-CSS werden entfernt.

## Laden und Neuladen

- **Start:** `LoadAreaBricks($TONKAGO_BRICKS_DIR)`, `LoadEditables($TONKAGO_EDITABLES_DIR)`
- **Ohne Neustart:** Studio → Verwaltung → Erweiterungen neu laden
  (`POST /admin/api/v1/extensions/reload`, Recht `settings.manage`)
- **API:** `GET /admin/api/v1/bricks`, `GET /admin/api/v1/editables`
