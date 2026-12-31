# AGENTS.md — Arbeitsstand TonkaGo

Diese Datei enthält den **aktuellen Stand** und die geltenden Regeln. Sie
wird in jeder Sitzung geladen und bleibt deshalb kurz: Nach jeder
Arbeitseinheit den Stand anpassen (höchstens etwa zehn Punkte) und Abgeschlossenes
oben in `STATUS-HISTORY.md` eintragen.

> Verbindliche Architektur: `ARCHITECTURE.md` (bei Konflikt gilt das Dokument,
> nicht der Code). Lizenz laut `LICENSE`: Apache-2.0 (Open Source).
>
> **Git-Doku:** `docs/git.md` — wird bei jeder Änderung am
> Branch-/Commit-/Release-Workflow mit gepflegt (siehe Arbeitsregeln).
> **Studio-Doku:** `README.md` + `docs/` im Repo TonkaGoStudio (Architektur,
> Styling, Konventionen) — gleiche Pflicht: nach jeder Studio-
> Arbeitseinheit aktualisieren.

## Projektstatus
- **Skeleton emails** Only Inky sources and styles belong in Git. Docker compiles a private theme tree. Contact and Dispatch stay editable at runtime. See `docs/emails.md`.
- **Core 2026.12.1** `cli/tonkago` is the project tool for developers (`docs/project-tool.md`). It runs outside the server, uses only the standard library and knows bundles by name, never by import.
- **Core 2026.12.0** First stable version. All repositories use calendar versions (`docs/versions.md`); tag `2026.12.0`, the workflow adds the Go tag `v1.202612.0`. `releaseVersion` in `version.go` converts it.
- **Core v1.0.0-rc.16** `internal/render/brick_errors.go` keeps errors and panics of a brick away from the rest of the page. Mails use `render.FailOnBrickError` and are not sent with a part missing.
- **Core v1.0.0-rc.15** `.github/workflows/publish.yml` publishes the Docker stage `runtime` as `ghcr.io/tonkago/core` on each tag, without Studio and bricks; projects build on it. `version.go` compares Core, Studio, its texts and bundles (`tonkago version --check`).
- **Core v1.0.0-rc.14** Every form submission is claimed by token and content before processing (`internal/web/forms_once.go`), a repeated one gets the result of the first. Studio v1.0.0-rc.4 (d36a102).
- **Core v1.0.0-rc.13** `app_disk_bytes` in the server load of the dashboard. `.Doc.Translation.T` is the same as `.Doc.T`. `service.ClientGone` keeps requests of clients that left out of the error log. Studio v1.0.0-rc.3 (ffb2b3d).
- **Core v1.0.0-rc.12** Table, multiselect and numeric editables work as documented, `.Doc.Editable.Value` reads checkbox, date, numeric and multiselect. `.Doc.T`/`c.T` are the short translation functions. Dashboard with database size and server load (`GET /admin/api/v1/dashboard/server`, admins only). `docs/function-reference.md` lists every template and controller function; a test fails when one is missing. Studio 4b18d23.
- **Core v1.0.0-rc.11** `SchemaHost.InstallSchema` also extends classes with their own layout. Studio 6a77529 keeps dialogs with input open.
- **Core v1.0.0-rc.10** Text fields of e-mail templates fill placeholders. A cleared optional email, date or select field of an object counts as empty. Studio 46adf83.
- **Core v1.0.0-rc.9** `ffprobe`/`ffmpeg` are limited to the file/pipe protocols and real container formats. Bundles declare `min_core`/`min_studio` in the manifest; the core warns at startup and on the plugin page when the installed core or studio is older (never blocks). `bundle.ClientAddressHost` gives bundles the visitor address behind a trusted proxy.

- **Document snippets** Render fixed and inherited snippets with .Doc.Document.Snippet. Edit-mode markers open the source in Studio 89bd369. See docs/template-helpers.md.
- **Editable blocks** Items carry their own `.Editable` with plain field names; optional label and bounds; blocks can be nested. Studio 7546e97. See docs/editables.md.
- **Thumbnail watermarks** Text or asset watermark as final step. Studio 6412fc0. See docs/assets.md.
- **Core v1.0.0-rc.8** Forms can have their own translation domain (`TranslationDomain`), bundles register editor texts there (`bundle.TranslationHost`). Forms v1.0.0-rc.2 needs it, together with a Studio that offers `data-studio-reference` and `data-studio-language` (`docs/sdk-ui.md` in the Studio).
- **Core v1.0.0-rc.7** Pages release only the thumbnails of their images; an original needs a signed address or a link in the content. The page at `/` stays above all others: it cannot be moved or deleted, with or without a lock, and pages without a parent go below it.
- **Core v1.0.0-rc.3** Folders need no publishing: they appear in the menu and lead to their first page (migration 0092 hides folders that were left out before). The Studio sidebar of a folder has the navigation settings. The preview follows `extends`. Open: the key of a website cannot be chosen (`CreateSite`).
- **Core v1.0.0-rc.2** Visitors see files of asset properties and selected folders through links signed by the page (`service/asset_links.go`, `docs/assets.md`). Changes reach `main` through pull requests in all repositories (`docs/git.md`). Skeleton, Demo and bundles still pin rc.1.
- **RC error log** Exact bundle or system filtering before pagination. Event bundle selection uses visible events only. Email is unchanged.
- **Headless reads (rc.9)** The optional `PublishedContentHost` reads rights-checked live documents by ID or path. TonkaGoHeadless needs it.
- **v1.0.0-rc.1** Core, Studio, Bricks, Skeleton, Demo and all bundles share this version. `app.go`, Helm chart and changelog are compared by a test. The history was rewritten on 2026-12-24 without AI attribution (`docs/git.md`); commit IDs named in older notes are the former ones. tonkago.com is not on the release candidate yet.
- **Security regression tests** Studio 8db94bc audits the locked dependencies in CI. Core verifies independent user sessions and the persisted draft after concurrent edits. The Dev permissions test uses all six bundles.
- **Core beta.25** Native time fields, tasks and review notes. Studio 417b099 includes content checks and scheduled publication of selected versions.
- **QA 2026-12-23** The isolated regression suite and container checks are documented in `docs/concurrency.md`. Use dedicated test instances and generated credentials.
- **Website** Uses Core beta.29 and Studio 663cceb. A push to `main` deploys it. `scripts/update.sh` always takes a verified dump and compares counts. Interface labels in `translations.csv` ship with the binary (`tonkago.WithTranslations`), texts edited in Studio stay. The Studio redirect sends / to /en. Both homepages use a dedicated landing template independent of the document key. Both languages describe product imports, asset reuse and draft sharing without a roadmap. The linked /de homepage shares the interactive CMS, PIM and DAM example, vector logo, Studio previews, compact list benchmark and messages catalog. The private tonkago.com checkout uses 127.0.0.1 port 8080 and Mailpit on 18025. Keep the demo on localhost port 8081. The private website documents its opt-in, directory-restricted Netcup workflow in NETCUP.md. Local Compose overrides stay off the server.
- **Maintenance mode** Core beta.30 and Studio 6e32a97: websites can be locked in the system settings or with `tonkago maintenance` (`docs/maintenance.md`, `THREAT-MODEL.md` I51). `scripts/update.sh` of Skeleton beta.32 and Demo beta.38 shows the same page while the application is stopped. tonkago.com does not have it yet and has its own update script.
- **Lists** Core beta.31 and Studio b361c69: document folders have the same saved filters as objects and assets (migration 0091). All open lists reload after changes (`useGridRefresh`). Skeleton beta.33 and Demo beta.39; tonkago.com does not have it yet.
- **Studio bar for bundles** All bundle pages use the slim `page-bar` of the editors (Studio 12eaf1c, `docs/bundles.md`). Section names appear on hover. Every section of documents, objects, assets and bundles has its own URL (`workspace/panelRoutes.ts`, `useTabPanel`). Bundle versions are listed only under System health. Skeleton beta.31 and Demo beta.37; tonkago.com does not have it yet.
- **Demo and screenshots** Always use light mode for the demo and all documentation captures. Keep the Studio interface in English for screenshots. Dark mode uses slate blue and is optional per user and browser. Studio cad47ee and Shop beta.7 share single-row navigation with touch and wheel scrolling. Open the object footer status icon for saved completeness by language.
- **SMTP documentation** Named transports and single-server mode are documented separately. The example for shop and magazine passed six routing and permission checks.
- **Demo and public manual** The manual uses the original color Studio favicon and has 80 English screenshots with fictional data and Shop pages up to a complete own shop. Every guide lives only in its own repository (`README.md` and `docs/`, pictures in `docs/images/`); the manual assembles them and holds only `intro.md`. Never write a guide in TonkaGoDocs. All examples were tested with orders. See `TonkaGoDocs/figures.json` and `screens.json`. The private demo builds against the public Shop release without a personal token. Local PostgreSQL 16 end-to-end tests passed. No campaigns or AI provider calls were started.

Stand 2026-12-23. Ältere Einträge stehen in `STATUS-HISTORY.md`. Dort nur
nachlesen, wenn eine frühere Entscheidung gebraucht wird.

- **Repos:** Core, Studio, Bricks, die Bundles (AI, Newsletter, PIM, SEO, Shop),
  Skeleton, Docs und die private Demo sind eigenständig. `TonkaGoDev` pinnt
  sie gemeinsam. Der Release-Ablauf steht in `docs/git.md`.
- **Migrationen:** Ausgangspunkt ist `0081_initial`, neue ab 0092.
- **v0.2.0-beta.5, Sicherheitsrunde:** Rollen werden in einer Transaktion
  gespeichert (`store.Roles.Save`). Konto- und Rollenänderungen erzeugen
  `security.*`-Ereignisse (`docs/events.md`). `THREAT-MODEL.md` enthält die
  KI-Funktionen (S10). CI-Actions sind auf Commits festgelegt, alle Repos
  mit Code haben einen CI-Workflow.
- **AI v0.2.0-beta.3:** `mail.send` verlangt Veröffentlichungsrecht und
  SMTP-Profilrecht. Nach einem KI-Schritt braucht jede Aktion mit
  Aussenwirkung die Freigabe `allow_ai` im Knoten. Das gilt auch für
  Abläufe, die eine solche Änderung auslöst. Webhooks sind begrenzt. Texte
  im Code sind Englisch, die Kataloge liegen in `translations/*.json`.
- **Core v0.2.0-beta.6, Meldungen:** Texte der Admin-API stehen englisch
  im Code, Übersetzungen in `internal/messages/messages.json` (nicht in den
  Studio-Katalogen). Ein Test verlangt für jede Meldung alle Sprachen
  (`docs/error-handling.md`). Ordner im Studio nutzen für Kacheln und Liste
  denselben Rahmen (`ElementGrid`).
- **Core v0.2.0-beta.7:** `ApplyProjectFiles` stellt bei einem Fehler alle
  Dateien wieder her. Asset-Übersicht und Ordner nutzen dieselbe Kachel-
  und Listenansicht (`AssetGridTab`, `useGridView`, `FolderTiles`).
- **Core v0.2.0-beta.8:** Fehlerprotokoll im Studio (`internal/errorlog`,
  Tabelle `error_log`, nur Administratoren, nur bereinigte Angaben).
  Navigationsgruppe „Protokolle“ mit Ereignissen, Fehlern und E-Mails.
  Farbstile im Profil, Firmenfarben in `config/studio.yaml`. Bundles
  liefern Templates, Seiten-Controller und Klassen selbst mit.
- **Core v0.2.0-beta.9:** Profilbild beim Benutzer in der Datenbank
  (`service/avatar.go`, Migration 0084), Zuschnitt im Studio über
  `ui/ImageCropDialog` (für alle Bilduploads nutzbar). Formular-Controller
  dürfen gelesene Objekte mit Zahlen zurückschreiben.
- **Core v0.2.0-beta.11:** Standard-Farbstil in den Systemeinstellungen oder
  über `TONKAGO_STUDIO_STYLE`. Hooks nennen bei jedem Speichern eines Objekts
  die geänderten Felder. Ausnahme: vererbte Objekte (Varianten).
- **Core v0.2.0-beta.12:** Filter in Objekt- und Assetliste, je Benutzer
  speicherbar (Migration 0086), und Bearbeiten mehrerer Einträge über
  `/objects/bulk` und `/assets/bulk`. Bedingungen prüft
  `service/grid_conditions.go` für Liste und Export, Passwortfelder sind
  ausgeschlossen (`docs/data-objects.md`).
- **Core v0.2.0-beta.13:** Feldregeln (`min`, `max`, `min_length`,
  `max_length`, `pattern` in `core/fields/rules.go`) gelten wie Pflichtfelder
  erst beim Veröffentlichen. Vollständigkeit je Sprache in
  `core/fields/completeness.go`, Anzeige im Objekteditor und in der Liste.
- **Core v0.2.0-beta.14:** Assets haben eine Lizenz mit Ablaufdatum
  (Migration 0087, Stundenjob `core:license-notices`), Dateien bleiben
  online. Dubletten nach Prüfsumme meldet das Studio beim Hochladen, am
  Asset und als Filter (`docs/assets.md`).
- **Core v0.2.0-beta.15:** `bundle.ObjectImportHost` prüft jede Zeile
  vollständig vor dem Schreiben, mit Probelauf (`docs/bundles.md`).
- **Core v0.2.0-beta.17:** Befristete Links für Seiten, E-Mails und Dateien
  (Migration 0088, `service/share_links.go`), Enddatum per Kalender, optional mit Passwort. Der Link
  hat nie mehr Rechte als sein Ersteller, gespeichert wird nur ein Hash
  (`docs/documents.md`, `THREAT-MODEL.md` I45).
- **Core v0.2.0-beta.18:** `bundle.ObjectStateHost` liefert Bundles den gespeicherten
  Stand mit geerbten Werten. Der Probelauf prüft auch veröffentlichte Eltern.
- **Core v0.2.0-beta.19:** `ObjectQuery.Inherited` liefert Bundles die veröffentlichten
  Werte samt geerbten. Ohne den Schalter enthält eine Variante nur ihre eigenen Werte.
- **Core v0.2.0-beta.20:** Übersetzungsstatus (Migration 0089,
  `service/translation_status.go`): veraltet ist eine Übersetzung, wenn die
  Ausgangsseite nach der Bestätigung mit anderem Inhalt veröffentlicht wurde.
  `translations install` aktualisiert Texte, die niemand bearbeitet hat
  (Migration 0090, Spalte `delivered`). `GET /objects/{id}` liefert den neuesten
  Entwurf als `working_data`; Editoren nehmen nie `object.data`.
- **Core v0.2.0-beta.21, AI v0.2.0-beta.8:** Texte und vorhandene Tags für Bilder
  vorschlagen (`Integration.AssetTextTools`, `assets_api.go` im AI-Bundle). Der
  Anbieter braucht die Aufgabe `describe`, gespeichert wird nur, was der Benutzer
  auswählt. Fehler eines Anbieters nennen die Ursache über `provider.ReasonOf`,
  nie seinen Wortlaut.
- **Core v0.2.0-beta.22, PIM v0.2.0-beta.5, Sicherheitsrunde 2:** Befristete Links
  zeigen keine Autosave-Entwürfe eingebetteter Snippets, Listen darauf nur
  Veröffentlichtes. CSV-Exporte nutzen immer `core.CSVText`, Importe `core.CSVValue`
  (Bundles: `bundle.CSVText`). PIM begrenzt Excel-Dateien vor dem Entpacken
  (`importer/workbook.go`). `THREAT-MODEL.md` I45 bis I49.
- **AI v0.2.0-beta.5:** Objekte übersetzen füllt nur leere Sprachen und geht vom
  gespeicherten Entwurf aus (`object_state.go`). **Shop v0.2.0-beta.8:** Bestandsliste
  mit geerbtem Bestand, Abfragen je Klasse.
- **PIM v0.2.0-beta.4** (neues öffentliches Repo TonkaGoPIM): Import aus CSV,
  Excel und JSON mit Zuordnung und Vorschau, im Menü unter Struktur. Variantenmatrix (`variants.go`), löscht nie Varianten.
  Ausgabekanäle (`channels.go`, Tabelle `pim_channels`, Migrationen ab 940001) mit
  Vollständigkeit und Export als CSV oder JSON, ohne öffentliche Adresse. Excel
  liest `excelize`, vom Benutzer freigegeben, nur in diesem Bundle.
- **Shop v0.2.0-beta.5** (Repo ist öffentlich): Kundenkonto per Mail-Link,
  Gutscheine, Retouren, Bewertungen, Rechnung als PDF mit QR-Zahlteil.
  Für Karte und TWINT gibt es nur die Schnittstelle (`docs/payment-gateway.md` im
  Shop-Repo). **Entscheidung:** Objekte, Klassen und Bricks löscht nur der
  Betreiber selbst, nie das Bundle. Shop-Sperren nie verschachteln, keine
  Mail und kein Zahlungsdienst unter einer Sperre (`docs/architecture.md`).
- **Demo v0.2.0-beta.22:** Das Hauptmenü folgt dem Dokumentenbaum
  (`.Navigation`). `scripts/shop.py` füllt den Demo-Shop und braucht einmalig
  das Administrator-Passwort.
- **Shop v0.2.0-beta.13:** Scheitert die Bestellmail, sieht der Kunde trotzdem seine
  Bestellseite mit Hinweis (`.Controller.MailFailed`). Nach dem Speichern der Bestellung
  darf kein Fehler mehr zu einer Fehlerseite führen.
- **Shop v0.2.0-beta.14:** Andere Länder: Ein Zahlungsdienst bringt eigene Zahlungsarten mit
  (`GatewayLabels`), registriert im Projekt vor `tonkago.Run`. Preise, Steuer und Versand
  folgen `TONKAGO_SHOP_COUNTRY` und `TONKAGO_SHOP_CURRENCY` (vor dem Setup setzen).
- **Core v0.2.0-beta.26, Shop v0.2.0-beta.15 und beta.16:** Unter „Funktionen“ schaltet der
  Betreiber Teile des Shops ab. Core blendet die Einträge über `bundle.NavigationFilter` aus, der
  Server sperrt Seiten und Formulare (`shop/features.go`). Mehrere Standorte mit eigenem Bestand,
  Liefergebiet, Abholung und Firma (`shop/locations.go`): Eine Bestellung geht an genau einen
  Standort, Auswahl und Buchung unter einer Sperre. Das Studio zeigt Bundle-Seiten ohne
  Browserdialoge, deshalb nie `window.confirm` oder `window.prompt`, sondern die Brücke (`confirm`).
- **Core v0.2.0-beta.27 und beta.28, Forms v0.1.0-beta.4:** Der Baukasten speichert Formulare als
  Objekte unter `/forms`, Einsendungen auf Wunsch unter `/form-entries` (nie öffentlich, das Bundle
  löscht nichts). Schritte nach dem Absenden wählt der Editor (`delivery.go`), eigene Schritte,
  Prüfungen und Feldtypen registriert das Projekt. Der Brick ist nur eine Vorlage
  (`examples/form-brick`). Spalten: `form.Width` und `StackBelow`, es zählt die Breite des Formulars.
  CAPTCHA im Studio (`service.CaptchaService`, Schlüssel verschlüsselt), `TONKAGO_CAPTCHA_*` hat
  Vorrang. Ein leerer Wert muss als 0 oder "" gespeichert werden, `nil` lässt den alten stehen.
- **Core v0.2.0-beta.29:** Unbekannte Sprache oder Website beim Speichern ergibt 400 mit Meldung statt 500
  (`mapError` in `internal/store/errors.go`). Kleine Core-Fehler immer gleich beheben.
- **Shop, noch nicht enthalten:** Anbindung eines Zahlungsdienstes,
  Gutschriften, Retourenetiketten, QR-IBAN.
- **PIM/DAM/CMS-Ausbau:** vom Benutzer freigegeben, nur die acht empfohlenen
  Schritte, jeder einzeln getestet und veröffentlicht. Erledigt: 1 Filter
  und Massenbearbeitung, 2 Feldregeln und Vollständigkeit je Sprache,
  3 Asset-Dubletten und Lizenzablauf, 4 Import mit Vorschau (Bundle PIM),
  5 befristete Links, 6 Variantenmatrix und Ausgabekanäle,
  7 Übersetzungsstatus und Versionsvergleich,
  8 KI-Vorschläge für Bilder. Alle acht Schritte sind umgesetzt. Nicht bauen: eigene
  Suchmaschine, XML-Import, eigenes DAM-Bundle, Rechte je Feld.
- **Shop v0.2.0-beta.11, AI beta.9, Newsletter beta.6:** Die Produktliste
  als Brick zählt nur gezeigte Produkte und schliesst Unterkategorien ein. Datumsfelder
  im Studio lesen den Tag zuerst (vorher wurden Tag und Monat vertauscht). Newsletter-Texte
  stehen in den Katalogen.
- **Weiter offen:** echte E-Mail-Programme und CAPTCHA-Dienste prüfen,
  Dokumentations-Screenshots nach Freigabe der englischen Demo.

## Dev-Umgebung (WSL, kein sudo)

- Go unter `~/.local/go` (Pfad je nach Installation; Skripte und
  Commands nutzen den absoluten Installationspfad)
- Tools in `~/go/bin`: `golangci-lint`, `sqlc`,
  `govulncheck`
- **Kein C-Compiler** → `go test -race` lokal nicht möglich;
  `scripts/test.sh` fällt ohne `-race` zurück (CI läuft mit `-race`)
- **bun** als Paketmanager/Runner für das Studio
- cwebp im Runtime-Image installiert (Debian-Paket `webp`)

## Entscheidungen (verbindlich)

Die CMS-Oberflächensprachen Deutsch, Englisch, Französisch, Italienisch
und Spanisch sind unabhängig von den Seitensprachen zu behandeln. Die
zugehörigen Studio-Übersetzungskataloge sind bei jeder Änderung von
Oberflächentexten aktuell und vollständig zu halten. Englisch ist die
Voreinstellung für neue Benutzer; vorhandene Profilsprachen bleiben
erhalten. Benutzer können die Backend-Sprache im Profil ändern.

| Thema | Entscheidung |
|---|---|
| Modulpfad | `github.com/TonkaGo/TonkaGoCore` |
| HTTP | `go-chi/chi/v5` |
| DB-Treiber | `jackc/pgx/v5` (+pgxpool) |
| SQL | **nur sqlc** (Queries in `internal/store/queries/`, generierter Code committet, `sql_package: pgx/v5`) |
| Migrationen | `pressly/goose/v3` mit `embed`, nur vorwärts |
| Datenmodell | JSONB (`objects.data`) + Relations-Mirror statt dynamischer DDL-Tabellen |
| Studio | React + TypeScript + Vite SPA im Repo TonkaGoStudio; `bun`; zustand; SCSS-Partials pro Komponente (`src/styles/components/`) |
| Studio-Auslieferung | `studio/dist/` als Ordner im Image (`TONKAGO_ADMIN_DIST_DIR`), nicht per `embed` |
| Sessions | `alexedwards/scs/v2` + pgxstore; Idle 8h + absolut 24h |
| CSRF | eigene Implementierung, `subtle.ConstantTimeCompare` (Header `X-CSRF-Token`) |
| Passwörter | Argon2id, PHC-Format, Parameter aus dem Hash |
| Templates | `html/template`, geladen von disk (Themes + Override `data/templates`); eingebettet sind `MigrationsFS` und die Übersetzungskataloge (Modul `TonkaGoStudio/translations`) |
| Config | `TONKAGO_*`-Env-Vars; `koanf`/`tonkago.toml` erst bei Bedarf |
| Logging | `log/slog` (nur Global-Level aus `TONKAGO_LOG`) |
| Runtime-Image | debian:bookworm-slim + curl + webp, UID/GID 10001 |
| Lizenz | Apache-2.0 (`LICENSE`), bleibt Open Source |
| Git-Identity | Name des GitHub-Profils des Inhabers mit No-Reply-Adresse (`docs/git.md`), nie die private E-Mail. **Kein Claude und kein anderes KI-Werkzeug als Autor oder Co-Autor**, keine `Co-Authored-By`-Zeile; keine privaten Pfade oder Kundendaten in Commits/Docs |

## Als Nächstes

1. DAM-Ausbau (Verwendungsnachweis, Custom-Metadaten bei Assets,
   Bildbearbeitung-Feinschliff)
2. Offene Punkte aus dem Projektstatus

## Build/Test-Befehle

> **Parallele Testläufe** verwenden eigene Logdateien. `scripts/test-db.sh`
> startet pro Lauf einen eigenen PostgreSQL-Container mit zufälligem
> Loopback-Port und beendet nur diesen Container.

```bash
# Go (Pfad je nach Installation, kein gcc auf dem Host):
export PATH="$HOME/.local/go/bin:$HOME/go/bin:$PATH"
cd /var/www/tonkago
gofmt -l .                 # muss leer sein
go vet ./...
./scripts/test.sh          # gofmt + vet + tests (race, wenn Compiler da)
golangci-lint run
sqlc generate              # nach Query-/Schema-Änderungen
./scripts/test-db.sh > /tmp/testdb.$$.log 2>&1  # wie test.sh + Throwaway-Postgres für DB-Tests;
                                                 # eigener Log-Pfad pro Agent (PID-Suffix), damit
                                                 # parallele Läufe sich nicht blockieren/überschreiben

# TonkaGo-Studio:
cd ../TonkaGoStudio && bun install && bun run dev   # http://localhost:5173
bun run typecheck && bun run test && bun run build

# E2E gegen laufenden Server (http://127.0.0.1:8099):
TONKAGO_BASE=http://127.0.0.1:8099 TONKAGO_USER=admin \
  TONKAGO_PASSWORD=... bash scripts/e2e-studio-check.sh

# Demo-Seite in einer laufenden Instanz anlegen:
TONKAGO_BASE=http://127.0.0.1:8080 TONKAGO_USER=admin \
  TONKAGO_PASSWORD=... bash /var/www/skeleton/scripts/demo-setup.sh
```

## Arbeitsregeln (Go, aus ARCHITECTURE §3/§19)

1. Erst lesen, dann schreiben. Kleine vertikale Scheiben, kleine Commits.
2. Schichten: `core` importiert nichts aus dem Projekt und macht kein I/O;
   SQL nur über sqlc in `internal/store`; keine Logik in Handlern.
3. `context.Context` als erster Parameter bei I/O; Fehler mit
   `fmt.Errorf("…: %w", err)`; kein `panic` in Produktionscode; keine
   veränderbaren Globals; Interfaces direkt bei Verwendung definieren.
4. Parameter: Ausdrücke in sqlc/Query-Parametern, keine Rohwerte.
5. Keine neuen externen Dependencies ohne Rückfrage (Go; Frontend-Pakete
   nur MIT/Apache-2.0-kompatibel).
6. Sicherheitsrelevantes (Cookies, CSRF, Argon2, Headers, generische
   Login-Fehler, Dummy-Hash-Timing, Session-Rotation) sorgfältig
   umsetzen und erwähnen.
7. Jeder Endpunkt/Service bekommt Tests (inkl. 401/403); DoD je
   Arbeitseinheit: `gofmt`/`vet`/`golangci-lint`/Tests grün, Status hier
   aktualisiert.
8. Unklarheiten benennen, nicht raten.
9. Code/Bezeichner/Commits Englisch; Doku/UI Deutsch/Englisch.
10. Keine Geheimnisse in Code, Tests, Logs oder Beispielen.
11. **Doku-Pflege:** `AGENTS.md` (kurzer Stand), `STATUS-HISTORY.md` (Verlauf) und `docs/git.md` (Git-Workflow)
    werden nach jeder Arbeitseinheit mit aktualisiert — neue Workflows,
    neue Konventionen, entfernte Altlasten sofort nachziehen.
    Bei Editable-Änderungen `docs/editables.md` mit dem implementierten
    Verhalten abgleichen; Brick-Dokumentation im Brick-Repository pflegen.
12. **Agent-Logs:** Jeder Agent (Sitzung/Parallelauftrag) legt seine
    Log-Datei selbst an und schreibt nur in sein eigenes Log, damit
    sich parallele Agenten nicht blockieren: `/tmp/testdb-<agent>.log`
    (z. B. `/tmp/testdb-ai.log`, `/tmp/testdb-shop.log`). Gemeinsame
    Dateien wie `/tmp/testdb.log` sind nur für den Hauptagenten
    vorgesehen; Hilfs- und Testläufe umleiten ihre Ausgabe in die
    agenteneigene Datei.
13. **Anti-Endlosschleife (verbindlich):** Am 2026-12-12 geriet die
    TonkaGoAI-Sitzung mehrfach in Endlosschleifen (Turn 15: 3008
    Tool-Aufrufe, Turn 17: 624, Turn 18: 324× reine Signatur-`grep`s
    ohne eine geschriebene Datei) — Muster: erst den ganzen Core
    per Einzel-`grep`/`sed` inventarisieren, leere Treffer endlos
    umformulieren, hängende Befehle im `read_powershell`/
    `stop_powershell`-Kreis. Regeln:
    - **2-Versuche-Regel:** Gleichen Befehl/dieselbe Suche maximal
      2×; danach Ansatz wechseln oder kurz melden – nie umformulieren
      und wiederholen.
    - **Keine Voll-Inventur vor dem Bauen:** Signaturen gezielt
      suchen (grep-/view-Tool, UNC-Pfad), Ergebnis notieren, dann
      bauen. Fehlende Details punktuell nachschlagen (max. ~3 Suchen
      pro Fragestellung), keine seitenweisen Datei-Reads.
    - **Schreiben vor dem nächsten grossen Suchlauf:** Nach der
      Orientierung (max. ~20 Suchen) erste Datei erstellen; wer nur
      sucht, ohne zu schreiben, ist auf dem falschen Weg.
    - **Hängende Befehle:** PowerShell >30 s ohne Ausgabe → einmal
      `stop_powershell`, danach anderer Weg; max. 3× `read_powershell`
      pro Befehl.
    - **Kleine Scheiben:** Ein TODO-Punkt pro Auftrag, Ergebnis
      melden, dann Freigabe abwarten – keine Sammelaufträge über
      mehrere Punkte (Betriebsbefehle wie „PC in Standby" nur bei
      expliziter Anweisung im selben Auftrag UND nach grünen Tests
      und Commit).
    - **STOP-Signal:** Bei Verdacht auf Schleife sofort anhalten,
      letzten erfolgreichen Schritt und nächsten Schritt in Text
      melden, dann genau eine kleine Aktion ausführen.
14. **Kein Datenverlust durch KI-Befehle (verbindlich, Vorfall
    14.12.2026):** Niemals `docker compose down -v`,
    `docker volume rm`/prune, `docker system prune`,
    `DROP DATABASE`/`DROP TABLE` oder `pg_restore --clean`
    ausführen — auch nicht „zum Testen“ von Setup-Skripten. Die
    Compose-Volumes sind external und bleiben es. Vor jedem
    DB-Eingriff (Restore, ID-Umbau, Datenmigration) liegt ein
    frischer `pg_dump` in `backups/`; danach Zählung/Sequenzen
    gegen den Ausgangszustand abgleichen. Setup-/Installations-
    flows werden an einer Wegwerf-DB (Throwaway-Postgres) getestet,
    nie an der Dev-Instanz.
15. **Nichts nur im Container (verbindlich, Vorfall 14.12.2026):**
    Code, Editable-Typen, Templates und Konfigurationen existieren
    ausschließlich in den Git-Repos (Core, Studio, Skeleton, Bricks,
    Bundles) — nie nur im laufenden Container oder in Volumes
    (`/data/editables`, `/data/templates` u. ä. sind keine Ablage;
    was nur dort liegt, ist beim nächsten Volume-Verlust unwieder-
    bringlich weg — so gingen die Demo-Editable-Typen `core/*`
    verloren). Jede Arbeitseinheit endet mit Commit + Push in den
    betroffenen Repos; danach muss `git status` in allen aktiven
    Repos sauber sein (das Dev-Meta-Repo `TonkaGoDev` pinnt die
    Einzelrepos als Submodule an einem Ort).
16. **Demo-Instanz immer synchron halten (verbindlich):** Nach
    jeder Core-/Studio-Änderung wird die Dev-Instanz im selben
    Arbeitsgang auf denselben Stand gebracht — Binary aus dem
    Skeleton gegen den lokalen Core neu bauen, Studio neu bauen,
    Instanz neu starten, Health/Root prüfen, Übersetzungen
    installieren (vor DB-Migrationen frischer `pg_dump` in
    `backups/`). Keine Änderung bleibt nur im Repo oder nur in
    der Instanz; danach sind alle Repos committed + gepusht
    (Meta-Pins inklusive) und `git status` überall sauber.
