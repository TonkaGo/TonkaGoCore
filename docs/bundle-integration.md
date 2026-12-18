# Bundle-Integration ins Studio (`tonkago.Integration`)

Anleitung für Bundle-Entwickler: Wie ein Bundle seine Funktionen
deklarativ ins TonkaGo-Studio einhängt — **ohne Core- oder
Studio-Änderung** und ohne eigenes Studio-JS zu schreiben. Alles
bleibt im Bundle; der Host generiert das Studio-Modul aus der
Deklaration. Mehrere Bundles registrieren über denselben Vertrag
nebeneinander (z. B. Shop-Kundenaktionen, Newsletter-Versand,
KI-Übersetzung). Grundlagen: [bundles.md](bundles.md),
`ARCHITECTURE.md` §Erweiterbarkeit.

## Inhaltsverzeichnis

1. [Überblick](#1-überblick)
2. [Schnellstart](#2-schnellstart)
3. [Die Deklaration `Integration`](#3-die-deklaration-integration)
4. [Endpunkt-Vertrag](#4-endpunkt-vertrag)
5. [Vollständiges Beispiel](#5-vollständiges-beispiel)
6. [Sicherheit](#6-sicherheit)
7. [Wann das native Studio-Modul nötig ist](#7-wann-das-native-studio-modul-nötig-ist)
8. [Checkliste für Bundle-Autoren](#8-checkliste-für-bundle-autoren)

## 1. Überblick

Ein Bundle implementiert das optionale Interface
`tonkago.IntegrationProvider`:

```go
type IntegrationProvider interface {
    Integration() tonkago.Integration
}
```

Beim Start validiert der Host die Deklaration
(`Integration.Validate`, siehe Abschnitt 6) und serviert daraus
unter `/admin/plugins/<key>/integration-module.js` das generierte
Studio-Modul — hinter der Plugin-Guard (Session, Passwort-Stempel,
CSRF für schreibende Methoden, Manifest-Permissions,
`frame-ancestors 'self'`). Das Studio lädt es wie jedes
Bundle-Modul und zeigt die registrierten Einträge an den
Andockpunkten:

| Bereich | Wo im Studio |
|---|---|
| `Tabs` | Eigene Arbeits-Tabs (Iframe der Bundle-Seite) |
| `Nav` | Navigation unter „Erweiterungen", optional Icon-Rail |
| `ContextMenus` | Rechtsklick-Menüs der Dokument-/Objekt-/Asset-Bäume |
| `EditorActions` | Fussleisten-Buttons im Dokument-/Objekt-Editor („Mehr"-Bereich) |
| `WysiwygActions` | Buttons in der Rich-Text-Leiste (Objekt- und Dokument-Editor) |
| `FieldWidgets` | Editor-Widget für einen eigenen Feldtyp |
| `DocumentPanels` | Prompt-Panel in der rechten Seitenleiste des Seiteneditors (z. B. „Seitenbau mit KI“) |
| `ImageTools` | Werkzeug in der Leiste des Bild-Editors (Assets → Bearbeiten), z. B. „KI“-Bildbearbeitung |

**DocumentPanels:** Das Studio zeigt das Panel als eigenen Abschnitt in der Seitenleiste von Seiten
und Snippets (Verlauf, Bereichsauswahl, Eingabefeld). Vor jedem Lauf legt der Editor seinen aktuellen Stand im
privaten Entwurf des Benutzers ab, ohne eine Version anzulegen. Danach sendet er pro Bereich `POST <ActionEndpoint>` mit
`{id, prompt, area, language, run, areas: [{name, allowed, limit}], bricks: [{key, label, description, fields}], history}`.
`fields` enthält auch die Asset-Listen aus den Brick-Einstellungen (`type: "assetlist"`); `asset_types` nennt
bei Asset-Feldern die erlaubten Asset-Typen.
`run` ist für alle Bereiche eines Auftrags gleich.
Antwort: `{message, changed}`. Bei `changed: true` übernimmt der Editor den Bereich aus dem Entwurf als
ungespeicherte Änderung. Das Bundle liest und schreibt dafür über `bundle.DocumentDraftHost`
(`DraftEditables`, `SaveDraftEditables`: mit Rechten und Sanitizing wie ein Studio-Speichern), nie direkt in
Core-Tabellen oder Dateien. Eine Version entsteht erst, wenn der Benutzer speichert oder veröffentlicht.
„Letzten Auftrag rückgängig“ im Panel stellt den Editor-Stand von vor dem Auftrag wieder her.

Mit `HistoryEndpoint` bleibt der Verlauf erhalten: Beim Öffnen lädt das Panel
`GET <HistoryEndpoint>?id=<Dokument>` mit der Antwort `{messages: [{role, text, user, at, proposal}]}`,
älteste zuerst (`role`: `user`, `assistant` oder `error`). Das Bundle schreibt den Verlauf selbst und
prüft dabei das Ansehen-Recht der Seite.

**ImageTools:** Das Studio zeigt das Werkzeug als Knopf neben Drehen und Spiegeln.

1. Ein Klick öffnet über dem Bild eine Prompt-Leiste mit den Schnellaktionen (`Presets`, Schlüssel und
   Label; den Prompt kennt nur das Bundle) und einem Pinsel. Mit dem Pinsel markiert man direkt auf dem
   Bild den Bereich.
2. „Vorschau erzeugen“ sendet `POST <ActionEndpoint>` mit
   `{action:"generate", asset_id, prompt, preset, mask, token}`.
   - `mask` ist ein PNG als Data-URL, bemalte Pixel sind deckend.
   - `token` setzt eine vorhandene Vorschau fort.
   Antwort: `{token, preview_url, width, height, message}`.
3. Die Vorschau ersetzt das Bild im selben Canvas. Das generierte Modul lädt `preview_url` nur aus dem
   Plugin-Pfad des Bundles.
4. `{action:"apply", asset_id, token}` speichert die Vorschau als neue Version,
   `{action:"discard", asset_id, token}` verwirft sie.

Lesen und Speichern laufen über `bundle.ImageAssetHost` (siehe `docs/bundles.md`). `Permission` blendet
das Werkzeug für Benutzer ohne dieses Recht aus.

`Mode: "page"` sendet einen Auftrag für die ganze Seite (ohne Bereichsschleife und ohne Speichern
vorher). Die Antwort darf einen Vorschlag enthalten:
`{message, changed, proposal: {id, status, blocked, review: {ok, findings}, files: [{path, change, added, removed, diff}]}}`.
Das Studio zeigt die Dateien mit Diff, das Prüfergebnis und die Knöpfe Übernehmen/Verwerfen,
nach dem Übernehmen „Rückgängig“. Diese Knöpfe senden `{id, action: "apply"|"discard"|"undo", proposal}`
an denselben Endpoint. `Permission` blendet das Panel für Benutzer ohne dieses globale Recht aus
(der Endpoint prüft selbst). Beispiel: „Theme & Bricks mit KI“ im KI-Bundle, das über
`bundle.ProjectFilesHost` nur Theme-Dateien schreibt (siehe docs/bundles.md).
Eine Datei mit `download: true` und `content` wird nicht geschrieben; das Studio zeigt dafür
einen Download-Knopf (z. B. Go-Controller, die ein Entwickler einbaut). Enthält ein Vorschlag nur
solche Dateien, fehlt der Knopf Übernehmen.

**Gruppen:** Panels mit gleichem `Group` erscheinen als ein Abschnitt (`GroupLabel`, `GroupIcon`)
mit Umschalter; `Label` benennt dann den Modus. Jedes Panel bleibt mit eigenem Verlauf montiert.
Sieht ein Benutzer nur ein Panel der Gruppe, entfällt der Umschalter. Beispiel: „KI-Assistent“ mit
den Modi „Inhalte“ und „Design & Code“ im KI-Bundle.

Wer volles Custom-React braucht (eigene Formulare, Diagramme),
liefert zusätzlich ein handgeschriebenes natives Studio-Modul
(`BundleManifest.StudioModule`, SDK `registerTab` usw.) — ein
deklarierter `StudioModule`-Pfad gewinnt immer; die generierte
Deklaration füllt nur Lücken (Abschnitt 7).

## 2. Schnellstart

**Schritt 1 — Deklarieren** (in eurem Bundle-Paket):

```go
func (b *Bundle) Integration() tonkago.Integration {
    return tonkago.Integration{
        ContextMenus: []tonkago.ElementActionSpec{{
            Key: "translate-page", Label: "Seite übersetzen",
            Icon: "translate",
            OnlyKinds: []string{tonkago.IntegrationKindDocument},
            ActionEndpoint: "/actions/translate-page",
        }},
    }
}
```

**Schritt 2 — Endpunkt im Admin-Handler** (voller Pfad, siehe
„Routing" in [bundles.md](bundles.md)):

```go
mux.HandleFunc("POST /admin/plugins/<key>/actions/translate-page", b.translatePage)
```

**Schritt 3 — Binary bauen, Studio neu laden.** Der Eintrag erscheint
im Rechtsklick-Menü der Dokumente; ein Klick POSTet an euren
Endpunkt.

## 3. Die Deklaration `Integration`

```go
type Integration struct {
    Tabs           []TabSpec             `json:"tabs,omitempty"`
    Nav            []NavSpec             `json:"nav,omitempty"`
    ContextMenus   []ElementActionSpec   `json:"context_menus,omitempty"`
    EditorActions  []ElementActionSpec   `json:"editor_actions,omitempty"`
    WysiwygActions []WysiwygActionSpec   `json:"wysiwyg_actions,omitempty"`
    FieldWidgets   []FieldWidgetSpec     `json:"field_widgets,omitempty"`
    DocumentPanels []DocumentPanelSpec   `json:"document_panels,omitempty"`
    ImageTools     []ImageToolSpec       `json:"image_tools,omitempty"`
}
```

### 3.1 Tabs

`TabSpec{Kind, Title, Route, Icon}` — `Kind` ist der eindeutige
Registry-Schlüssel (nur Bezeichnerzeichen), `Route` ein relativer
Pfad unter eurem Plugin-Prefix (z. B. `"/translate"`). Der Tab rendert
eure Admin-Seite als Iframe in der Studio-Oberfläche.

### 3.2 Navigation

`NavSpec{Key, Label, Icon, Module, Route, Parent, Sidebar}`.
`Module` verweist auf einen Tab-`Kind` und öffnet ihn. `Route`
(ohne `Module`) zeigt auf eine Bundle-Seite. `Parent` gruppiert
(üblich `"extensions"`), `Sidebar: true` zeigt zusätzlich einen
Button in der linken Icon-Rail.

### 3.3 Kontextmenüs & Editor-Aktionen

`ElementActionSpec{Key, Label, Icon, Kind, OnlyKinds,
ActionEndpoint}`. `OnlyKinds` schränkt auf `"document"`, `"object"`
und/oder `"asset"` ein (`tonkago.IntegrationKindDocument` usw.);
leer = alle passenden Andockpunkte. Schlüssel müssen pro Bundle
eindeutig sein. Dieselbe Aktion darf in beiden Listen stehen (z. B.
Kontextmenü *und* Editor-Button) — dann dedupliziert der Host
nicht, beide Einträge führen zum selben Endpunkt.

### 3.4 WYSIWYG-Aktionen

`WysiwygActionSpec{Key, Label, Icon, ActionEndpoint}` — Buttons in
der gemeinsamen Rich-Text-Leiste. Siehe Vertrag in Abschnitt 4.3.

### 3.5 Feld-Widgets

`FieldWidgetSpec{FieldType, Widget}` wählt für einen Feldtyp ein
deklaratives Widget: `select` (Optionen aus der Felddefinition),
`text`, `textarea`, `checkbox`, `number`. Nur diese geschlossene
Menge ist erlaubt. Für eigene Feldtypen kombiniert mit
`FieldTypeProvider` deklarieren; reiche Custom-Widgets bleiben dem
nativen Modul vorbehalten.

## 4. Endpunkt-Vertrag

Alle Aktionen laufen als **POST** an
`/admin/plugins/<key><ActionEndpoint>` — **same-origin**, mit
Session-Cookie und `X-CSRF-Token` (das generierte Modul holt das
Token von `/auth/me`). Die Plugin-Guard prüft vor jedem Aufruf
Session, Passwort-Stempel (Passwortwechsel entwertet alte
Sessions), CSRF im Constant-Time-Vergleich und die
Manifest-Permissions. Ihr baut **keine** eigene Auth.

### 4.1 Kontextmenü / Editor-Aktion

Anfrage (JSON):

```json
{ "kind": "document", "id": 239, "key": "ca-token", "path": "/login/ca-token", "type": "page" }
```

Antwort (JSON, optional):

```json
{ "message": "Seite ins Englische übersetzt." }
```

- `message` wird als Toast gezeigt — **reiner Text**, auf 300
  Zeichen gekürzt, HTML-Zeichen werden entfernt. Nie HTML liefern.
- Fehler: HTTP-Status ≥ 400 mit `{ "message": "…" }` oder
  `{ "error": "…" }` → Fehler-Toast.
- Body-Limit der Plugin-Pipeline gilt; grosse Nutzlasten gehören
  hinter einen eigenen Prozess-Endpunkt mit Streaming.

### 4.2 Rechte im Bundle prüfen

Der eingeloggte Studio-Benutzer steht hinter dem Endpunkt; prüft
zusätzlich mit `bundle.Host.Can(ctx, access, kind, path, right)`
(`"view"`, `"save"`, `"publish"` …), bevor ihr lesend/schreibend
eingreift. Das generierte Modul kennt eure Permissions nicht —
die Durchsetzung bleibt Server-Aufgabe (eures Handlers bzw. des
Host-API-Scope).

### 4.3 WYSIWYG-Aktion

Anfrage:

```json
{ "text": "<gesamter Feld-HTML>", "selection": "<markierter HTML-Ausschnitt>", "field": "beschreibung" }
```

Antwort:

```json
{ "text": "<Ersatz-HTML für die Markierung>" }
```

- Die Rückgabe läuft vor dem Einfügen durch den serverseitigen
  Allowlist-Sanitizer (`tonkago.SanitizeIntegrationHTML`):
  Tags/Attribute einer Rich-Text-Leiste bleiben, Skripte,
  Event-Handler (`onclick` …) und unsichere URL-Schemata
  (`javascript:`, `data:`) werden entfernt — auch wenn euer Bundle
  sie liefert.
- Maximal 200'000 Zeichen; darüber bleibt der Text unverändert und
  das Studio zeigt eine Fehlernotiz.
- Liefert bewusst **keine** Skripte, iframes oder Inline-Styles mit
  URLs.

## 5. Vollständiges Beispiel

Ein Bundle „KI-Helfer" mit vier Tabs, Kontextmenüs, Editor- und
WYSIWYG-Aktionen:

```go
package kihelfer

import (
    "encoding/json"
    "net/http"

    "github.com/tonkago/tonkago"
    "github.com/tonkago/tonkago/bundle"
)

type Bundle struct {
    host bundle.Host
}

func (b *Bundle) BindHost(host bundle.Host) { b.host = host }

func (b *Bundle) Manifest() tonkago.BundleManifest {
    return tonkago.BundleManifest{
        Key: "ki", Name: "KI-Helfer", Version: "1.0.0",
        Permissions: []string{"ki.manage"},
        // kein StudioModule: die Deklaration unten generiert ihn
    }
}

func (b *Bundle) Integration() tonkago.Integration {
    return tonkago.Integration{
        Tabs: []tonkago.TabSpec{
            {Kind: "ki-translate", Title: "Übersetzung", Route: "/translate", Icon: "translate"},
            {Kind: "ki-check", Title: "Website-Prüfung", Route: "/check", Icon: "fact_check"},
        },
        Nav: []tonkago.NavSpec{
            {Key: "ki-translate", Label: "KI-Übersetzung", Icon: "translate", Module: "ki-translate", Parent: "extensions", Sidebar: true},
            {Key: "ki-check", Label: "KI-Prüfung", Icon: "fact_check", Module: "ki-check", Parent: "extensions"},
        },
        ContextMenus: []tonkago.ElementActionSpec{
            {Key: "translate-page", Label: "Seite mit KI übersetzen", Icon: "translate",
                OnlyKinds: []string{tonkago.IntegrationKindDocument}, ActionEndpoint: "/actions/translate-page"},
            {Key: "check-page", Label: "Seite mit KI prüfen", Icon: "fact_check",
                OnlyKinds: []string{tonkago.IntegrationKindDocument}, ActionEndpoint: "/actions/check-page"},
        },
        EditorActions: []tonkago.ElementActionSpec{
            {Key: "translate-page", Label: "Seite mit KI übersetzen", Icon: "translate",
                OnlyKinds: []string{tonkago.IntegrationKindDocument}, ActionEndpoint: "/actions/translate-page"},
        },
        WysiwygActions: []tonkago.WysiwygActionSpec{
            {Key: "rewrite", Label: "Umschreiben", Icon: "auto_awesome", ActionEndpoint: "/actions/rewrite"},
            {Key: "correct", Label: "Korrigieren", Icon: "spellcheck", ActionEndpoint: "/actions/correct"},
        },
    }
}

func (b *Bundle) AdminHandler() http.Handler {
    mux := http.NewServeMux()
    mux.HandleFunc("GET /admin/plugins/ki/translate", b.page)
    mux.HandleFunc("GET /admin/plugins/ki/check", b.page)
    mux.HandleFunc("POST /admin/plugins/ki/actions/translate-page", b.translatePage)
    mux.HandleFunc("POST /admin/plugins/ki/actions/check-page", b.checkPage)
    mux.HandleFunc("POST /admin/plugins/ki/actions/rewrite", b.rewriteText)
    mux.HandleFunc("POST /admin/plugins/ki/actions/correct", b.rewriteText)
    return mux
}

type elementRequest struct {
    Kind string `json:"kind"`
    ID   int64  `json:"id"`
    Key  string `json:"key"`
    Path string `json:"path"`
    Type string `json:"type"`
}

func writeJSON(w http.ResponseWriter, status int, payload any) {
    w.Header().Set("Content-Type", "application/json")
    w.WriteHeader(status)
    _ = json.NewEncoder(w).Encode(payload)
}

// translatePage nutzt die Host-API (rechte-gescoped) und euren
// eigenen Übersetzungsservice.
func (b *Bundle) translatePage(w http.ResponseWriter, r *http.Request) {
    var req elementRequest
    if err := json.NewDecoder(r.Body).Decode(&req); err != nil || req.ID <= 0 {
        writeJSON(w, http.StatusBadRequest, map[string]any{"message": "Ungültige Anfrage."})
        return
    }
    // Der Host hat Session + CSRF + Manifest-Permissions vor diesem
    // Handler bereits geprüft. Für feinere Rechte baut ihr den
    // Access aus dem Benutzerkontext eures Bundles (nie aus
    // Client-Input) und prüft ihn vor dem Schreiben:
    access := b.accessOf(r) // eure Session-Identität -> bundle.Access
    if ok, _ := b.host.Can(r.Context(), access, bundle.KindDocument, req.Path, bundle.RightSave); !ok {
        writeJSON(w, http.StatusForbidden, map[string]any{"message": "Kein Recht zum Speichern."})
        return
    }
    // ... hier eure Logik (z. B. übersetzen, Entwurf schreiben) ...
    writeJSON(w, http.StatusOK, map[string]any{"message": "Seite übersetzt."})
}

func (b *Bundle) checkPage(w http.ResponseWriter, r *http.Request) {
    // Prüflogik, Ergebnis als message zurückgeben.
    writeJSON(w, http.StatusOK, map[string]any{"message": "Prüfung abgeschlossen: keine Fehler."})
}

func (b *Bundle) rewriteText(w http.ResponseWriter, r *http.Request) {
    var req struct {
        Text      string `json:"text"`
        Selection string `json:"selection"`
        Field     string `json:"field"`
    }
    if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
        writeJSON(w, http.StatusBadRequest, map[string]any{"message": "Ungültige Anfrage."})
        return
    }
    // Eure Texttransformation auf req.Selection anwenden und als
    // HTML zurückgeben (wird serverseitig sanitisiert).
    writeJSON(w, http.StatusOK, map[string]any{"text": req.Selection})
}
```

## 6. Sicherheit

Die Schnittstelle ist so gebaut, dass ein Bundle das Studio und
seine Daten nicht missbrauchen kann — auch nicht versehentlich:

### 6.1 Bestehende Plugin-Guard (gilt für jeden Endpunkt)

- **Session + Passwort-Stempel:** Nur eingeloggte Benutzer;
  Passwortwechsel entwertet alte Sessions sofort.
- **CSRF:** Jede schreibende Methode verlangt `X-CSRF-Token`
  (Constant-Time-Vergleich). Das generierte Modul schickt es
  automatisch mit.
- **Manifest-Permissions:** Jeder deklarierte globale Schlüssel
  (z. B. `"ki.manage"`) muss dem Benutzer via Rolle gewährt sein —
  im Studio *und* an der Route. Ohne Eintrag: jeder eingeloggte
  Benutzer.
- **`frame-ancestors 'self'`** auf Plugin-Seiten: keine
  Einbettung in fremde Seiten.

### 6.2 Validierung der Deklaration (`Integration.Validate`)

Der Host validiert beim Start und verweigert den Start bei
Verstössen (kein stilles Ignorieren):

- **Schlüssel** (`Kind`, `Key`, `Module`, `FieldType`): nur
  `[A-Za-z0-9._-]{1,64}`, pro Bundle eindeutig.
- **Endpunkte & Routen:** nur same-origin relative Pfade mit
  Leading `/`, keine Schemata (`https://`, `javascript:`), kein
  `//host`, kein Fragment (`#`), kein Backslash, kein `..`,
  keine Steuerzeichen, max. 256 Zeichen. Ein Bundle kann das
  Studio damit **nicht** auf fremde Hosts umleiten (kein
  Cookie-/Session-Abfluss an Dritte).
- **Labels:** begrenzter Klartext (UTF-8, ≤ 120 Zeichen, keine
  Steuerzeichen). Das Studio rendert sie als Text, nie als HTML.
- **Element-Kinds:** nur `document/object/asset`.
- **Feld-Widgets:** geschlossene Menge
  (`select/text/textarea/checkbox/number`).

### 6.3 Generierter Client-Code

- Der Bundle-Key wird als Bezeichner validiert; der Payload wird
  JSON-kodiert mit HTML-Escaping (`<`, `>`, `&`, U+2028/29) —
  kein Ausbruch aus dem Script-Kontext (`</script>`-Injektionen
  sind unmöglich).
- Toast-Texte aus Bundle-Antworten werden auf 300 Zeichen gekürzt
  und von HTML-Zeichen bereinigt — sie werden als Text angezeigt.
- Fetches sind **POST same-origin** an
  `/admin/plugins/<key><endpoint>`; ein deklarierter Endpunkt
  kann die Studio-Origin nicht verlassen.

### 6.4 WYSIWYG-Rückgaben

Serverseitiger Allowlist-Sanitizer (`htmlsan`):
nur Rich-Text-Tags/Attribute, URLs nur (`http/https/mailto`,
relativ, Fragmente). Bundle-Antworten sind damit auch bei
kompromittiertem KI-Output sicher; beim Speichern wird ohnehin
erneut sanitisiert.

### 6.5 Was Bundles grundsätzlich nicht dürfen

- Keine Core-Interna importieren (`internal/store`,
  `internal/service`, `internal/admin`); ausschliesslich
  `bundle.Host` (rechte-gescoped, validierte Schreibpfade).
- Keine eigene Auth (Login-Methoden sind Kernverantwortung);
  Identität kommt aus der Host-Session, Rechte via
  `bundle.Host.Can`.
- Keine Secrets im Code (API-Keys nur per Env oder verschlüsselter
  Provider-Konfiguration des Bundles).
- Keine fremden Redirects/Origins aus deklarierten Pfaden;
  keine HTML-Ausgabe aus Aktions-Antworten (nur `message`/`text`
  nach Vertrag).

### 6.6 Studio-Loader

Das Studio importiert Bundle-Module nur, wenn der deklarierte
Pfad die Validierung besteht (same-origin im Plugin-Prefix). Ein
fehlerhaftes Modul wird übersprungen und protokolliert — es kann
das Studio nicht blockieren.

## 7. Wann das native Studio-Modul nötig ist

Die Deklaration deckt die Standardfälle ab. Ein eigenes
Modul-JS (`BundleManifest.StudioModule`) ist sinnvoll, wenn ihr

- eigene, komplexe Oberflächen im Studio ohne Iframe baut
  (Formulare, Karten, Editoren mit `sdk.h`/`sdk.render`),
- Feld-Widgets mit eigener Logik registriert (`sdk.registerFieldWidget`
  mit JS-Funktion statt Deklaration),
- Kontexte auslesen/steuern müsst, die die Deklaration nicht kennt.

Beides darf kombiniert werden: Sobald `StudioModule` gesetzt ist,
gewinnt es; die Deklaration wird dann **nicht** zusätzlich
generiert. Faustregel: Deklaration zuerst, natives Modul nur bei
echtem Bedarf.

## 8. Checkliste für Bundle-Autoren

1. `Integration()` mit Tabs/Nav/Aktionen deklarieren; Schlüssel
   eindeutig, Endpunkte relativ (`/actions/...`).
2. Endpunkte im Admin-Handler mit **vollem Pfad** registrieren und
   `bundle.Host.Can` für `view/save/publish` prüfen.
3. Antworten exakt nach Vertrag: `{message}` bzw. `{text}` —
   kein HTML in `message`, kein Script in `text`.
4. Keine Secrets im Code; Keys per Env/Config des Bundles.
5. Validierung beim Start muss durchlaufen (`go run` bzw. Binary
   startet sonst nicht).
6. Tests: Endpunkt ohne Recht → 403; ungültiger Endpunkt/Versuch
   fremder Origin → Startfehler; WYSIWYG-Rückgabe mit
   `javascript:` → sanitisiert.
7. Doku des Bundles: Andockpunkte, erforderliche Permissions und
   Endpunkt-Verhalten beschreiben.
