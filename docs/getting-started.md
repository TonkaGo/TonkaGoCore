# Erste Schritte: vom leeren Projekt zur News-Seite

Diese Anleitung baut in sechs Schritten einen kleinen News-Bereich. Danach
kennst du die vier Bausteine von TonkaGo: **Template**, **Brick**, **Klasse**
und **Route**.

| Baustein | Wofür | Liegt in |
|---|---|---|
| Template | Aufbau einer Seite | `templates/site/documents/*.html` |
| Brick | Inhaltsblock, den Redakteure einfügen | `bricks/<key>/` |
| Klasse | Felder für wiederkehrende Daten (News, Produkte) | Studio, Datenbank |
| Route | Adresse für viele gleich aufgebaute Seiten | Studio, Datenbank |

Voraussetzung ist ein laufendes Projekt aus dem
[Skeleton](https://github.com/TonkaGo/skeleton) mit einem Admin-Benutzer.

## 1. Seite mit eigenem Template

`templates/site/documents/news.html`:

```html
{{ define "content" }}
<h1>{{ .Doc.Editable.Input "headline" (dict "placeholder" "Überschrift") }}</h1>
{{ .Doc.Editable.Area "content" }}
{{ end }}
```

- `Input` ist ein Textfeld, das Redakteure direkt in der Vorschau ausfüllen.
- `Area` ist ein Bereich für Bricks.
- Das Layout drumherum kommt aus `templates/site/layout.html`.

Die App neu starten (oder im Studio den Cache leeren). Dann im Studio unter
**Dokumente** die Seite `news` anlegen und rechts unter
**Inhaltseinstellungen** die Vorlage `news` wählen.

Alle Feldarten: [editables.md](editables.md).

## 2. Eigener Brick

Ein Hinweis-Block mit Titel, Text und Farbe. `bricks/notice/brick.json`:

```json
{
  "key": "notice",
  "label": "Notice",
  "icon": "info",
  "category": "text",
  "description": "Highlighted note with a title.",
  "fields": [
    { "name": "title", "type": "input", "label": "Title" },
    { "name": "text", "type": "wysiwyg", "label": "Text" }
  ],
  "settings": [
    { "name": "tone", "type": "select", "label": "Tone", "options": [
      { "value": "info", "label": "Info" },
      { "value": "warning", "label": "Warning" }
    ] }
  ],
  "css": ["notice.css"],
  "translations": {
    "de": { "label": "Hinweis", "fields.title.label": "Titel" }
  }
}
```

`bricks/notice/render.html`:

```html
<aside class="notice notice--{{ or .tone "info" }}">
  <strong>{{ .Doc.Editable.Input "title" }}</strong>
  {{ .Doc.Editable.Wysiwyg "text" }}
</aside>
```

`bricks/notice/notice.css`:

```css
.notice { padding: 1rem; border-left: 4px solid #2563eb; }
.notice--warning { border-color: #d97706; }
```

Nach **Cache leeren** steht „Hinweis“ in der Block-Auswahl. Das CSS lädt nur auf
Seiten, die den Brick verwenden. Mehr: [bricks.md](bricks.md).

## 3. Klasse für die Daten

Im Studio unter **Verwaltung → Struktur → Klassen** die Klasse `News` anlegen:

| Feld | Typ | |
|---|---|---|
| `title` | Einzeilige Eingabe | Pflicht |
| `date` | Datum | |
| `teaser` | Mehrzeiliger Text | |
| `text` | WYSIWYG-Editor | |
| `image` | Asset (einzeln) | nur Bilder |

Dann unter **Objekte** zwei, drei Einträge erfassen und **veröffentlichen**. Nur
veröffentlichte Objekte erscheinen auf der Website.

Alle Feldtypen: [data-objects.md](data-objects.md).

## 4. Liste auf der Seite

In `news.html` vor `{{ end }}` ergänzen:

```html
{{ $news := .Doc.Object.List "news" (dict "per_page" 9 "order" "date desc") }}
{{ range $news.Items }}
<article>
  {{ $.Doc.Asset.Image .Data.image "card" (dict "alt" .Data.title) }}
  <h2><a href="{{ $.Doc.Route "news_detail" (dict "id" .ID) }}">{{ .Data.title }}</a></h2>
  <p>{{ .Data.teaser }}</p>
</article>
{{ else }}
<p>Noch keine News.</p>
{{ end }}
{{ $news.Pager.Render }}
```

- `news` ist der **Schlüssel** der Klasse: ihr Name in Kleinbuchstaben.
- `"order" "date desc"` zeigt die neueste News zuerst.
- `$.Doc` statt `.Doc`: In der Schleife steht der Punkt für den Eintrag, `$`
  für die Seite.
- `card` ist eine Thumbnail-Konfiguration, siehe [assets.md](assets.md). Besucher
  sehen das Bild nur, wenn auch eine veröffentlichte Seite es verwendet, siehe
  [Wer eine Datei abrufen kann](assets.md#wer-eine-datei-abrufen-kann).
- `Pager.Render` gibt die Seitenzahlen aus, sobald es mehr als eine Seite gibt.

## 5. Detailseite über eine Route

`templates/site/documents/news-detail.html`:

```html
{{ define "content" }}
{{ with .Doc.Object.ByID (.Doc.RouteParam "id") }}
<article>
  <h1>{{ .Data.title }}</h1>
  <time>{{ .Data.date }}</time>
  {{ $.Doc.Asset.Image .Data.image "content" }}
  {{ richtext .Data.text }}
</article>
{{ else }}
<p>Diese News gibt es nicht mehr.</p>
{{ end }}
{{ end }}
```

`richtext` ist eine eigene Template-Funktion. Templates geben Text aus
Datenobjekten sicherheitshalber maskiert aus, `<p>` stünde also sichtbar auf der
Seite. WYSIWYG-Felder bereinigt TonkaGo schon beim Speichern, darum darf ihr HTML
unverändert auf die Seite. `helpers/richtext.go`:

```go
package helpers

import "html/template"

// RichText gibt ein bereinigtes WYSIWYG-Feld eines Datenobjekts als HTML aus.
// Nie für andere Felder oder Formulareingaben verwenden.
func RichText(value any) template.HTML {
	text, _ := value.(string)
	return template.HTML(text)
}
```

In `helpers/helpers.go` bei `Funcs()` eintragen: `"richtext": RichText,` und das
Binary neu bauen.

Im Studio unter **Verwaltung → Wartung → Routen** anlegen:

| Feld | Wert |
|---|---|
| Name | `news_detail` |
| URL-Muster | `/news/{id:[0-9]+}` |
| Ziel | Controller / View |
| View | `site/documents/news-detail.html` |

Ein Dokument pro News ist nicht nötig. Mehr: [routes.md](routes.md).

## 6. Logik in Go

Soll eine unbekannte News einen echten 404 liefern, kommt ein Controller dazu.
`controllers/news.go`:

```go
package controllers

import "github.com/tonkago/tonkago/site"

type News struct{ site.Controller }

// Detail: Schlüssel "news.detail".
func (News) Detail(c *site.Context) error {
	item, err := c.Objects.ByID(c, c.ParamInt("id"))
	if err != nil || item == nil || item.ClassKey != "news" {
		return c.NotFound()
	}
	return c.RenderView("site/documents/news-detail.html", site.Vars{"item": item})
}
```

In `cmd/tonkago/main.go` registrieren und das Binary neu bauen:

```go
tonkago.WithActions(controllers.Default{}, controllers.Contact{}, controllers.News{}),
```

In der Route jetzt den Controller `news.detail` wählen und im Template
`{{ with .Controller.item }}` statt `ByID` verwenden.

## Was wirkt wann?

| Änderung | Nötig |
|---|---|
| Inhalte, Klassen, Routen, Thumbnails im Studio | nichts, gilt sofort |
| Templates, Bricks | Cache leeren im Studio oder App-Neustart |
| Frontend (SASS, JS) | `bash scripts/build-layout.sh`, in Docker danach `docker compose cp var/static/. tonkago:/data/static/` |
| Go-Code (Controller, Helper, Bundles) | Binary bzw. Image neu bauen |
| Umgebungsvariablen | Container neu erstellen |

Im Image des Skeletons sind Templates und Bricks eingebaut. Für die Entwicklung
mountest du die Ordner, sonst wirkt eine Änderung erst nach einem neuen Build:

```yaml
# docker-compose.override.yml
services:
  tonkago:
    volumes:
      - ./templates:/app/templates
      - ./bricks:/app/bricks
```

## Weiter

- [Formulare](forms.md) mit Validierung, Bot-Schutz und E-Mail
- [E-Mails](emails.md), [Übersetzungen](translations.md), [Rechte](permissions.md)
- [Bundles](bundles.md) für wiederverwendbare Erweiterungen
