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

Checkbox, Multiselect, Table, Numeric, Date, PDF, Video, Snippet, Renderlet,
Block und ScheduledBlock sind in diesem Core-Stand keine bereitgestellten
Editable-Methoden. Vorhandene Studio-Bausteine dafür bedeuten noch keine
vollständige Core-Unterstützung.

## Platzierung

```html
{{ .Doc.Editable.Input "headline" (dict "placeholder" "Überschrift") }}
{{ .Doc.Editable.Textarea "intro" (dict "placeholder" "Einleitung") }}
{{ .Doc.Editable.Wysiwyg "body" }}
{{ .Doc.Editable.Image "hero" (dict "thumbnail" "hero" "title" "Bild hierher ziehen") }}
{{ .Doc.Editable.Link "cta" (dict "class" "button") }}
```

`dict` erzeugt die Optionen, `slice` Listen. Im Editmode markiert der Core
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
intern ausgewählt werden. Die Template-Option `class` ergänzt die Klasse.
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
