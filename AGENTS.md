# AGENTS.md — Arbeitsstand TonkaGo

Dieses File ist die **laufende Statusdatei**. Es wird nach jeder
Arbeitseinheit aktualisiert: aktueller Stand, was erstellt wurde, was als
Nächstes kommt, welche Entscheidungen gelten.

> Verbindliche Architektur: `ARCHITECTURE.md` (bei Konflikt gilt das Dokument,
> nicht der Code). Lizenz: MIT (Open Source).

## Projektstatus

- **Stand:** 2026-12-07
- **Aktuelle Phase:** Studio à la ReferenceCMS — Runde 1–4 + Editor/Thumbnails/Mail-Runde abgeschlossen.
  Klassenlayout-Editor neu aufgebaut: links eine verschachtelte
  Klassenstruktur mit Rechtsklick-Menüs für Feld-/Layout-Erstellung,
  Entfernen und Öffnen; Drag-and-drop verschiebt Elemente im Baum.
  Rechts erscheinen je nach Auswahl Klassen-Grundeinstellungen,
  Feldeigenschaften oder Layout-Eigenschaften. Name und Gruppe werden
  mitgespeichert; die rekursiven Menüs verwenden die gemeinsame
  TreeContextMenu-Komponente und verschachtelte Stufen werden nicht
  mehr durch das Scrollen ihrer Eltern abgeschnitten. OpenAPI und
  API-Tests aktualisiert. Studio-Tests,
  Build und Admin-API-Tests grün; Compose aktualisiert, Health-Checks
  erfolgreich.
  Feldtypen im Kontextmenü sind nach Text, Zahlen, Datum, Auswahl,
  Relationen, Medien und strukturierten Daten gruppiert. Der neue
  verschachtelbare Layouttyp „Lokalisierte Felder“ macht Nachfahren
  mehrsprachig; beim manuellen Verschieben werden bisherige Werte in
  die konfigurierte Standardsprache migriert. Beim Rückverschieben
  bleibt nur diese Sprache erhalten und es ist eine Datenverlust-
  Bestätigung nötig. Alte Versions-Snapshots werden beim Restore gemäß
  der aktuellen Lokalisierung transformiert. Studio-Build/Tests,
  Go-Tests und Postgres-gestützte Service-/Admin-Tests grün; Compose
  neu gebaut, `/healthz` und `/readyz` erfolgreich.
  Objektformulare aus neuen Klassenlayouts umbrechen ihre Tab-Unter-
  navigation jetzt in weitere Zeilen, statt sie horizontal abzuschneiden
  oder mit einem Scrollbalken darzustellen.
  **Demo-Runde:** Skeleton-Theme „Tonka-Rösterei" (Farbwelt aus dem
  Logo: Espresso/Karamell/Amber) mit `site/pages/demo.html` — alle
  Basis-Editables (2× Input, 2× Textarea, Wysiwyg, Link, Image mit
  alt/title, Select als Karten-Stil-Umschalter) plus alle fünf Bricks
  in zwei Areas; E2E-Test im Skeleton (`demo_template_test.go`,
  Server-Roundtrip: Login → Template-Liste → Anlegen → Save → Publish
  → public `/demo` + Preview-Marker; PASS). Compose-Mounts sind jetzt
  env-basiert (`TONKAGO_THEMES_HOST_DIR`/`TONKAGO_BRICKS_HOST_DIR`,
  Default bleibt Core-Theme); `.env.local` schaltet auf
  `../skeleton/templates` um. `skeleton/scripts/demo-setup.sh` legt die
  Demo-Seite in einer LAUFENDEN Instanz an (Uploads inkl.
  Konflikt-Reuse, Purge alter Demo-Seiten, Save mit vollem
  Editables-Payload, Publish, Public-Verify) — läuft grün gegen
  127.0.0.1:8080, Demo-Seite dokument 28 unter `/demo`.
  Studio-Palette auf Logo-Farben umgestellt (`_variables.scss`).
  **DB-Hardening-Runde (ReferenceCMS-Modellvergleich):** Migration 0029 —
  tote `tower_sessions`-Tabelle (0002) gedroppt, `og_image_asset_id`
  bekommt FK + Index wie die Link-Spalten, `roles.allowed_classes`
  (ReferenceCMS `users.classes`-Parität: Rolle kann Objekt-Klassen
  einschränken, Union über Rollen, leere Liste = alle; Check in
  `ObjectService.CreateObject` via `UserAccess.AllowedClasses`).
  **Dependencies decken jetzt Editables→Assets ab** (Delete-Guard- und
  ReferenceCMS-Dependencies-Parität): `DependencyDocumentEditableAssetRefs`
  + `DependencyRequiredByEditables` scannen Live- UND Draft-Editables
  nach `asset_id`/`asset_ids` (flach + über `$.**`-JSON-Pfad für
  Brick-Payloads); Requires-Bug im Document-Pfad gefixt (Self-Edge).
  `core.WorkspaceGrant`/`PathRights` haben JSON-Tags (Rollen-API).
  Tests: Dependencies-Editable-Coverage (Required-By, Delete-Guard,
  Requires, Edge verschwindet nach Re-Publish) + Role-Allowed-Classes
  (Whitelist blockt/liftet), Migrationszähler 29.
  Lokaler Docker-Dev-Workflow ergänzt: `scripts/dev.sh` lädt bevorzugt
  `.env.local`, baut das Dev-Image und stellt Postgres lokal nur an
  `127.0.0.1` bereit. Keine Registry-Veröffentlichung oder
  Produktionsauslieferung.
  Grundlage: `docs/ReferenceCMS-studio-analyse.md` (volle Analyse des
  ReferenceCMS Studio UI Bundles im Projekt landscapehunter.ch-2026-studio:
  ~45 Module, Architektur-Muster, Funktionsvergleich, Priorisierung).
  **Runde 1:** Rollen-Editor im Studio (RolesTab mit Permissions-
  Katalog `GET /permissions` + Workspace-Grants-Grid je Elementtyp/
  Pfad, Payload-Validierung im Service `service/roles_admin.go` —
  Pfad-Prefix, Duplikate 409, unbekannte Rechte abgewiesen), Tags-Tab
  (Baum-CRUD: anlegen/umbenennen/verschieben/löschen), Tab Vordefinierte
  Properties, Abhängigkeiten-Panel in ElementExtras (requires/
  required-by, Klick öffnet das Element), Dokument-Versionen
  (`GET /documents/{id}/versions` + `POST /documents/{id}/restore` →
  Entwurf + Save-Version mit restored_from; Versions-Panel im
  DocumentTab). **Runde 2:** Globale Suche (`GET /search/quick` —
  OpenSearch-Index oder SQL-ILIKE-Fallback, List-Recht auf /
  erforderlich, Wildcard-Escaping; Such-Modal über Icon-Leiste + Ctrl+K,
  Treffer öffnen Tabs), Dokument-AutoSave (Debounce 1,2 s → Draft,
  Skip nach frischem Laden, Content-Hash dedupliziert), Grid 2.0 in
  Asset-/ObjectGridTab (Zeilauswahl mit Header-Checkbox, Batch-Löschen
  sequenziell über die guarded Delete-Endpoints mit Fortschritt +
  Fehlerliste, CSV-Export der Seite mit BOM, Spaltenwahl der Objekt-
  Grids persistiert pro Klasse in localStorage). Tests: DB-API-Tests
  für Rollen (Lifecycle inkl. Validierung/403), Quick-Search
  (inkl. 403 Gast), Document-Versionen (Save/Publish/Restore);
  E2E `scripts/e2e-studio-check.sh` (Login, Katalog, Rollen-Roundtrip,
  Workspace-Validierung, Suche, Versionen) gegen laufenden Server
  verifiziert. Veraltetes Test-MigrateStatus-Zähler-Assert gefixt
  (dynamisch statt fix 14). **Runde 3:** Workflows-Panels in Asset-
  und DocumentTab, Cache-Clear-Action (`POST /cache/clear`,
  settings.manage, Aktion in der Verwaltungsnavigation), Element-Selector-Modal
  (lazy Trees für Seiten/Assets/Objekte + Quick-Search-Filter,
  integriert im Link-Editor als „Seite/Asset wählen"), Schedules
  (geplante Veröffentlichung: Migration 0023, Store + ScheduleService
  mit Dispatcher-Goroutine alle 30 s, Endpoints
  `GET/POST/DELETE /elements/{kind}/{id}/schedules`, Cleanup in
  Delete-Flows, UI „Zeitplan" in ElementExtras; nur document/object),
  Document-Unpublish (Service + `document.unpublished`-Event), Edit-
  Lock (Migration 0024, GET/POST/DELETE/POST-takeover
  `/elements/{kind}/{id}/editlock`, 10-Min-TTL + Janitor, Release beim
  Tab-Schließen keepalive, Banner mit Übernahme im Asset-/Object-/
  DocumentTab; Rechte via Element-Loader). Tests: Schedules-DB-API
  (Dispatcher publishes/unpublishes, invalid action, executed
  unveränderlich, Assets nicht einplanbar), EditLock-DB-API
  (Acquire/Foreign-Conflict 409/Takeover/Release/403 Gast),
  Migrationszähler 24. **Runde 4 (Vertiefung):** Klassen-Import/
  Export (`GET /classes/{id}/export` → `{kind: tonkago.class,...}`,
  `POST /classes/import` erstellt/updatet mit Data-Loss-Protokoll;
  `ClassService.UpdateIdentity`/`ByKey`; Test mit 403-Checks),
  Feldsammlungen (Migration 0025 `field_collections`, CRUD
  `GET/POST/PUT/DELETE /fieldcollections` mit classes.manage, neuer
  Feldtyp `fieldcollection` in der Registry mit Shape-Validierung,
  tiefe Validierung + Relations-Spiegelung von Einträgen im
  ObjectService via `SetCollectionStore`, Verwaltungs-Tab
  FieldCollectionsTab, ClassTab mit Sammlungs-Keys-Datalist,
  ObjectTab-CollectionEditor; DB-API-Test mit Deep-Validation-Fällen),
  Document-Convert (`POST /documents/{id}/convert` — page↔snippet↔
  email↔link, Guards: Ordner/Roots/locked/published/Kinder, Link
  räumt Editables, Save-Version mit converted_from,
  `document.converted`-Event, ConvertControl im DocumentTab),
  Übersetzungs-Verlinkung (`GET/POST/DELETE
  /documents/{id}/translations[/{targetId}]` auf translation_group_id,
  nur page/snippet desselben Typs mit verschiedenen Sprachen,
  TranslationsPanel im DocumentTab mit ElementSelector),
  Site-Verfeinerung (Migration 0026: `sites.redirect_to_main_domain`
  + `error_documents` JSONB; `PUT /sites/{id}` akzeptiert beides,
  Web-Router leitet Sekundär-Domains 302 zur Hauptdomain und wählt
  404-Seiten per Accept-Language mit Fallback, Site-Modal im
  DocumentTree mit Redirect-Schalter + Sprach-ErrorDocs; DB-API-Test
  mit Redirect- und Accept-Language-Fällen). Number-Input im
  ObjectTab. Tests: Klassen-IO, Feldsammlungen, Convert,
  Translations, Site — Migrationszähler 26. E2E erweitert
  (Feldsammlungen, Convert, Translations) und läuft mit
  Laufzeit-Unique-Keys gegen laufenden Server komplett grün.
  **Editor/Thumbnails/Mail-Runde:** WYSIWYG (neuer Registry-Typ `htmlsan`
  — Allowlist-Sanitizer mit golang.org/x/net/html, verdrahtet in den
  Save/Publish-Pfad der Dokumente inkl. Brick-Felder via
  `DocumentService.SetBricks` und in Object-Feldern `wysiwyg`;
  Studio-Editor `wysiwyg.ts` mit Quill-artiger Toolbar (undo/redo, H2/
  H3, B/I, Ausrichtung, Listen, Einzug, Zitat, Link, Format entfernen)
  im Iframe; projektspezifische Formatvorlagen aus
  `templates/site/wysiwyg-styles.json` werden über die authentifizierte
  `GET /wysiwyg/styles`-API geladen und zusammen mit Theme-CSS sowie
  selbst gehosteten Material-Symbol-Icons ins Iframe injiziert; der
  Sanitizer erhält sichere `text-align`-Werte und `tonkago-rte-*`-
  Klassen; Toolbar bietet Copy/Cut/Paste mit verständlichem Feedback),
  Bild-Editable mit alt/title/link-Feldern
  (`data-tonkago-data` im Editmode), Thumbnails ReferenceCMS-artig erweitert
  (Migration 0027: Formate `webp`/`auto` + `high_resolution` 0,5x–3x;
  webp-Encoding über cwebp-Binary im Runtime-Image — Dockerfile
  installiert Debian-Paket `webp` —, `imaging.WebpAvailable()` Fallback
  auf jpeg; ThumbnailsTab mit Format- und Auflösungswahl), Mail-Versand
  (Config `TONKAGO_SMTP_HOST/PORT/USERNAME/PASSWORD/FROM` +
  `TONKAGO_MAIL_DEBUG_TO`, `internal/mail` Sender via net/smtp mit
  STARTTLS/AUTH, Migration 0028 `email_log`, MailService rendert den
  Body über das E-Mail-Theme `templates/site/email.html` (fallback
  Wrapper) und loggt jeden Versuch, Endpoints
  `POST /documents/{id}/email/send` (test_to) + `GET /emails`,
  E-Mail-Log-Tab im Verwaltungsmenü, Senden-/Test-senden-Buttons im
  Email-Dokument; DB-Test gegen Fake-SMTP-Server prüft Envelope,
  Base64-Body, Log und Test-Redirect), Style-Elemente in Klassen
  (FieldDefinition `title`/`tooltip`/`width` half|third mit
  Whitelist-Validierung; ClassTab Zeilen für Label/Hinweis/Breite;
  ObjectTab rendert Label, Tooltip und Spaltenbreite), Klassenlayouts
  (separater Layoutbaum mit Gruppen, Panels, Tabs, Überschriften,
  Hinweisen und Trennern; Feldreferenzen werden serverseitig genau
  einmal validiert; Designer mit linker Feldtypen-Palette über den
  Layout-Elementen, Anlegen per Klick/Drag-and-drop und sichtbaren
  Ablagezonen, nicht platzierte Bestandsfelder bleiben einfügbar,
  Feldeinstellungen sind anfangs eingeklappt und lassen sich über den
  Feldtitel direkt darunter öffnen/schließen; Optionen erscheinen nur
  bei Typen mit Optionsbedarf, erlaubte Klassen nur bei Relationen,
  Auf-/Ab-Sortierung;
  Klassenaktionen
  (Speichern/Verwerfen) als sticky Aktionsleiste am unteren Tab-Rand,
  Verwerfen bestätigt und schließt den Tab ohne die gespeicherte Klasse
  zu löschen;
  Übersetzungsschlüssel für Labels/Hinweise), per
  Feld mehrsprachigen Objektwerten mit dauerhaftem Sprachumschalter und
  fixierter Aktionsleiste. Das Layout ändert weder Objekt-Daten noch
  Version-Snapshots; alte Klassen bleiben flach darstellbar. Zudem
  scrollen Objektformular und Dokument-Versionen unabhängig von ihrer
  festen Aktionsleiste. `go test ./...`, `go vet ./...`, Studio-
  Typcheck/Build und `bun test` erfolgreich; gezielter Go-Lint für
  `internal/core/fields` grün. Der vollständige Go-Lint meldet noch
  einen bestehenden QF1001 in `internal/core/htmlsan/sanitize.go`.
  Tests: htmlsan,
  Mail-RFC822, Email-Send-DB-API, Migrationszähler 28; lint/vet/Tests
  grün; E2E grün.
  Studio-Navigation: schmale Icon-Leiste mit
  Suche, Systemeinstellungen, Plugins sowie Seiten-/Asset-/Objekt-
  Umschaltung; die ausgewählten Trees nutzen vorhandene Komponenten.
  Lokaler Suchfehler behoben: Compose-Backend aus dem aktuellen Stand
  neu gebaut, sodass `/search/quick` nicht mehr auf die SPA zurückfällt;
  `.dockerignore` schließt `studio/node_modules` und `studio/dist` aus.
  Verwaltungsnavigation: gruppiertes freistehendes Menü für alle
  Admin-Bereiche, Cache-Aktion und Plugins; der AdminTree ist entfernt.
  Klassen, Sprachen, Feldsammlungen und Thumbnails haben kontextbezogene
  linke Listen-Navigation mit Editor im Arbeitsbereich; neue und bestehende
  Einträge bleiben über eigene Admin-URLs direkt aufrufbar. Aktueller
  Studio-Build in Compose eingespielt; `/healthz` und `/readyz` erfolgreich.
  Dokumenteditor: obere Abschnittsnavigation für Bearbeiten, Vorschau,
  Eigenschaften, Versionen, Zeitplan, Abhängigkeiten, Notizen, Tags und
  Workflow. Die Kopfzeile ist entfernt; Pfad, Typ und Veröffentlichungs-
  status stehen links in der unteren sticky Aktionsleiste, die Aktionen rechts;
  die Leiste hat links und rechts zusätzlichen Innenabstand.
  Der Dokument-Tab nutzt die verfügbare Breite und Höhe
  ohne 60rem-Begrenzung. Vorschau im selben Tab; rechte, einklappbare
  Einstellungen für Inhalt, Sprache/Übersetzungen, SEO und Navigation.
  Editier- und Vorschau-iframe sind auf den verfügbaren Bereich begrenzt
  und scrollen intern; die Aktionsleiste reicht bis zum unteren Fensterrand.
  Direkt darüber erscheint im Vorschau-Modus eine Geräteleiste für Mobil quer
  (844 × 390), Mobil hochformat (390 × 844), Tablet (768 × 1024) und Desktop
  (verfügbare Breite). Build erfolgreich, Compose-Image aktualisiert; die
  Authentifizierung im Browser ist für die Sichtprüfung erforderlich.
  Nur der aktive Navigationspunkt zeigt Text; die
  übrigen Punkte bleiben als beschriftete Icons kompakt. Restore lädt den
  vollständigen Entwurfszustand neu.
  Studio-Typcheck/Build erfolgreich und Compose aktualisiert; `/healthz`
  und `/readyz` erfolgreich. Der Browser ist aktuell nicht angemeldet,
  daher steht die authentifizierte Sichtprüfung noch aus.
  Danach: ReferenceCMS-Feature-Runden — Roles
  (CRUD, Permissions, Workspace-Grants, User-Zuweisung), Login-Rate-
  Limiter (5 Fehlversuche → 5 Min Sperre, Sperre hält bei weiteren
  Versuchen, Clear bei Erfolg; Migration 0018), Notifications-Inbox
  (per-user + Broadcast, Ownership in SQL, Bell im Studio-Header,
  Job-Abschlüsse benachrichtigen; 0019), Workflows (JSON-Definitionen
  in `config/workflows.json`, `TONKAGO_WORKFLOWS_FILE`, Element-
  States, Transitions im Objekt-Tab, Cleanup in allen Delete-Flows),
  Redirects (site-scoped/global, öffentliche Auswertung vor der
  Dokument-Auflösung, Admin-CRUD; 0020), sitemap.xml (Startseite +
  veröffentlichte Seiten, ohne Ordner/404-Seite/Emails), Media-
  Range-Streaming, PDF-/Video-Preview im Asset-Tab, E-Mail-Dokumente
  (Mail-Envelope in Settings, Body als Editables, Publish persistiert
  sie, nie öffentlich/Navigation; 0021), Perspectives (users.
  perspective als Default-Bereich, Self-Service-Endpoint; 0022).
  Roadmap danach: Grid 2.0/CSV/Batch, DAM-Ausbau weiter, dann
  OIDC/Passkeys.
- **Bisherige Phase:** Bundle-Struktur — Core-Package, Skeleton, TonkaGoBricks.
  `TonkaGo/tonkago` (dieses Repo) ist das **Core-Package** (Go-Modul
  `github.com/tonkago/tonkago`, Tag **v0.1.0** + Release); das Studio
  liegt hier unter `studio/` (ex-frontend) und wird in das Image gebaut.
  Kundenprojekte bootstrappen mit **`TonkaGo/skeleton`** (dünner
  `cmd/tonkago/main.go` → `tonkago.Run`, Starter-Theme unter
  `templates/site/`, Bricks als Submodul `TonkaGo/TonkaGoBricks` unter
  `templates/areas/`, `config/`, `public/`, `var/` als Data-Dir). Lokale
  Entwicklung am Core: `replace github.com/tonkago/tonkago => ../tonkago`
  im Skeleton. ReferenceCMS-artige Ordnungsregeln: `TONKAGO_DATA_DIR`
  (default `./var`) hält nur Mutable-Data; Theme/Bricks/Editables sind
  Projekterweiterungen (`TONKAGO_THEMES_DIR`, `TONKAGO_BRICKS_DIR`,
  `TONKAGO_EDITABLES_DIR`), Grund-Editables fix im Core.
  Infrastruktur: **internal/cache** (in-mem default, Redis via
  `TONKAGO_CACHE_URL`; SSR-Output-Cache mit Tag-Invalidation bei jedem
  document/object/asset-Event, `TONKAGO_SSR_CACHE_TTL`, CLI
  `tonkago cache clear`), **internal/events** (Studio-Event-Hub, SSE
  unter `/admin/api/v1/events`, Service-Emits bei Publish/Move/Rename/
  Delete/Lock/Save, Studio hört per EventSource → tree-changed),
  **internal/jobs** (Job-Engine mit Progress, `/jobs` + `/jobs/{id}/cancel`).
  Redis in Compose. Roadmap danach: OpenSearch (Suche/Indexer + Filter-
  API), Papierkorb + Dependencies, Grid 2.0/CSV/Batch, Workflows/Notes,
  DAM-Ausbau (Chunked Upload/Replace/Zip), dann OIDC/Passkeys.
- **Bisherige Phase:** Studio-Ablösung abgeschlossen — das TonkaGo-Studio
  (React-SPA) ist die einzige Admin-Oberfläche; die server-seitigen
  Studio-Seiten sind entfernt. `/admin` serviert die SPA, die JSON-API
  `/admin/api/v1` ist der einzige Zugriff. E2E über die laufende API
  verifiziert (Login → Klasse → Objekt → Versionen → Publish). Repo in
  der Org TonkaGo (Core heute `github.com/TonkaGo/TonkaGoCore`), Arbeit auf `main`.
  Asset-Runde: Thumbnail-Cache-Bug gefixt (`storage.SaveKey` — der
  generierte Thumb lag unter dem Hash-Key, wurde aber unter dem
  logischen `thumbs/`-Key gelesen → 404; Regressionstest
  TestThumbnailCacheIsReadable); Asset-Tab zeigt für Ordner die
  Kinder-Übersicht (Subnav Vorschau/Metadaten/Versionen nur noch für
  Dateien); Favicons ersetzt, README-Header-Bild `docs/git_header.jpg`;
  patina→tonkago-Stack-Migration (Volumes kopiert, DB-Rolle/DB umbenannt).
- **Ziel:** Selbst gehostetes CMS mit Go-Backend und React-Studio, betreibbar
  per Docker **und** Kubernetes, update-fähig (eingebettete Migrationen,
  expand/contract, Rollback über Image-Tags).

## Dev-Umgebung (WSL, kein sudo)

- Go **1.27.4** unter `/home/manuel/.local/go` (PATH-Zeile in `.bashrc`
  gescheitert → Skripte und Commands nutzen absolute Pfade):
  `/home/manuel/.local/go/bin/go`
- Tools in `/home/manuel/go/bin`: `golangci-lint` (2.15.0), `sqlc` (1.31.1),
  `govulncheck` (1.10.0)
- **Kein C-Compiler** → `go test -race` lokal nicht möglich;
  `scripts/test.sh` fällt ohne `-race` zurück (CI auf ubuntu-latest läuft
  mit `-race`).
- **bun** für das TonkaGo-Studio (Paketmanager/Runner; Scripts `bun run …`).

## Bereits erstellt

- [x] Main-Knoten (ID 0, ReferenceCMS-artig) + Grid-Übersichten: Virtuelle
      Oberknoten in allen drei Bäumen — „🏠 Startseite“ (Seiten),
      „📦 Assets“, „🗂 Objekte“ — nicht verschiebbar (dragbar=false),
      Drop darauf = an die Wurzelebene verschieben, Rechtsklick =
      Anlegen (Seite/Snippet/Link/Ordner; Ordner/Upload; Klassen-
      gruppen); `+`-Buttons an den Akkordeons entfernt; Startseiten-
      Dokumente (site.root_document_id) tragen das Home-Icon;
      Klick auf Startseite öffnet die Startseite der Default-Site
      (Sites-API liefert jetzt root_document_id); Klick auf
      Assets/Objekte öffnet die neuen Grid-Tabs: AssetGridTab
      (Tabelle aller Assets rekursiv, Suche, Typ-Filter, Sortierung
      Name/Größe/Geändert, Pagination, Thumbnails, Zeile öffnet
      Asset-Tab) und ObjectGridTab (Klassenwahl, Suche über
      Schlüssel/Pfad/Inhalt, dynamische Spalten aus der Klassendefi-
      nition, sortierbare ID/Schlüssel/Erstellt/Geändert-Spalten,
      Pagination, Zeile öffnet Objekt-Tab); Backend: GET
      /objects/grid (ListForStudio: auch unveröffentlichte,
      Whitespace-whitelist Order inkl. created_at/updated_at) und
      GET /assets/grid (SearchAssetGrid/CountAssetGrid mit CASE-
      Sortierung), Rechteprüfung RightList auf „/“; DB-Test
      TestObjectGridListsUnpublishedWithSearchAndOrder; E2E um
      Grid-Endpoints + root_document_id erweitert. Commits: noch offen
- [x] ReferenceCMS-artige Link-Dokumente + verschachtelte Navigation:
      Migration 0014 (documents.link_document_id/link_asset_id),
      Link-Validierung (exakt ein Ziel: http(s)-URL, mailto: oder
      interne Referenz), LinkTargetOf löst interne Ziele bei jedem
      Read über die ID auf (Verschieben/Umbenennen folgt automatisch),
      Navigation rekursiv (Unterseiten als Children, Ordner als
      Gruppen mit Kindern, Links mit aufgelöstem Ziel,
      NavName-Fallback auf Key, maxNavDepth 5), öffentliche
      Weiterleitung für Link-Dokumente (302 auf das aufgelöste Ziel),
      öffentlicher Asset-Download /asset/{id} für Asset-Links,
      Publish für link/folder (ohne Editables, Settings-Snapshot),
      core.ErrInvalid → 400 im API-Envelope; Studio:
      Aufklappen des Seiten-Baums für alle Typen (Unterseiten
      sichtbar), Kontextmenü „Anlegen“ (Seite/Snippet/Link/Ordner mit
      Name-Modal, Root mit Site-Auswahl), Link-Editor im DocumentTab
      (URL/E-Mail/Seite/Asset, Drop-Zone: Seite/Asset hineinziehen —
      Anzeige des Pfads, gespeichert wird die ID); Site-Layout rendert
      verschachtelte Nav (Dropdown-Untermenüs); DB-Tests
      (Validierung, Rename folgt, Navigation, Publish) + E2E
      scripts/e2e-links-check.sh (Nesting, externe/mailto-Links,
      Redirect extern + intern über ID inkl. Rename-Folge,
      Asset-Download). Commits: noch offen
- [x] Fundament: Migrationen (0001–0006), Store (sqlc/pgx, Repositories,
      Versionierungs-Repository), Config (alle `TONKAGO_*`-Vars), Argon2id
      (PHC, Parameter aus dem Hash), AuthService, Sessions scs+pgxstore
      (Idle 8h + absolut 24h, Rotation beim Login), Render-Engine
      (html/template, Override `data/templates`), `/healthz`+`/readyz`,
      CLI (`serve`, `migrate [status]`, `version`, `user …`,
      `cache clear`), Graceful Shutdown
- [x] Datenobjekte: Field-Registry in `internal/core/fields` (ein File pro
      Typ, `RegisterFieldType` für Custom-Types), `internal/core/versioning`
      (kanonisches JSON + Content-Hash, Diff, Aufräumregel), Klassen-/Objekt-
      Services (Validierung, Speichern/Publish/Restore, Optimistic Locking,
      Relations-Mirror), Rechteprüfung je Pfad in den Services, Versionen
      mit Keep-Steps-Backup-Garantie, Retention je Elementtyp per
      `TONKAGO_VERSIONS_KEEP_STEPS_/DAYS_…`
- [x] Admin-JSON-API `/admin/api/v1` (auth/classes/objects/languages/
      users/search/fieldtypes) über die Services; `openapi/admin-v1.yaml`
      als Vertrag; PasswordHash verlässt das Backend nie; CORS folgt mit
      der SPA
- [x] Verwaltungsbereich: Bereichs-Umschaltung (Inhalte/Verwaltung) im
      Studio-Header; Sprachen-Verwaltung (Migration 0007 mit
      'de'-Default, CRUD + languages.manage, Default-Clearing, Delete-
      Schutz); Benutzer-Verwaltung (users.manage: Liste, Anlegen mit
      gehashtem Initialpasswort, Profil/Deaktivierung, Passwort-Reset);
      Objekt-Sprachumschalter (lokalisierte Felder pro Sprache, Merge
      beim Speichern); Commits 68b28d2, b80f829
- [x] Klassen-Migration: Definition-Diff (unchanged/added/removed/renamed/
      type_changed) mit Kompatibilitätsmatrix; Rename migriert Daten
      (JSONB-Rename), typkompatible Wechsel bleiben erhalten (select→
      multiselect wrapt), entfernt/nicht-migrierbar → 422 data_loss mit
      Änderungsanalyse + Gründen; nach Bestätigung (confirm_data_loss)
      Migration in einer Transaktion vor dem Speichern; Bestätigungs-
      dialog im Field-Editor; Commit 7c968b0
- [x] System-Settings + Translations: Migration 0008 (settings-KV mit
      date_format/site_name-Seed, translations-Table mit FK auf
      languages), SettingsService mit Whitelist-Katalog (unbekannte
      Keys → 404, leeres Format → 400), Translations-CRUD mit
      dotted-key-Validierung, settings.manage-Recht; API /settings,
      /settings/{key}, /translations(+/{key}); Studio-Tabs
      Systemeinstellungen + Übersetzungen im Verwaltungsbereich;
      Commit 866b38d
- [x] Phase 3 (1/3): Asset-Fundament — Migration 0009 (assets-Baum +
      asset_versions), `internal/storage` (content-addressed
      SHA-256-Keys, Dedup, lokal unter TONKAGO_DATA_DIR/storage,
      Storage-Interface für S3 später), AssetService (Ordner, Upload
      mit Inhalts-MIME-Erkennung, reine Go-PNG/JPEG/GIF-Dimensionen,
      Metadaten + Datei als neue Versionen, Suche, Delete mit
      Child-Check), API /assets (Liste/Suche, Folder, Multipart-Upload
      64 MiB, Content mit ETag+nosniff, Versions, Metadata, Delete);
      Commits 4b62dc0. Offen: Thumbnails mit Fokuspunkt,
      Bildbearbeitung, Verwendungsnachweis
- [x] Phase 3 (2/3): Studio-Asset-UI — Header-Bereich „Assets“ mit
      eigener Sidebar (Ordner/Dateien, lazy Children, Upload pro Ordner,
      Schnell-Ordner), AssetTab (Bildvorschau mit Dimensionen,
      Metadaten-Formular inkl. Alt-Text pro Sprache, Versionen,
      Löschen); Commit 8564b2d. Offen: Thumbnails mit Fokuspunkt,
      Bildbearbeitung, Verwendungsnachweis
- [x] Studio-UX-Runde: Migration 0010 (locked-Flags für objects/assets,
      unique class key + group_name), Rename/Lock-Endpoints + Services
      (gesperrte Nodes verweigern Save/Rename), Accordion-Sidebar mit
      Kontextmenüs (Umbenennen/Sperren/Löschen/Anlegen), Klassen aus dem
      Inhalts-Baum entfernt (nur Verwaltung), Drag&Drop-Upload mit
      Fortschritts-Modal, tree-changed-Event (Navigation refreshed nach
      Speichern/Erstellen), Klassen-Editor mit Gruppe, Sprach-Presets
      (de/de_DE/de_CH/en_US/…); Klassen-Anlegen-Bug gefixt (Key wird
      mitgesendet, Duplikatnamen abgelehnt); Commits 6d9497d, 610f670
- [x] Phase 4 (1/3): Dokumente-Fundament — Migration 0011 (sites für
      Multi-Site mit default-Site + Default-Sprache, documents-Baum mit
      SEO-/Nav-Feldern, translation_group, locked; document_editables
      Live- + Draft-Tabellen), DocumentService (Tree-CRUD mit Rechten,
      Settings, Rename/Lock, Publish mit Editables + Versions-Snapshot),
      API /documents (+sites, publish, rename, lock); Studio:
      Dokumenten-Baum im Inhalts-Bereich, DocumentTab mit einblendbarer
      Einstellungs-Leiste links (Template/Sprache/SEO/Navigation) und
      Editables + Publish rechts; Commit 932b107. Offen: Editor-iframe
      (/__tonkago/edit), Sprach-Verknüpfung pro Seite, Bricks,
      Frontend-Auslieferung mit SSR
- [x] Öffentliche Auslieferung (SSR): Web-Router Catch-All löst
      veröffentlichte Dokumente per Pfad auf und rendert sie in das
      Seiten-Template (Brick-Renderer geteilt mit der Vorschau,
      published-only, 404 sonst); öffentliche Thumbnails unter
      /thumb/{config}/{asset_id} (volle Qualität bleibt hinter der
      Session); Publish setzt documents.published (Bug gefixt);
      Layout-Redesign (Header/Brand/Navigation aus veröffentlichten
      Roots/Footer mit SiteName aus den Einstellungen, eigene
      Farbpalette — Site-CSS vollständig vom Studio getrennt);
      doppelt-kodierte Legacy-Rows werden beim Rendern entpackt;
      SSR-E2E verifiziert (Seite öffentlich mit Brick-Inhalt);
      Commits 8e7faaa, 0e04456, 06bcefc, ce056dd
- [x] Bricks + Drag&Drop: Move-Services für Objekte/Assets (Subtree-Pfade
      in einer Tx), API /move, Drag&Drop in Bäumen (Objekte + Assets +
      Dateien auf Ordner), Bricks-Architektur (Registry in service/
      bricks.go, Template-Areas, BrickInstance in document_editables als
      areas:<area>), Layout-Editor im DocumentTab (Areas als Karten,
      Bricks add/sortieren/remove/ausschneiden/kopieren/einfügen +
      Drag&Drop-Reordering), Publish sendet Area-Zeilen; Commits 60b4e42,
      6d5a4c0, 818245e
- [x] Test-Layout + Layout-Vorschau: templates/site (layout.html +
      default.html [content/sidebar] + home.html [hero/content/sidebar],
      Areas als umrandete Blöcke mit Area-/Brick-Markern),
      RenderLayout im Render-Engine-Port, Preview-Endpoint
      /documents/{id}/preview (Session+can_view, noindex, rendert
      Live-Editables in das Seiten-Template), Vorschau-Link im
      DocumentTab; Commit f16a7d0
- [x] Iframe-Layout-Editor + Speichern: DocumentTab rendert die echte
      Vorschau (Site-HTML/CSS) in einem same-origin iframe und legt
      Area-Toolbars (Brick-Add/Paste) + Brick-Controls (Drag&Drop,
      ↑↓, Ausschneiden/Kopieren/Entfernen, Inline-Inputs) direkt aufs
      gerenderte Layout; Strukturänderungen mutieren Studio-State und
      iframe-DOM direkt; POST /documents/{id}/save schreibt die
      Editables als Arbeitsentwurf (document_editables_draft) + Save-
      Version, Vorschau bevorzugt den Entwurf, Publish übernimmt und
      verwirft ihn; Commit 0ac825d
- [x] Tab-URLs + Brick-Fixes: Jeder Studio-Tab hat eine eigene
      /admin-URL (/admin/objects/{id}, /admin/classes/{id|new},
      /admin/documents/{id}, /admin/assets/{id},
      /admin/languages/{code|new}, /admin/users|settings|
      translations|thumbnails); Reload öffnet Tab + Bereich wieder;
      Document-Save normalisiert Brick-Editables VOR dem Draft-Schreib
      en, Studio entpackt legacy doppelt-kodierte Area-Rows beim
      Laden — Brick-Inhalt überlebt Speichern und erscheint in der
      Vorschau; Commit 05effac
- [x] Brick-Editor-Injektion gefixt: inject() dekoriert jetzt pro Brick-
      Element (statt Areas mit Toolbar zu überspringen) — neue Bricks
      bekommen sofort Controls + Feld-Inputs; alle Operationen lösen
      Bricks über data-brick-id auf (keine veralteten Positions-
      Closures beim Drag&Drop), Einfügen hängt den Brick direkt an
      statt die Vorschau neu zu laden; Commit 9b6358f
- [x] Bricks- und Editables-Erweiterungen aus Ordnern (ReferenceCMS-artig):
      `internal/bricks` lädt Bricks AUSSCHLIESSLICH von `data/bricks/<key>/`
      (brick.json + render.html; mitgelieferte Bricks werden beim ersten
      Start als Seeds dorthin geschrieben, nie überschrieben) — keine
      Brick-Logik mehr im Core; Grund-Editables (input/textarea/wysiwyg/
      image/link) bleiben embedded und geschützt, `data/editables/`
      ergänzt weitere Typen; Renderer (Preview + öffentlich) führen die
      View-Templates aus ({{ .asset_url }}-Anreicherung, `html`-Funktion
      für wysiwyg); flache Editables im Layout platzierbar
      (`{{ index .Editables "headline" }}` mit Studio-Marker);
      GET /bricks + /editables, POST /extensions/reload ohne Neustart
      (settings.manage); Studio: Toolbars/Felder/Drop-Ziele aus der
      Registry; docs/bricks.md
- [x] ReferenceCMS-artige Platzierung im Template: DocumentView
      (internal/render) als gemeinsamer Code-Pfad für Preview und
      öffentliche Seite — .Doc.Input/.Textarea/.Wysiwyg/.Image/.Link/
      .Select mit Optionen (placeholder, class, thumbnail, store,
      defaultValue) und .Doc.Area; dict/slice-Template-Funktionen;
      Frontend rendert nicht-Gesetztes leer (einmaliges HTML, kein
      Nachladen), Editmode setzt Marker für Eingabefelder/Drop-Ziele,
      Select editierbar, Werte über .Doc.Value; Toolbar im Editor jetzt
      ein „+ Brick“-Button mit Popup-Menü der Registry; Commits
      a88ef32, dbf6891
- [x] Editmode-Feinschliff: Area-/Brick-Deko (Rahmen, Flächen,
      Bereichs-/Brick-Titel) aus dem Site-Template entfernt — Vorschau
      zeigt die echte Seite nur mit + Toolbar und Controls; Bearbeiten-
      Button weg (Inline-Widgets genügen); Select-Editables speichern
      jetzt (Marker ist das Select selbst, Listener direkt darauf,
      Änderungen laufen über patchFlatEditable in den Save-Payload),
      Demo-Template nutzt .Doc.Value für if/else-Klassen; Commits
      1ec6260, e745fe9
- [x] Objekt-Auslesen im Template (ReferenceCMS-artig): .Doc.Objects mit
      Filtern (Felder eq + __like auf JSONB, id/parent_id/path),
      order "<feld> asc|desc" und Pagination (page/per_page, Total/
      Pages im Ergebnis); .Doc.ObjectByID / .Doc.ObjectByPath für
      Einzelabruf; Store-Build der WHERE mit validierten Identifiern
      + Parametern (published-only, PerPage ≤ 100, Fehler → leere
      Liste); Klassen-Responses tragen key/group_name, Klassen-
      Auflösung per Key als Fallback; DB-Tests für Liste/Filter/
      Order/Pagination; Commit d3a6949
- [x] Multi-Site + Baum-UX: Migration 0013 (sites mit
      root_document_id, domains[], error_document_id), Kontextmenü
      „Zur Startseite umwandeln“ im Dokumenten-Baum (Modal: Site,
      Domains mehrzeilig, 404-Seite), öffentliche Host-Auflösung
      gegen die Site-Domains mit Pfaden unterhalb des Roots und
      gerenderter Fehlerseite mit 404-Status, Navigation ab der
      Startseite (Fallback: Roots); Dokumente per Drag&Drop
      verschiebbar (Subtree-Pfade in einer Tx, API
      /documents/{id}/move); Objekt-Baum: Kontextmenü „Objekt
      anlegen“ mit gruppiertem Klassen-Submenü (Gruppentitel,
      sortiert) + Name-Modal → anlegt und öffnet direkt; Asset-Drop
      bubblt nicht mehr in die Upload-Zone; Commits 4517278, e745fe9,
      1ec6260
- [x] Phase 3 (3/3): Thumbnails + Bildbearbeitung — `internal/imaging`
      (reines Go: PNG/JPEG/GIF-Decode, Crop, Fokus-Crop um
      focus_x/focus_y aus den Metadaten, CatmullRom-Scaling, Encode),
      Migration 0012 (thumbnail_configs mit Seeds thumb/teaser),
      Thumbnail-Endpoint mit Storage-Cache + Konfigurations-CRUD
      (settings.manage), Bildbearbeitung als neue Version (Original
      bleibt in Historie); Commit 03e4787. Offen: Fokus-Picker-UI im
      Asset-Tab (Metadaten), Verwaltungstab für Thumbnail-Konfigurationen
- [x] Asset-Tab-Unternavigation + Thumbnail-Verwaltung: AssetTab mit
      linker Sub-Navigation (Vorschau/Metadaten/Bild bearbeiten/
      Versionen), Fokus-Picker direkt auf dem Bild (speichert in
      Metadaten), Crop-Formular (Zielgröße/Fokus) → neue Version;
      Thumbnails-Tab im Verwaltungsbereich (inline Size/Mode/Format/
      Quality + create/delete); iframe-Editor füllt volle
      Arbeitsflächen-Höhe/-Breite; Commit 7880201
- [x] Assets in den Inhalts-Bereich integriert: Seiten/Assets/Objektbaum
      als Accordions in EINER Spalte; separates „Assets“-Header-Area
      entfernt (Header nur noch Inhalte/Verwaltung); Commit 7424928
- [x] Docker (Multi-Stage, CGO_ENABLED=0, UID 10001, HEALTHCHECK), Compose,
      Helm-Chart, CI (fmt/vet/lint/govulncheck/sqlc diff/tests mit
      Postgres-Service, Docker-Build, Helm)
- [x] Branding: Favicon-/Logo-Set unter `static/site/`, Logo in der README
- [x] Doku: `ARCHITECTURE.md` als einziges verbindliches Architektur-
      dokument (inkl. TonkaGo-Studio-Zielbild), `docs/deployment.md`
- [x] ReferenceCMS-Feature-Runden (alle live verifiziert + DB-Tests):
      Element-Extras (vererbbare Properties/Tags/Notizen), Papierkorb
      + Dependencies (Snapshot/Restore/Purge, Delete-Guard mit force),
      OpenSearch (event-getriebener Index, Reindex-Job, öffentliche
      Suche), Translations-Export/Import (CSV + XLIFF 1.2), PATCH
      /objects, Asset-Replace/Chunked-Upload/Zip-Download-Job, Roles
      + Login-Rate-Limiter, Notifications + Workflows, Redirects +
      sitemap.xml + Range-Streaming, E-Mail-Dokumente, Perspectives

## Entscheidungen (verbindlich)

| Thema | Entscheidung |
|---|---|
| Module-Pfad | `github.com/tonkago/tonkago` |
| HTTP | `go-chi/chi/v5` |
| DB-Treiber | `jackc/pgx/v5` (+pgxpool) |
| SQL | **nur sqlc** (Queries in `internal/store/queries/`, generierter Code committet, `sql_package: pgx/v5`) |
| Migrationen | `pressly/goose/v3` mit `embed`, nur vorwärts |
| TonkaGo-Studio | **React + TypeScript + Vite** SPA in `frontend/`; `bun` als Paketmanager; `zustand` für Tabs/Dirty-State; typisierter Client aus `openapi/admin-v1.yaml` (`openapi-typescript`) |
| Studio-Auslieferung | `frontend/dist/` als Ordner im Image (`TONKAGO_ADMIN_DIST_DIR`), nicht per `embed` |
| Sessions | `alexedwards/scs/v2` + pgxstore; Cookie enthält Session-ID; Idle 8h + absolut 24h |
| CSRF | eigene Implementierung, `subtle.ConstantTimeCompare` (Header `X-CSRF-Token` für die API) |
| Passwörter | Argon2id via `golang.org/x/crypto/argon2`, PHC-Format, Parameter **aus dem Hash parsen** (m=19456, t=2, p=1) |
| Templates | `html/template` + `embed.FS` für die **Site**, Override `data/templates` (Studio rendert client-seitig) |
| Config | `TONKAGO_*`-Env-Vars; `koanf`/`tonkago.toml` erst bei Bedarf |
| CLI | stdlib `flag` + Subcommand-Switch |
| Logging | `log/slog` (nur Global-Level aus `TONKAGO_LOG`) |
| Runtime-Image | debian:bookworm-slim + curl, UID/GID 10001 |
| Lizenz | MIT, bleibt Open Source |

## Als Nächstes

1. DAM-Ausbau (Verwendungsnachweis, Custom-Metadaten bei Assets,
   Bildbearbeitung-Feinschliff)
2. OpenID Connect (OIDC) + Passkeys als Login, Passwort-Login abschalten
3. TonkaGoShop (Idee, noch nicht geplant)

## Build/Test-Befehle

```bash
# Go (IMMER diese Pfade, kein gcc auf dem Host):
export PATH=/home/manuel/.local/go/bin:/home/manuel/go/bin:$PATH
cd /var/www/tonkago
gofmt -l .                 # muss leer sein
go vet ./...
./scripts/test.sh          # gofmt + vet + tests (race, wenn Compiler da)
golangci-lint run
sqlc generate              # nach Query-/Schema-Änderungen
./scripts/test-db.sh       # wie test.sh + Throwaway-Postgres für DB-Tests

# TonkaGo-Studio:
cd studio && bun install && bun run dev   # http://localhost:5173
bun run typecheck && bun run build

# Nach jeder Studio-Änderung für den lokalen Browser-Test:
# das laufende Compose-Image neu bauen/ersetzen und /healthz + /readyz prüfen.
# Dabei den vorhandenen Session-Secret des Containers beibehalten, nicht ersetzen.
CONTAINER="$(bash ./scripts/dev.sh ps -q tonkago)"
while IFS= read -r entry; do
  case "$entry" in TONKAGO_*|POSTGRES_PASSWORD=*) export "$entry";; esac
done < <(docker inspect --format '{{range .Config.Env}}{{println .}}{{end}}' "$CONTAINER")
test -n "$TONKAGO_SESSION_SECRET"
bash ./scripts/dev.sh build tonkago
bash ./scripts/dev.sh up -d --no-deps tonkago
for attempt in {1..30}; do
  if curl -fsS http://127.0.0.1:8080/readyz >/dev/null; then break; fi
  sleep 2
done
curl -fsS http://127.0.0.1:8080/healthz
curl -fsS http://127.0.0.1:8080/readyz

# E2E gegen laufenden Server (http://127.0.0.1:8099):
TONKAGO_BASE=http://127.0.0.1:8099 TONKAGO_USER=admin \
  TONKAGO_PASSWORD=... bash scripts/e2e-studio-check.sh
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
