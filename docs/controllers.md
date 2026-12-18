# Controller, Layouts und Areas

Wie eine Seite zu ihrem HTML kommt: Dokument → (optionale) Controller-
Action → Seiten-Template → Layout. Eine Seite **ohne** Logik braucht
keinen Controller. Das Dokument rendert sein Template direkt, und
Editables und Areas stehen im Template zur Verfügung.

Seiten ohne Dokument im Backend (Shop, Listen, Detailseiten) laufen über **Routen**
mit festem URL-Muster, siehe [routes.md](routes.md). Die Platzhalter kommen als `c.Param(...)` an.

## Action-Controller (`site.Actions`)

Ein Controller ist ein benanntes Struct, jede exportierte Methode mit
Action-Signatur ist eine Action:

```go
package controllers

import "github.com/tonkago/tonkago/site"

type News struct{ site.Controller }

// GET: key "news.detail", view site/documents/detail.html
func (News) Detail(c *site.Context) error {
	if c.Param("id") == "" {
		return c.NotFound()
	}
	return c.Render(site.Vars{"id": c.Param("id"), "title": c.Document.Title})
}

// POST derselben Seite (CSRF/Spam prüft der Core vorher)
func (News) DetailSubmit(c *site.FormContext) error {
	if c.Field("email") == "" {
		c.Fail("email", c.Text("error_email"))
		return nil
	}
	c.Flash("Danke!")
	return nil
}
```

Verdrahtung in `cmd/tonkago/main.go`:

```go
tonkago.Run(os.Args[1:], os.Stdout,
	tonkago.WithActions(controllers.News{}, controllers.Contact{}),
	tonkago.WithSiteActions("shop", shopcontrollers.Cart{}), // nur Site "shop"
)
```

Konventionen:

| | |
|---|---|
| Schlüssel | `<controller>.<action>` in kebab-case (`EditablesTest` → `editables-test`). Im Studio wählt man ihn in den Seiteneinstellungen aus (Feld „Controller“). |
| View | `site/documents/<action>.html`. Eine andere View geht per `ViewFor(action)` am Controller (`site.ViewNamer`) oder per `c.RenderView(...)`. |
| Formular | `<Action>Submit(c *site.FormContext)` ist der POST derselben Seite. |
| Fehler | Ein fehlerhafter Controller (falsche Signatur, doppelter Schlüssel) bricht den Start ab. |

Die bisherigen Signaturen bleiben gültig:
`Name(ctx, site.DocumentRequest) (map[string]any, error)` und
`NameForm(ctx, site.DocumentFormRequest) (site.FormResult, error)`.
Das gilt auch für die `Registration`-API (`WithControllers`,
`WithDocumentController`, …).

### `site.Context` (GET)

| Aufruf | Wirkung |
|---|---|
| `c.Document` | `DocumentInfo`: ID, Key, Path, Type, Template, Language, Title, Description, NavName, `Property("key")` (Dokument-Properties inkl. vererbter) |
| `c.Param("x")` | Query-Parameter, sonst fester Registrierungs-Parameter |
| `c.ParamInt("id")` | wie `Param`, als `int64` (0 bei fehlend/ungültig) |
| `c.Pager(total, perPage)` | Seitenzahlen und Links für diese Anfrage (`pager.Param("seite")` ändert den Parameter); im Template `{{ .Controller.pager.Render }}` nach `c.Set("pager", p)` |
| `c.Text("headline")` | Klartext eines Text-Editables der Seite |
| `c.Set(k, v)` / `c.Render(site.Vars{…})` | Werte für das Template (`.Controller.<k>`) |
| `c.RenderView("site/documents/x.html", …)` | andere View |
| `c.Layout("site/layouts/landing.html")` | anderes Layout |
| `c.Redirect(url)` / `c.RedirectPermanent(url)` | 302/301; nur lokale Pfade (`/…`, nicht `//`) oder http(s)-URLs |
| `c.NotFound()` | 404-Seite der Site |
| `c.AssetURL(id)` / `c.ThumbnailURL(id, "card")` | öffentliche Adresse einer Datei, siehe [unten](#dateien-von-objekten) |
| `c.Status(410)`, `c.Header(k, v)` | Status und Header der Antwort |

Setzt eine Action Status, Header, Redirect oder 404, wird die Antwort
weder im SSR-Cache noch als statische Datei abgelegt.

### Dateien von Objekten

Der Controller darf alle Daten eines Objekts lesen. Besucher können nur die
Dateien öffnen, für die er oder das Template eine Adresse erzeugt:

```go
func (Product) Show(c *site.Context) error {
	product, err := c.Objects.ByID(c, c.ParamInt("id"))
	if err != nil {
		return err
	}
	if product == nil {
		return c.NotFound()
	}
	// Nur die Anleitung bekommt einen Link, andere Dateien bleiben gesperrt.
	return c.Render(site.Vars{
		"title":  product.Data["title"],
		"manual": c.AssetURL(product.Data["manual"]),
	})
}
```

Gib nicht das ganze Objekt an das Template, wenn es interne Felder hat, sondern
nur die Werte, die die Seite braucht. Ist das Feld leer, liefert `AssetURL` `""`.
Regeln und Grenzen: [assets.md](assets.md#dateien-von-datenobjekten).

### `site.FormContext` (POST)

`Field(name)` (getrimmt), `Fail(field, msg)` (Formular erneut mit den
eingegebenen Werten), `Failed()`, `Flash(msg)` (Meldung nach dem
Redirect), `RedirectTo("/danke")` (nur lokale Pfade), `Text(name)`.
Mails: `c.Email.Send(c, site.EmailMessage{DocumentID: …})` mit einem
E-Mail-Dokument aus dem Studio.

- **Empfänger:** Ohne `Recipients` geht die Mail an die Adresse „An“ des
  Dokuments, zum Beispiel für Systemmails an das Team. Angaben im Controller
  (`Recipients`, `Cc`, `Bcc`, `ReplyTo`) ersetzen den jeweiligen Wert des Dokuments.
- **Absender:** zuerst der des Dokuments, dann der Absender der Website
  (Website-Dialog oder Systemeinstellungen), zuletzt `TONKAGO_SMTP_FROM`.
- **Protokoll:** Jede Mail steht mit Parametern und Vorschau im E-Mail-Log.
  Passwörter, Tokens und Einmal-Links werden dort ersetzt.

Für Formulare mit Feldern, Validierung, Bot-Schutz, Uploads, Objekt-
und Mail-Versand: `c.Form(def)` (GET) und `c.Handle(def)` (POST) mit
einer `form.Definition`, siehe [forms.md](forms.md).

## Layout pro Seite

Standard ist `site/layout.html`. Ein Seiten-Template kann sein Layout
selbst wählen:

```html
{{ define "extends" }}site/layouts/landing.html{{ end }}
{{ define "content" }} … {{ end }}
```

Der Pfad ist relativ zum Template-Verzeichnis (kein `/` am Anfang,
kein `..`) und muss existieren. Ein Layout, das die Registrierung
(`WithLayout`) oder die Action (`c.Layout`) festlegt, hat Vorrang.

## Areas mit Regeln

```html
{{ .Doc.Editable.Area "sidebar" (dict
     "allowed" (slice "headline" "wysiwyg" "button")
     "limit" 3
     "label" "Seitenleiste") }}
```

| Option | Bedeutung |
|---|---|
| `allowed` (auch `bricks`) | erlaubte Brick-Schlüssel als Liste oder `"a,b,c"`; leer = alle |
| `limit` (auch `max`) | höchstens so viele Bricks; `0` = unbegrenzt |
| `label` | Anzeigename im Studio |

Im Studio zeigt die Palette nur die erlaubten Bricks und sperrt
weitere Einträge, sobald das Limit erreicht ist. Einfügen,
Ziehen und Kopieren werden mit einem Hinweis abgewiesen. Nicht erlaubte
Bricks, die schon gespeichert sind, rendert die öffentliche Seite nicht.
Im Editor bleiben sie markiert sichtbar (`tonkago-brick-rejected`),
damit sie entfernt werden können.

## Bricks

Ein Brick ist ein Ordner unter `TONKAGO_BRICKS_DIR` mit `brick.json`,
`render.html` und optional CSS/JS:

```json
{
  "key": "button",
  "label": "Button",
  "icon": "smart_button",
  "category": "navigation",
  "description": "Call-to-action link styled as a button.",
  "fields": [{ "name": "label", "type": "input", "label": "Link" }],
  "settings": [{ "name": "style", "type": "select", "label": "Style",
                 "options": [{ "value": "primary", "label": "Primary" }] }],
  "css": ["button.css"],
  "translations": {
    "de": { "label": "Button", "fields.label.label": "Link",
            "settings.style.options.primary.label": "Primär" }
  }
}
```

- **Texte** im Manifest sind Englisch (Basis). `translations` enthält
  sie pro Sprache mit relativen Schlüsseln: `label`, `description`,
  `fields.<name>.label`, `settings.<name>.label`,
  `<fields|settings>.<name>.options.<value>.label`. Reihenfolge: im
  Studio bearbeitete Übersetzung (`brick.<key>.…`) → Manifest-Sprache
  (bzw. Basissprache, `de-CH` → `de`) → englischer Basistext.
  `translations install` legt nur fehlende englische Zeilen an. Ältere
  Installationen können deshalb englische Zeilen mit altem Text haben,
  die die neuen Manifest-Texte überdecken; diese Zeilen im Studio
  korrigieren oder löschen.
- **`icon`**: Material-Symbols-Name für die Palette. **`category`**
  gruppiert die Palette: `text`, `media`, `layout`, `navigation`,
  `form`, `commerce` sind übersetzt, andere Werte erscheinen wie
  angegeben.
- **CSS/JS** (`css`, `scripts`): Dateien neben `render.html`. Sie werden
  unter `/brick-assets/<key>/<file>` ausgeliefert und von
  `.Doc.LayoutStyles` / `.Doc.LayoutScripts` automatisch eingebunden,
  wenn der Brick auf der Seite vorkommt (nach dem Site-Build, das Theme
  kann also überschreiben). Keine Inline-Styles in `render.html`.
- **Feldtypen**: `input`, `textarea`, `wysiwyg`, `asset`, `assetlist`,
  `asset_folder`, `number`, `select`, `checkbox`, `relation`,
  `relations`. **Settings** (Einstellungsdialog): `select`,
  `asset_folder`, `thumbnail`, `element`, `assetlist`. Felder und
  Settings liegen im selben Wertebereich (`.name` im Template).
- **Verschachtelte Areas** in Bricks gibt es nicht. Spalten-Bricks
  arbeiten mit eigenen Feldern pro Spalte (Beispiel `grid`:
  `col_1`…`col_3`).

### Laden, Überschreiben, Neuladen

Reihenfolge: Bundle-Bricks (`bundle.BrickProvider`, im Binary) →
Projekt-Ordner `TONKAGO_BRICKS_DIR/<key>/`. Ein Projekt-Ordner mit
demselben `key` überschreibt den Bundle-Brick. Die eingebauten
Editable-Typen des Cores sind geschützt und lassen sich nicht
überschreiben. Ein fehlerhafter Brick (ungültiges JSON, unbekannter
Feldtyp, Template-Fehler) wird mit einer Warnung im Log übersprungen.
Die übrigen Bricks laden weiter.

Änderungen an `brick.json` oder `render.html` wirken nach einem
App-Neustart oder über Studio → Cache leeren (lädt Bricks, Editables und
Templates neu).

### Feldoptionen

| Option | Wirkung |
|---|---|
| `options` | Auswahlwerte für `select` (`value`, `label`) |
| `toolbar` | Werkzeugleiste eines `wysiwyg`-Felds |
| `allowed` | Element-Setting/Relation: `asset`, `document`, `object` |
| `allowed_asset_types` | `image`, `document`, `video`, `audio`, `other` (bei Element-Settings auch `folder`) |
| `allowed_document_types` | `folder`, `document`, `snippet`, `link`, `email` |
| `allowed_object_types`, `allowed_classes` | Objekt-Auswahl einschränken (`folder`/`object`, Klassen-Keys) |
| `recursive` | Ordner-Felder: Unterordner einbeziehen |
| `max_items` | Obergrenze für `assetlist` und `relations` |

Die Auswahlfilter gelten nur für Element-Settings, Relationen und
Asset-Felder. Ein falscher Wert lässt den Brick nicht laden.

### Daten im Brick-Template

| Wert | Inhalt |
|---|---|
| `.<feld>` | gespeicherter Wert eines Felds oder Settings (z. B. `.heading`). Ein Element-Setting ist `{"type":"document","id":12}` |
| `.Doc.Editable.*` | wie auf der Seite, aber für Brick-Felder: `Input`, `Textarea`, `Wysiwyg`, `Image`, `Link`, `LinkData`, `Select`, `Checkbox`, `Date`, `Numeric`, `Video`, `Relation(s)`, `Value`. Im Editmode sind sie inline bearbeitbar |
| `.Doc.Asset.*` | `ByID`, `ByPath`, `Image`, `Images`, `Thumbnail`, `Children`, `Descendants`, `List` |
| `.Doc.Object.*` | veröffentlichte Objekte: `List "Klasse" (dict …)`, `ByID`, `ByPath` |
| `.Doc.Translation.Translate "Key"`, `.Doc.Property "name"` | Übersetzungen und Dokument-Properties |
| `.asset_url`, `.asset_urls`, `.asset_ids_csv` | aufgelöste URLs von `asset_id`/`asset_ids` |
| `.Action` | Werte der Brick-Action |
| `.Form` | Formularzustand des Bricks (siehe Brick-Controller) |
| `.BrickID` | ID des platzierten Bricks, z. B. für Anker oder `id`-Attribute |

Template-Funktionen im Brick: `dict`, `slice`, `contains`, `html`
(gibt einen Wert als HTML aus; nur für bereinigte Wysiwyg-Inhalte).
Alles andere wird automatisch escaped.

Für Besucher rendert ein Brick nur, wenn er sichtbaren Inhalt hat (Text
oder ein Medienelement). Ein leerer Button oder ein Bild ohne Asset
hinterlässt keinen Wrapper. Im Editmode bleibt jeder Brick sichtbar.

### Eigenen Brick anlegen (Kurzanleitung)

1. Ordner `bricks/<key>/` anlegen; `key` in Kleinbuchstaben, Ziffern,
   `-` und `_`.
2. `brick.json` mit `key`, `label`, `icon`, `category`, `fields`
   (optional `settings`, `css`, `scripts`, `translations`).
3. `render.html` mit dem Markup. Felder über `.Doc.Editable.*`
   ausgeben, damit sie im Editor inline bearbeitbar sind.
4. Styles in eine eigene Datei (z. B. `<key>.css`) und in `css`
   eintragen.
5. Logik bei Bedarf in Go: Brick-Action für Daten, Brick-Controller für
   ein Formular (siehe unten).
6. App neu starten oder im Studio den Cache leeren. Der Brick erscheint
   in der Palette, sofern die Area ihn erlaubt.

### Brick-Action (Go-Logik vor dem Template)

```go
tonkago.WithBrickAction("news-teaser", func(c *site.BrickContext) (site.Vars, error) {
	items, err := loadNews(c, c.Text("limit"))
	return site.Vars{"items": items}, err
})
```

Die Action bekommt Typ, eine Kopie der Brick-Werte und `Editmode`. Ihre
Werte stehen im Template als `.Action.items` bereit. Liefert sie einen
Fehler, schlägt der Render der Seite fehl. Für erwartbare Leerfälle
deshalb leere Werte zurückgeben.

### Brick-Controller (Formular im Brick)

Ein Brick kann sein Formular selbst verarbeiten, ohne Formular-Controller
auf der Seite: Anmeldung, Kontakt, Objekt anlegen, Bestätigungs-E-Mail.
`site.BrickController` bündelt `Action` (GET, wie oben) und `Submit`
(POST):

```go
tonkago.WithBrickController("callback", site.BrickController{
	Submit: func(c *site.BrickFormContext) error {
		if c.Field("phone") == "" {
			c.Fail("phone", "Bitte eine Telefonnummer angeben.")
			return nil
		}
		_, err := c.Objects.Create(c, site.NewObject{
			Key: "rueckruf-" + c.Field("phone"), ClassKey: "callback",
			Data: map[string]any{"phone": c.Field("phone"), "topic": c.Setting("topic")},
		})
		if err != nil {
			return err
		}
		c.Flash("Danke, wir rufen zurück.")
		return nil
	},
})
```

Template des Bricks (`bricks/callback/render.html`):

```html
<form method="post">
  {{ .Form.Hidden }}
  {{ with .Form.Error "_form" }}<p role="alert">{{ . }}</p>{{ end }}
  <input name="phone" value="{{ .Form.Value "phone" }}"> {{ .Form.Error "phone" }}
  <button>Senden</button>
</form>
{{ with .Form.Flash }}<p role="status">{{ . }}</p>{{ end }}
```

- `{{ .Form.Hidden }}` gibt CSRF-Token und `_brick` (die Brick-ID) aus.
  Der Core prüft vor dem Handler dasselbe wie bei Seitenformularen:
  CSRF, Formular-Cookie, Rate-Limit und Body-Limits. Eine `_brick`-ID,
  die auf der veröffentlichten Seite nicht als Brick mit Submit-Handler
  steht, wird mit 400 abgelehnt.
- `BrickFormContext` hat alles von `site.FormContext` (`Field`, `Fail`,
  `Flash`, `RedirectTo`, `Handle`, `Objects`, `Assets`, `Email`,
  `Newsletter`, `Language`) und zusätzlich `Brick` (ID, Typ, gespeicherte
  Werte). `Setting("name")` liest ein Feld oder Setting des Bricks,
  `SettingElement("name")` ein Element-Setting (`kind`, `id`, `ok`),
  z. B. die im Studio gewählte Bestätigungs-E-Mail.
- Werte, Fehler und Flash erscheinen nur im abgeschickten Brick. Zwei
  Bricks desselben Typs auf einer Seite stören sich nicht.
- Bundles liefern Brick-Controller über `bundle.BrickControllerProvider`.
  Beispiel: `newsletter-signup` im Newsletter-Bundle (Double-Opt-in).
