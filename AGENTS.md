# AGENTS.md — Arbeitsstand TonkaGo

Dieses File ist die **laufende Statusdatei**. Es wird nach jeder
Arbeitseinheit aktualisiert: aktueller Stand, was erstellt wurde, was als
Nächstes kommt, welche Entscheidungen gelten.

> Verbindliche Architektur: `ARCHITECTURE.md` (bei Konflikt gilt das Dokument,
> nicht der Code). Lizenz: MIT (Open Source).
>
> **Git-Doku:** `docs/git.md` — wird bei jeder Änderung am
> Branch-/Commit-/Release-Workflow mit gepflegt (siehe Arbeitsregeln).
> **Studio-Doku:** `studio/README.md` + `studio/docs/` (Architektur,
> Styling, Konventionen) — gleiche Pflicht: nach jeder Studio-
> Arbeitseinheit aktualisieren.

## Projektstatus

- **Geplant — Objektvererbung:** Noch nicht implementiert. Die
  Versionshistorie bleibt unabhängig: Sie dient dem Wiederherstellen
  älterer Stände, Vererbung dagegen untergeordneten Objekten mit
  einzelnen eigenen Feldwerten. Öffentliche Aufrufe dürfen nur
  veröffentlichte Elternwerte übernehmen; ein Kind darf einen Wert
  ausdrücklich leer überschreiben und die Vererbung wiederherstellen.
  Zu prüfen sind insbesondere lokalisierte Felder, Pflichtfelder,
  Beziehungen und deren Löschschutz, Filter und Listen, Rechte,
  Verschieben sowie Draft/Publish/Restore. Die Klassengruppe ist
  bereits vorhanden; ein Klassenicon und weitere sinnvolle
  Grundeinstellungen nach ReferenceCMS-Vorlage sind ebenfalls gewünscht.
  Die Architektur schließt Produktvarianten bislang aus und muss vor
  deren Umsetzung entsprechend angepasst werden.

- **Newsletter-Plugin funktionsfähig (erste lokale Tests grün):** Der
  Core verdrahtet die Newsletter-Pipeline vollständig: Empfängerauswahl,
  Kampagnenservice, Warteschlange, Verwaltung und ein Worker laufen im
  `serve`-Prozess; ein neuer Dispatcher leert die Queue alle 10 Sekunden
  (Runden bis 50 Sends, das globale Throttle erzwingt den Abstand).
  `TONKAGO_NEWSLETTER_HOURLY_LIMIT` (Standard 60/h, 0 = Dispatcher aus)
  steuert die Drosselung; die vorbereitete Admin-API liefert keine
  „nicht verfügbar"-Antworten mehr. Das TonkaGoNewsletter-Bundle
  (Bundle-Commits ba0e150, f4f765b, 8fd7844) hat statt Statusseiten echte
  Iframe-Arbeitsseiten: Übersicht (Ablauf, Voraussetzungen), Empfänger
  (Klassen-/E-Mail-Feldauswahl, Vorschau mit Dubletten- und
  Ausschluss-Report, Kampagnenstart an den Vorschau-Fingerabdruck
  gebunden, bei Selektionsänderung ungültig), Kampagnen (Liste je
  E-Mail-Dokument mit Pause/Fortsetzen) und Warteschlange (Versand-
  historie, Retry nur mit bestätigtem Duplikatrisiko); die Seiten rufen
  die Core-Admin-API same-origin auf, CSRF kommt aus `/auth/me`.
  Konfliktfehler (z. B. „Audience changed") zeigen ihre Detailnachricht
  statt nur „Konflikt." (mapServiceError, Admin-Tests grün).
  `TonkaGoNewsletter/scripts/e2e-newsletter.sh` deckt gegen die lokale
  Instanz mit Mailpit den kompletten Lauf ab (synthetische `e2e-*`-Daten,
  Cleanup der eigenen Rows): Anmeldung, Klasse mit E-Mail-Feld,
  Empfängerobjekte mit bestätigten Einwilligungen, E-Mail-Dokument,
  Vorschau (2 Empfänger, 1 Dublette), veralteter Fingerabdruck → 409,
  Start → sofort Pause → Resume → Dispatcher sendet beide Mails über
  Mailpit inklusive Abmelde-Link, Endstatus „completed" mit 2× sent.
  Der Lauf ist grün; die Plugin-Seiten wurden zusätzlich im Browser
  geprüft (Preview-Tabellen, Kampagnenkarte, Warteschlangen-Historie).
  Die Instanz auf 8080 läuft mit dem neuen Skeleton-Binary
  (`bin/tonkago`-ro-Mount) und Mailpit (`docker-compose.mailpit.yml` +
  `docker-compose.local-build.yml`).

- **Brick-Editables über Editmode-Marker — fertig:** Alle Starter-Bricks
  (image, headline, richtext, link, gallery) rendern im Editmode
  `data-tonkago-editable`-Marker (`Registry.RenderEditable`, `editmode`
  im Template-Data; `asset_ids_csv` als abgeleiteter Schlüssel für die
  Galerie). Der Iframe-Editor leitet Editable-Änderungen über
  `patchEditable` in die Brick-Daten (Bild-/Link-Patch = voller Payload,
  Input/WYSIWYG/Select-Patch = Feldwert über den Editable-Namen,
  assetlist wird kommasepariert zum Array); der Link-Brick verwendet
  denselben Link-Renderer und dasselbe Bearbeitungsmodal wie normale
  Editables. Richtext-Bricks starten direkt mit dem gemeinsamen WYSIWYG-
  Editor. Bild-Editables beziehen Alt-Text und Titel aus den Asset-Metadaten;
  ein expliziter Editable-Alt-Text bleibt vorrangig. Marker außerhalb von
  Bricks bleiben Flat-Editables. Der alte Studio-Inline-Brick-Feldeditor
  (`input[data-field]`-Widgets, `dropAssetOnBrick`, Brick-Level-Asset-Drop)
  ist entfernt; Asset-Drops handhaben die Marker selbst. Stray-Dateien
  (200, build-studio.sh, test-brick.sh, commit-msg.txt) aus dem
  Core-Repo entfernt. Die laufende Instanz liefert das neue
  Skeleton-Binary über den ro-Mount `./bin/tonkago -> /app/tonkago` und
  den Studio-Build über `./studio/dist -> /app/admin-dist`
  (`docker-compose.local-build.yml`); die Bricks kommen wie bisher
  live aus dem rw-Mount. Browser-Harness für Bild-, Link- und
  Richtext-Bricks sowie die Asset-Metadatenauflösung sind ergänzt. Das
  Bildmenü bietet aktuell Bildauswahl und Entfernen; die Auswahl enthält
  Suche. Zuschneiden, Marker, Öffnen, Im Baum und Hochladen sind noch nicht
  umgesetzt. Go-Tests
  und `go vet ./...`, 77 Studio-Tests, Typecheck und Build sind grün. Der
  neue Skeleton-Core-Build und Studio-Bundle (`index-Dg7BR1uY.js`) laufen
  auf Port 8080; Container healthy, `/healthz`, `/readyz` und `/admin`
  liefern 200. Der Browser-Aufruf von Dokument 20 wurde nicht geprüft,
  da die Browser-Sitzung zur Anmeldung umgeleitet wurde.

- **Plugin-Instanz erneut wiederhergestellt:** Nach einem weiteren Start
  des Core-Binarys ohne Bundles läuft auf Port 8080 wieder ein aktuelles
  Skeleton-Projekt-Binary (`tonkago:project-restore-73ff`), mit dem
  bestehenden Studio-Dist-Mount. Health, Ready, Admin und Startseite sind
  erreichbar; die angemeldete Plugin-API und beide Studio-Module wurden
  geprüft. Der vorherige Container bleibt als Rollback erhalten. Ein
  Core-only-Rebuild kann die Plugins weiterhin erneut entfernen.

- **Plugin-Untertabs:** Shop und Newsletter verwenden für ihre Bereiche
  weiterhin dieselbe `SectionSubnav` wie Dokumente, nun mit Symbolen und
  Beschriftung nur beim aktiven Tab. Bundle-Tests und ein Wechseltest
  aller zugehörigen Iframe-Routen sind grün. Das Projekt-Image
  `tonkago:plugin-tabs-73ff` läuft auf Port 8080 mit dem bestehenden
  Studio-Build; Shop und Newsletter sowie der Tabwechsel wurden angemeldet
  im Browser geprüft. Health, Ready, Admin und Startseite liefern 200.

- **Plugin-Navigation, lokale Instanz:** Auf Port 8080 lief versehentlich
  das Core-Binary ohne Projekt-Bundles. Die Instanz verwendet wieder ein
  aus dem Skeleton gebautes Projekt-Binary mit Shop, Newsletter und Demo
  (`tonkago:project-plugins-73ff`); der bestehende Studio-Dist-Mount bleibt.
  `BundleNavigationItem.Sidebar` wird nun bis zur Plugin-API durchgereicht,
  damit Bundle-Einträge und deren Iframe-Fallback in der Symbolleiste
  erscheinen. Projekt-Build, gezielte Tests, `go vet` und `golangci-lint`
  sind grün; Health, Ready, Admin und Startseite liefern 200. Die Anzeige
  nach Anmeldung wurde noch nicht im Browser geprüft. Ein regulärer
  Core-Build via `scripts/dev.sh` baut weiterhin kein Projekt-Binary und
  kann die Bundles erneut entfernen.

- **Wiederherstellung abgeschlossen:** Bei der Icon-Umstellung wurden
  zwischenzeitlich Arbeitsverzeichnis-Änderungen zurückgesetzt und die
  nicht versionierten Verzeichnisse `internal/admin/data` und
  `static/admin` gelöscht. Verifiziert: Die substantive Core-Arbeit
  (Bundle-Navigation/Sidebar in `app.go`, `bundle.go`, `bundle_test.go`,
  `docs/bundles.md`, `internal/admin/router.go`) ist committet (9fc2812)
  und im Arbeitsverzeichnis; der Studio-Stand ist committet (e5d8b33).
  Endgültig verloren sind nur die beiden unversionierten Verzeichnisse
  (Inhalte unbekannt, nicht in Git). Der alternlose Commit 7eeada2
  (verworfene Bundle-Import-Entfernung) ist durch die committete
  Docker-Kontext-Lösung obsolet. Der ältere Stash wurde nicht angefasst.
  Link-Editables laden die Icon-Schrift nun über die von Vite aufgelöste
  URL und übernehmen die Textfarbe der Vorschau. Studio-Build und Icon-Test
  sind grün; Schriftladung, Ligaturen und Link-Dialog wurden im Browser
  geprüft. Der Studio-Build ist in der laufenden Instanz ausgerollt.

- **Studio-Bedienicons:** Zeichen und Emojis der Bedienelemente in
  Dokumentvorschau, Bäumen, Tabellen und Verwaltung auf die lokal
  gebündelte Icon-Schrift umgestellt. Textwerte und Projektinhalte bleiben
  unverändert. Die Iframe-Schrift wird über die gebündelte URL geladen.
  Studio-Build, Tests (57 pass), Schrift-Ligaturen, Bildmenü und
  Baumwechsel wurden geprüft; der aktualisierte Studio-Build läuft in der
  lokalen Instanz. Im Studio-Repo committet: Plugin-Rail/native Module
  (04556bb) und Icon-Umstellung (e5d8b33).

- **Bild-Editables/Area-Bricks vereinheitlicht (Arbeitsstand):** Image-
  Editable und Bild-Brick behalten im Editmode dasselbe servergerenderte
  Bild-Markup wie auf der Seite; die separate Einstellungsbox und
  bildspezifische Link-/Titel-Eingaben entfallen. Asset-Metadaten liefern
  Alt-Text und Titel; ein nichtleerer Editable-Alt-Text überschreibt den
  Asset-Alt-Text. Beschriftungen bleiben Bildinhalt. Gezielte Tests und
  kompletter Studio-Typecheck/Build (temporäres Ziel) sowie Go-Tests und
  `go vet` sind erfolgreich. Das Skeleton-Projekt-Binary wurde gegen den
  lokalen Core-Checkout und die registrierten Bundles gebaut; Core-Binary
  und Studio-Bundle laufen auf Port 8080 über
  `docker-compose.local-build.yml`. Health, Ready und `/admin` liefern 200;
  Datenbank und Mailpit wurden nicht verändert. Eine visuelle Prüfung nach
  Anmeldung steht aus (Browser-Session zeigte die Login-Seite).

- **Studio-SDK:** Native Plugin-Module können mit `sdk.SectionSubnav` und
  `sdk.useState` eigene Untertabs in der gemeinsamen Studio-Optik aufbauen.
  Iframe-Plugins behalten ihre eigene Oberfläche; bestehende Plugin-Menüs
  werden nicht automatisch umgebaut. SDK-Tests, Typecheck und Build sowie
  Klick- und Tastaturwechsel im isolierten Browser wurden geprüft; die
  laufende Instanz liefert den neuen Studio-Build aus.
  Shop und Newsletter definieren je einen nativen Arbeitsbereich mit
  Studio-Untertabs und behalten ihre bisherigen Iframe-Seiten. Ein
  `replacesPlugin`-Menüeintrag ersetzt die alte Plugin-Navigation nur,
  wenn das native Modul erfolgreich registriert wurde. Plugins mit
  `sidebar`-Einträgen und native Module erscheinen zusätzlich als
  Buttons in der linken Icon-Leiste (PluginRail) und öffnen dort direkt
  ihren Arbeitsbereich.

- **In Arbeit — Systemeinstellungen nach ReferenceCMS-Vorlage:** Die
  Systemeinstellungen sind als einheitlicher Tab mit aufklappbaren
  Abschnitten umgesetzt (Lokalisierung, Debug, Website, Dokumente,
  Navigation). Migration 0042 ergänzt die Sprachspalten
  `fallbacks` (geordnete Kette, statt der einzelnen `fallback`-Spalte)
  und `is_mandatory` sowie `sites.redirect_unknown_domains`.
  Fallback-Ketten dienen nur der Anzeige (lokalisierte Objektfelder via
  `ObjectEntry.Localized`, Übersetzungstexte via neuem `\.T` am
  Dokument-View; Texte werden pro Request-Kette vorgeladen); Selbst-
  bezüge, fremde Codes und Zyklen lehnt der Sprachservice ab.
  Pflichtsprachen verlangen lokalisierte Pflichtfelder beim Speichern,
  Wiederherstellen und Veröffentlichen in jeder Pflichtsprache
  (Fehler mit Feld und Sprache; die Prüfung läuft über
  `prepareCommand`, ohne Pflichtsprachen bleibt das Verhalten
  unverändert). Debug: Schalter `translations.debug` markiert
  Site-Übersetzungen mit `[schlüssel]`; die Debug-Mail-Umleitung
  (`mail.debug_to`, mehrere Adressen) gilt für alle Versandwege
  inkl. BCC und Newsletter, eine gesetzte ENV `TONKAGO_MAIL_DEBUG_TO`
  hat stets Vorrang, die wirksame Quelle zeigt das UI (Newsletter-
  Double-Opt-in-Ablehnung bei Umleitung auf fremde Adressen bleibt).
  Website: die Standard-Site ist in den Einstellungen bearbeitbar
  (Hauptdomain, Fehlerseite, neuer optionaler Schalter „Unbekannte
  Domains umleiten" — nur GET/HEAD, 302 zur Hauptdomain, POST bleibt
  404, Standard aus, keine Schleifen, Site-APIfeld
  `redirect_unknown_domains`). Dokumente: Aufbewahrung (Steps/Tage je
  Elementart) im Studio bearbeitbar, explizite
  `TONKAGO_VERSIONS_*`-ENVs haben Vorrang; der automatische
  Bereinigungsjob (Stunde-Takt, PostgreSQL-Advisory-Lock, Standard
  aktiviert mit Studio-Schalter) läuft im ersten Durchlauf nur als
  Report und löscht danach; bestehende Schutzregeln bleiben. Settings
  erweitern den Katalog (checkbox/number mit Min/Max, mail_list mit
  Mailbox-Validierung; `tree.page_size` 10–100 als Grundlage für die
  Pagination des parallelen Branches). Tests: Go-Suite mit DB grün
  (Fallback-Regeln, Pflichtprüfung, Mail-Präzedenz, Redirect-Fälle,
  Retention), E2E-Skript um Settings-Checks erweitert (18 Checks
  grün), Studio 51 Tests + Build grün. Offen: die Pagination selbst
  (paralleler Branch) liest `tree.page_size`; Studio-i18n bleibt
  außen vor.

- **In Arbeit — Erweiterbarkeit (Branches `feature/extensibility`):**
  Lifecycle-Hooks, Bundle-SDK und Deskriptoren sind umgesetzt und im
  Skeleton per Demo-Bundle end-to-end nachgewiesen
  (`skeleton/scripts/ext-demo-e2e.sh`, grün): Admin-Bereich mit
  Nav-Gruppe und Rechten, eigener Objekt-Feldtyp
  (`demo_color`, Deskriptor über `/fieldtypes` mit
  `label/group/editor_kind`), Custom-Editable
  (`.Doc.Custom "typ" "name"`, Ordner via
  `scripts/ext-demo-setup.sh`), Brick mit eigenem CSS
  (Manifest `css`/`scripts`, Auslieferung `GET /brick-assets/<key>/<file>`
  mit Whitelist, Sammlung `.Doc.BrickCSS`/`.Doc.BrickScripts`
  bereits im View-Konstruktor wegen Theme-Head-Order),
  BeforePublish-Veto (`HookVetoError` → 409 mit Hook-Nachricht),
  Worker und öffentliche Route. Weitere Bausteine: `internal/hooks`
  (Before synchron mit Abbruch in Registrierungsreihenfolge, After
  best-effort; Wiederherstellen zählt als save, Papierkorb-Restore als
  create, Systemaktionen UserID 0), öffentliches Paket `bundle`
  (Host: rechte-gescopede Objekt-Verwaltung, `Can`, Klassen, Mails —
  kein *AppState; `Access.UserID == 0` = Systemaktion), optionale
  Bundle-Interfaces (HookProvider, FieldTypeProvider,
  WorkerProvider, PublicRouteProvider, MigrationProvider, HostAware),
  `tonkago.RegisterFieldType` öffentlich, Plugin-Routen-Prechecks
  (Session, CSRF ab POST, Manifest-Permissions), Rechteprüfung
  dokumentiert in `docs/bundles.md`. ARCHITECTURE.md hat einen
  verbindlichen Abschnitt §Erweiterbarkeit (Erweiterungspunkte-Matrix,
  Deskriptoren statt 4 Registrierungsschichten, D4 nativer
  Studio-Module bewusst zurückgestellt); Doc-Drift behoben
  (studio/, embed-Claims, doppelte Roadmap, Newsletter-Prosa →
  AGENTS.md). Gefixt unterwegs: Plugin-Routen und der
  `/plugins`-Endpunkt lasen die User-ID als String statt int64 und
  hielten gültige Sessions für leer (Plugin-Bereich war faktisch
  unbetretbar); Klassen-Keys werden lowercased (Adapter-Test nutzt
  `demoitem`). Die Studio-UI-Grundlage (Feature-Ordner, Workspace-
  Tabs, Plugin-Iframe-Layout, Dialog-Fokus) aus dem separaten
  Worktree `feature/studio-ui-foundation` ist in den
  Studio-Branch gemerged (d1d9bda; 41 Tests + Build grün),
  der Core-Gitlink aktualisiert; Ausrollen des Studio-Builds in der
  Dev-Instanz über den neuen ro-Mount
  `docker-compose.studio-dist.yml` (`/admin` liefert den neuen
  Bundle-Hash; healthz/admin/Startseite 200). Offen: Studio-seitige
  generische Widgets nach `editor_kind`, iframe-Bridge (D3), native
  Studio-Module (D4, zurückgestellt); Merge in `main` nach Prüfung.
  Achtung: Das Skeleton-Demo läuft nur mit dem Core-Stand des
  Branches (Bundle-SDK); das alte Projekt-Image (Checkpoint) hat den
  Stand noch nicht.
  Weiterer Stand: Studio-seitige generische Widgets nach
  `editor_kind` sind umgesetzt (ObjectTab löst den Widget-Typ über den
  Deskriptor auf, Special-Widgets für E-Mail/Anrede/Multiselect
  bleiben; unbekannte Typen fallen auf Text zurück) und der
  Iframe-Editor liest `data-tonkago-editor-kind` aus dem
  Editmode-Marker (Renderer setzt das Attribut aus dem
  Editable-Manifest `editor_kind`). Die iframe-Bridge (D3) läuft:
  `pluginBridge.ts` + `PluginBridgeHost` in der Studio-Shell,
  same-origin postMessage mit Umschlag
  (`tonkago-bridge`), Aktionen ping/session (ohne CSRF-Token)/toast/
  refresh/open/selector; Toast-Stack und Selector-Mount im Layout,
  Tests (5) und Build grün, Protokoll in `docs/bundles.md`
  dokumentiert. Das Projekt-Image wurde erneuert
  (`tonkago:test` auf Basis des vorherigen Images neu gebaut, vorheriger
  Stand als `tonkago:pre-extensibility-checkpoint` gesichert): Die
  Dev-Instanz läuft nun mit dem Core-Stand des Branches
  (healthz/admin/Startseite 200, Plugin-Guard aktiv, neues
  Studio-Bundle `index-x8_aV2G7.js` live); das Skeleton-Demo läuft
  damit auch in der echten Instanz. D4 (native Studio-Module) bleibt
  zurückgestellt. Die Änderungen sind in `main` (Core/Studio) und
  `master` (Skeleton) gemerged.
  D4 ist inzwischen umgesetzt: `BundleManifest.StudioModule` zeigt auf
  ein vom Bundle bedientes ES-Modul (z. B.
  `/admin/plugins/<key>/studio-module.js`), das die Studio-Shell nach
  `/plugins` dynamisch importiert und `init(sdk)` ausführt
  (`sdk/studioSdk.ts`, `sdk/sdkStore.ts`, Loader in der Layout-Shell;
  kaputte Module werden mit Warnung übersprungen). Registries:
  eigene Workspace-Tabs (`registerTab`, URL `/admin/module/<kind>`,
  `ModuleTab`-Renderer), Nav-Einträge im Erweiterungsmenü,
  Kontextmenü-Einträge in den drei Bäumen und native Feld-Widgets, die
  die generischen `editor_kind`-Widgets im ObjectTab schlagen. Das SDK
  bindet die Host-React-Instanz (`sdk.h`/`render`) — Bundles bündeln
  kein zweites React; Toasts laufen über einen gemeinsamen Store mit der
  iframe-Bridge. Studio-Tests (50, inkl. SDK-Registries, Loader und
  Tab-Roundtrip) und Build grün; Protokoll in `docs/bundles.md`
  dokumentiert; das Skeleton-Demo liefert ein Beispielmodul (E2E prüft
  Manifest-Pointer und Modul-Auslieferung).
- **Thumbnail-Pipeline:** Die vorhandenen Modi `focus`, `fit`
  und `stretch` werden nun unterschiedlich verarbeitet; der Thumbnail-Cache
  berücksichtigt Konfiguration und Asset-Metadaten. Das Aktualisieren
  bestehender Konfigurationen verlangt keinen nicht übergebenen Namen mehr.
  Fehlende Fokuskoordinaten verwenden die Bildmitte, explizite Nullwerte
  bleiben gültig.
  Eine geordnete Transformationskette mit zehn Schritten wird gespeichert
  und im Studio bearbeitet. GIF-, TIFF- und AVIF-Ausgabe sowie die
  Originalformat-Auswahl sind ergänzt; GIF-Animation ist konfigurierbar.
  Responsive Media-Query-Varianten werden in `<picture>` ausgegeben und
  pro Variante gecacht. Transformationsketten können je Variante
  abweichen; Qualität, Format, Pixeldichte und erweiterte Bildoptionen
  sowie Gruppe und Beschreibung liegen in den allgemeinen Einstellungen.
  Bestehende Größen-/Moduseinstellungen werden beim Laden im Editor für die
  Bearbeitung in Transformationen überführt; variantenbezogene Overrides
  globaler Optionen entfallen dabei im Editor. Erst Speichern schreibt die
  Umstellung, die Größe oder Ausschnitt verändern kann. Es gibt keine
  zusätzlichen Umstellungsdialoge oder Datenbankmigration. Neue
  Konfigurationen behalten ohne Transformationen bei 1× die Originalgröße.
  Die eigene Verarbeitung pro Variante ist direkt auswählbar und die
  Checkbox im Studio-Layout korrigiert. Tests und synthetische
  Browserprüfungen liefen erfolgreich; der Studio-Build ist lokal ausgerollt.
  Breakpoints sind im Studio als Media-Query-Tabs mit Presets bearbeitbar
  und sortierbar; doppelte Media Queries werden abgewiesen. Dafür wird die
  gemeinsame `SectionSubnav`-Komponente verwendet, die auch Dokumente,
  Assets und Objekte für ihre Abschnitts-Tabs nutzen.
  Farbprofil-Erhalt, ICC-Umwandlung, Metadaten, Cropbox, SVG-Rasterung und
  Download-Verhalten sind global konfigurierbar.
  SVG-Uploads werden vor Speicherung sanitisiert; Rasterung läuft begrenzt
  über librsvg. AVIF benötigt `avifenc`, ICC-Umwandlung ImageMagick und
  Metadaten-Erhalt `exiftool`; AVIF-Eingabe wird noch nicht unterstützt.
  Bildgrößen und GIF-Frames sind begrenzt. Go-Tests, `go vet`, gezieltes
  `golangci-lint`, Studio-Typecheck/Build und isolierte PostgreSQL-Tests
  liefen erfolgreich. Template-Helper und Bild-/Galerie-Bricks unterstützen
  Presets und responsive HTML mit 1x-/2x-Ausgabe; die bisherige URL behält
  ihre konfigurierte Pixeldichte. Bei Transformationsketten wird die
  Pixeldichte nachträglich skaliert; 2x gewinnt nach einer Verkleinerung
  keine zusätzlichen Bilddetails. Die Änderungen sind im lokalen
  Skeleton-Projekt-Image `tonkago:thumbnail-editor-project-checkpoint`
  ausgerollt; Migration 0041 ist angewendet. `tonkago:test` zeigt ebenfalls
  auf dieses Image; das vorherige Projekt-Image bleibt als
  `tonkago:pipeline-project-checkpoint` verfügbar.
  Vorher wurde ein lokales Datenbank-Backup erstellt. `/healthz`, `/admin`
  und die Startseite liefern HTTP 200; das ausgelieferte Studio-Bundle
  entspricht dem Build.   AVIF-Eingabe wird weiterhin nicht unterstützt.
  Die Auswahl der Übersetzungsbereiche
  bleibt offen; vorhandene Übersetzungen sollen Studio zugeordnet werden.
- **Stand:** 2026-12-10, 08:05 UTC (Area-Brick-Editables aktualisiert und auf Port 8080 ausgerollt)
- **In Arbeit — ReferenceCMS-artiges Form-SDK (getestet, im
  Core/Skeleton committet):** Das `site`-Contract gibt geschützten
  Formularen die volle Objektverwaltung mit Systemidentität:
  `EnsureFolder` (Ordnerpfad inkl. Anlage, ReferenceCMS-
  createFolderByPath), `UniqueKey` (Bereinigung + -2/-3-Suffixe gegen
  alle Geschwister-Keys), `Publish`/`Unpublish`, `Update`
  (validierte neue Version; veröffentliche Objekte bleiben live
  unverändert bis zum nächsten Publish) und `Delete` (nur Papierkorb,
  nie Hard-Delete). `NewObject.Published` legt Objekte direkt
  veröffentlicht an. E-Mail-Contract um BCC erweitert (nur Envelope,
  kein Bcc-Header; Debug-Umleitung gilt auch für BCC). Flash-Meldungen
  als signiertes, einmal lesbares Cookie (`FormResult.Flash` →
  `{{ .Form.Flash }}`, TTL 30 min). Template-Funcs (`dict`, `slice`,
  `contains`) sind über `tonkago.TemplateFuncs()` exportiert. Tests
  mit isoliertem PostgreSQL und ohne DB sind grün. Das Skeleton hat
  die Formular-Bibliothek `forms/` (Feldtypen in Go, Parse/Bind,
  ReferenceCMS-artiges Save, Aktions-Dispatcher für Buttons), das
  Umfrage-Demo (Anlegen/Bearbeiten/Löschen/Publish + Bestätigungsmail
  mit BCC) und das Kontakt-Demo auf die Bibliothek umgestellt; die
  Demo-Klassen kommen aus `scripts/demo-setup.sh`.
- **Entscheidung Skeleton-Rolle:** Das Skeleton ist eine einmalige
  Installations-/Strukturvorlage für das Startprojekt: Templates,
  Controller und `demo-setup.sh` (Demo-/Formularseiten, Shop-Produkte,
  Bestätigungsdokumente in einer laufenden Instanz) gehören zur
  einmaligen Anfangsaufsetzung. Laufende Projekte entwickeln sich danach
  eigenständig; wiederverwendbare Funktionalität gehört in Bundles
  (TonkaGoShop, TonkaGoNewsletter), nicht ins Skeleton. Core und Studio
  liefern keine Projekt-Demos.
- **Bundles:** TonkaGoShop (`/var/www/TonkaGoShop`) und das neue
  TonkaGoNewsletter (`/var/www/TonkaGoNewsletter`) sind separate
  Git-Repos als kompilierte Bundles (Shop-Muster: Manifest +
  `/admin/plugins/{key}`-Handler) und im Skeleton via
  `WithBundle` registriert. Der Shop-Bundle baut den kleinen öffentlichen
  Shop (Katalog, Produktdetail, Direkt-Bestellung über die
  Formular-Pipeline, Bestellungen als `shop_order`-Objekte,
  Bestätigungsmail mit BCC); `demo-setup.sh` legt Shop-Klassen,
  Beispielp produkte, Seiten und Bestätigungsdokument an. Newsletter
  behält die Mechanik vorerst im Core (Consent, Empfänger, Queue);
  die Übersiedlung in das Bundle folgt mit dem Bundle-SDK
  (Host-Injection, Worker-Lebenszyklus, eigene Migrationen,
  öffentliche Routen). Achtung: Ein Hintergrund-Agent (Copilot)
  committet regelmäßig Snapshots und hat zwischenzeitlich
  Arbeitsdateien geleert/verworfen; der Zustand vor dem Reapply liegt
  im Stash `agent-state-backup-before-forms-reapply`.
- **Studio-Zwischenstand:** Die rechte Dokument-Sidebar hat eine links
  angeordnete Symbolleiste und eine Block-Palette mit Klick und Drag-and-drop.
  Build, Tests und isolierte Vorschau sind geprüft; die laufende Instanz
  verwendet den neuen Studio-Build. Controller-Schnittstelle und
  Newsletter-Massenversand stehen weiterhin aus.
  Die Vereinheitlichung von Formularen, Tabellen und globalen Styles ist
  umgesetzt: kein rohes `fetch` mehr außerhalb von `api/client.ts`
  (Bäume, Übersetzungen, Modals und Upload laufen über den Client; der
  Client setzt bei `FormData` keinen JSON-Content-Type), Bestätigungen
  laufen über `uiConfirm` statt `window.confirm`, hartcodierte Farben in
  den Komponenten-Styles sind durch `--tonkago-*`-Tokens ersetzt (neue
  Tokens: surface-inverse, text-inverse, warning-surface/-border).
  Tabellen nutzen die gemeinsamen Grid-Klassen, Aktionsleisten
  `ActionFooter`. Tests (46) und Build sind grün; der neue
  Studio-Bundle-Hash ist in der Dev-Instanz live.
- **Architektur:** Go-Core (`internal/`) + React-Studio (`studio/`) +
  Kundenprojekte als Skeleton (`/var/www/skeleton`). Datenhaltung
  PostgreSQL mit JSONB-Datenmodell (`objects.data`, GIN-Index,
  Relations-Mirror) — kein dynamisches DDL-Tabellenmodell.
- **Feature-Stand (alles live verifiziert + Tests):**
  - Studio: Dokument-/Asset-/Objekt-Bäume mit Drag&Drop und
    Kontextmenüs, Dokument-Editor mit Iframe-Vorschau und
    Geräte-Simulation, Asset-Tab mit Bildbearbeitung und Thumbnails
    (webp/auto + high_resolution), Objekt-Editor mit
    Sprachumschalter, Grid-Übersichten mit Zeilauswahl,
    Batch-Löschen, CSV-Export und Spaltenwahl
  - Verwaltung: Rollen mit Workspace-Grants und Klassen-Whitelist
    (`allowed_classes`), Benutzer, Sprachen, Übersetzungen,
    Thumbnails, Feldsammlungen, Tags, Vordefinierte Properties,
    E-Mail-Log, Papierkorb, Cache-Aktion
  - Element-Funktionen: Extras (Properties/Tags/Notizen),
    Abhängigkeiten (inkl. Editables→Assets), Zeitpläne (Dispatcher),
    Edit-Lock, Workflow-Status, Notifications, Quick-Search (Ctrl+K),
    Element-Selector-Modal
  - Dokumente: Draft/AutoSave, Publish/Unpublish, Versionen mit
    Restore, Convert-API (Control aus der Seiten-UI entfernt),
    Übersetzungs-
    Verlinkung, Sites (Domains, Redirect-to-Main, Sprach-ErrorDocs),
    E-Mail-Dokumente mit SMTP-Versand + Log
  - Klassen: Formular-Editor + Layout-Designer, Import/Export (JSON),
    Feldsammlungen, Style-Elemente (Label/Hinweis/Breite), erste
    zusätzliche CRM-/Datum-/E-Mail-Feldtypen; Grundeinstellungen über
    den Wurzelknoten, Feldtyp-Umwandlung über das Feld-Kontextmenü
  - Studio-Navigation: Dokumente, Assets und Objekte nutzen die
    gemeinsame Abschnittsnavigation für ihre Bereiche; Objekt-Klassentabs
    liegen im Bearbeitungsbereich und spiegeln die Klassenvorgaben.
    Bestehende Objekte werden über den Baum umbenannt; ihr Schlüssel
    erscheint nicht im Bearbeitungsformular; die Klassenauswahl im
    Anlege-Kontextmenü wird an den Dialog übernommen
  - Sicherheit: Argon2id, CSRF, Login-Rate-Limiter, WYSIWYG-
    Allowlist-Sanitizer (`internal/core/htmlsan`), Session-Rotation
- **Dev-Runtime:** Docker-Compose (Postgres, Redis, OpenSearch),
  Theme-/Bricks-Mounts env-basiert (`TONKAGO_THEMES_HOST_DIR`/
  `TONKAGO_BRICKS_HOST_DIR` — aktuell auf das Skeleton-Theme
  „Tonka-Rösterei" umgestellt), Demo-Seite via
  `skeleton/scripts/demo-setup.sh` reproduzierbar anlegbar.
  In der aktuellen Dev-Instanz liegt die Testklasse
  `testklasse_alle_feldtypen` mit der Feldsammlung `test_merkmale`.
  Die laufende Instanz verwendet `tonkago:project-checkpoint` mit dem
  Skeleton-Projekt-Binary und dem aktuellen Studio-Build. Migrationen bis
  0036 sind angewendet; vor dem Rollout wurde ein lokales Datenbank-Backup
  erstellt. Mailpit ist aktiv und fängt den SMTP-Verkehr lokal ab. Das Image
  wurde aus dem vorhandenen Runtime-Image sowie lokal gebauten Projekt- und
  Studio-Artefakten erstellt, nicht über das Core-Dockerfile. Ein normaler
  Aufruf von `scripts/dev.sh` baut weiterhin das Core-Binary und stellt das
  Projekt-Image nicht automatisch wieder her.

- **In Arbeit — Profil und Studio-Layout:** Profilmenü mit Abmelden und
  Self-Service für Name, E-Mail, Sprache und Passwort, kompaktere Tabs und
  Blockleiste sind im Arbeitsverzeichnis umgesetzt. Passwortwechsel prüft
  das bisherige Passwort und erneuert die aktuelle Session und deren
  CSRF-Token; andere bereits bestehende Sessions bleiben gültig. Profil-API
  und isolierte Browserprüfungen sind getestet; der Zwischenstand ist im
  lokalen Projekt-Image ausgerollt.
- **In Arbeit — einheitliche Referenzauswahl:** Die Objekt-Relationsprüfung
  lehnt beim Anlegen, Speichern und Wiederherstellen fehlende Ziele,
  Ordner und nicht erlaubte Klassen ab; lokalisierte Felder und
  Feldsammlungen werden berücksichtigt. Die globale Auswahl inklusive
  gemischter Referenzen, Migration, Berechtigungsprüfung, konfigurierbarer
  Filter und Editables ist noch offen. Der aktuelle Zwischenstand ist auf
  ausdrücklichen Wunsch lokal im Projekt-Image
  ausgerollt. Der Klassen- und Feldsammlungseditor bietet Auswahl für
  Elementarten, Objektklassen und Asset-/Dokumenttypen; typisierte
  Relationen und Asset-Felder nutzen eine erste Auswahl im Objekteditor.
  Die Prüfung bestehender Werte bei
  Änderungen der Definition, vollständige Migration und die systemweite
  Integration fehlen noch; dieser Stand ist nicht produktionsreif.
  Asset-/Relations-Konvertierungen warnen nun vor Datenverlust, statt
  vorhandene IDs als Ziele einer anderen Elementart fehlzuinterpretieren.
  Die Anzeige der Elementarten und Untertypen für `relation` und `relations`
  ist durch Studio-Tests und im lokalen Browser geprüft.
  Der Feldinspektor gruppiert die Untertypfilter nun aufklappbar nach
  Elementart; ohne Elementart-Einschränkung sind alle Arten angehakt.
  Ungültige Feldsammlungsdaten werden im Objekteditor nicht mehr still
  durch eine leere Sammlung ersetzt; der Fehler blockiert das Speichern.
- Die Seiten-, Asset- und Objektbäume zeigen Verbindungslinien mittig
  unter den Ausklapppfeilen; die erste Eintragsebene hat keine Linie
  und keinen zusätzlichen Einzug. Blätter und Ordner sind unabhängig
  von der Ausklappbarkeit ausgerichtet. E-Mail-Dokumente tragen ein
  Briefumschlag-Symbol. Die Baumabschnitte bleiben geöffnet; die
  Wurzelknoten sind ohne Ausklapppfeil und Einzug dargestellt.
- **Geplant — Newsletter:** E-Mail-Templates als Skeleton-Dateien mit
  Editables; personalisierte Empfänger aus einer gefilterten Objektklasse,
  nur mit aktiver und bestätigter Einwilligung und Abmeldemöglichkeit.
  Dauerhafte Warteschlange mit globaler ENV-konfigurierbarer Drosselung
  (Standard 60 E-Mails/Stunde) und Pause bei SMTP-Fehlern. Fortsetzen
  überspringt bestätigte und unklare Sendungen; unklare bzw. fehlgeschlagene
  Empfänger werden anschließend mit optionalem erneutem Versuch angezeigt.
  Bei unklarer SMTP-Übergabe kann ein erneuter Versuch ein Duplikat erzeugen.
  Als vorbereitender Baustein unterscheidet der SMTP-Sender im
  Arbeitsverzeichnis eine fehlende DATA-Bestätigung von einer expliziten
  Ablehnung; ein fehlgeschlagenes QUIT nach bestätigter Annahme gilt nicht
  als fehlgeschlagener Versand. Das E-Mail-Log unterscheidet unklare
  Zustellungen und das Studio warnt beim manuellen Versand vor möglichen
  Duplikaten; dieser Zwischenstand ist lokal ausgerollt.
  Getrennte E-Mail-Templates mit Editables,
  Draft und Vorschau sowie ein Skeleton-Beispiel sind im Arbeitsverzeichnis
  ergänzt. Beim Versand dieser Templates müssen Links und Bildquellen
  derzeit absolut sein; relative Ziele werden mit Fehler abgewiesen.
  Mit lokalem Fake-SMTP getestet und im lokalen Projekt-Image ausgerollt.
  Der personalisierte Massenversand ist noch nicht implementiert.
  Kontaktformular- und Newsletter-Versand sollen denselben E-Mail-Dokumenttyp
  und dieselben Templates verwenden, ohne Unterteilung nach Verwendungszweck.
  „Newsletter“ ist lediglich der Name eines Beispiel-Templates; die
  Kontaktformulare werden im Skeleton-Template erstellt. Projektseitige
  MVC-Controller sollen die Verarbeitung, Objektfeldwerte und E-Mail-
  Empfänger selbst definieren und dabei Core-Hilfsfunktionen verwenden.
  Einwilligungen verwaltet TonkaGo nun im Arbeitsverzeichnis pro Site und
  Adresse mit 48 Stunden gültigem Double-Opt-in, Zustimmungstext und
  Historie. Formular-Controller können Bestätigungsmails mit demselben
  E-Mail-Dokumenttyp versenden. Bestätigung und Abmeldung erfordern nach
  GET jeweils einen POST; Tokens werden nur als Hash gespeichert. Eine
  Debug-Umleitung auf andere Empfänger wird für Anmeldungen abgewiesen.
  Der Ablauf ist mit isoliertem PostgreSQL und Mailpit getestet und lokal
  ausgerollt. Das Newsletter-Beispiel benötigt weiterhin ein separat
  konfiguriertes Bestätigungsdokument. Eine persistente Queue-Grundlage mit eingefrorenen
  Nachrichten, globaler Drosselung, Zustellhistorie und explizitem Retry
  für fehlgeschlagene oder unklare Versuche ist im Arbeitsverzeichnis
  ergänzt und mit isoliertem PostgreSQL getestet. Wiederaufnahmen überspringen
  diese Versuche; abgelaufene Claims werden als unklar markiert. Frische
  Abmeldetokens werden erst beim Versand erzeugt, die Queue speichert nur
  einen Platzhalter. Die Queue prüft einen tatsächlichen absoluten
  Abmeldelink und gleicht die eingefrorene Empfängeradresse mit der
  bestätigten Einwilligung ab; die Snapshot-Erstellung prüft die Zuordnung
  des Links zur richtigen Site. Der Worker-Versand
  und der erzeugte Abmeldelink sind zusätzlich mit isoliertem PostgreSQL
  und Mailpit getestet.
  Für die spätere Empfängerauswahl soll der Veröffentlichungsstatus pro
  Kampagne wählbar sein. Mehrfach vorkommende E-Mail-Adressen sollen vor
  dem Versand geprüft bzw. übersprungen und zur anschließenden Bereinigung
  sichtbar gemacht werden; Versandversuche werden je Empfänger protokolliert.
  Eine noch nicht angeschlossene Auswahlgrundlage liest Objekte und
  bestätigte Site-Einwilligungen konsistent, berücksichtigt Klassen- und
  Pfadrechte, Veröffentlichungsstatus und JSON-Filter und meldet Dubletten
  sowie ausgeschlossene Objekte. Vorerst werden nicht lokalisierte
  E-Mail-Felder unterstützt. Ein ebenfalls noch nicht angeschlossener
  Kampagnenservice rendert personalisierte Snapshots mit einem
  Site-Abmeldelink und verlangt den Fingerabdruck der bestätigten Vorschau;
  bei Änderungen der Auswahl muss sie erneut geprüft werden. Der Ablauf
  bis zur Queue und zum Versand eines eingefrorenen Snapshots ist mit
  isoliertem PostgreSQL getestet. Die vorbereitete Admin-API und Kampagnen-
  verwaltung prüfen das Rollenrecht `newsletters.manage` sowie Dokument-,
  Klassen- und Objektzugriff. Protokolle enthalten Versandversuche; bei
  gelöschten Dokumenten oder Empfängern ist nur Administratorzugriff erlaubt.
  Pause, Fortsetzen und Retry sind abgesichert, Retry verlangt eine
  Bestätigung des Duplikatrisikos. Die API ist noch nicht mit der Anwendung
  verdrahtet; Dispatcher, Studio-Bedienung und vollständiger Massenversand
  fehlen weiterhin. Dieser Zwischenstand ist nicht ausgerollt.
  Das Skeleton enthält ein Formular- und Bestätigungstemplate als Beispiel;
  die ID des veröffentlichten Bestätigungsdokuments wird projektseitig
  konfiguriert. Das Core-Dockerfile kopiert für den Build nun auch das
  Controller-Paket `site`.
  Formularaktionen werden einer Systemidentität zugeordnet, keinem
  technischen Benutzerkonto. GET-Controller und geschützte Formular-POSTs
  mit CSRF, datenbankgestützter Rate-Begrenzung und optional vertrauenswürdigen
  Proxys sind im Arbeitsverzeichnis implementiert. Formular-Controller können
  veröffentlichte Objekte lesen, validierte unveröffentlichte Objekte anlegen
  und veröffentlichte E-Mail-Dokumente mit `.Data` und expliziten Empfängern
  als System versenden. Debug-Umleitung, System-Log und HTML-Escaping wurden
  mit isoliertem PostgreSQL und Mailpit getestet. Bei unklarer Zustellung oder
  Logfehler nach SMTP-Annahme kann ein erneuter Versuch Duplikate erzeugen;
  Objekt- und Mailaktionen sind nicht transaktional. SMTP-Verbindungen sind
  zeitlich begrenzt und reagieren auf Kontextabbruch; beim erneuten Laden
  eines Formulars wird die Laufzeit des CSRF-Cookies aufgefrischt.
  Weitere Objektänderungen
  und Newsletter-Versand stehen noch aus. Der Zwischenstand ist nicht ausgerollt.
  Das Skeleton enthält eine lesende Objektliste und ein Kontaktformular-
  Beispiel, das die Klasse `demo_contact` voraussetzt und keine E-Mail sendet.
- **Lokaler E-Mail-Test:** Das optionale Compose-Override
  `docker-compose.mailpit.yml` konfiguriert Mailpit statt eines externen
  SMTP-Servers. Die Oberfläche bindet nur an Loopback, die Inbox ist
  flüchtig; ausschließlich synthetische Testdaten verwenden. Die Basis-
  Compose-Konfiguration reicht SMTP-Einstellungen nun durch; bei gesetztem
  SMTP-Host kann nach einem Neustart real versendet werden. Das Mailpit-
  Override löscht auch eine eventuell gesetzte Debug-Umleitung.
- **In Arbeit — Brick-Einstellungen:** Manifest-gesteuertes Modal für Select
  und Asset-Ordner ist im Arbeitsverzeichnis ergänzt; die Beispielgalerie
  nutzt wahlweise direkt im Ordner liegende Bilder oder die bisherige manuelle
  Liste. Rechte und Werte werden serverseitig geprüft; Speichern,
  Veröffentlichen und Wiederherstellen wurden mit isoliertem PostgreSQL
  inklusive verweigerter Bildrechte getestet. Vorschau aktualisiert sich
  nach manuellem Speichern. Ordnerreferenzen registrierter Brick-Typen
  erscheinen in der Abhängigkeitsanzeige; der Löschschutz berücksichtigt
  Entwürfe und veröffentlichte Inhalte. Bei Fehlern der Abhängigkeitsprüfung
  wird das Löschen verweigert. Erzwungenes Löschen und entfernte
  Brick-Erweiterungen bleiben Sonderfälle. Dieser Zwischenstand ist nicht
  ausgerollt.
- **Lokale Git-Sicherung:** Der getestete Arbeitszwischenstand von Core,
  Studio, Bricks und Skeleton wird auf den bestehenden `snapshot/`-Branches
  lokal gesichert. Er ist nicht mit einem produktionsreifen Release oder
  einem Remote-Push gleichzusetzen.
- **Link-Editables im Editmode:** Der gerenderte Link bleibt sichtbar;
  daneben stehen zwei Icon-Buttons — Bleistift (Modal „Link bearbeiten“
  mit Text und Pfad inkl. Auswahl interner Ziele) und Ordner (öffnet ein
  internes Dokument/Asset als Tab, nur bei internem Ziel). Das Modal hat
  die Tabs „Basis“ (Text, Pfad, Ziel, Parameter, Anker, Titel) und
  „Erweitert“ (Zugriffstaste, Relation, Tabindex, Klasse). Backend:
  `render.Link` validiert (Ziel nur `_blank/_self/_parent/_top`,
  numerischer Tabindex, einzelne Zugriffstaste), baut `href` aus
  Pfad/Parameter/Anker und setzt bei `_blank` ohne Relation
  `rel="noopener"`; Go-Tests grün. Studio-Build wird über
  `docker-compose.studio-dist.yml` live ausgeliefert; das Go-Backend
  ist wegen des bestehenden Build-Fehlers (`HookRegistration`) noch
  nicht im Image ausgerollt.
- **In Arbeit — Inline-Editables:** Input und Textarea werden in der
  Vorschau mit nativen Textfeldern an der Layoutposition bearbeitet.
  Eingabe, mehrzeilige Enden und Einfügen von reinem Text wurden in einem
  isolierten Iframe-Browser-Harness geprüft. Der Zwischenstand ist nicht
  ausgerollt; Tests mit echter Instanz und weitere Editable-Typen sind offen.
  AutoSave, Speichern, Veröffentlichen und Wiederherstellen sind pro
  Dokument serialisiert; Tabwechsel erhalten den Editorzustand. Verzögerte
  Schreibvorgänge, parallele Eingaben, Wiederherstellen und Tabwechsel wurden
  mit synthetischen Browserdaten sowie Warteschlangen-Tests geprüft.
  Der sichtbare Dokument-Tab füllt den verfügbaren Bereich wieder; die
  Fußleiste wurde bei zwei Fenstergrößen und nach Tabwechsel im isolierten
  Browser geprüft.
  Die Änderungen nach dem Git-Snapshot sind noch nicht committet.
- **Danach prüfen und umsetzen:** weitere seitenlayoutgetreue Editables
  sowie eine Demo-Seite mit allen
  unterstützten Editables im Demo-Layout. Die Sprachauswahl der Dokument-
  Sidebar bietet installierte Sprachen an (getestet und lokal ausgerollt);
  Übersetzungs- und Benutzerverwaltung sollen sich an den gezeigten
  Vorlagen orientieren. Nach diesen Optimierungen den Klasseneditor anhand
  der ReferenceCMS-Vorlagen prüfen und testen: allgemeine Klasseneinstellungen,
  Feldoptionen einschließlich Select, Panel-Layout und Darstellung der
  definierten Felder im Objekteditor.
  Im Studio-Arbeitsverzeichnis hat der Dokumenteditor eine einklappbare
  Einstellungsleiste mit Abschnittssymbolen und eine randbündige Fußleiste;
  Tabs, Profil und Benachrichtigung wurden kompakter ausgerichtet. Die
  Tab-Leiste ist nun auch bei Dashboard und Assets randbündig; Dokument-,
  Asset-, Objekt-, Klassen- und Feldsammlungsaktionen liegen unten.
- **Mehrere Home-Seiten:** Der Startseiten-Dialog legt für weitere Seiten
  eigene Sites an. Domains sind eindeutig; eine Standard-Home-Seite kann
  gewählt werden, sonst gilt die oberste Home-Seite im Dokumentbaum.
  Nicht zugeordnete Domains zeigen unabhängig vom Pfad die Standardseite.
  Hauptdomain und zusätzliche Domains sind getrennte Felder; Fehlerseiten
  können aus dem Seitenbaum gezogen oder per Dokumentauswahl gesetzt werden.
  Links innerhalb derselben Site bleiben relativ.
- **Interne Links, Zwischenstand:** ID-basierte Link-Dokumente in
  Navigation und Weiterleitung lösen Ziele anderer Sites über deren
  Hauptdomain auf. Bei fehlender Hauptdomain wird der site-relative Pfad
  verwendet, der nur auf dem passenden Host funktioniert. Text-, Link- und
  Bild-Editables sowie Link-Felder von Bricks bieten im Arbeitsverzeichnis
  eine Dokument-/Asset-Auswahl. Dokumentziele verwenden
  `/_tonkago/document/{id}` und leiten auf den aktuellen siteabhängigen
  Pfad um; unveröffentlichte Ziele liefern 404. Der Zwischenstand ist im
  lokalen Projekt-Image ausgerollt.
  Benutzerdefinierte Routen und die Migration vorhandener URLs sind noch
  nicht umgesetzt.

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

| Thema | Entscheidung |
|---|---|
| Modulpfad | `github.com/tonkago/tonkago` |
| HTTP | `go-chi/chi/v5` |
| DB-Treiber | `jackc/pgx/v5` (+pgxpool) |
| SQL | **nur sqlc** (Queries in `internal/store/queries/`, generierter Code committet, `sql_package: pgx/v5`) |
| Migrationen | `pressly/goose/v3` mit `embed`, nur vorwärts |
| Datenmodell | JSONB (`objects.data`) + Relations-Mirror statt dynamischer DDL-Tabellen |
| Studio | React + TypeScript + Vite SPA in `studio/`; `bun`; zustand; SCSS-Partials pro Komponente (`src/styles/components/`) |
| Studio-Auslieferung | `studio/dist/` als Ordner im Image (`TONKAGO_ADMIN_DIST_DIR`), nicht per `embed` |
| Sessions | `alexedwards/scs/v2` + pgxstore; Idle 8h + absolut 24h |
| CSRF | eigene Implementierung, `subtle.ConstantTimeCompare` (Header `X-CSRF-Token`) |
| Passwörter | Argon2id, PHC-Format, Parameter aus dem Hash |
| Templates | `html/template`, geladen von disk (Themes + Override `data/templates`); eingebettet ist nur `MigrationsFS` |
| Config | `TONKAGO_*`-Env-Vars; `koanf`/`tonkago.toml` erst bei Bedarf |
| Logging | `log/slog` (nur Global-Level aus `TONKAGO_LOG`) |
| Runtime-Image | debian:bookworm-slim + curl + webp, UID/GID 10001 |
| Lizenz | MIT, bleibt Open Source |
| Git-Identity | **Neutral:** pro Repo `user.name=TonkaGo` / `user.email=dev@tonkago.dev`; keine privaten Namen, Pfade oder Kundendaten in Commits/Docs |

## Als Nächstes

1. DAM-Ausbau (Verwendungsnachweis, Custom-Metadaten bei Assets,
   Bildbearbeitung-Feinschliff)
2. OpenID Connect (OIDC) + Passkeys als Login, Passwort-Login abschalten
3. TonkaGoShop (Idee, noch nicht geplant)

## Build/Test-Befehle

```bash
# Go (Pfad je nach Installation, kein gcc auf dem Host):
export PATH="$HOME/.local/go/bin:$HOME/go/bin:$PATH"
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
11. **Doku-Pflege:** `AGENTS.md` (Status) und `docs/git.md` (Git-Workflow)
    werden nach jeder Arbeitseinheit mit aktualisiert — neue Workflows,
    neue Konventionen, entfernte Altlasten sofort nachziehen.
