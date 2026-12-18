# Assets: Dateien, Bilder, Videos

Alle hochgeladenen Dateien liegen im Bereich **Assets**. Das Original bleibt
immer erhalten, Vorschaubilder werden daraus berechnet.

## Hochladen

Dateien in den Baum oder die Übersicht ziehen. Grosse Dateien gehen in Teilen
über die Leitung, bis 10 GB. Nötig sind das Recht **Assets hochladen** und
**Erstellen** im Zielordner.

Jeder Upload wird geprüft, egal woher er kommt:

| Prüfung | Ergebnis |
|---|---|
| Programme (Windows, Linux, macOS), Skripte | abgelehnt |
| HTML, PHP und Dateien mit eingebettetem Script | abgelehnt |
| ZIP, JAR, APK | abgelehnt |
| Word, Excel, PowerPoint (`.docx`, `.xlsx`, `.pptx`) | derzeit ebenfalls abgelehnt; als PDF hochladen |
| SVG | wird bereinigt, bei unsicherem Inhalt abgelehnt |

Einen **Virenscanner enthält TonkaGo nicht**. Wer Dateien von Fremden annimmt,
sollte einen vorschalten.

## Wer eine Datei abrufen kann

Eine hochgeladene Datei ist zunächst nur im Studio sichtbar. Öffentlich wird sie,
sobald eine **veröffentlichte Seite** sie verwendet: in einem Bild-, Galerie- oder
Videofeld, in einem [Brick](bricks.md) mit dem Feld `asset_id` oder `asset_ids`,
als Link im Text oder als Vorschaubild für soziale Medien.

> **Datenobjekte zählen dabei nicht.** Ein Bild, das nur an einem Produkt oder
> einer News hängt, bekommen Besucher nicht zu sehen, auch wenn das Objekt
> veröffentlicht ist. Bis der Core das unterstützt, muss das Bild zusätzlich auf
> einer veröffentlichten Seite vorkommen.

## Bilder bearbeiten

**Bearbeiten** öffnet den Bildeditor: zuschneiden, drehen, spiegeln, skalieren
und Fokuspunkt setzen. Das Ergebnis ist eine neue Version. Der **Fokuspunkt**
bleibt beim Zuschneiden immer im Bild. Mit dem
[KI-Bundle](https://github.com/TonkaGo/TonkaGoAI) kommt die Bearbeitung per Text
dazu.

## Thumbnails

Unter **Verwaltung → Medien** legst du benannte Grössen an, zum Beispiel `card`
und `content`. Templates nennen nur den Namen:

```html
{{ .Doc.Asset.Image 42 "card" }}
{{ .Doc.Asset.Image .Data.image "card" (dict "class" "rounded" "alt" "Titel") }}
{{ .Doc.Editable.Image "hero" (dict "thumbnail" "content") }}
```

Ausgegeben wird ein fertiges Bild für normale und scharfe Displays, mit Varianten
pro Bildschirmgrösse als `<picture>`. Ändert sich die Konfiguration, werden die Bilder neu berechnet.

| Einstellung | Werte |
|---|---|
| Modus | `focus` zuschneiden um den Fokuspunkt, `fit` einpassen, `stretch` strecken |
| Format | `auto` (WebP, sonst JPEG), `jpeg`, `png`, `webp`, `avif`, `gif`, `tiff`, `original` |
| Qualität | Kompression |
| Hohe Auflösung | Faktor für scharfe Displays |
| Varianten | eigene Grösse pro Media Query, zum Beispiel `(max-width: 600px)` |
| Schritte | `cover`, `contain`, `resize`, `crop`, `scale_width`, `scale_height`, `trim`, `grayscale`, `sepia`, `sharpen` |

Nur die Adresse statt des ganzen Bildes, zum Beispiel für einen Hintergrund:

```html
{{ $t := .Doc.Asset.Thumbnail 42 "card" }}
<div style="background-image: url('{{ $t.URL }}')"></div>
```

## Videos

Eigene Konfigurationen erzeugen Videos in mehreren Grössen (MP4, WebM) und ein
Standbild:

```html
{{ $v := .Doc.Asset.VideoThumbnail 43 "content" }}
```

Das braucht `ffmpeg` und `ffprobe`, im offiziellen Image sind beide enthalten.
Berechnet wird im Hintergrund, vergrössert wird nie.

## Ordner ausgeben

```html
{{ range .Doc.Asset.Children 12 "image" }}
  {{ $.Doc.Asset.Image .ID "card" (dict "alt" .Alt) }}
{{ end }}
```

`12` ist die ID des Ordners. `Children` liefert die direkten Einträge,
`Descendants` auch die Unterordner, aber nur Dateien, die schon öffentlich sind.

## Metadaten, Ersetzen, Verwendung

- **Metadaten:** Titel, Alt-Text, Copyright und eigene Felder. EXIF-Daten zeigt
  das Studio an.
- **Ersetzen:** neue Datei, gleiche Verknüpfungen. Alle Seiten zeigen danach das
  neue Bild.
- **Abhängigkeiten:** zeigt, wo eine Datei verwendet wird, bevor du sie löschst.
- **Herunterladen:** einzeln oder als ZIP.

## Aufräumen

```bash
tonkago assets cleanup-orphans           # zeigt Dateien ohne Eintrag
tonkago assets cleanup-orphans --apply   # löscht sie
```

## Für Bundles

`bundle.ImageAssetHost` bearbeitet Bilder, `bundle.ImageImportHost` und
`bundle.VideoImportHost` importieren Medien mit Copyright, siehe
[bundles.md](bundles.md#bilder-importieren-bundleimageimporthost).
