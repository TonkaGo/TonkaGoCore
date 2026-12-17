# Routen (benannte URLs)

Eine **Route** ist eine feste URL mit Platzhaltern, zum Beispiel
`/shop/{category}/{id}`. Sie wird im Studio unter **Admin → Routen**
(`/admin/routes`) angelegt und zeigt auf

- ein **Dokument** (dessen Template und Controller rendern die Seite) oder
- einen **Controller und/oder eine View**, ganz **ohne Dokument** im Backend.

Das ist der Weg für Shops, Listen und Detailseiten, bei denen tausend
Seiten gleich aussehen und nur die Daten wechseln. Es muss kein
dynamisches Dokument pro Produkt angelegt werden. Links erzeugt das
Template über den **Namen** der Route (wie `path()` in ReferenceCMS). Ändert
sich die URL, ändert man sie an einer Stelle.

## Route anlegen

| Feld | Bedeutung |
|---|---|
| Name | Schlüssel der Route (`a-z 0-9 _ . -`), pro Site eindeutig. Damit baut das Template den Link. |
| URL-Muster | Pfad mit Platzhaltern (siehe unten). |
| Variablen | Optional, kommagetrennt, **ReferenceCMS-Stil**: das Muster ist dann ein regulärer Ausdruck, jede Gruppe `( … )` bekommt der Reihe nach einen Namen. |
| Reverse-Muster | Nur mit Variablen: Vorlage, aus der Links entstehen, z. B. `/shop/%category/%id`. |
| Ziel | **Controller / View (ohne Dokument)** oder **Dokument**. |
| Controller | Schlüssel eines registrierten Seiten-Controllers (`<controller>.<action>`, siehe [controllers.md](controllers.md)), z. B. `shop.product`. Leer = nur die View. |
| View | Relativer Pfad des Templates, z. B. `site/shop/product.html`. Leer = die Vorgabe des Controllers (`site/documents/<action>.html`). Eine angegebene View gewinnt gegenüber dem Controller. |
| Site | Eine Site oder „Alle Sites“. Eine Route der aktuellen Site schlägt eine globale gleichen Namens. |
| Priorität | Höher zuerst, bei Gleichstand die Route der Site, dann die ältere. |

### Muster mit Platzhaltern (Standard)

```
/news/{id}                       ein Segment, alles außer /
/shop/{category}/{id:[0-9]+}     mit eigenem Ausdruck für den Platzhalter
/archiv/{year:[0-9]{4}}/{slug}
```

- Ein Platzhalter passt auf **ein** Pfadsegment, außer ein Ausdruck sagt etwas anderes
  (`{path:.+}` nimmt auch Schrägstriche).
- Jeder Name kommt einmal vor. Ein abschließender `/` in der Anfrage ist egal.
- Dasselbe Muster dient zum **Erkennen** der URL und zum **Bauen** von Links. Ein Wert, der nicht zum
  Ausdruck passt (`{id:[0-9]+}` mit `abc`), ergibt beim Bauen einen Fehler statt eines kaputten Links.

### ReferenceCMS-Stil: Ausdruck, Variablen, Reverse

```
URL-Muster:     /shop/([a-z-]+)/(\d+)
Variablen:      category,id
Reverse-Muster: /shop/%category/%id
```

Das Muster wird als regulärer Ausdruck gelesen (ohne `^`/`$` wird es auf den ganzen Pfad
verankert). Die Anzahl der Gruppen muss zur Variablenliste passen. `%name` und `{name}` sind im
Reverse-Muster gleichwertig. Ohne Reverse-Muster erkennt die Route Anfragen, aber `Route` kann dafür
keine Links bauen.

## Im Controller: die Werte der Platzhalter

Die Werte kommen wie Query-Parameter an, `?id=5` und `/shop/schuhe/5` sind für den Controller
gleich. Der Besucher kann sie nicht per Query überschreiben, die URL-Werte gewinnen.

```go
type Shop struct{ site.Controller }

// key "shop.product", View site/documents/product.html (oder die der Route)
func (Shop) Product(c *site.Context) error {
	id := c.ParamInt("id")          // int64, 0 bei fehlend/ungültig
	if id == 0 {
		return c.NotFound()
	}
	item, err := c.Objects.ByID(c, id) // das Objekt neu laden
	if err != nil || item == nil {
		return c.NotFound()
	}
	return c.Render(site.Vars{
		"product":  item,
		"category": c.Param("category"),
	})
}
```

Registrierung wie jeder Action-Controller: `tonkago.WithActions(controllers.Shop{})`. Alles, was in
`c.Render(site.Vars{…})` steht, ist im Template als `.Controller.<name>` erreichbar. Mit
`c.Status(…)`, `c.Redirect(…)` oder `c.NotFound()` steuert der Controller die Antwort wie bei einem
Dokument.

## Im Template

```gotemplate
{{/* Link auf eine Route: Dict, Objekt oder einzelner Wert */}}
<a href="{{ .Doc.Route "shop_product" (dict "category" "schuhe" "id" 42) }}">…</a>
<a href="{{ .Doc.Route "shop_product" $product }}">…</a>   {{/* Objekt: {id}, {key}, {path} */}}
<a href="{{ .Doc.Route "news_detail" 5 }}">…</a>            {{/* einzelner Wert → {id} */}}
{{ .Doc.RouteURL "shop_product" (dict "category" "schuhe" "id" 42) }} {{/* absolut, mit Domain */}}
```

- Ist ein Wert im Dict ein **Objekt** (`ObjectEntry`, Asset, Dokument), zählt seine ID.
- Wird der zweite Parameter ein Objekt statt eines Dicts, füllt es `{id}`, `{key}` und `{path}`.
- Fehlt ein Wert oder passt er nicht zum Ausdruck, bricht das Rendern mit einem klaren Fehler ab. So fällt ein
  falscher Link bei der Entwicklung auf.

Auf der Seite selbst (View der Route oder Dokument-Template):

| Aufruf | Ergebnis |
|---|---|
| `.Doc.RouteName` | Name der passenden Route, `""` bei einer normalen Dokument-URL |
| `.Doc.RouteParam "id"` | ein Platzhalter-Wert |
| `.Doc.RouteParams` | alle Werte (Map) |
| `.Doc.Query "q"` | ein Query-Parameter der Anfrage |
| `.Controller.<name>` | Werte aus `c.Render(site.Vars{…})` |

Die Objekte lassen sich auch im Template laden: `{{ with .Doc.Object.ByID (.Doc.RouteParam "id") }}{{ .Data.title }}{{ end }}`.
Bilder aus dem Objekt: `{{ .Doc.Asset.Image .Data.image "card" }}` ([template-helpers.md](template-helpers.md)).

## Beispiel: Shop ohne Dokumente

1. Controller `shop.product` und View `site/documents/product.html` anlegen (siehe oben).
2. Route anlegen: Name `shop_product`, Muster `/shop/{category}/{id:[0-9]+}`, Controller `shop.product`.
3. Liste (auf einem normalen Dokument):

```gotemplate
{{ $list := .Doc.Object.List "product" (dict "per_page" 12) }}
{{ range $list.Items }}
  <a href="{{ $.Doc.Route "shop_product" (dict "category" .Data.category "id" .ID) }}">
    {{ $.Doc.Asset.Image .Data.image "card" (dict "alt" .Data.title) }}
    <h3>{{ .Data.title }}</h3>
  </a>
{{ end }}
{{ $list.Pager.Render }}
```

`/shop/schuhe/42` rendert den Controller `shop.product` mit dem Layout der Site. Es gibt dafür kein Dokument
im Backend.

## Verhalten

- **Reihenfolge:** Weiterleitungen zuerst, dann Routen, dann Dokumente. Eine Route
  überdeckt ein Dokument unter derselben URL.
- **Ohne Dokument** ist die Seite eine virtuelle, veröffentlichte Seite mit dem Pfad der Anfrage.
  Sprache ist die Standardsprache der Site, Navigation und Layout kommen aus der Site. Editables
  gibt es nicht, die Inhalte kommen aus dem Controller.
- **Mit Dokument** rendert dessen Template und Controller unter der Routen-URL. Die Platzhalter
  stehen zusätzlich als Query-Parameter bereit.
- **Cache:** Antworten von Routen werden nicht im SSR-Cache und nicht als statische Datei abgelegt
  (die Anfrage trägt die Werte als Query).
- **Mehrere Sites:** Eine Route gilt für die gewählte Site oder für alle. Die Link-Erzeugung nimmt die
  Route der aktuellen Site, sonst die globale.
- **Rechte:** Das Studio verlangt `settings.manage`. Anlegen prüft Muster, Namen, View-Pfad (nur
  relative `.html`-Pfade, kein `..`) und ob das Zieldokument existiert. Ein doppelter Name ergibt `409`.
- Die Routen werden bis zu 15 Sekunden zwischengespeichert, nach Änderungen im Studio gelten sie sofort.

## API

`GET/POST /admin/api/v1/routes`, `PUT/DELETE /admin/api/v1/routes/{id}` (Recht `settings.manage`). Felder:
`site_id`, `name`, `pattern`, `variables`, `reverse`, `document_id`, `controller`, `view`, `priority`.
