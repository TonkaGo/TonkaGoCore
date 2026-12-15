# Übersetzungen

Texte in Seiten-, Layout-, E-Mail- und Brick-Templates können mit
`html/template` übersetzt werden:

```html
{{ .Doc.Translation.Translate "Keine Bilder gewählt." }}
{{ .Doc.Translation.Translate "Warenkorb" "shop" }}
{{ .Doc.Translation.Translate "Feldtitel" "studio" }}
```

Der optionale zweite Parameter ist der Bereich. `messages` ist die Vorgabe
für die Website; `studio` enthält Studio-Texte, weitere klein geschriebene
Bereiche können Bundles nutzen. Bereichsnamen dürfen Ziffern, Unterstriche
und Punkte enthalten. Schlüssel sind groß-/kleinschreibungsabhängig.

Die Dokumentsprache und ihre konfigurierte Fallback-Kette bestimmen die
Ausgabe (siehe unten). Fehlt der Schlüssel vollständig, wird der
übergebene Text als Ausgabe verwendet. Das automatische Anlegen
fehlender Schlüssel in der Default-Sprache passiert **nur in der
angemeldeten Studio-Vorschau** — bei öffentlichen Aufrufen wird nichts
geschrieben (sonst könnten Besucher über Schlüsseltexte unbegrenzt
Zeilen erzeugen). Bestehende Übersetzungen werden dabei nicht
überschrieben; Fehler beim Speichern brechen das Rendern ab. Pro Render
werden höchstens 128 fehlende Schlüssel angelegt.

Nur ausdrücklich an `Translate` übergebene Texte werden erfasst. Da diese
auch beim öffentlichen Aufruf dauerhaft gespeichert werden, dürfen keine
personenbezogenen Daten, Suchbegriffe oder sonstigen vom Besucher
beeinflussten Werte als Schlüssel übergeben werden. Für dynamische Inhalte
feste Schlüssel verwenden und die Inhalte getrennt ausgeben.

Unter **Übersetzungen** im Studio werden die Bereiche getrennt angezeigt;
zusätzliche Bundle-Bereiche lassen sich auswählen. Ein CSV- oder
XLIFF-Export umfasst den gewählten Bereich und trägt ihn in der Datei.
Importe mit einem abweichenden Bereich werden abgewiesen. Ältere Dateien
ohne Bereich werden in den ausgewählten Bereich importiert. Änderungen
invalidieren den SSR-Cache.

`.Doc.Translation.T "technischer.schluessel"` verwendet `messages` und
erfasst keine fehlenden Schlüssel. Die früheren flachen Aufrufe `.Doc.T`
und `.Doc.Translate` stehen nicht mehr zur Verfügung; bestehende Templates
müssen auf den Namensraum umgestellt werden. Migration 0045 übernimmt bisher gemeinsam verwendete
Übersetzungen in `messages` und kopiert sie für bestehende Studio-Labels
auch nach `studio`. Danach sind beide Bereiche unabhängig.

## Studio-Oberfläche

Die Studio-Oberfläche verwendet saubere englische Schlüssel
(dot-case-Identifier wie `common.cancel` oder `documents.publish`).
Im Studio-Code dienen `t("key")` beziehungsweise `useT()`
(`studio/src/studio/i18n`) mit Platzhaltern wie
`t("objects.count", { count })`. Englisch ist die Fallback-Sprache:
`studio/src/studio/i18n/catalog.ts` wird beim Build aus
`translations/studio-en.csv` erzeugt (`bun scripts/build-catalog.mjs`)
und enthält die englischen Texte. Fehlt ein Schlüssel überall, bleibt
der Schlüssel selbst sichtbar.

Die Texte der angemeldeten Benutzersprache kommen aus dem Bereich
`studio` der Datenbank und liegen über dem englischen Fallback. Ein
Sprachwechsel im Profil lädt die Texte neu. Die Studio-Sprachen sind
unabhängig von den Seitensprachen; bereitgestellt sind Englisch,
Deutsch, Französisch, Italienisch und Spanisch, weitere Sprachcodes
werden bei Bedarf angelegt.

`bun scripts/extract-i18n.mjs > studio-keys.csv` (im Ordner `studio/`)
listet alle verwendeten Schlüssel als CSV-Skelett; `bun run build`
erzeugt den englischen Fallback neu.

## Seiten-Sprachen und Fallback-Ketten

Es gibt zwei getrennte Sprachbegriffe:

- **Seiten-Sprachen** (Verwaltung → Sprachen; in den
  Systemeinstellungen unter Lokalisierung dieselben Datensätze):
  die Sprachen der Website (Codes wie `de`, `en`, `fr`, `de_CH`). Jede
  Sprache hat Name, Aktiv-Flag, Default-Flag, Pflicht-Flag und eine
  **geordnete Fallback-Kette** (z. B. `fr → de → en`). Der Code ist
  nach dem Anlegen fest (Identität für Seiten, lokalisierte Felder und
  Übersetzungszeilen) — änderbar sind Name, Aktiv/Default/Pflicht und
  die Kette.
- **Studio-Sprache**: die Oberflächensprache des angemeldeten Users
  (Profil-Einstellung; fest die fünf Studio-Sprachen aus den
  Katalogen) — unabhängig von den konfigurierten Seiten-Sprachen.

Beim Rendern gilt für `Translate`/`T` und lokalisierte Objektfelder
die Kette: **Sprache der Seite → ihre konfigurierten Fallbacks →
Default-Sprache** (dedupliziert, Texte werden pro Request einmal
vorgeladen). Fehlt ein Text in der ganzen Kette, greift der
übergebene Schlüsseltext als Ausgabe.

Neue Dokumente erben die Sprache automatisch: explizit gewählte
Sprache gewinnt, sonst die des Eltern-Dokuments, sonst die
Default-Sprache der Site. Es gibt dafür keine globale
System-Auswahl — die Studio-Sprache bleibt eine reine
Profil-Einstellung pro User.

## Kataloge

Mitgelieferte Kataloge installiert das Kommando
`tonkago translations install` (fehlende Schlüssel, mit `--overwrite`
werden bestehende Texte ersetzt); der Serve-Prozess liest Kataloge beim
Start nicht mehr:

- **Core:** `translations/studio-<sprache>.csv` für die fünf
  CMS-Sprachen (embedded, wie MigrationsFS).
- **Bricks:** Die Manifesttexte (Brick, Felder, Einstellungen, Optionen)
  erhalten stabile Schlüssel wie `brick.<key>.label`,
  `brick.<key>.fields.<feld>.label` und
  `brick.<key>.settings.<feld>.options.<wert>.label` (Werte sind
  URL-codiert). Ausgangssprache ist Englisch; ohne Übersetzung zeigt das
  Studio den Manifesttext.
- **Bundles:** Kompilierte Bundles können das Interface
  `bundle.TranslationProvider` implementieren und eigene Kataloge
  bereitstellen.

Installation und Aktualisierung laufen über zwei Wege:

- **Kommandozeile:** `tonkago translations install` ergänzt fehlende
  Schlüssel; `tonkago translations install --overwrite` ersetzt
  bestehende Katalogtexte durch die mitgelieferten Werte.
- **Studio:** Unter **Übersetzungen** im Bereich `studio` ersetzt die
  Schaltfläche „Kataloge aktualisieren“ bestehende Katalogtexte durch
  die mitgelieferten Werte (Bestätigungsdialog, `settings.manage`);
  eigene Schlüssel bleiben unberührt. Ohne Überschreiben werden nur
  fehlende Schlüssel ergänzt.

Katalogschlüssel können übersetzt, aber nicht gelöscht werden; für
leere Zellen zeigt das Studio den mitgelieferten Katalogtext als
Rückfall an. Katalogzeilen für nicht konfigurierte Seitensprachen
werden übersprungen.
