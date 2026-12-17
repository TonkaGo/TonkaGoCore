# Editables

Editables sind benannte, im Studio bearbeitbare Inhalte in Seiten- und
E-Mail-Templates. Der Core stellt die folgenden Template-Methoden bereit.
Alle sind nach Zweck in Namensräumen am Dokument gruppiert:

| Namensraum | Inhalt |
|---|---|
| `.Doc.Editable.*` | Editables platzieren: `Input`, `Textarea`, `Wysiwyg`, `Image`, `Link`, `Select`, `Custom`, `Value`, auf Seiten zusätzlich `Area` und `Brick` |
| `.Doc.Asset.*` | Assets: `Thumbnail`, `Children`, `Descendants`, `List`, `Images` |
| `.Doc.Object.*` | Objekte: `List`, `ByID`, `ByPath` |
| `.Doc.Translation.*` | Übersetzungen: `Translate`, `T` (siehe `translations.md`) |
| `.Doc.Property` | Aufgelöste Element-Eigenschaft (inkl. Vererbung): `{{ .Doc.Property "key" }}` |

## Properties im Template

`{{ .Doc.Property "key" }}` gibt die aufgelöste Eigenschaft des
Dokuments zurück (eigene + geerbte, nächster Vorfahre gewinnt;
fehlend → `nil`). Felder: `Key`, `Type`, `Data`, `Inheritable`.
Bei Referenz-Typen (`document`, `asset`, `object`) ist zusätzlich
`ID` und der aufgelöste `Path` gesetzt. Zeigt eine Referenz auf
einen **Ordner** (Seiten-/Asset-/Objekt-Ordner — im Studio per
Drag&Drop oder Picker in die Eigenschaft ziehbar), ist
`IsFolder` wahr und `Children` enthält die direkten Kinder
(`ID`, `Key`, `Path`, `Type`, `Published`) zum Durchloopen:

```html
{{ with .Doc.Property "gallery" }}
  {{ if .IsFolder }}
    {{ range .Children }}<img src="{{ .Path }}" alt="{{ .Key }}">{{ end }}
  {{ else if .Path }}
    <a href="{{ .Path }}">{{ .Path }}</a>
  {{ end }}
{{ end }}
```

Für optimierte Bilder (Thumbnail-Presets mit `srcset`/`<picture>`)
die `.Doc.Asset.Thumbnail`-Funktion mit der Kinder-ID nutzen —
`URL` allein genügt für ein simples `<img>`, `.HTML` rendert das
vollständige responsive Markup:

```html
{{ with .Doc.Property "gallery" }}
  {{ if .IsFolder }}
    {{ range .Children }}
      {{ with $.Doc.Asset.Thumbnail .ID "teaser" }}
        {{ .HTML }}
      {{ end }}
    {{ end }}
  {{ end }}
{{ end }}
```

Alternativ direkt die URL (ohne `<picture>`):

```html
{{ range .Children }}<img src="{{ ($.Doc.Asset.Thumbnail .ID "teaser").URL }}" alt="">{{ end }}
```

Der Preset-Name (`"teaser"`) muss einer definierten Thumbnail-
Konfiguration entsprechen.

Auch in Brick-Templates verfügbar (``{{ .Doc.Property "key" }}``,
gleicher Resolver wie auf Seiten).

Für Editables, Assets, Objekte und Übersetzungen gibt es keine flachen Aufrufe am Dokument; sie
werden ausschließlich über ihren Namensraum angesprochen. Innerhalb von
`range` oder `with` verweist `$.Doc` auf das Dokument; einfacher ist eine
Variable wie `{{ $asset := .Doc.Asset }}` vor der Schleife.

| Editable | Template-Aufruf | Verwendung |
|---|---|---|
| Input | `.Doc.Editable.Input` | Einzeiliger Text |
| Textarea | `.Doc.Editable.Textarea` | Mehrzeiliger Text |
| WYSIWYG | `.Doc.Editable.Wysiwyg` | Formatierter Text |
| Image | `.Doc.Editable.Image` | Bild aus den Assets |
| Link | `.Doc.Editable.Link` | Link mit Text und weiteren Eigenschaften |
| Select | `.Doc.Editable.Select` | Auswahl für Template- oder Layouteinstellungen |
| Custom | `.Doc.Editable.Custom` | Registrierter zusätzlicher Editable-Typ |

Checkbox, Multiselect, Table, Numeric, Date, PDF, Video, Snippet, Renderlet
und Block sind keine eigenen Template-Methoden, sondern als eingebettete
Core-Typen im Binary registriert (`internal/editables/embedded/editables/core_*`
mit Slash-Schlüsseln `core/checkbox`, `core/multiselect`, `core/table`,
`core/numeric`, `core/date`, `core/pdf`, `core/video`, `core/snippet`,
`core/renderlet`, `core/relation`, `core/relations`, `core/block`) — sie
stehen auf jeder frischen Installation zur Verfügung und überleben
Volume-Verluste. Platzierung via `{{ .Doc.Editable.Custom "core/video" "name" }}`;
das Studio bindet das jeweilige Widget an den Marker (das Studio erkennt
die Typen an `data-tonkago-type="core/…"`). Die Templates rendern nur Inhalt
(öffentlich z. B. Text/Zahlen, Multiselect-Werte als Text, PDF-Objekt);
Dropzones, Menüs und Widgets baut der Studio-Editor selbst (Bild/Video/PDF/
Snippet/Renderlet als gestrichelte Zonen mit ⋯-Menü oben rechts, Drag&Drop
aus den Bäumen, Crop/Marker als nicht-destruktive Prozentdaten).
Relation und Relationen rendern öffentlich **kein Markup mehr**
(keine Backend-Linkliste): Templates lösen die Ziele selbst über
`.Doc.Editable.Relation "name"` (einzeln, direkter Zugriff ohne
Loop) bzw. `.Doc.Editable.Relations "name"` (Liste zum Loopen,
`TemplateReference` mit `Type`/`ID`/`Key`/`Path`/`Label`/
`Published` sowie `Document`/`Asset`/`Object`-Payload) auf —
Details in `docs/template-helpers.md`. Im Editmode bleibt die
Platzhalter-Zone wie bisher. Für eigenes Markup am Link (Button,
Bild im Link) gibt es `.Doc.Editable.LinkData "name"` (aufgelöste
URL/Titel/Target/Blank/Rel/Parameter/Anker) und
`.Doc.Editable.LinkedImage "bild" "link"` für den Standardfall —
Details in `docs/template-helpers.md`.
Die gespeicherten Datenformen der eingebauten Custom-Typen (wie sie
das Studio schreibt):

| Typ | Datenform | Öffentlich gerendert |
|---|---|---|
| `core/checkbox` | `{ "checked": bool }` | Checkbox-Input (deaktiviert) |
| `core/date` | `{ "value": "YYYY-MM-DD" }` | Datumstext |
| `core/numeric` | `{ "value": number }` | Zahlentext |
| `core/multiselect` | `{ "values": [string] }` | Werte als Text |
| `core/video` | `{ "asset_id": string }` | `<video>` mit Poster/Renditions |
| `core/pdf` | `{ "asset_id": string }` | PDF-`<object>` |
| `core/snippet` | `{ "document_id": string }` | gerendertes Snippet-Dokument |
| `core/renderlet` | `{ "document_id": string }` oder `{ "object_id": string }` | gerendertes Dokument/Objekt |
| `core/relation` | `{ "value": { "type", "id" } \| null }` | nichts (Ziele über `.Doc.Editable.Relation`) |
| `core/relations` | `{ "values": [{ "type", "id" }] }` | nichts (Ziele über `.Doc.Editable.Relations`) |
| `core/embed` | `{ "url": string }` | responsives 16:9-Iframe (YouTube/Vimeo/Dailymotion) |
| `core/table`, `core/block` | siehe eingebettete Templates | Tabellen-/Block-HTML |

ScheduledBlock ist weiterhin keine Core-Methode.

## Darstellung im Studio (Editor-Abgleich)

Im Editmode folgen die Felder der ruhigen Editor-Darstellung:

- Text-, Textarea- und WYSIWYG-Felder stehen in der Seitentypografie
  ohne sichtbaren Kasten; eine dezente gestrichelte Umrandung und das
  Feldname-Label erscheinen erst bei Hover/Fokus. Mit dem Auge-Schalter
  („Editables anzeigen“) gilt dasselbe Verhalten in der Vorschau.
- Leere Bild-, Video- und PDF-Felder sind helle, gestrichelte
  Drop-Zonen (Icon über einer Textzeile: „Hochladen, hinzufügen oder
  Bild direkt hier ablegen“, „Klicken, um ein Video hinzuzufügen“,
  „Dokument-Asset hier ablegen“). Ein Klick öffnet die
  Elementauswahl, Ziehen und Ablegen aus dem Asset-Baum füllt das
  Feld; das •••-Menü oben rechts bietet Suche, Upload (nur Bild),
  Crop/Marker (nur Bild), Öffnen/Im Baum (nur Bild) und Leeren.
  Ein leeres Video zeigt **keinen** leeren Player – der Player mit
  Standbild (`preload="metadata"`) erscheint erst mit gesetztem Video.
- Snippet- und Renderlet-Zonen („Snippet hier ablegen“,
  „Element hier ablegen“) öffnen per Klick die Auswahl; gefüllt
  zeigen sie Statuszeile plus •••-Menü (Suche/Leeren). Beide
  Zonen nehmen Elemente auch per Drag-and-Drop aus den Bäumen
  entgegen: Snippet nur Snippet-Dokumente (als `document_id`
  gespeichert, wie die Auswahl), Renderlet Dokumente und Objekte
  (Ordner werden abgewiesen) – jeweils mit derselben Validierung
  wie die Auswahl.
- Das Bildmenü (•••) bietet bei gesetztem Bild Zuschneiden und
  Marker/Hotspots als Dialoge mit Bildvorschau (Ziehen zum
  Zuschneiden bzw. Marker setzen/Hotspot zeichnen, Name/Titel/
  Link je Overlay, Entfernen, Übernehmen speichert `crop`/
  `hotspots`/`marker` im Editable), Öffnen (Asset-Tab) und
  „Im Baum“ – das wechselt die Sidebar in den Asset-Baum,
  klappt den Pfad auf und hebt das Asset hervor.
- Link-Felder nehmen interne Elemente per Drag-and-Drop aus den
  Bäumen entgegen (Dokument/Asset): Das Ziel wird mit derselben
  internen URL gefüllt und validiert wie bei der Auswahl im Dialog
  (`/_tonkago/document/<id>` bzw. `/asset/<id>`). Externe
  `https://`-Ziele werden weiterhin im Bearbeitungsdialog getippt;
  die bestehende Eingabe- und Auswahlfunktion bleibt unverändert.
  Die Drop-Handler der übrigen Felder (Bilder, Bricks, Areas,
  ReferenceInput) sind davon nicht betroffen.
- Das Auswahlfenster ist global für Seiten, Assets und Objekte
  aufgebaut (eine Tabelle mit Vorschau/Icon, Name, Typ und Pfad,
  Suche, Typ-Select und Pagination über die Grid-Endpunkte
  `/documents/grid`, `/assets/grid`, `/objects/grid`; der Baum
  bleibt als Navigation darunter). Die Typ-Filter der einzelnen
  Editables sind fest gesetzt und lassen sich im Auswahlfenster
  nicht aufweichen: Video-Editable nur `video`, Bild-Editable nur
  `image`, PDF-Editable nur `document`, Snippet-Editable nur
  `snippet`, Link-Ziel bei Dokumenten nur `page`/`link`. Ist ein
  Picker auf genau einen Typ beschränkt, zeigt der Typ-Select nur
  diese Option und ist gesperrt; die Auswahl-Validierung (Typ und
  Rechte) greift beim Übernehmen wie bisher.
- Der Auge-Schalter („Editables anzeigen“) umrandet bei aktivem
  Zustand alle Editables gestrichelt und zeigt ihre Namen; ohne
  aktiven Schalter bleiben die Felder ruhig und reagieren nur auf
  Hover/Fokus. Das gilt im Editor wie in der Vorschau.

## Platzierung

```html
{{ .Doc.Editable.Input "headline" (dict "placeholder" "Überschrift") }}
{{ .Doc.Editable.Textarea "intro" (dict "placeholder" "Einleitung") }}
{{ .Doc.Editable.Wysiwyg "body" }}
{{ .Doc.Editable.Image "hero" (dict "thumbnail" "hero" "title" "Bild hierher ziehen") }}
{{ .Doc.Editable.Link "cta" (dict "class" "button") }}
{{ .Doc.Editable.Area "content" (dict "allowed" (slice "headline" "wysiwyg") "limit" 5) }}
{{ .Doc.Editable.Brick "image" (dict "asset_id" "7") }}
```

`dict` erzeugt die Optionen, `slice` Listen. Area-Optionen (`allowed`,
`limit`, `label`) beschreibt `docs/controllers.md`. Im Editmode markiert der Core
die Editables für die Studio-Vorschau; öffentlich wird der gespeicherte
Inhalt ohne diese Marker ausgegeben.

## Input und Textarea

Beide werden im Studio direkt im Layout bearbeitet. `placeholder` zeigt
einen Hinweis für ein leeres Feld. Input ist einzeilig, Textarea mehrzeilig.

## WYSIWYG

Die Bearbeitung erfolgt direkt im Layout. Die Formatierungsleiste erscheint
nahe am aktiven Feld und kann mit Alt+F10 erreicht werden; Escape führt
zurück zum Text. Einfügen übernimmt im Inline-Modus nur Text.

Optional steuert `toolbar` die sichtbaren Funktionen:

```html
{{ .Doc.Editable.Wysiwyg "body" (dict "toolbar" (slice "bold" "italic" "link" "internalLink")) }}
```

Ohne Option erscheint die vollständige Leiste; eine leere Liste
`(slice)` blendet sie aus. Die Standardreihenfolge bleibt erhalten.
Ungültige Werte oder Namen zeigen im Editmode einen Fehler und verhindern
die Initialisierung des betroffenen Editors.

Verfügbar sind `undo`, `redo`, `format`, `bold`, `italic`, `underline`,
`strike`, `alignLeft`, `alignCenter`, `alignRight`, `alignJustify`,
`orderedList`, `bulletList`, `outdent`, `indent`, `link`, `internalLink`,
`unlink`, `copy`, `cut`, `paste` und `clear`. `link` öffnet die URL-Eingabe,
`internalLink` die interne Elementauswahl.

Die Auswahl begrenzt nur Bedienelemente, nicht Tastatur, Einfügen oder
erlaubtes HTML. Die serverseitige HTML-Allowlist gilt unabhängig davon.
WYSIWYG-Felder in Bricks verwenden dieselbe Toolbar-Konfiguration im
Feldmanifest oder ausdrücklich die `toolbar`-Option am Editable-Aufruf;
eine Template-Option hat Vorrang. Siehe die Dokumentation im
Brick-Repository.

### Formatvorlagen

Zusätzliche Vorlagen können in `templates/site/wysiwyg-styles.json` stehen:

```json
{
  "styles": [
    { "label": "Einleitung", "tag": "p", "class": "tonkago-rte-lead" }
  ]
}
```

Die Klasse muss mit `tonkago-rte-` beginnen; CSS-Regeln gehören ins
Site-Theme. Erlaubt sind `p`, `h1`–`h6`, `blockquote` und `pre`.
Die Datei wird beim Serverstart validiert und geladen. Der HTML-Sanitizer
erhält diese Klassenfamilie und Textausrichtung; andere Klassen und
Inline-CSS werden entfernt.

## Image

`thumbnail` wählt eine Thumbnail-Konfiguration, `title` ist der Hinweis im
Editmode. `uploadFolderID` oder `uploadPath` steuern das Upload-Ziel;
andernfalls wird `uploads` im Asset-Wurzelverzeichnis verwendet. Leere Bilder
zeigen im Editmode eine Drop-Fläche, öffentlich keinen Platzhalter.
Das Upload-Ziel wird ausdrücklich über die Template-Option übergeben;
gleichnamige gespeicherte Daten allein konfigurieren es nicht.

Alt-Text und Titel stammen aus den Asset-Metadaten; ein ausdrücklich
gesetzter Alt-Text am Editable hat Vorrang. Das Bildmenü bietet Auswahl,
Upload, Zuschneiden, Marker/Hotspots, Öffnen und Auffinden des Assets.
Bildattribute können etwa mit `imgAttributes` angegeben werden:

```html
{{ .Doc.Editable.Image "hero" (dict "thumbnail" "hero" "imgAttributes" (dict "class" "hero" "loading" "lazy")) }}
```

Unterstützt werden außerdem `pictureAttributes`, `sourceAttributes`,
`useDataSrc`, `disableImgTag`, `alt` und die Go-Callbacks
`pictureCallback`, `sourceCallback`, `imgCallback`. Übliche unkritische
Attribute sowie `data-*` und `aria-*` sind erlaubt; URL- und
Event-Handler-Attribute werden abgewiesen.

Für Asset-IDs aus Objektfeldern oder Controller-Daten ist dieselbe Ausgabe
auch ohne Editable verfügbar:

```html
{{ $image := .Doc.Asset.Thumbnail .Data.image "content" }}
<img src="{{ $image.URL }}" alt="Beispiel">
{{ $image.HTML (dict "alt" "Beispiel" "imgAttributes" (dict "class" "teaser" "loading" "lazy")) }}
```

`.URL` liefert die Standard-URL; `.Media "(max-width: 600px)"` liefert die
URL einer konfigurierten Media Query. `.HTML` unterstützt dieselben
Bildattribute und Callbacks wie das Image-Editable. Öffentliches HTML
enthält 1x-/2x-`srcset`, soweit die 2x-Ausgabe sicher innerhalb der
Pixelgrenze liegt; andernfalls bleibt die URL ohne 2x-Alternative.
Bei Transformationsketten wird die Pixeldichte nach der Kette skaliert:
Ein 2x-Bild gewinnt nach einer Verkleinerung keine zusätzlichen Bilddetails.

Für Asset-Ordner liefern `.Doc.Asset.Children folderID` direkte Kinder und
`.Doc.Asset.Descendants folderID` alle Nachfahren. Optional begrenzt ein
zweites Argument den Typ (`folder`, `image`, `document`, `video`, `audio`,
`other`). In der Vorschau werden nur lesbare Einträge und durchsuchbare
Unterordner berücksichtigt. `.Doc.Asset.List` löst gespeicherte Asset-ID-Listen
auf. Die zurückgegebenen Einträge besitzen `ID`, `Type`, `IsImage`, `Alt`
und `Title` und können ausdrücklich an `.Doc.Asset.Thumbnail` übergeben werden.

## Link

Der Editmode zeigt den Link und einen Bearbeitungsdialog. Der Dialog
unterstützt Text, Zielpfad, Fensterziel, Parameter, Anker, Titel,
Zugriffstaste, Relation, Tabindex und Klasse. Dokumente und Assets können
intern ausgewählt werden – oder per Drag-and-Drop aus dem Baum auf das
Link-Feld gezogen werden (siehe „Darstellung im Studio“). Die
Template-Option `class` ergänzt die Klasse.
Für `_blank` wird ohne explizite Relation `rel="noopener"` gesetzt.

## Select

`store` enthält Paare aus Wert und Beschriftung, `defaultValue` setzt die
Vorauswahl im Editmode. Öffentlich rendert `Select` selbst nichts;
`.Doc.Editable.Value` liest den gespeicherten Wert:

```html
{{ .Doc.Editable.Select "color" (dict "store" (slice (slice "light" "Hell") (slice "dark" "Dunkel")) "defaultValue" "light") }}
<p>Farbe: {{ .Doc.Editable.Value "color" }}</p>
```

## Eigene Editable-Typen

Zusätzliche Typen liegen unter `TONKAGO_EDITABLES_DIR` und werden mit
`{{ .Doc.Editable.Custom "typ" "name" }}` platziert. Das Manifest kann über
`editor_kind` das Studio-Widget bestimmen. Die eingebauten Typen
`input`, `textarea`, `wysiwyg`, `image` und `link` sind geschützt.
Ein unbekannter Typ rendert öffentlich nichts. Weitere Informationen zur
Erweiterung stehen in [bundles.md](bundles.md).

Beispiel – die Studio-Widgets für Video/PDF/Snippet zuständig machen
(Ordnername beliebig, der Manifest-Schlüssel steuert den Marker-Typ):

```text
<editables>/core_video/brick.json   →  "key": "core/video"
<editables>/core_video/render.html  →  {{ if .asset_id }}<video …>{{ end }}
```

```html
{{ .Doc.Editable.Custom "core/video" "trailer" }}
{{ .Doc.Editable.Custom "core/pdf" "broschuere" }}
{{ .Doc.Editable.Custom "core/snippet" "teaser_snippet" }}
{{ .Doc.Editable.Custom "core/renderlet" "produkt_teaser" }}
```

Multiselect und Checkbox brauchen im Editmode die Widgets, die das
Studio erwartet: `<select multiple data-tonkago-values="[…]">` bzw.
das `<input type="checkbox">` als Marker selbst.
