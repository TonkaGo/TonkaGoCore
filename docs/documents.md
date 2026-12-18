# Dokumente: Seiten, Versionen, Workflows

Dokumente sind alles, was im Seitenbaum liegt.

| Typ | Zweck |
|---|---|
| `document` | Seite der Website |
| `snippet` | wiederverwendbarer Inhalt, zum Beispiel ein Footer |
| `email` | E-Mail-Vorlage, siehe [emails.md](emails.md) |
| `link` | Navigationspunkt auf eine Seite, Datei oder URL |
| `folder` | Ordner ohne eigene Seite |

## Einstellungen einer Seite

| Einstellung | Wirkung |
|---|---|
| Vorlage | Template aus `templates/site/documents/` |
| Controller | Go-Logik der Seite, siehe [controllers.md](controllers.md) |
| Sprache | Sprache der Seite; Übersetzungen werden verknüpft |
| Titel, Beschreibung, Canonical, Robots | Angaben für Suchmaschinen, ausgegeben von `{{ .Doc.SeoHead }}` |
| Navigationsname, -titel, ausblenden | Darstellung in `.Navigation` |
| Statische Seite | fertiges HTML ausliefern, mit Lebensdauer in Minuten |
| Eigenschaften | freie Werte, vererbbar an Unterseiten: `{{ .Doc.Property "theme" }}` |

Navigation im Layout:

```html
<nav>
  {{ range .Navigation }}
    <a href="{{ .Path }}">{{ .Label }}</a>
    {{ range .Children }}<a href="{{ .Path }}">{{ .Label }}</a>{{ end }}
  {{ end }}
</nav>
```

## Entwurf, Version, veröffentlicht

| Stand | Entsteht durch | Sichtbar für |
|---|---|---|
| privater Entwurf | automatisches Speichern, KI-Assistent | nur dich |
| Version | **Entwurf speichern** | alle mit Leserecht |
| veröffentlicht | **Speichern & Veröffentlichen** | Besucher |

Der private Entwurf ist keine Version. Weicht er beim nächsten Öffnen von der
Seite ab, fragt das Studio, ob du weitermachen oder ihn verwerfen willst.

### Versionen

Jede Version lässt sich ansehen, wiederherstellen, direkt veröffentlichen und
löschen. Nicht löschbar sind die neueste, die zuletzt veröffentlichte,
angeheftete und eingeplante Versionen.

Ein stündlicher Job räumt auf. Standard: die neuesten 10 Versionen bleiben
immer, ältere werden nach 30 Tagen gelöscht. Einstellbar unter
**Systemeinstellungen → Versionen** oder per
[Umgebungsvariable](deployment.md#configuration), getrennt für Dokumente, Assets
und Objekte.

### Zeitplan

Unter **Zeitplan** lässt sich ein Element zu einem Zeitpunkt (UTC)
veröffentlichen oder zurückziehen. Der Job prüft alle 30 Sekunden.

### Bearbeitungssperre

Wer ein Element bearbeitet, sperrt es für 10 Minuten; die Sperre verlängert sich
während der Arbeit. Andere sehen, wer daran arbeitet, und können übernehmen.

### Papierkorb

Gelöschte Elemente bleiben 30 Tage im Papierkorb und lassen sich
wiederherstellen. Frist und automatisches Leeren stehen in den
Systemeinstellungen.

## Workflows

Ein Workflow gibt einem Element einen Status, zum Beispiel für eine Freigabe. Er
steht in `config/workflows.json` im Datenverzeichnis (anderer Ort:
`TONKAGO_WORKFLOWS_FILE`):

```json
{
  "workflows": {
    "review": {
      "label": "Freigabe",
      "initial_place": "draft",
      "places": { "draft": "In Arbeit", "review": "Zur Prüfung", "approved": "Freigegeben" },
      "transitions": [
        { "from": "draft", "to": "review", "label": "Zur Prüfung geben" },
        { "from": "review", "to": "approved", "label": "Freigeben", "right": "publish" },
        { "from": "review", "to": "draft", "label": "Zurück an Redaktion" }
      ],
      "element_kinds": ["document", "object"]
    }
  }
}
```

`right` legt fest, welches Recht der Übergang braucht: `save` (Standard),
`publish`, `rename` oder `delete`. Oben darf also nur freigeben, wer auch
veröffentlichen darf. Ein unbekannter Wert verhindert den Start.

Der Status dient der Abstimmung im Team. Er verhindert das Veröffentlichen
nicht; das steuern die [Rechte](permissions.md).

## Mehrere Websites

Eine Installation bedient mehrere Websites mit eigenen Domains, Sprachen,
Absendern und Vorlagen.

1. Im Dokumentenbaum eine Startseite für die neue Website anlegen.
2. Im Kontextmenü die Seite als Website einrichten: Schlüssel, Domains,
   Hauptdomain.
3. Abweichende Vorlagen unter `templates/sites/<schlüssel>/` ablegen, mit
   denselben Pfaden wie im Standard-Theme. Fehlt eine Datei, gilt der Standard.

Controller für eine einzelne Website registriert
`tonkago.WithSiteActions("<schlüssel>", …)`. Details:
[deployment.md](deployment.md#multisite-themes).
