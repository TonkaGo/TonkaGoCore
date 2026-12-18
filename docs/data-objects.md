# Datenobjekte und Klassen

Wiederkehrende Inhalte wie Produkte, Personen oder Termine sind **Objekte**. Eine
**Klasse** legt fest, welche Felder sie haben. Objekte liegen in einem eigenen
Baum, haben Versionen und werden wie Seiten veröffentlicht.

**Inhalt:** [Klasse anlegen](#klasse-anlegen) · [Feldtypen](#feldtypen) ·
[Feldoptionen](#feldoptionen) · [Im Template](#im-template) ·
[In Go](#in-go) · [CSV](#csv-import-und--export) · [Grenzen](#gut-zu-wissen)

## Klasse anlegen

**Verwaltung → Struktur → Klassen**: Name vergeben, Felder per Rechtsklick
hinzufügen und durch Ziehen ordnen. Nötig ist das Recht **Klassen verwalten**.

Der Export einer Klasse ist JSON und lässt sich in einem anderen Projekt wieder
importieren. So sieht die Definition aus:

```json
{
  "fields": [
    { "name": "title", "type": "input", "title": "Titel", "required": true, "localized": true },
    { "name": "sku", "type": "input", "title": "Artikelnummer", "locked": true },
    { "name": "tags", "type": "multiselect", "title": "Schlagwörter", "options": ["holz", "modern"] },
    { "name": "price", "type": "number", "title": "Preis", "width": "half" },
    { "name": "status", "type": "select", "title": "Status", "options": ["neu", "aktiv", "archiv"] },
    { "name": "image", "type": "asset", "title": "Bild", "allowed_asset_types": ["image"] },
    { "name": "related", "type": "relations", "title": "Passt dazu", "max_items": 4 }
  ]
}
```

- **Schlüssel:** Templates und Go sprechen eine Klasse über ihren Schlüssel an. Das
  ist der Name in Kleinbuchstaben: Klasse `Product`, Schlüssel `product`.
- **Namen** beginnen mit einem Buchstaben und enthalten nur Buchstaben, Ziffern
  und `_`.
- **Reserviert** sind `id`, `parent_id`, `key`, `path`, `type`, `class_id`,
  `published`, `data`, `sort_index`, `created_by`, `created_at`, `updated_at`.
- Beim Ändern warnt das Studio, wenn vorhandene Daten verloren gingen, zum
  Beispiel beim Entfernen eines Feldes.

## Feldtypen

### Text

| Typ | Inhalt | Gespeichert als |
|---|---|---|
| `input` | einzeilig | Text |
| `textarea` | mehrzeilig | Text |
| `wysiwyg` | formatiert, HTML wird bereinigt | HTML |
| `urlslug` | Kleinbuchstaben, Ziffern, Bindestriche, bis 200 Zeichen | `mein-produkt` |
| `password` | verdeckte Eingabe | Text, **unverschlüsselt**; Hashen übernimmt dein Code |

### Zahlen

| Typ | Inhalt | Gespeichert als |
|---|---|---|
| `number` | Ganz- oder Dezimalzahl | `12.5` |
| `slider` | Wert in einem Bereich, Optionen `[min, max, schritt]` | `40` |
| `quantityvalue` | Messwert mit Einheit | `{"value": 1.5, "unit": "kg"}` |

### Auswahl

| Typ | Inhalt | Gespeichert als |
|---|---|---|
| `checkbox` | Ja/Nein | `true` |
| `select` | ein Wert aus `options` | `"aktiv"` |
| `multiselect` | mehrere Werte aus `options` | `["rot", "blau"]` |

### Datum und Zeit

| Typ | Gespeichert als |
|---|---|
| `date` | `"2026-12-24"` |
| `datetime` | Datum mit Uhrzeit |
| `time` | Uhrzeit |
| `daterange` | `{"from": "2026-01-01", "to": "2026-01-31"}` |

### Medien, Verknüpfungen, Struktur

| Typ | Inhalt | Gespeichert als |
|---|---|---|
| `asset` | eine Datei | ID |
| `assets` | mehrere Dateien | Liste von IDs |
| `relation` | ein Objekt, Dokument oder Asset | Verweis |
| `relations` | mehrere davon | Liste von Verweisen |
| `link` | URL, interner Pfad, `mailto:` oder `tel:` | Text |
| `fieldcollection` | wiederholbare Feldgruppen, `options` nennt die erlaubten | `[{"type": "…", "data": {…}}]` |

### Orte, Sprachen, Kontakte, Sonstiges

| Typ | Inhalt | Gespeichert als |
|---|---|---|
| `country`, `countries` | Land oder Länder | `"CH"`, `["CH", "DE"]` |
| `language`, `languages` | Sprache oder Sprachen | `"de"` |
| `firstname`, `lastname`, `email`, `gender` | Kontaktdaten | Text |
| `newsletteractive`, `newsletterconfirmed` | Newsletter-Status; die Bestätigung setzt nur der Bestätigungslink | `true` |
| `color` | Farbe mit Deckkraft | `"rgba(184, 104, 40, 1)"` |

Bundles können eigene Typen ergänzen, siehe
[bundles.md](bundles.md#eigene-objekt-feldtypen).

## Feldoptionen

| Option | Wirkung |
|---|---|
| `title`, `tooltip` | Beschriftung und Hilfetext |
| `required` | Pflichtfeld |
| `localized` | eigener Wert pro Sprache, gespeichert als `{"de": "…", "en": "…"}` |
| `locked` | im Studio nur lesbar, siehe [class-fields.md](class-fields.md) |
| `options` | Werte für `select`, `multiselect`, `slider`, `fieldcollection` |
| `options_provider` | zentrale Auswahlliste statt fester `options` (**Struktur → Auswahllisten**) |
| `allowed_classes`, `allowed`, `allowed_asset_types`, `allowed_document_types` | was sich bei Relationen und Assets wählen lässt |
| `max_items` | höchstens so viele Einträge bei `assets` und `relations` |
| `width` | `half` oder `third` für mehrere Felder nebeneinander |

## Im Template

Es erscheinen nur **veröffentlichte** Objekte.

```html
{{/* Liste mit Filter, Sortierung und Seitenzahlen */}}
{{ $list := .Doc.Object.List "product" (dict
     "status" "aktiv" "title__like" "stuhl" "order" "title asc" "per_page" 12) }}
{{ range $list.Items }}
  <h3>{{ .Localized "title" }}</h3>
  <p>{{ $.Doc.Money .Data.price "CHF" }}</p>
{{ end }}
{{ $list.Pager.Render }}

{{/* ein einzelnes Objekt */}}
{{ with .Doc.Object.ByPath "/produkte/stuhl-1" }}{{ .Data.sku }}{{ end }}
```

- `feld` filtert auf genau diesen Wert, `feld__like` sucht im Text.
- `order` ist ein Feld mit `asc` oder `desc`. Zusätzlich gehen `id`, `key`, `path`
  und `updated_at`; `id desc` zeigt zuletzt angelegte Objekte zuerst.
- Felder werden **als Text** sortiert. Datumswerte passen, Zahlen nicht: `1000`
  steht vor `449`. Solche Listen in einem [Controller](controllers.md) sortieren.
- Höchstens 100 Einträge pro Seite.
- Text wird maskiert. WYSIWYG-Felder gibt eine eigene Funktion als HTML aus, siehe
  [Erste Schritte](getting-started.md#5-detailseite-über-eine-route).
- `.Localized "title"` nimmt die Sprache der Seite, bei Bedarf die
  Ersatzsprache. `.Data.title` ist bei lokalisierten Feldern die ganze
  Sprachliste.
- Alle Optionen: [template-helpers.md](template-helpers.md).

## In Go

In einem Seiten-Controller steht `c.Objects` zum Lesen bereit:

```go
page, err := c.Objects.List(c, site.ObjectFilter{
	ClassKey: "product",
	Fields:   []site.ObjectCondition{{Field: "status", Value: "aktiv"}},
	Order:    "title asc",
	Page:     1,
	PerPage:  12,
})
```

In einem Formular-Controller kommt das Schreiben dazu:

```go
folder, err := c.Objects.EnsureFolder(c, "/anfragen")
if err != nil {
	return err
}
key, err := c.Objects.UniqueKey(c, &folder, "anfrage")
if err != nil {
	return err
}
_, err = c.Objects.Create(c, site.NewObject{
	ParentID: &folder, Key: key, ClassKey: "inquiry",
	Data: map[string]any{"email": c.Field("email")},
})
```

Weitere Methoden: `ByID`, `ByPath`, `Update`, `Publish`, `Unpublish`, `Delete`
(in den Papierkorb). Ohne `Published: true` bleibt ein neues Objekt
unveröffentlicht. Der Core prüft die Werte gegen die Klasse; welche Klassen und
Einträge dein Code anfasst, verantwortest du selbst.

Einfacher geht es mit [Formularen](forms.md#objekt-anlegen): Dort legst du nur
fest, welches Feld in welches Objektfeld gehört.

## CSV-Import und -Export

In der Objekt-Tabelle über die Werkzeugleiste. Der Export enthält die gefilterten
Einträge mit den gewählten Spalten.

```csv
key;parent_path;published;title.de;title.en;price;tags
stuhl-1;/produkte;true;Stuhl;Chair;129.90;holz|modern
tisch-1;/produkte;false;Tisch;Table;449;holz
```

| Spalte | Bedeutung |
|---|---|
| `key` | Schlüssel des neuen Objekts |
| `id` | ändert das Objekt mit dieser ID; ohne `id` legt die Zeile ein neues an |
| `parent_path`, `published` | optional; der Ordner muss schon existieren |
| `feld` | Wert des Feldes |
| `feld.<sprache>` | Wert eines lokalisierten Feldes |

Trennzeichen ist Komma oder Semikolon, die Datei ist UTF-8. Mehrfachauswahl
trennt `|`. Leere Zellen werden ausgelassen. Jede Zeile läuft durch dieselbe
Prüfung wie im Studio; fehlerhafte Zeilen werden gemeldet, die übrigen
importiert.

## Gut zu wissen

- **Bilder und Dateien:** Öffentlich ist nur, was ein Template oder Controller
  ausgibt. Die übrigen Dateien des Objekts bleiben gesperrt. Siehe
  [assets.md](assets.md#dateien-von-datenobjekten).
- **Versionen:** Jedes Speichern legt eine an. Ein gleicher Inhalt erzeugt keine
  neue. Aufbewahrung: [documents.md](documents.md#versionen).
- **Gleichzeitiges Bearbeiten:** Wer einen veralteten Stand speichert, bekommt
  einen Konflikt statt fremde Änderungen zu überschreiben.
- **Vererbung** zwischen Objekten (`allow_inheritance`) ist experimentell und
  standardmässig abgeschaltet.
