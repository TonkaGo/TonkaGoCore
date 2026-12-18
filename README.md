<p align="center">
  <img src="docs/git_header.jpg" alt="TonkaGo CMS – flexibel, performant, in Go" width="480">
</p>

**TonkaGo** ist ein selbst gehostetes CMS in **Go** mit einem React-basierten
**TonkaGo-Studio** (Admin-Oberfläche): Dokumente, Assets und Datenobjekte in
einem Baum, frei definierbare Klassen, Versionierung mit Wiederherstellen
und Aufräumen, Benutzer/Rollen mit Rechten pro Pfad.

- **Backend:** Go · chi · PostgreSQL (pgx + sqlc) · goose-Migrationen · scs-Sessions · Argon2id
- **TonkaGo-Studio:** React 18 · TypeScript · Vite · SCSS · zustand · bun
- **Lizenz:** Apache License 2.0 (siehe [LICENSE](LICENSE), Marke siehe [TRADEMARK.md](TRADEMARK.md))

---

## Dokumentation

| Dokument | Inhalt |
|---|---|
| [`README.md`](README.md) | Überblick, Schnellstart, Tests (diese Datei) |
| [`ARCHITECTURE.md`](ARCHITECTURE.md) | Verbindliche Architektur (Schichten, Datenmodell, Sicherheit) |
| [`AGENTS.md`](AGENTS.md) | Arbeitsstand, Entscheidungen, Arbeitsregeln (für Entwicklung/Agents) |
| [`docs/deployment.md`](docs/deployment.md) | Betrieb: Konfiguration, Docker, Helm, Backups |
| [`docs/controllers.md`](docs/controllers.md) | Controller-Actions, Layout pro Seite, Area-Regeln, Brick-Manifest und Brick-Actions |
| [`docs/forms.md`](docs/forms.md) | Formulare: Definition im Controller, Validierung, Bot-Schutz, Uploads, Objekt/Mail |
| [`docs/class-fields.md`](docs/class-fields.md) | Gesperrte Klassenfelder (`locked`), Admin-Modus für Objekte |
| [`docs/routes.md`](docs/routes.md) | Routen: benannte URLs mit Platzhaltern auf Controller/View oder Dokument (ohne Dokument im Backend), `.Doc.Route`, Pager |
| [`docs/editables.md`](docs/editables.md) | Editables: Template-Aufrufe, Optionen und Erweiterungen |
| [`docs/translations.md`](docs/translations.md) | Übersetzungen: Template-Funktion, Bereiche und Import/Export |
| [TonkaGoBricks](https://github.com/TonkaGo/TonkaGoBricks) | Bricks: Aufbau, Manifest und eigene Bricks |
| [`docs/git.md`](docs/git.md) | Git-Workflow: Repos, Submodule, Commits, Releases |
| [`docs/studio-analyse.md`](docs/studio-analyse.md) | Studio-Funktionsanalyse & Umsetzungsplan |
| [`studio/README.md`](studio/README.md) | Studio: Struktur, Dev-Server, Build |
| [`studio/docs/architecture.md`](studio/docs/architecture.md) | Studio-Architektur (Routing, Stores, API, Editier-Flows) |
| [`studio/docs/styles.md`](studio/docs/styles.md) | Studio-Styling (SCSS-Partials, Design-Tokens) |
| [`studio/docs/conventions.md`](studio/docs/conventions.md) | Studio-Konventionen |

---

## Schnellstart (Docker)

```bash
test -f .env.local || cp .env.example .env.local  # nur einmal; Secret sicher ersetzen
bash ./scripts/dev.sh            # baut und startet Backend + TonkaGo-Studio
bash ./scripts/dev.sh ps
```

Ersten Benutzer anlegen (Passwort kommt aus der Umgebung, nie als Argument):

```bash
bash ./scripts/dev.sh exec -e TONKAGO_USER_PASSWORD='change-me-please' tonkago \
  /app/tonkago user create admin admin@example.com Administrator --admin
```

TonkaGo-Studio öffnen: <http://localhost:8080/admin>

## Lokale Entwicklung

### Backend

```bash
export PATH="$HOME/.local/go/bin:$PATH"        # je nach Go-Installation
go build -o /tmp/tonkago ./cmd/tonkago

# Datenbank starten
bash ./scripts/dev.sh up -d postgres

# konfigurieren (Auswahl)
export TONKAGO_DATABASE_URL='postgres://tonkago:tonkago@localhost:5432/tonkago'
export TONKAGO_SESSION_SECRET='64+ zufällige Zeichen'
export TONKAGO_COOKIE_SECURE=false              # nur für lokales HTTP

# Server starten (migriert beim Start)
/tmp/tonkago serve                              # http://localhost:8080
```

### TonkaGo-Studio (React-Dev-Server)

```bash
cd studio
bun install
bun run dev                                    # http://localhost:5173
```

`studio/.env.local` (Vorlage: `studio/.env.example`):

```
VITE_API_BASE_URL=http://localhost:8080
```

Der Studio-Login läuft über die JSON-API `/admin/api/v1` des Backends;
CORS dafür mit `TONKAGO_CORS_ALLOWED_ORIGINS=http://localhost:5173` am
Backend freigeben (siehe `docs/deployment.md`).

### Seiten-Controller (Zwischenstand)

Ein Projekt kann für ein Seitentemplate einen lesenden Controller über
`tonkago.WithPageController` registrieren. Die Funktion erhält
`site.PageRequest` und liefert Werte für `{{ .Controller.<Name> }}`.
Auch die Studio-Vorschau ruft den Controller mit `Preview: true` auf;
Controller dürfen bei GET und Vorschau keine Daten verändern. Sobald ein
Controller registriert ist, werden Seiten nicht im SSR-Cache gespeichert
und mit `Cache-Control: no-store` ausgeliefert. Fehler werden ausgegeben,
nicht durch leere Daten ersetzt.

`PageRequest.Objects` bietet paginierte Listen mit Feldfiltern sowie
Einzelobjekte per ID oder Pfad. Es werden ausschließlich veröffentlichte
Objekte gelesen; ungültige Filter und Datenbankfehler werden als Fehler
zurückgegeben.

Mit `WithPageFormController` kann zusätzlich ein POST-Controller registriert
werden. Ein Template übergibt `{{ .Form.Token }}` in einem versteckten
`_csrf`-Feld; die Vorschau setzt `.Form.Preview` und führt keine POSTs aus.
Das Backend prüft ein browsergebundenes Token, beschränkt die Anfragen und
akzeptiert höchstens 64 KiB URL-encoded Formulardaten. Feldfehler und
Eingaben stehen unter `.Form.Errors` und `.Form.Values` zur Verfügung.
`FormRequest.Objects` kann veröffentlichte Objekte lesen und validierte,
unveröffentlichte Objekte mit Systemidentität anlegen. Projekt-Controller
sind vertrauenswürdiger Code und müssen Daten und Zielklassen selbst prüfen.
Weiterleitungen dürfen nur lokale absolute Pfade sein. Bei einem Fehler
nach einer Schreibaktion kann diese bereits erfolgt sein; beim Wiederholen
des Formulars sind Duplikate möglich.

`FormRequest.Email.Send` versendet veröffentlichte E-Mail-Dokumente an
explizit angegebene Empfänger; `EmailMessage.Data` steht dem Template als
`.Data` zur Verfügung. Die Eingaben und Empfänger muss der Projekt-Controller
prüfen. Der Versand wird als Systemaktion protokolliert; `TONKAGO_MAIL_DEBUG_TO`
ersetzt dabei alle tatsächlichen Empfänger. Bei unklarer SMTP-Bestätigung
oder einem Logfehler nach SMTP-Annahme kann ein erneuter Versuch ein Duplikat
erzeugen. Objektänderung und E-Mail-Versand bilden keine gemeinsame Transaktion.

Weitere Objektänderungen sind noch offen. Der Newsletter-Massenversand
läuft über das TonkaGoNewsletter-Bundle (Empfängerauswahl, Kampagnen,
Queue und Dispatcher in dessen Admin-Bereich).

Area-Bricks können auch in kompilierten Bundles mitgeliefert werden
(`bundle.BrickProvider`); ein Projekt-Ordner `bricks/<key>` in
`TONKAGO_BRICKS_DIR` überschreibt den Bundle-Brick. Details in
[`docs/bundles.md`](docs/bundles.md).
Ein Controller wird im Projekt-Binary registriert; Änderungen erfordern
einen Neubau. Konfiguration für Limits und vertrauenswürdige Proxys steht in
`docs/deployment.md`.

Als Newsletter-Zwischenstand kann ein geschützter Formular-Controller
`FormRequest.Newsletter.Subscribe` verwenden. Der Projektcode muss zuvor
eine ausdrückliche Zustimmung prüfen und den angezeigten Text als
`ConsentText` übergeben. Er wählt ein veröffentlichtes E-Mail-Dokument
derselben Site, dessen Template `{{ .Data.ConfirmationURL }}` enthält.
Die Hauptdomain der Site muss eingerichtet sein. Einwilligungen sind pro
Site und E-Mail-Adresse getrennt; die Bestätigungslinks gelten 48 Stunden.
Bestätigung und Abmeldung erfolgen erst nach einem zusätzlichen Klick.
Eine Debug-Umleitung auf eine andere Adresse wird für die Anmeldung
abgewiesen, damit nur der tatsächliche Empfänger zustimmen kann. Empfängerauswahl, Kampagnenstart und Versand laufen über das
TonkaGoNewsletter-Bundle mit eigenem Studio-Arbeitsbereich.

## Tests

```bash
./scripts/test.sh          # gofmt, go vet, go test (mit -race, wenn Compiler da)
./scripts/test-db.sh       # wie test.sh + Throwaway-PostgreSQL für DB-Tests
golangci-lint run
sqlc generate              # nach Query-/Schema-Änderungen
```

Frontend:

```bash
cd studio
bun run typecheck          # tsc --noEmit
bun run build              # Produktionsbuild nach dist/
```

## CLI

```
tonkago serve                             # Server (mit Migrationen beim Start)
tonkago migrate [status]                  # Migrationen ausführen/Status zeigen
tonkago version
tonkago user create <name> <email> <anzeigename> [--admin]
tonkago user reset-password <name>
tonkago user list
tonkago cache clear
```

Passwörter werden immer über `TONKAGO_USER_PASSWORD` übergeben, nie als Argument.

## Konfiguration

Alle Einstellungen come als `TONKAGO_*`-Umgebungsvariablen; die komplette
Tabelle und Betriebsthemen (Docker, Helm, Backups, Versionierung-Retention)
stehen in [`docs/deployment.md`](docs/deployment.md). Die verbindliche
Architektur beschreibt
[`ARCHITECTURE.md`](ARCHITECTURE.md).

## Projektstruktur

```
cmd/tonkago/          CLI (serve, migrate, user, …)
internal/core/       Domänentypen, Rechte, Query-Builder, Versionierung (kein I/O)
internal/core/fields Field-Registry (ein File pro Feldtyp)
internal/store/      Repositories (sqlc/pgx), Migrator
internal/service/    Use-Cases, Config, Rechteprüfungen
internal/render/     Site-Templates (SSR)
internal/admin/      JSON-API /admin/api/v1 + SPA-Auslieferung
studio/              TonkaGo-Studio (React + Vite + SCSS, Submodule)
bundle/              Öffentliches Bundle-SDK für kompilierte Erweiterungen
openapi/             API-Spezifikation (Source of Truth)
migrations/          goose-Migrationen
deploy/helm/         Kubernetes-Chart
```
