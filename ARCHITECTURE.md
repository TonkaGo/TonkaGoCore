# TonkaGo – Architektur

> Status: v1.0 — Go-Backend mit TonkaGo-Studio als eigenständigem Frontend.
> Zweck: Dieses Dokument ist die verbindliche Leitplanke für Entwicklung und KI-Unterstützung.
> Bei Konflikten zwischen Code und diesem Dokument wird zuerst das Dokument bewusst geändert, dann der Code.

---

## 1. Vision und Scope

TonkaGo ist ein selbst gehostetes, in Go geschriebenes CMS mit TonkaGo-Studio:

- **Dokumente (Pages)** in einem Baum, mit Inline-Bearbeitung direkt in der gerenderten Seite
- **Assets** (Dateien, Bilder) mit Ordnerstruktur, Metadaten und Thumbnails
- **Datenobjekte** mit frei definierbaren Klassen (Felddefinitionen)
- **Benutzer- und Rollenverwaltung** mit Rechten pro Funktion und pro Pfad
- **Mehrsprachigkeit** (Übersetzung von Dokumenten und Objekten, Texte)
- **SEO** (Meta, Open Graph, Sitemap, Redirects)
- **Navigation** (aus dem Dokumentenbaum generiert)
- **Versionierung** für Dokumente, Assets und Datenobjekte (Versionsliste, Vergleich, Wiederherstellen, Entwürfe, Aufräumen), siehe 5.7

### Nicht-Ziele (vorerst)

Bewusst nicht Teil von v1, um den Scope klein zu halten:

- Kein Plugin-System zur Laufzeit: Bundles sind kompiliert in das Binary
  eingebaut (§Erweiterbarkeit); kein WASM-/Subprozess-Plugin-Loader
- Kein E-Commerce und keine Workflow-Engine; allgemeine
  Objektvererbung ist davon unabhängig und gemäß §7 vorgesehen.
- Kein Page-Builder mit Drag-and-drop-Layouts außerhalb definierter Editables
- Keine Multi-Mandanten-Fähigkeit (eine Instanz = eine Site-Gruppe)
- Kein GraphQL (REST/JSON reicht)

### Erweiterbarkeit (§Erweiterbarkeit)

TonkaGo ist ohne Kern-Änderung erweiterbar. Core und Studio bauen einmal
die Erweiterungsmaschinerien (Registries, Deskriptoren, Bridges); jede
weitere Erweiterung braucht danach keinen Core- und keinen Studio-Change
mehr — wie andere Editoren-Plugins in dessen Registries, aber ohne deren vier
Registrierungsschichten pro Feature (PHP-Klasse → Config-Map →
Index-Adapter → React-Dynamic-Type). TonkaGo kürzt das auf **eine
deskriptive Schicht** (JSON/Go-Descriptoren, wie `brick.json`).

**Erweiterungspunkte-Matrix** (verbindliche Leitplanke):

| Erweiterung | Mechanismus |
|---|---|
| Bundle (kompiliert, `WithBundle`) | Manifest + `AdminHandler`, optionale Interfaces: `HookProvider`, `WorkerProvider`, `PublicRouteProvider`, `MigrationProvider`, `HostAware`, `BrickProvider` (eigene Bricks im Binary; Projekt-`bricks/<key>` überschreibt) |
| Host-Zugriff | `bundle.Host` (öffentliches Paket `bundle`): rechte-scopedes Objekt-Lesen/Schreiben, `Can`, Klassen, Mails — kein `*AppState` |
| Lebenszyklus-Hooks | `internal/hooks`-Registry; `WithHook(...)` und/oder `HookProvider`; Events `Kind×Action` (create/save/publish/unpublish/delete/move/rename) |
| Objekt-Feldtypen | Öffentliche `tonkago.RegisterFieldType`-API; Deskriptor `{name, label, group, editor_kind, requires_options}` über `/admin/api/v1/fieldtypes` |
| Editables/Bricks | Ordner-Bricks deklarativ (`brick.json`); Manifest-Felder `css`/`scripts` für Site-Assets; Editables-Registry (deskriptiv) |
| Studio | Deskriptor-getriebene Widgets nach `editor_kind`; iframe-Seiten für Bundle-UIs; iframle-Bridge (`postMessage`-SDK) erst wenn D2 nicht reicht |

**Hook-Semantik:** `Before*`-Hooks laufen synchron in Registrierungsreihen-
folge; der erste Fehler bricht die Mutation ab (`func(ctx, Event) error` —
kein Exception-Cancel wie in Editor). `After*`-Hooks sind best-effort;
Fehler werden geloggt und beeinflussen die abgeschlossene Mutation nicht.
Die Reihenfolge ist deterministisch (Registrierungsreihenfolge,
doppelte Namen abgelehnt). Der Studio-SSE-Hub (`internal/events`) bleibt
getrennt. Versionen-Wiederherstellung zählt als `save`, Papierkorb-Restore
als `create`; Systemaktionen tragen `UserID 0`.

**Sicherheitsstand der Bundle-Admin-Routen:** Session-Prüfung
(`GetInt64`-User-ID), CSRF-Pflicht für alle nicht-lesenden Methoden
(`X-CSRF-Token`) und Manifest-`Permissions` (globale Rollenrechte) vor
jedem Handler-Aufruf.

**Bewusst zurückgestellt:** native Studio-Module (SPA-seitiges
Plugin-Loading à la Editor Registry) — erst wenn die iframe-Bridge plus
Deskriptoren einen realen Bedarf nicht mehr decken. Kriterium für die
Aufnahme: wiederkehrende Bundles, die Element-Selector, Nav-Einträge und
Widgets im Studio nativ brauchen, ohne Iframe-Akzeptanz.

Das Go-Paket `plugin` bleibt ausgeschlossen (nur Linux/macOS, exakt
gleiche Toolchain, nicht mit statischem Binary vereinbar).

### Leitprinzipien

1. **Einfach vor flexibel.** Lieber ein Feature weniger, dafür sauber.
2. **Typsicherheit, wo es das Datenmodell stabil hält**, Flexibilität (JSONB), wo Inhalte variabel sind.
3. **Ein Binary, eine Datenbank.** Betrieb per Docker Compose, keine Pflicht-Zusatzdienste.
4. **Server-Side-Rendering für die Site, TonkaGo-Studio für das Backend.** Öffentliche Dokumente rendert die Go-Anwendung server-seitig; das Studio (Admin) ist eine eigenständige React-SPA, die ausschließlich über die JSON-API kommuniziert.
5. **Sicherheit ist Standard**, nicht Zusatz (siehe Abschnitt 13).
6. **Statisches Binary.** Build mit `CGO_ENABLED=0`; Abhängigkeiten, die cgo erzwingen, brauchen eine bewusste Entscheidung (§17).

---

## 2. Technologie-Stack

| Bereich | Wahl | Anmerkung |
|---|---|---|
| Sprache | Go (aktuelle stabile Version) | Version in `go.mod` fixiert; `gofmt`, `go vet` und `golangci-lint` sind Pflicht |
| HTTP-Router | `chi` | Middleware-Stack für Sessions, Logging, Rate-Limits, Request-ID |
| Datenbank | PostgreSQL | JSONB, Volltext, optional `ltree` |
| DB-Treiber | `pgx` v5 (`pgxpool`) | |
| Queries | `sqlc` | SQL liegt in `internal/store/queries/`, generierter Code wird eingecheckt; `sqlc diff` in CI |
| Migrationen | `goose` | Eingebettet per `embed`, nur vorwärts, siehe §15 |
| Frontend-Templates | `html/template` | Zur Laufzeit ladbar (Override aus `data/templates`), kontextabhängiges Autoescaping |
| Admin-Templates | – | Das Studio ist eine SPA und rendert client-seitig; `html/template` bleibt nur für die Site (§6) |
| Admin-UI | React + TypeScript + Vite | SPA in `studio/`; `bun` als Paketmanager, `zustand` für Tabs/State; Kommunikation ausschließlich über `/admin/api/v1` (§14) |
| API-Typen | `openapi/admin-v1.yaml` + `openapi-typescript` | Der typisierte Client wird aus der Spezifikation generiert |
| Rich-Text-Editor | TipTap (JS) | Läuft im Studio (Browser), nicht selbst gebaut |
| Passwörter | `golang.org/x/crypto/argon2` (Argon2id) | PHC-Hash-Format; die Parameter stehen im Hash und bleiben so erhalten |
| Sessions | `scs` mit `pgxstore` | Cookie: HttpOnly, Secure, SameSite=Lax |
| CSRF | Eigene kleine Implementierung | Token pro Session, Header + Formularfeld |
| HTML-Bereinigung | `bluemonday` | Für gespeicherten Rich-Text |
| Bilder | `imaging` / `golang.org/x/image` (reines Go) | Thumbnails; libvips (cgo) nur nach Entscheidung, §17 |
| MIME-Erkennung | `mimetype` | Inhaltsbasiert, nicht per Dateiendung |
| Datei-Speicher | Eigenes `Storage`-Interface | Lokale Implementierung zuerst, S3-kompatibel (`aws-sdk-go-v2`) später |
| Serialisierung | `encoding/json` | |
| Validierung | Eigene Schema-Validierung in `core`, `validator` für einfache Eingaben | |
| Fehler | Standardbibliothek (`errors`, `fmt.Errorf` mit `%w`) | Sentinel- und Typfehler im `core` |
| Logging | `log/slog` | Strukturiert, Request-ID pro Anfrage |
| Cache | In-Memory (z. B. `otter` oder `ristretto`) | Dokumente, Navigation, Übersetzungstexte |
| Rate-Limiting | `httprate` (chi) | Login pro IP und pro Benutzername |
| Config | `knadh/koanf` | Env mit Präfix `TONKAGO_` + optionale `tonkago.toml` (M0 entschieden, §17), 12-Factor |
| CLI | Standardbibliothek (`flag`) | Subcommand-Switch, in M0 entschieden (§17) |
| Tests | `testing`, tabellengetriebene Tests, feste Test-Postgres (Skript lokal, Service-Container in CI, kein testcontainers) | API-Tests je Endpunkt; Golden Files nur für Site-HTML |

Konkrete Versionen werden beim Anlegen per `go get` bestimmt und in `go.mod`/`go.sum` fixiert. Sie stehen bewusst nicht in diesem Dokument.

---

## 3. Projektstruktur

TonkaGo ist editor-artig in **Bundles** gedacht: das **Core-Package**
(dieses Repo, Go-Modul `github.com/tonkago/tonkago` — Clients require es
als Abhängigkeit), das **TonkaGo-Studio** (React-SPA, hier unter
`studio/`, im Image als `admin-dist`) und **Erweiterungen** (Bricks
`TonkaGo/TonkaGoBricks`, Editables, Themes — projektspezifisch). Das
Kundenprojekt startet mit `TonkaGo/skeleton`: `cmd/tonkago/main.go`
bootstrapt `tonkago.Run`, das Theme liegt unter `templates/`, der
Data-Dir ist `var/` (`TONKAGO_DATA_DIR`, editor-artig).

Seiten-Controller werden beim Start mit `WithPageController` für einen
Template-Pfad registriert. GET und Studio-Vorschau erhalten
dokumentbezogene Daten unter `.Controller`;
in der Vorschau ist `Preview` gesetzt. Registrierte Controller
deaktivieren den SSR-Cache für Seiten und erzwingen `no-store`. Lesende
Objekthelfer geben ausschließlich veröffentlichte Objekte zurück.
Optional registrierte Formular-Controller erhalten POSTs erst nach Prüfung
eines browsergebundenen CSRF-Tokens und eines datenbankgestützten
Rate-Limits. Die Vorschau löst keine Formularaktionen aus. Formularhelfer
können validierte unveröffentlichte Objekte als System anlegen; die
Versionshistorie unterscheidet Systemaktionen von Benutzeraktionen und
unbekannten Autoren. Formular-Controller können veröffentlichte
E-Mail-Dokumente an explizite Empfänger mit Template-Daten (`.Data`)
versenden; der E-Mail-Log kennzeichnet Systemaktionen. Ein Debug-Empfänger
ersetzt die tatsächlichen Empfänger. Fehlende SMTP-Bestätigung oder
fehlgeschlagenes Log nach Annahme gilt als unklarer Versand; eine
Wiederholung kann Duplikate erzeugen. Objekt- und Mailaktionen sind nicht
transaktional miteinander verbunden.

**Newsletter und Einwilligungen** gehören dem Bundle TonkaGoNewsletter
(Consent pro Site und Adresse, Double-Opt-in, persistente Queue mit
eingefrorenen Mails, Zeitplan, Drosselung). Der Core stellt dafür nur
allgemeine Bausteine bereit: E-Mail-Dokumente rendern, einzelne Mails senden
und protokollieren, Objekte mit Rechten lesen, Cron-Jobs, Events
(`bundle/hosts.go`). Die ersten `newsletter_*`-Tabellen stammen noch aus
Core-Migrationen, Änderungen daran liegen im Bundle. Die Mails enthalten
personenbezogene Inhalte und müssen entsprechend geschützt und
aufbewahrt werden.

```
tonkago/                          # Core-Repo (= Go-Modul)
├── go.mod
├── embed.go                      # Paket tonkago: exportiert eingebettete Dateisysteme (siehe unten)
├── app.go                        # tonkago.Run: die öffentliche CLI-API (serve, migrate, user, cache)
├── ARCHITECTURE.md
├── AGENTS.md
├── docker-compose.yml
├── sqlc.yaml
├── openapi/
│   └── admin-v1.yaml         # API-Spezifikation des Studios (Source of Truth)
├── migrations/               # goose-Migrationen (nur vorwärts, nummeriert)
├── templates/
│   └── site/                 # Site-Templates (SSR; das Studio rendert client-seitig)
├── static/
│   └── site/                 # Logos, Favicons, Fonts (Auslieferung folgt)
├── studio/                   # TonkaGo-Studio (Vite + TypeScript, bun)
│   ├── src/
│   │   ├── styles/           # _variables.scss, _mixins.scss, _base.scss, main.scss
│   │   ├── api/              # generierte Typen + fetch-Client (VITE_API_BASE_URL)
│   │   ├── studio/           # StudioLayout, Baum, Multi-Tab-Workspace (zustand)
│   │   └── ui/               # Modal-Dialoge, Icons, Material-Symbols-Subset
│   └── vite.config.ts
├── cmd/
│   └── tonkago/               # dünner main.go → tonkago.Run
├── internal/
│   ├── core/                 # Domänentypen, Fehler, Berechtigungslogik (kein I/O)
│   ├── core/fields/          # Schema-Welt: Field-Registry, ein File pro Feldtyp
│   ├── core/versioning/      # kanonisches JSON, Hash, Diff, Aufräumregel
│   ├── store/                # Repositories (sqlc/pgx), Pool, Migrator, alle SQL-Statements
│   ├── service/              # Use-Cases, Config, AuthService, AppState; orchestriert Repos + Storage + Rechte
│   ├── render/               # Template-Setup, Render-Kontext, Editables, Navigation, SEO-Helfer
│   ├── web/                  # Site-Routing und Auslieferung (+ SSR-Output-Cache)
│   ├── admin/                # Admin-JSON-API (/admin/api/v1) + SPA-Auslieferung + SSE/Jobs
│   ├── cache/                # Cache-Interface: in-mem default, Redis (TONKAGO_CACHE_URL)
│   ├── events/               # Studio-Event-Hub → SSE /admin/api/v1/events
│   ├── jobs/                 # Hintergrund-Job-Engine (Progress, Cancel)
│   ├── bricks/               # Loader/Seeds für Ordner-Erweiterungen
│   ├── storage/              # Content-Addressed Storage (lokal, S3 später)
│   └── imaging/              # Thumbnail-/Bildverarbeitung (reines Go)
├── deploy/helm/tonkago/
├── docs/
├── .github/workflows/
└── tests/                    # Integrationstests über mehrere Pakete
```

**Hinweis zu `embed.go`:** `go:embed` kann nicht in übergeordnete Verzeichnisse greifen. Deshalb liegt
`embed.go` im Repository-Root und exportiert `MigrationsFS` (einzige eingebettete Quelle); Site-Templates
und Static-Assets laden zur Laufzeit von disk (`TONKAGO_THEMES_DIR`, Override `data/templates`), damit
Projekte sie ohne Rebuild ändern können.
Das gebaute Studio (`studio/dist/`) wird **nicht** eingebettet, sondern als Ordner im Image
ausgeliefert und über `TONKAGO_ADMIN_DIST_DIR` gefunden (§15.1).

### Abhängigkeitsregeln (strikt)

```
core      ←  store
core      ←  service  ←  render
service   ←  web
service   ←  admin
cmd/tonkago →  alle (hier werden Konstruktoren und Implementierungen verdrahtet)
```

- `internal/core` importiert **keine** anderen Projektpakete und weder `pgx`, `chi` noch `html/template`.
- SQL steht **nur** in `internal/store` (und `migrations/`).
- Handler in `web`/`admin` enthalten **keine Geschäftslogik**, sie rufen Services auf.
- Rechteprüfung passiert **im Service**, nicht im Handler.
- `service` definiert die Repository-/Storage-Interfaces, die es braucht; `store` implementiert sie.
  `service` importiert `store` nicht direkt, die Verdrahtung passiert in `cmd/tonkago`.
- Alles unter `internal/` ist für Fremdprojekte nicht importierbar (gewollt, TonkaGo ist eine Anwendung).

---

## 4. Schichtenmodell

```
HTTP-Handler  →  Service (internal/service)  →  Repository (internal/store)  →  PostgreSQL
                     ↓
                 Storage (Interface)
```

- **Handler:** Request parsen, `CurrentUser` aus dem Kontext lesen, Service aufrufen, Response bauen.
- **Service:** Rechte prüfen, Validierung, Transaktionsgrenzen, Versionierung, Events.
- **Repository:** Reine Datenzugriffe, gibt Domänentypen zurück, keine Rechte.
- **Transaktionen:** Services starten sie über ein `TxRunner`-Interface; Repositories arbeiten mit den
  `sqlc`-`Queries`, die entweder an den Pool oder an eine Transaktion gebunden sind.
- **Context:** `context.Context` ist bei allem mit I/O der erste Parameter und wird durchgereicht.

Abhängigkeiten werden per Konstruktor übergeben und in einem `AppState` gebündelt. Kein globaler veränderbarer Zustand.

---

## 5. Datenmodell (PostgreSQL)

Allgemeine Konventionen:

- Primärschlüssel: `BIGINT GENERATED ALWAYS AS IDENTITY` (einfach für Bäume und Pfade)
- Zeitstempel: `TIMESTAMPTZ`, immer UTC, Spalten `created_at`, `updated_at`
- Baumelemente: `parent_id`, `key` (Segment), `path` (voller Pfad, z. B. `/news/2026/artikel`), `sort_index`
- Pfad ist redundant gespeichert (Materialized Path) mit Index `text_pattern_ops` für Präfixabfragen
- Beim Verschieben/Umbenennen werden alle Nachfahren-Pfade in **einer Transaktion** aktualisiert
- Variable Inhalte: `JSONB`

### 5.1 Benutzer und Rechte

```sql
CREATE TABLE users (
  id            BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
  username      TEXT NOT NULL UNIQUE,
  email         TEXT NOT NULL UNIQUE,
  password_hash TEXT NOT NULL,
  display_name  TEXT NOT NULL,
  language      TEXT NOT NULL DEFAULT 'de',     -- Sprache der Admin-Oberfläche
  is_admin      BOOLEAN NOT NULL DEFAULT FALSE, -- Superuser, umgeht alle Prüfungen
  active        BOOLEAN NOT NULL DEFAULT TRUE,
  last_login_at TIMESTAMPTZ,
  created_at    TIMESTAMPTZ NOT NULL DEFAULT now(),
  updated_at    TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE roles (
  id          BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
  name        TEXT NOT NULL UNIQUE,
  description TEXT
);

CREATE TABLE user_roles (
  user_id BIGINT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  role_id BIGINT NOT NULL REFERENCES roles(id) ON DELETE CASCADE,
  PRIMARY KEY (user_id, role_id)
);

-- Globale Funktionsrechte, z. B. 'users.manage', 'assets.upload', 'classes.manage'
CREATE TABLE role_permissions (
  role_id    BIGINT NOT NULL REFERENCES roles(id) ON DELETE CASCADE,
  permission TEXT   NOT NULL,
  PRIMARY KEY (role_id, permission)
);

-- Rechte pro Elementtyp und Pfad (Workspaces)
CREATE TABLE role_workspaces (
  id           BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
  role_id      BIGINT NOT NULL REFERENCES roles(id) ON DELETE CASCADE,
  element_type TEXT   NOT NULL CHECK (element_type IN ('document','asset','object')),
  path_prefix  TEXT   NOT NULL,                   -- z. B. '/' oder '/news'
  can_list     BOOLEAN NOT NULL DEFAULT FALSE,
  can_view     BOOLEAN NOT NULL DEFAULT FALSE,
  can_create   BOOLEAN NOT NULL DEFAULT FALSE,
  can_save     BOOLEAN NOT NULL DEFAULT FALSE,
  can_publish  BOOLEAN NOT NULL DEFAULT FALSE,
  can_rename   BOOLEAN NOT NULL DEFAULT FALSE,
  can_delete   BOOLEAN NOT NULL DEFAULT FALSE,
  UNIQUE (role_id, element_type, path_prefix)
);
```

**Berechtigungsauflösung (in `internal/core`, rein funktional, vollständig getestet):**

1. `is_admin = true` → alles erlaubt.
2. Globale Rechte: Vereinigung aller `role_permissions` der Rollen des Users.
3. Elementrechte: Alle `role_workspaces` des passenden `element_type`, deren `path_prefix` ein Präfix des Elementpfads ist (an Segmentgrenzen: `/news` gilt nicht für `/newsletter`). Der **spezifischste** (längste) Präfix gewinnt **pro Rolle**; zwischen mehreren Rollen gilt die **Vereinigung** (ein Recht, das irgendeine Rolle gewährt, gilt).
4. Kein passender Eintrag → verboten (Default Deny).

### 5.2 Sprachen

```sql
CREATE TABLE languages (
  code         TEXT PRIMARY KEY,        -- 'de', 'en', 'fr' ...
  name         TEXT NOT NULL,
  is_default   BOOLEAN NOT NULL DEFAULT FALSE,
  active       BOOLEAN NOT NULL DEFAULT TRUE,
  fallbacks    JSONB NOT NULL DEFAULT '[]', -- geordnete Ersatzsprachen
  is_mandatory BOOLEAN NOT NULL DEFAULT FALSE
);
```

**Fallbacks und Pflichtsprachen (Systemeinstellungen, §Erweiterbarkeit):**
Fallback-Ketten dienen nur der **Anzeige** — fehlende lokalisierte
Objektfeldwerte und Übersetzungstexte (`.T`) rendern aus den
Ersatzsprachen, gespeicherte Werte bleiben unberührt; Selbstbezüge,
fremde Codes und Zyklen lehnt der Service ab. Pflichtsprachen
verlangen, dass lokalisierte Pflichtfelder **beim Veröffentlichen**
in jeder Pflichtsprache gefüllt sind (Fehler mit Feld und Sprache).
Die Übersetzungs-Debug-Ausgabe
(`translations.debug`) stellt `[schlüssel]` vor den Text. Fehlende
Übersetzungsinfrastruktur im Studio wird nicht vorgetäuscht — der
Schalter wirkt auf die Site-Übersetzungen.
### 5.3 Dokumente

```sql
CREATE TABLE documents (
  id                   BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
  parent_id            BIGINT REFERENCES documents(id),
  key                  TEXT NOT NULL,                 -- URL-Segment
  path                 TEXT NOT NULL UNIQUE,          -- '/de/ueber-uns'
  type                 TEXT NOT NULL CHECK (type IN ('page','snippet','link','folder')),
  template             TEXT,                          -- z. B. 'site/documents/default.html'
  language             TEXT REFERENCES languages(code),
  translation_group_id BIGINT,                        -- gleiche Gruppe = Übersetzungen voneinander
  published            BOOLEAN NOT NULL DEFAULT FALSE,
  sort_index           INTEGER NOT NULL DEFAULT 0,
  -- SEO
  seo_title            TEXT,
  seo_description      TEXT,
  seo_canonical        TEXT,
  seo_robots           TEXT,                          -- z. B. 'index,follow'
  og_image_asset_id    BIGINT,                        -- FK auf assets (später)
  -- Navigation
  nav_name             TEXT,
  nav_title            TEXT,
  nav_hidden           BOOLEAN NOT NULL DEFAULT FALSE,
  nav_target           TEXT,
  -- Link-Dokument
  link_target          TEXT,
  created_by           BIGINT REFERENCES users(id),
  created_at           TIMESTAMPTZ NOT NULL DEFAULT now(),
  updated_at           TIMESTAMPTZ NOT NULL DEFAULT now(),
  UNIQUE (parent_id, key)
);
CREATE INDEX documents_path_prefix ON documents (path text_pattern_ops);
CREATE INDEX documents_translation ON documents (translation_group_id);

-- Inhalte der Editables (veröffentlichter Stand)
CREATE TABLE document_editables (
  document_id BIGINT NOT NULL REFERENCES documents(id) ON DELETE CASCADE,
  name        TEXT   NOT NULL,                        -- z. B. 'headline' oder 'content:1.text'
  type        TEXT   NOT NULL,                        -- 'input','textarea','wysiwyg','image','link','block',...
  data        JSONB  NOT NULL,
  PRIMARY KEY (document_id, name)
);
```

### 5.4 Assets

```sql
CREATE TABLE assets (
  id          BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
  parent_id   BIGINT REFERENCES assets(id),
  filename    TEXT NOT NULL,
  path        TEXT NOT NULL UNIQUE,                   -- logischer Pfad im Asset-Baum
  type        TEXT NOT NULL CHECK (type IN ('folder','image','document','video','audio','other')),
  mime_type   TEXT,
  size_bytes  BIGINT,
  checksum    TEXT,                                   -- SHA-256, für Deduplizierung/Integrität
  storage_key TEXT,                                   -- Schlüssel im Storage (nicht der Pfad!)
  width       INTEGER,
  height      INTEGER,
  metadata    JSONB NOT NULL DEFAULT '{}',            -- Alt-Texte pro Sprache, Copyright, EXIF-Auszug
  created_by  BIGINT REFERENCES users(id),
  created_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
  updated_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
  UNIQUE (parent_id, filename)
);
CREATE INDEX assets_path_prefix ON assets (path text_pattern_ops);
```

Thumbnail-Konfigurationen (Name, Gruppe, Beschreibung, Breite/Höhe, Modus,
Format, Qualität und responsive Varianten) liegen in `thumbnail_configs`.
Im Pipeline-Modus können Transformationen pro Variante abweichen; eine
leere Transformationsliste erhält bei 1× die Originalgröße. Qualität, Format,
Pixeldichte und erweiterte Bildoptionen werden im Studio allgemein
eingestellt. Alte Größen-/Moduseinstellungen und Varianten-Overrides dieser
Optionen bleiben aus Kompatibilitätsgründen bis zu einer bestätigten
Umstellung wirksam. Fehlende Varianten-Overrides erben die
Standardverarbeitung. Erzeugte Thumbnails werden bei Bedarf generiert und
im Storage gecacht.

### 5.5 Datenobjekte

```sql
CREATE TABLE object_classes (
  id         BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
  name       TEXT NOT NULL UNIQUE,                    -- 'Product', 'NewsArticle'
  definition JSONB NOT NULL,                          -- Felddefinitionen, siehe 7.
  created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
  updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE objects (
  id         BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
  parent_id  BIGINT REFERENCES objects(id),
  key        TEXT NOT NULL,
  path       TEXT NOT NULL UNIQUE,
  type       TEXT NOT NULL CHECK (type IN ('folder','object')),
  class_id   BIGINT REFERENCES object_classes(id),
  published  BOOLEAN NOT NULL DEFAULT FALSE,
  data       JSONB NOT NULL DEFAULT '{}',             -- Feldwerte, lokalisierte Felder verschachtelt
  sort_index INTEGER NOT NULL DEFAULT 0,
  created_by BIGINT REFERENCES users(id),
  created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
  updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
  UNIQUE (parent_id, key)
);
CREATE INDEX objects_data_gin ON objects USING GIN (data jsonb_path_ops);

-- Beziehungen, damit Rückwärts-Abfragen („wo wird X verwendet?") schnell sind
CREATE TABLE relations (
  source_type TEXT   NOT NULL,                        -- 'object','document'
  source_id   BIGINT NOT NULL,
  field_name  TEXT   NOT NULL,
  target_type TEXT   NOT NULL,                        -- 'object','asset','document'
  target_id   BIGINT NOT NULL,
  position    INTEGER NOT NULL DEFAULT 0,
  PRIMARY KEY (source_type, source_id, field_name, target_type, target_id)
);
CREATE INDEX relations_target ON relations (target_type, target_id);
```

### 5.6 Übersetzungstexte, Redirects, Audit (Versionen siehe 5.7)

```sql
-- Statische UI-/Template-Texte (Shared Translations)
CREATE TABLE translations (
  key      TEXT NOT NULL,
  language TEXT NOT NULL REFERENCES languages(code),
  text     TEXT NOT NULL,
  PRIMARY KEY (key, language)
);

CREATE TABLE redirects (
  id          BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
  source      TEXT NOT NULL,                          -- Pfad oder Regex (siehe is_regex)
  is_regex    BOOLEAN NOT NULL DEFAULT FALSE,
  target      TEXT NOT NULL,
  status_code SMALLINT NOT NULL DEFAULT 301,
  priority    INTEGER NOT NULL DEFAULT 0,
  active      BOOLEAN NOT NULL DEFAULT TRUE
);

CREATE TABLE audit_log (
  id           BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
  user_id      BIGINT REFERENCES users(id),
  action       TEXT NOT NULL,                         -- 'document.publish', 'user.login', ...
  element_type TEXT,
  element_id   BIGINT,
  details      JSONB,
  ip           INET,
  created_at   TIMESTAMPTZ NOT NULL DEFAULT now()
);
```

### 5.7 Versionierung

Dokumente, Assets und Datenobjekte werden **einheitlich** versioniert:
Jede Speicherung hinterlässt eine Version, Redakteure sehen die Historie, vergleichen Stände,
stellen alte Stände wieder her, und ein Aufräumjob hält die Datenmenge klein. Die Infrastruktur
ist für alle drei Elementtypen dieselbe und wird einmal gebaut (Phase 2, zuerst für Objekte).

```sql
CREATE TABLE versions (
  id             BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
  element_type   TEXT    NOT NULL CHECK (element_type IN ('document','object','asset')),
  element_id     BIGINT  NOT NULL,
  version_number INTEGER NOT NULL,                    -- fortlaufend pro Element
  kind           TEXT    NOT NULL CHECK (kind IN ('save','publish','unpublish')),
  user_id        BIGINT  REFERENCES users(id) ON DELETE SET NULL,
  note           TEXT,                                -- optionale Notiz des Redakteurs
  restored_from  INTEGER,                             -- Versionsnummer, aus der dieser Stand wiederhergestellt wurde
  schema_version INTEGER NOT NULL,                    -- Format des Snapshots (für spätere Änderungen)
  content_hash   TEXT    NOT NULL,                    -- SHA-256 des kanonischen Snapshots
  snapshot       JSONB   NOT NULL,
  pinned         BOOLEAN NOT NULL DEFAULT FALSE,      -- vom Aufräumen ausgenommen
  created_at     TIMESTAMPTZ NOT NULL DEFAULT now(),
  UNIQUE (element_type, element_id, version_number)
);
CREATE INDEX versions_element ON versions (element_type, element_id, version_number DESC);
CREATE INDEX versions_created ON versions (created_at);

-- Autosave-Entwurf: genau einer pro Element und Benutzer, kein Teil der Versionshistorie
CREATE TABLE version_drafts (
  element_type TEXT   NOT NULL CHECK (element_type IN ('document','object','asset')),
  element_id   BIGINT NOT NULL,
  user_id      BIGINT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  base_version INTEGER,                               -- Version, auf der der Entwurf aufbaut
  snapshot     JSONB  NOT NULL,
  updated_at   TIMESTAMPTZ NOT NULL DEFAULT now(),
  PRIMARY KEY (element_type, element_id, user_id)
);
```

**Was ein Snapshot enthält (und was nicht):**

| Typ | Im Snapshot | Nicht im Snapshot |
|---|---|---|
| Dokument | Typ, Template, Sprache, Veröffentlichungsstatus, SEO- und Navigationsfelder, Link-Ziel, **alle Editables** | Pfad, Schlüssel, Eltern-Element, Sortierung (Struktur) |
| Datenobjekt | Klassenname, Veröffentlichungsstatus, `data` (inkl. lokalisierter Felder) | Pfad, Schlüssel, Eltern-Element, Sortierung |
| Asset | Metadaten sowie **Dateiverweis** (`storage_key`, Prüfsumme, Größe, MIME-Typ, Maße) | Dateiname, Pfad, Eltern-Element |

Struktur-Änderungen (Verschieben, Umbenennen) erzeugen **keine** Version, landen aber im Audit-Log.
Eine Wiederherstellung ändert deshalb nie den Pfad eines Elements. Ordnerknoten
(`type = 'folder'`) werden **nicht** versioniert; Link-Dokumente schon.

Zwei Konventionen dazu:

- Der Objekt-Snapshot speichert den **Klassennamen**, nicht die Klassen-ID. Beim Wiederherstellen
  wird der Name gegen die aktuelle Klasse aufgelöst; eine unbekannte Klasse bricht die
  Wiederherstellung mit einer verständlichen Meldung ab.
- `schema_version` startet bei `1`. Die Konstante und das Snapshot-Format je Typ liegen in
  `internal/core/versioning`; ein Formatwechsel erhöht die Version und braucht einen Lesepfad
  für alte Stände.

**Regeln:**

1. **Wann eine Version entsteht:** Bei jedem expliziten *Speichern* (`save`), *Veröffentlichen* (`publish`) und
   *Zurückziehen* (`unpublish`). Die Nummer wird in derselben Transaktion vergeben, die die Element-Zeile
   mit `FOR UPDATE` sperrt, damit parallele Speichervorgänge keine doppelten Nummern erzeugen.
   Die neueste und die zuletzt veröffentlichte Version werden nie gelöscht, daher werden Nummern nie wiederverwendet.
   Ein `unpublish`-Stand sichert den Live-Stand **im Moment des Zurückziehens** (den Stand, der damit
   offline geht).
2. **Live-Stand und Arbeitsstand:** Die Auslieferung zeigt immer den **Live-Stand**
   (Dokument-/Objekt-/Asset-Tabellen). *Speichern* eines veröffentlichten Elements legt nur eine Version an und
   lässt den Live-Stand unberührt. *Veröffentlichen* schreibt den Snapshot in den Live-Stand und legt eine
   `publish`-Version an. Bei einem **nie veröffentlichten** Element (`published = false`) schreibt auch
   *Speichern* in den Live-Stand, weil dadurch nichts Öffentliches überschrieben wird. Der Editor öffnet
   immer die **neueste Version**, falls sie neuer ist als der Live-Stand. Die „Live“-Markierung im
   Versionspanel entspricht bei Dokumenten und Objekten der neuesten Version mit `kind = 'publish'`
   (eine eigene Spalte dafür ist nicht nötig), bei Assets der neuesten Version insgesamt.
   **Ausnahme Assets:** Assets haben in v1 keinen Veröffentlichungs-Workflow (die Tabelle `assets`
   kennt kein `published`). Jedes Speichern schreibt den Live-Stand direkt und erzeugt eine
   `save`-Version; `unpublish` entfällt für Assets.
3. **Entwürfe (Autosave):** Der Editor speichert periodisch in `version_drafts`, ein Entwurf pro Element und
   Benutzer. Er ist privat, erscheint nicht in der Versionsliste und wird beim nächsten expliziten Speichern
   verworfen. Beim Öffnen wird ein vorhandener, neuerer Entwurf angeboten („Entwurf fortsetzen oder verwerfen").
4. **Keine Dubletten:** Ist der `content_hash` eines neuen Stands identisch mit dem der neuesten Version, wird
   keine neue `save`-Version angelegt. Der Hash wird über kanonisches JSON berechnet (sortierte Schlüssel,
   normalisierte Zahlen). Eine `publish`-/`unpublish`-Version entsteht immer, weil sie den Status dokumentiert.
5. **Wiederherstellen:** Eine alte Version wird als **Arbeitsstand in den Editor geladen** (nicht sofort live).
   Erst *Speichern* legt eine neue Version mit `restored_from = N` an, *Veröffentlichen* macht sie live.
   Die Historie wird dabei nie umgeschrieben. Als Abkürzung gibt es „Diese Version veröffentlichen"
   (Wiederherstellen + Veröffentlichen, braucht `can_publish`).
6. **Kompatibilität:** Vor dem Wiederherstellen wird der Snapshot gegen das **aktuelle** Schema geprüft
   (`internal/core`). Bei Datenobjekten gilt: Felder, die es in der Klasse nicht mehr gibt, werden verworfen,
   neue Felder erhalten Standardwerte, bei Typkonflikten bricht die Wiederherstellung mit einer
   verständlichen Meldung ab. Das Ergebnis der Prüfung wird in der UI vor dem Laden angezeigt.
   Nach dem Wiederherstellen eines Objekts werden die `relations`-Einträge neu gespiegelt.
7. **Vergleichen:** Ein Diff zweier Versionen (oder Version gegen Live-Stand) wird feldweise berechnet
   (`internal/core/versioning`): hinzugefügt, entfernt, geändert, jeweils mit altem und neuem Wert.
   Rich-Text wird in der UI als Wortvergleich dargestellt. Bei Assets werden Metadaten verglichen und
   Dateiänderungen als altes/neues Vorschaubild gezeigt.
8. **Vorschau:** Dokumentversionen lassen sich über `/__tonkago/preview/documents/{id}/versions/{n}` im Renderer
   anzeigen (schreibgeschützt, `noindex`, nur mit `can_view`). Das Renderer-Setup entspricht dem Edit-Modus,
   nur ohne Editoren. Objekt- und Asset-Versionen zeigen zunächst die Datenansicht.
9. **Aufräumen:** Pro Elementtyp konfigurierbar sind `keep_steps` (Anzahl
   neuester Versionen) und `keep_days` (Alter in Tagen), Vorschlag für Standardwerte: 10 Versionen, 30 Tage.
   In der Konfiguration heißen sie `TONKAGO_VERSIONS_KEEP_STEPS_{DOCUMENTS,ASSETS,OBJECTS}` und
   `TONKAGO_VERSIONS_KEEP_DAYS_{DOCUMENTS,ASSETS,OBJECTS}`.
   Eine Version wird nur gelöscht, wenn sie **weder** zu den neuesten `keep_steps` gehört, **noch** jünger als
   `keep_days` ist, **noch** angeheftet (`pinned`) ist, **noch** die zuletzt veröffentlichte Version ist.
   Das `keep_steps`-Fenster ist absolut: Diese Versionen bleiben unabhängig vom Alter erhalten, `keep_days`
   greift nur außerhalb des Fensters.
   Der Job läuft periodisch im Prozess und per CLI (`tonkago versions cleanup --dry-run`). Bei mehreren
   Instanzen sorgt ein Postgres-Advisory-Lock dafür, dass nur eine aufräumt.
   Derselbe Job entfernt auch veraltete Entwürfe aus `version_drafts` (Standard: älter als 30 Tage).
10. **Dateien von Assets:** Weil `storage_key` aus der Prüfsumme gebildet wird, verweisen Versionen einfach auf
    vorhandene Dateien, eine ersetzte Datei bleibt also in der Historie erhalten. Nach dem Aufräumen löscht
    eine **Garbage Collection** nur Dateien, auf die weder ein Asset noch eine Version verweist, mit einer
    Karenzzeit gegen Race Conditions beim Upload.
11. **Löschen von Elementen:** Der Service löscht die Versionen und Entwürfe des Elements in derselben
    Transaktion (es gibt keinen Fremdschlüssel, weil `element_type` polymorph ist). Ob stattdessen ein
    Papierkorb mit Wiederherstellung kommt, ist offen (§17).
12. **Parallelität:** Speichern sendet die `base_version` mit. Gibt es inzwischen eine neuere Version eines
    anderen Benutzers, antwortet der Server mit 409 und die UI bietet Vergleichen oder Überschreiben an
    (Ergänzung zum Optimistic Locking aus §14).
13. **Rechte:** Versionsliste und -ansicht erfordern `can_view`, Speichern und Wiederherstellen `can_save`,
    Veröffentlichen `can_publish`, Anheften und Notizen `can_save`. Das Löschen einzelner Versionen erfordert das
    globale Recht `versions.delete`. Die Prüfung erfolgt im Service (Default Deny).

**Umsetzung im Code:**

- `internal/core/versioning`: Snapshot-Typen, kanonische Serialisierung und Hash, Diff, Aufräumregel
  (reine Funktionen ohne I/O, tabellengetrieben getestet).
- `internal/store`: `VersionRepository` (Anlegen, Lesen, Listen, Löschen, Entwürfe) mit `sqlc`-Queries.
- `internal/service`: ein `VersionService` für alle drei Typen. Jeder Elementtyp implementiert ein kleines Interface
  (z. B. `Versionable` mit `Snapshot()` und `ApplySnapshot()`), das der Service nutzt. Die Element-Services
  (Dokumente, Objekte, Assets) rufen ihn bei jeder inhaltlichen Änderung auf.
- Alle inhaltlichen Änderungen laufen **ausschließlich** über die Element-Services, damit keine Speicherung
  an der Versionierung vorbeigeht (siehe §19).

---

## 6. Dokumente, Templates und Editables

### 6.1 Prinzip

**Das Template deklariert**, welche Stellen editierbar sind. Der Entwickler legt Templates an, Redakteure füllen die Editables.

Go-Templates kennen keine Vererbung per `extends`. Stattdessen wird pro Seitentemplate ein eigenes
Template-Set aus `layout.html` und der Seitendatei geparst. Das Layout definiert Platzhalter mit
`{{ block "content" . }}{{ end }}`, die Seitendatei füllt sie mit `{{ define "content" }}`.

```html
{{/* templates/site/documents/default.html */}}
{{ define "content" }}
  <h1>{{ .Editable "input" "headline" }}</h1>
  <div class="lead">{{ .Editable "wysiwyg" "intro" }}</div>
  {{ .Editable "image" "hero" (opts "thumbnail" "hero") }}
  {{ .Editable "block" "sections" }}
{{ end }}
```

### 6.2 Editable-Typen (v1)

`input`, `textarea`, `wysiwyg`, `checkbox`, `select`, `image`, `link`, `relation` (zu Dokument/Asset/Objekt), `block` (wiederholbare Gruppe).
Weitere (Areablock, Video, Tabelle) kommen später.

### 6.3 Umsetzung im Renderer

- **Helfer sind Methoden des Render-Kontexts** (`.Editable`, `.T`, `.Navigation`, `.Breadcrumbs`, `.SEOHead`),
  nicht Einträge der globalen `FuncMap`. Grund: Funktionen in der `FuncMap` sind nicht an einen einzelnen
  Request gebunden, der Render-Kontext (`*render.Context`) dagegen schon, und das Template-Set muss
  nicht pro Request geklont werden. Nur zustandslose Helfer (z. B. `opts`) kommen in die `FuncMap`.
- Der Render-Kontext kennt den **Modus**: `Live` oder `Edit`.
  - **Live:** gibt den gespeicherten Wert aus. Rich-Text ist beim Speichern bereinigt worden und wird als `template.HTML` ausgegeben, alle anderen Werte werden von `html/template` escaped.
  - **Edit:** gibt ein Wrapper-Element mit Datenattributen aus, z. B.
    `<div data-tonkago-editable data-name="headline" data-type="input">…Wert…</div>`.
    Namen, Typen und Werte werden dabei explizit escaped, weil die Methode `template.HTML` zurückgibt.
- Editables in `block`-Wiederholungen bekommen hierarchische Namen (`sections:0.title`).
- Area-Bricks können `settings` mit Select- und Asset-Ordnerfeldern
  deklarieren; die Einstellungen liegen in den Brick-Daten und werden im
  Studio separat bearbeitet. Das Brick-Template übergibt den Ordner
  ausdrücklich an einen Render-Helfer, wenn es dessen direkte Bilder
  benötigt; die Namen der Felder lösen keine automatische Bild- oder
  Linkverarbeitung aus. Beim Speichern gelten die Asset-Zugriffsrechte.
  Änderungen am Ordnerinhalt wirken auf die gerenderte Seite; entfernte
  Ordner ergeben einen expliziten Renderfehler.
- Dieselben Editable-Renderer und Optionen stehen in Seiten und Bricks
  zur Verfügung. Die Speicherung und Wiedergabe vorhandener Brick-Daten
  bleibt erhalten; Anpassungen an älteren Brick-Templates erfolgen explizit.
  Auswahlfilter unterscheiden Elementarten und ihre jeweiligen Untertypen.
  Navigationsknoten bleiben erreichbar, ohne automatisch auswählbar zu sein;
  UI-Filter ersetzen keine serverseitige Prüfung und keine Zugriffsrechte.
- Der Renderer sammelt während des Renderns, welche Editables das Template tatsächlich verwendet. Das ist die Grundlage für „unbenutzte Editables aufräumen".
- **Template-Auflösung:** Standard-Templates stammen aus dem eingebetteten Dateisystem, gleichnamige Dateien in `data/templates` überschreiben sie (siehe §15.1). Geparste Template-Sets werden gecacht und beim Ändern von Override-Dateien neu geladen.

### 6.4 Inline-Bearbeitung (Ablauf)

1. Admin klickt ein Dokument im Baum → Admin-UI lädt einen **iframe** mit `GET /__tonkago/edit/{document_id}`.
2. Dieser Endpunkt erfordert eine gültige Admin-Session und `can_view`; er rendert die Seite im **Edit-Modus** und bindet `editor.js` ein.
3. `editor.js` initialisiert pro `data-tonkago-editable` den passenden Editor (contenteditable, TipTap, Bild-Auswahldialog, …).
4. Änderungen werden **im Browser gesammelt**. Autosave sendet periodisch einen **Entwurf** (`PUT /admin/api/v1/documents/{id}/draft`) → gespeichert in `version_drafts` (ein Entwurf pro Dokument und Benutzer, siehe 5.7).
5. **Speichern** (`POST …/save`) legt eine neue Version an (`save`) und verwirft den Entwurf. Bei einem veröffentlichten Dokument bleibt der Live-Stand unberührt.
6. **Veröffentlichen** (`POST …/publish`) legt eine `publish`-Version an, schreibt den Snapshot nach `document_editables` und in die Dokumentfelder, setzt `published` und invalidiert den Cache.
7. Die Live-Seite zeigt immer nur den Live-Stand aus `document_editables`. Beim Öffnen im Editor wird die neueste Version (oder ein neuerer eigener Entwurf) geladen.
8. Das **Versions-Panel** im Admin zeigt die Historie (Nummer, Art, Benutzer, Zeit, Notiz, Live-Markierung) und bietet Vorschau, Vergleich, Wiederherstellen, „Diese Version veröffentlichen", Notiz und Anheften.

Kommunikation iframe ↔ Admin-Shell über `postMessage` (mit Origin-Prüfung).

---

## 7. Datenobjekte und Klassendefinitionen

Klassen werden in der Admin-UI definiert und als JSON gespeichert. Beispiel:

```json
{
  "name": "NewsArticle",
  "fields": [
    { "name": "title",   "type": "input",    "required": true, "localized": true },
    { "name": "teaser",  "type": "textarea", "localized": true },
    { "name": "body",    "type": "wysiwyg",  "localized": true },
    { "name": "date",    "type": "date",     "required": true },
    { "name": "image",   "type": "asset",    "allowed": ["image"] },
    { "name": "related", "type": "relations","allowed_classes": ["NewsArticle"] },
    { "name": "category","type": "select",   "options": ["Allgemein", "Technik"] }
  ],
  "layout": [
    { "type": "tabs", "children": [
      { "type": "tab", "title": "Inhalt", "children": [
        { "type": "field", "field": "title" },
        { "type": "field", "field": "teaser" },
        { "type": "field", "field": "body" },
        { "type": "field", "field": "date" },
        { "type": "field", "field": "image" },
        { "type": "field", "field": "related" },
        { "type": "field", "field": "category" }
      ] }
    ] }
  ]
}
```

- **Feldtypen v1:** `input`, `textarea`, `wysiwyg`, `number`, `checkbox`, `date`, `select`, `multiselect`, `asset`, `assets`, `relation`, `relations`. **Erweitert (Editor-Abgleich):** `firstname`, `lastname`, `email`, `gender`, `datetime`, `time`, `newsletteractive`, `newsletterconfirmed`, `fieldcollection`, `country`, `countries`, `password`, `slider` (Optionen `min`/`max`/`step`), `color` (RGBA), `urlslug`, `language`, `languages`, `daterange` (`{from,to}`), `quantityvalue` (`{value,unit}`), `link` (http(s)/site-relativ). Alle mit Registry-Deskriptor (`label`/`group`/`editor_kind`) und Studio-Widget.
- **Lokalisierte Felder** werden in `objects.data` verschachtelt gespeichert: `{"title": {"de": "…", "en": "…"}}`.
- **Klassenlayout:** `layout` ordnet Felder über Referenzen in Gruppen, Panels und Tabs an; Überschriften, Hinweise und Trenner sind ebenfalls möglich. Jedes Feld muss genau einmal vorkommen. Klassen ohne `layout` bleiben als flache Formulare darstellbar. Layoutänderungen verändern weder `objects.data` noch die Snapshot-Form.
- **Lokalisierung der Darstellung:** Felder können ein statisches Fallback (`title`/`tooltip`) und Schlüssel (`title_key`/`tooltip_key`) aus der Tabelle `translations` verwenden. Der Objekteditor zeigt sprachabhängige Feldwerte nur für Felder mit `localized: true`; andere Werte bleiben sprachübergreifend gleich.
- **Validierung** erfolgt serverseitig anhand der Klassendefinition (`internal/core/fields`), nie nur im Browser. Die Feldtypen werden in Go als geschlossene Menge modelliert (eigener Typ mit Konstanten und einer Validierungsfunktion pro Typ), unbekannte Typen werden abgelehnt.
- **Klassenänderungen:** Entfernen/Typwechsel zeigen eine Datenverlustanalyse und benötigen eine explizite Bestätigung. Layoutänderungen sind reine Darstellungsänderungen und benötigen keine Datenmigration.
- **Versionierung:** Jede Speicherung eines Objekts erzeugt eine Version (siehe 5.7). Beim Wiederherstellen alter Versionen nach einer Klassenänderung wird der Snapshot gegen die aktuelle Klassendefinition geprüft (entfernte Felder verworfen, neue Felder mit Standardwerten, Typkonflikte führen zu einer Meldung).
- **Beziehungen** werden zusätzlich in `relations` gespiegelt (beim Speichern synchron aktualisiert).
- Relationsfelder akzeptieren bisherige numerische Objekt-IDs und typisierte
  Referenzen `{"type":"object|asset|document","id":123}`. Beim Anlegen,
  Speichern, Veröffentlichen und Wiederherstellen werden Ziel, Leserecht
  und konfigurierte Arten, Objektklassen bzw. Untertypen geprüft; fehlerhafte
  Ziele verhindern die Aktion. Dies gilt auch für lokalisierte Felder und
  Relationen in Feldsammlungen. Die gesonderte Prüfung von Bestandswerten
  beim Ändern der Definition und die Migration gespeicherter Altwerte sind
  noch nicht umgesetzt.
- Asset-Felder speichern weiterhin numerische Asset-IDs; ihre erlaubten
  Typen werden beim Speichern wie bei Relationen geprüft.
- **Abfrage im Template/Code:** Ein `ObjectQuery`-Builder (Klasse, Pfad, Bedingungen auf JSONB, Sortierung, Limit), kein rohes SQL im Template.

### Objektvererbung

- Vererbung ist pro Klasse ausdrücklich freizuschalten und für bestehende
  Klassen standardmäßig ausgeschaltet. Untergeordnete Objekte derselben
  Klasse können einzelne Felder überschreiben. Die bestehende
  Versionshistorie bleibt davon getrennt; Versionen speichern ausschließlich
  die eigenen Overrides, nicht erneut kopierte Elternwerte.
- Eigene Werte und geerbte Werte müssen unterscheidbar bleiben: Ein
  ausdrücklich leerer Wert, `false` oder `0` ist eine Überschreibung.
  Eine Aktion im Studio stellt für ein Feld die Vererbung wieder her.
  Lokalisierte Felder werden für jede Sprache separat überschrieben.
- Das Studio zeigt die Herkunft der Werte. Änderungen am Elternobjekt
  wirken auf nicht überschriebene Kinderwerte; auch mehrstufige
  Vererbung ist zu berücksichtigen. Öffentliche Lesewege dürfen
  ausschließlich veröffentlichte Elternwerte verwenden und niemals
  Entwürfe preisgeben.
- Effektive Werte werden konsistent bei Einzelabruf, Listen, Filtern und
Sortierung aufgelöst. Validierung, Pflichtsprachen, Beziehungen,
Löschschutz, Zugriffsrechte und Wiederherstellen berücksichtigen die
Elternkette. **Pflichtfelder und Pflichtsprachen werden nur beim
Veröffentlichen geprüft** — Entwürfe (Anlegen, Speichern, Wieder-
herstellen) dürfen unvollständig bleiben; Form und Typen (Shape,
Optionen, Datumsformate) werden auch im Entwurf validiert, damit
gültige Werte nicht versehentlich gespeichert werden. Das Verschieben vererbender Objekte wird abgewiesen, da sich
ihr Elternbezug nicht durch einen Ordnerwechsel ändern darf. Ihre
Sortierung kann ausschließlich innerhalb der vollständigen Geschwisterliste
ihres festen Elternobjekts geändert werden; die Sortieroperation ändert
niemals `parent_id`. Änderungen an
Felddefinitionen einer Klasse mit vererbenden Objekten werden bis zur
sicheren Migration ihrer Overrides abgewiesen; reine Layoutänderungen
bleiben möglich.

---

## 8. Assets

- **Upload:** Multipart, Größenlimit konfigurierbar, Streaming in den Storage (kein komplettes Laden in den RAM).
- **Validierung:** MIME-Typ per Inhaltserkennung (`mimetype`), nicht per Dateiendung. Erlaubnisliste konfigurierbar.
- **Speicherung:** Dateien liegen unter `storage_key` (z. B. `ab/cd/<sha256>.<ext>`), der logische Pfad ist nur Datenbank-Sache. Umbenennen/Verschieben berührt den Storage nicht. Zugriff nur über das `Storage`-Interface.
- **Metadaten:** Bildgröße, EXIF-Auszug, pro Sprache Alt-Text/Titel, Copyright.
- **Thumbnails:** On-demand unter `/thumb/{config}/{asset_id}/{filename}`, gecacht im Storage. Konfigurationen in `thumbnail_configs`. Gleichzeitige Anfragen für dasselbe Thumbnail werden zusammengefasst (`singleflight`), damit nicht mehrfach gerechnet wird. Die Zahl paralleler Bildverarbeitungen ist begrenzt (Semaphor), um Speicherspitzen zu vermeiden.
- **Auslieferung:** Über den Anwendungsserver mit korrekten Cache-Headern (ETag, `Cache-Control`). Optional später Auslieferung direkt über den Reverse Proxy oder CDN.
- **Verwendungsnachweis:** Über die `relations`-Tabelle („wo wird dieses Asset verwendet?"). Löschen eines verwendeten Assets wird blockiert oder explizit bestätigt.
- **SVG:** Nur mit Bereinigung (Skripte entfernen) oder ausgeschlossen.
- **Versionen:** Das Ersetzen einer Datei und das Ändern von Metadaten erzeugt eine Asset-Version (siehe 5.7). Alte Dateien bleiben im Storage erhalten, solange eine Version auf sie verweist. Eine Garbage Collection entfernt nur Dateien ohne Verweis (weder Asset noch Version), mit Karenzzeit. Thumbnails sind an die Prüfsumme gebunden (ETag), eine wiederhergestellte Datei liefert daher sofort die passenden Vorschaubilder.

---

## 9. Mehrsprachigkeit

- **Sprachen** sind konfigurierte Datensätze (`languages`) mit Standardsprache und optionalem Fallback.
- **Dokumente:** Jede Sprachversion ist ein eigenes Dokument im Baum (z. B. `/de/...`, `/en/...`). Verbundene Versionen teilen eine `translation_group_id`. Daraus entstehen `hreflang`-Links und der Sprachumschalter.
- **Objekte/Assets-Metadaten:** Lokalisierte Felder im JSON (siehe 7).
- **Statische Texte:** Tabelle `translations`, im Template via `{{ .Doc.Translation.T "footer.imprint" }}` mit Fallback auf die Standardsprache.
- **Admin-Oberfläche:** Sprache pro User (`users.language`); UI-Texte in Sprachdateien (eingebettete TOML/JSON-Dateien oder `go-i18n`, Entscheidung beim Einbau der zweiten Admin-Sprache).
- **Sprachermittlung im Frontend:** Aus dem Pfadpräfix, nie aus `Accept-Language` allein. Die Startseite `/` darf per Header zur passenden Sprache weiterleiten.

---

## 10. SEO

- Pro Dokument: Titel, Description, Canonical, Robots, Open-Graph-Bild.
- Renderer erzeugt ein `<head>`-Fragment (`{{ .SEOHead }}`) mit Title, Meta, Canonical, Open Graph, Twitter Card, `hreflang`-Alternates.
- **Sitemap:** `/sitemap.xml` aus allen veröffentlichten, indexierbaren Dokumenten (mit `lastmod`, Sprachalternativen). Bei großen Mengen als Sitemap-Index.
- **robots.txt:** Aus der Konfiguration generiert.
- **Redirects:** Tabelle `redirects`, geprüft **vor** der Dokumentauflösung. Automatischer Redirect-Eintrag beim Umbenennen/Verschieben eines veröffentlichten Dokuments.
- **Strukturierte Daten (JSON-LD):** Später, über Render-Kontext-Helfer.

---

## 11. Navigation

- Die Navigation wird **aus dem Dokumentenbaum** erzeugt, nicht separat gepflegt.
- Relevante Felder pro Dokument: `nav_name`, `nav_title`, `nav_hidden`, `nav_target`, `sort_index`.
- Render-Kontext-Helfer: `{{ .Navigation "/de" 2 }}` liefert einen Baum (Struktur, die aktive Seite ist aus dem Kontext bekannt), das Markup bleibt im Template. Zusätzlich `{{ .Breadcrumbs }}`.
- Nur **veröffentlichte, nicht versteckte** Dokumente erscheinen.
- Der Navigationsbaum pro Sprache wird **gecacht** und bei jeder Änderung an Dokumenten invalidiert.

---

## 12. Frontend-Request-Ablauf

```
Request GET /de/ueber-uns
  1. Redirect-Regeln prüfen (exakt, dann Regex nach Priorität)
  2. Dokument per path laden (Cache → DB)
  3. Nicht gefunden / nicht veröffentlicht → 404 (außer Edit-Modus mit Rechten)
  4. Sprache aus Dokument bestimmen
  5. Template wählen (documents.template)
  6. Kontext bauen: document, editables, navigation, seo, language, translations
  7. Template ausführen (Live-Modus) in einen Puffer, erst bei Erfolg an den Client senden
  8. Antwort mit Cache-Headern
```

- **Sites und Domains:** Jede Home-Seite kann eine eigene Site mit
  eindeutig zugeordneten Domains besitzen. Bei bekannter Domain wird
  der Pfad unter deren Home-Seite aufgelöst. Nicht zugeordnete Domains
  zeigen unabhängig vom angefragten Pfad die Standard-Home-Seite;
  diese ist auswählbar, andernfalls gilt die erste Home-Seite in
  Dokumentbaum-Reihenfolge. Die Navigation wird relativ zur
  aufgerufenen Site erzeugt. ID-basierte Link-Dokumente zu einer anderen
  Site verwenden deren Hauptdomain mit HTTPS (Loopback mit HTTP); ohne
  Hauptdomain wird der site-relative Pfad verwendet.
- **Caching:** In-Memory-Cache für Dokumente, Navigation, Übersetzungstexte; Invalidierung bei Publish/Move/Delete. Optional später ein Voll-Seiten-Cache.
- **Fehlerseiten:** 404/500 sind Dokumente vom Typ `snippet` oder Templates, pro Sprache konfigurierbar.
- **Panic-Schutz:** Eine Recover-Middleware fängt unerwartete Panics ab, loggt sie mit Request-ID und antwortet mit 500. Das ersetzt keine saubere Fehlerbehandlung.

---

## 13. Sicherheit

- **Passwörter:** Argon2id, Parameter konfigurierbar, PHC-Format. Kein Klartext, nirgends. Bei unbekanntem Benutzer wird ein Dummy-Hash verglichen, damit das Zeitverhalten gleich bleibt.
- **Sessions:** Serverseitig gespeichert (`scs` + `pgxstore`), Cookie `HttpOnly; Secure; SameSite=Lax`. Session-Rotation (`RenewToken`) beim Login. Idle- und absolutes Timeout.
- **CSRF:** Token bei allen zustandsändernden Studio-Requests (`X-CSRF-Token`-Header der SPA; für Site-Formulare Formularfeld), Vergleich in konstanter Zeit (`subtle.ConstantTimeCompare`).
- **Login-Schutz:** Rate-Limit pro IP und pro Benutzername (`httprate`), generische Fehlermeldung, Audit-Log.
- **Login-Methoden:** Passwort (Argon2id), OpenID Connect (Authorization Code + PKCE, `coreos/go-oidc`; Identität per Subject verlinkt, JIT nur über verifizierte E-Mail, provisionierte SSO-Konten ohne Passwort-Login), WebAuthn-Passkeys (`go-webauthn`; Registrierung/Login als 2. Faktor oder passwortlos — RP-ID muss eine Domain sein, keine IP) und E-Mail-Code als zweiter Faktor (gehasht, 10 min gültig, 5 Versuche, Single-use; Either-Factor-Policy mit Passkey). Zwischen erstem und zweitem Schritt existiert nur eine `pending_user_id` in der unauthentifizierten Session — geschützte Routen bleiben unerreichbar. Passwort-Policy zentral (`service.DefaultPasswordPolicy` + `AssessPasswordStrength`, Score 0–4): ≥12 Zeichen, Sonderzeichen Pflicht, ≥3 Zeichenklassen, Common-Passwort-Muster, keine Account-Token, keine offensichtlichen Muster (Sequenzen `123456`/`abcd`, Wiederholungen `aaaa`/`abcabc`, Tastaturläufe `qwertz`). Score <2 wird serverseitig abgewiesen; das Studio spiegelt die Regeln live im Stärkemeter (Policy-Werte via `password_policy` in `/auth/login-options`). Der Passwort-Login ist global (`TONKAGO_PASSWORD_LOGIN_DISABLED`) und pro Benutzer (`users.password_login_disabled`) abschaltbar.
- **Rich-Text:** Beim **Speichern** mit `bluemonday` bereinigen (Erlaubnisliste von Tags/Attributen/Protokollen), nicht erst bei der Ausgabe.
- **Template-Escaping:** `html/template` escaped kontextabhängig. Die Typen `template.HTML`, `template.JS`, `template.URL` usw. werden nur für bereits bereinigte Werte verwendet und in Code-Reviews gesondert geprüft.
- **Uploads:** Inhaltsbasierte Typprüfung, Größenlimit, zufällige Storage-Keys, **keine** vom Benutzer kontrollierten Dateipfade im Dateisystem (Path-Traversal ausschließen, `filepath.Clean` allein reicht nicht). Schadcode-Schutz ist zweistufig und gilt für alle Upload-Wege (Einzel-, Chunk-, Replace- und Ordner-Upload): (1) Erweiterungs-Blockliste (inkl. Doppel-Endungen wie `job.php.txt`); (2) Inhaltsprüfung der gepufferten Bytes (`validateUploadContent`): native Executable-Magic (MZ/ELF/Mach-O), generische ZIP/JAR/APK-Container (nur echte Office-Open-XML-Typen passieren), Shebang-Skripte und Server-/HTML-Marker (`<?php`, `<%`, `<script`, `javascript:`) werden abgewiesen. SVG bleibt sanitisiert erlaubt.
- **Auslieferung von Uploads:** `X-Content-Type-Options: nosniff`, passende `Content-Disposition` für nicht-darstellbare Typen.
- **Header:** CSP (restriktiv, Editor-iframe ausgenommen und gesondert abgesichert), `X-Frame-Options`/`frame-ancestors` nur für die Admin-Origin erlaubt, HSTS (am Reverse Proxy), `Referrer-Policy`.
- **SQL:** Ausschließlich parametrisierte Queries über `sqlc`/`pgx`. Kein String-Bauen mit Benutzereingaben (auch nicht für `ORDER BY`; dort Erlaubnisliste).
- **Autorisierung:** Default Deny, geprüft im Service, mit Tests für jede Rechtekombination.
- **Secrets:** Nur über Umgebungsvariablen/Secret-Dateien, nie im Repository, nie in Logs.
- **Audit-Log:** Login, Fehlversuche, Publish, Löschen, Rechteänderungen.
- **Abhängigkeiten:** `govulncheck` in CI, `go.sum` eingecheckt.

---

## 14. API- und Routen-Konventionen

- **Site (SSR):** `/{pfad…}` (Catch-All, löst Dokumente auf), `/thumb/…`, `/sitemap.xml`, `/robots.txt`
- **Studio (SPA):** `/admin/**` liefert das gebaute `studio/dist/` (History-Fallback auf `index.html`), wenn `TONKAGO_ADMIN_DIST_DIR` gesetzt ist
- **Admin-API (JSON):** `/admin/api/v1/…`, versioniert — die einzige Quelle der Wahrheit für das Studio
- **Auth im Studio:** Session-Cookie (`scs`, unverändert) + `X-CSRF-Token`-Header für alle Mutationen; `POST /auth/login` ist CSRF-frei und rotiert nach Erfolg das Session-Token
- **CORS:** `TONKAGO_CORS_ALLOWED_ORIGINS` (default leer = aus) erlaubt der Vite-Dev-Instanz den API-Zugriff
- **Editor-Iframe:** `/__tonkago/edit/{id}` (rendert server-seitig im Edit-Modus; die Studio-Shell drumherum ist React)
- Ressourcen im Plural, JSON im `snake_case`.
- **Fehlerformat (JSON):**
  ```json
  { "error": { "code": "validation_failed", "message": "…", "fields": { "title": ["required"] } } }
  ```
- HTTP-Status korrekt nutzen: 400 Validierung, 401 nicht eingeloggt, 403 keine Berechtigung, 404, 409 Konflikt (z. B. Schlüssel existiert), 422 semantisch ungültig.
- **Optimistic Locking:** Bearbeitbare Elemente liefern ein `updated_at`/Versionsfeld; Speichern mit veraltetem Stand → 409.
- **Paginierung:** Cursor- oder Offset-basiert, Standardlimit, Maximum erzwungen.
- **Fehlerabbildung:** Services geben Fehler aus dem `core` zurück (`ErrNotFound`, `ErrForbidden`, `ErrConflict`, `ValidationError`); eine zentrale Funktion im Handler-Layer bildet sie per `errors.Is`/`errors.As` auf Status und JSON ab.

---

## 15. Konfiguration, Betrieb, Deployment

- **Konfiguration:** Umgebungsvariablen mit Präfix `TONKAGO_` (z. B. `TONKAGO_DATABASE_URL`, `TONKAGO_DATA_DIR`, `TONKAGO_SESSION_SECRET`). Optionale Datei `tonkago.toml` für Nicht-Geheimes. Kommandos, die nur die Datenbank brauchen (`migrate`, `user`), verlangen kein `TONKAGO_SESSION_SECRET`, nur `serve` tut das.
- **Docker:** Mehrstufiges Image (Build mit `CGO_ENABLED=0` → schlankes Runtime-Image), Container läuft als Nicht-Root-User (UID/GID 10001), Root-Dateisystem read-only, `/data` als Volume, `/tmp` als tmpfs. `docker-compose.yml` mit `tonkago` + `postgres`; Volumes für Datenbank und Assets (oder S3-Konfiguration).
- **Reverse Proxy:** TLS-Terminierung außerhalb der Anwendung. Anwendung vertraut `X-Forwarded-*` nur von konfigurierten Proxys.
- **Migrationen:** Beim Start optional (`tonkago migrate` oder Flag). Nur vorwärts, nie bestehende Migrationen ändern. `goose` liest sie aus dem eingebetteten Dateisystem. Down-Migrationen sind optional und nie Teil eines Produktiv-Rollbacks (Rollback läuft über Image-Tag und Backup).
- **Health:** `/healthz` (Prozess), `/readyz` (Datenbank erreichbar).
- **Backups:** Datenbank-Dump plus Asset-Storage. Ein dokumentiertes Wiederherstellungsverfahren gehört zu v1.
- **Observability:** `slog` mit strukturierten Logs, Request-ID pro Anfrage, optional Metriken (Prometheus).
- **Graceful Shutdown:** `serve` fängt SIGTERM/SIGINT ab, beendet laufende Requests mit Timeout und schließt den Pool.
- **Speicherlimits im Container:** `GOMEMLIMIT` knapp unter dem Container-Limit setzen.
- **CLI:** `tonkago serve`, `tonkago migrate`, `tonkago migrate status`, `tonkago version`, `tonkago user create|reset-password|list`, `tonkago cache clear`, später `tonkago reindex`. Passwörter werden nur über `TONKAGO_USER_PASSWORD` übergeben, nie als Argument.

### 15.1 Trennung von Anwendung, Templates und Erweiterungen

Damit Updates und spätere Migrationen sauber bleiben, sind **Code** und
**veränderliche Daten** strikt getrennt:

- **Anwendung (Image):** unveränderlicher Code, inklusive der mitgelieferten
  Standard-Templates (per `embed` **im Binary**) und des gebauten Studios
  (`studio/dist/`, als Ordner im Image).
  Das Image kann read-only laufen.
- **Daten (`TONKAGO_DATA_DIR`, Standard `/data`):** persistente Volumes mit
  `storage/` (Assets), `templates/` (überschreibbare **Site**-Templates),
  `static/` (eigene Assets) und `extensions/` (Erweiterungen/Plugins, nach v1).
- **Template-Auflösung:** Zuerst Standard-Templates aus dem eingebetteten Dateisystem, dann
  Nutzer-Templates aus `data/templates` mit gleichem Namen (überschreiben).
  Das Override betrifft nur die Site — das Studio ist eine SPA und wird über
  neue Image-Releases aktualisiert. Nutzer-Templates werden nie durch ein Update überschrieben.
- **Erweiterungen:** liegen ausschließlich in `data/extensions`, nicht im
  Image. Der Plugin-Mechanismus wird nach v1 entschieden (§17), die
  Verzeichnis- und API-Trennung steht aber schon.
- **Updates:** neues Image ausrollen → `tonkago migrate` (eingebettet) →
  Nutzerdaten und Templates bleiben unangetastet; Rollback über Image-Tag.

### 15.2 Kompatibilität bestehender Installationen

- **Migrationen:** Datenbanken älterer TonkaGo-Versionen migrieren automatisch — der erste
  `tonkago migrate` überführt eine vorhandene Migrationshistorie in die goose-Versionstabelle
  und setzt danach regulär fort (siehe `docs/deployment.md`).
- **Passwort-Hashes:** Argon2id im PHC-Format; die Parameter stehen im Hash, alte Hashes bleiben gültig.
- **Sessions:** Session-Daten liegen serverseitig; ein Wechsel der Session-Implementierung
  macht alte Sessions ungültig, Benutzer melden sich erneut an.

---

## 16. Teststrategie

- **Unit-Tests:** Vor allem in `internal/core` (Berechtigungsauflösung, Schema-Validierung, Pfadlogik). Tabellengetrieben, hohe Abdeckung hier ist Pflicht.
- **Repository-Tests:** Mit echter Postgres-Instanz (feste Instanz per Skript lokal, Service-Container in CI, kein testcontainers), jeder Test mit eigener Datenbank (Goose-Migrationen) oder Transaktion mit Rollback.
- **Service-Tests:** Mit echter Datenbank, inklusive Rechteprüfung (erlaubt/verboten).
- **HTTP-Tests:** Router direkt mit `net/http/httptest`, ohne Netzwerk.
- **API-Tests:** Je Studio-Endpunkt (401 ohne Session, 403 ohne Recht/CSRF, 409 Konflikt, Happy-Path); Seiten-Tests der server-rendered Ära wanderten in API-Tests.
- **Template-Tests:** Golden Files (`testdata/*.golden`) für gerenderte Site-HTML-Ausgaben (Live- und Edit-Modus).
- **Frontend-Checks:** `bun run typecheck` (tsc) und `bun run build` in der CI; Komponenten-/E2E-Tests folgen mit dem Studio-Ausbau.
- **Sicherheitstests:** Jeder Endpunkt hat mindestens einen Test „ohne Login → 401" und „ohne Recht → 403".
- **Nebenläufigkeit:** Tests laufen mit `-race`.
- **CI:** `gofmt -l .` (ohne Ausgabe), `go vet ./...`, `golangci-lint run`, `go test -race ./...`, `sqlc diff`, `govulncheck ./...`, Docker-Build mit Cache, Frontend-Job mit bun.

---

## 17. Entscheidungen

### Offen (vor dem jeweiligen Start entscheiden)

| Thema | Optionen | Entscheidung bis |
|---|---|---|
| Bildverarbeitung | Reines Go (`imaging`, statisches Binary) vs. libvips über cgo (schneller, WebP/AVIF, aber kein `CGO_ENABLED=0`) | Phase 3 |
| Pfad-Speicherung | `text` + Präfixindex vs. `ltree` | Phase 2 |
| Voll-Seiten-Cache | Anwendung vs. Reverse Proxy | Phase 6 |
| Suche | Postgres-Volltext vs. Meilisearch | Phase 6 |
| Zwei-Faktor-Login | v1 oder später | Phase 1 (offen geblieben) |
| Plugin-Mechanismus | WASM (`wazero`) vs. Subprozess mit RPC | nach v1 |

### Entschieden

| Thema | Entscheidung |
|---|---|
| Studio-UX | Alles per Klick/Input editierbar: Listen-Übersichten mit Sortierung, Formulare aus der Klassendefinition, interner Suche im Baum; Assets mit Ordnerorganisation, Bildbearbeitung und Thumbnail-Fokuspunkt |
| Editable-Bricks | Bricks als **separate Erweiterungen** (Template + Daten + optionale Komponenten-CSS/JS), im Seitentemplate per Name eingebaut; wiederholbar/sortierbar; Studio-Assets vollständig von der Kundenseite getrennt |
| Implementierungssprache | Go |
| Studio-UI | **React + TypeScript + Vite** als eigenständige SPA in `studio/`; `bun` als Paketmanager; `zustand` für Tabs/Dirty-State; der typisierte API-Client wird aus `openapi/admin-v1.yaml` generiert (`openapi-typescript`). Die server-seitigen Studio-Seiten (html/template) wurden entfernt; die Site rendert weiter server-seitig |
| Studio-Auslieferung | `studio/dist/` als Ordner im Image (`TONKAGO_ADMIN_DIST_DIR`), nicht per `embed` — Studio-Updates erfordern ein neues Image oder einen dist-Mount (dev: `docker-compose.studio-dist.yml`), aber kein Go-Binary-Wachstum |
| Template-Helfer | Methoden des Render-Kontexts statt globaler `FuncMap` (§6.3) |
| Datenzugriff | `pgx` + `sqlc`, Migrationen mit `goose` |
| Sessions | `scs` mit `pgxstore`; Cookie enthält nur die Session-ID (serverseitiger Store), eigene CSRF-Prüfung in konstanter Zeit |
| Config | `koanf`: Env mit Präfix `TONKAGO_`, optional `tonkago.toml` (M0) |
| CLI | Standardbibliothek `flag` mit Subcommand-Switch (M0) |
| Plugin-Technik | Go-Paket `plugin` ausgeschlossen (§1) |

---

## 18. Roadmap

**Phase 1: Fundament** (abgeschlossen)
- [x] Migrationen, Datenbankanbindung, Konfiguration, Logging
- [x] Benutzer, Rollen, Berechtigungslogik, Login/Logout, Session, CSRF
- [x] CLI `user create|reset-password|list`, `migrate`, `cache clear`
- [x] Dockerfile, Compose, Helm-Chart, CI mit Schwachstellenprüfung
- [ ] Audit-Log-Grundlage

**Phase 2: Datenobjekte**
- [x] Klassendefinitionen (Validierung, Editor)
- [x] Objektbaum, Validierung über das fields-Schema
- [x] Beziehungen, Versionen (Speichern/Publish/Restore/Aufräumen)
- [x] Studio-Ablösung React: `openapi/admin-v1.yaml` → JSON-API `/admin/api/v1` →
      SPA (bun/Vite/SCSS/zustand) → Baum + Multi-Tab-Studio →
      server-seitige Studio-Seiten entfernt → Docker/CI mit `dist/`

**Phase 3: Assets**
- [x] Upload, Ordnerbaum, Listen-Übersichten, Storage-Abstraktion
- [x] Metadaten: Alt-Text/Titel pro Sprache, Copyright, SEO-Texte
- [x] Thumbnails mit **Fokuspunkt** pro Bild (Ausschnitt um den gesetzten Punkt) und Transformationsketten
- [x] Direkte Bildbearbeitung im Studio (Zuschneiden/Drehen, neue Version statt Datei-Überschreibung)
- [ ] Verwendungsnachweis
- [ ] Interne Suche über den Asset-Baum (Name, Metadaten)

**Phase 4: Dokumente und Inline-Editing**
- [x] Dokumentenbaum, Templates, Editables (input, wysiwyg, image, link, block)
- [x] **Bricks als eigene Erweiterungen:** Ordner-Bricks deklarativ
      (Template + Daten + optional Settings/Felder), im Seitentemplate
      per Name eingebaut; wiederholbar und sortierbar. Studio-CSS/JS
      bleibt komplett getrennt von der Kundenseite
- [x] Edit-Modus im Renderer, Editoren im TonkaGo-Studio, Entwürfe, Veröffentlichen
- [x] Frontend-Auslieferung mit SSR-Cache

**Phase 4b: Klassen-Werkzeuge**
- [x] Klassen-Export/Import als JSON-Paket (Definition + Feldtypen), inkl.
      Warnung bei Typkonflikten

**Phase 5: Mehrsprachigkeit, SEO, Navigation**
- [x] Sprachen, Übersetzungsgruppen, Sprachumschalter
- [x] SEO-Felder pro Dokument (Title, Description, Canonical, Robots, OG-Bild)
- [x] Navigation, Breadcrumbs, Statische Übersetzungstexte
- [ ] `hreflang`, Sitemap, robots.txt, Redirects aus dem Studio (Redirects existieren server-seitig)

**Phase 6: Feinschliff (laufend)**
- [ ] Interne Suche (Dokumente/Objekte: OpenSearch-Qualität), Backups,
      Metriken, Performance, Sicherheits-Review, Dokumentation

---

## 19. Arbeitsregeln für KI-gestützte Entwicklung

Diese Regeln gelten für jeden Prompt/jede Session:

1. **Erst lesen, dann schreiben.** Vor jeder Änderung relevante Dateien und dieses Dokument lesen.
2. **Kleine vertikale Scheiben.** Ein Feature komplett (Migration → sqlc-Query → Repository → Service → Handler → Template → Test), nicht ganze Module auf einmal.
3. **Schichtenregeln einhalten** (Abschnitt 3 und 4). Kein SQL außerhalb von `internal/store`, keine Logik in Handlern, keine Projektimporte in `internal/core`.
4. **Keine neuen Abhängigkeiten ohne Rückfrage.** Wenn ein Modul nötig ist, Begründung und Alternativen nennen. Die Standardbibliothek hat Vorrang.
5. **Datenmodell-Änderungen nur per neuer Migration** und nur nach Abstimmung. Bestehende Migrationen nie bearbeiten. Nach SQL-Änderungen `sqlc generate` ausführen und den generierten Code mit einchecken.
6. **Kein `panic` im Produktivcode** (außer bei Initialisierung mit klarer Begründung). Fehler werden mit `fmt.Errorf("…: %w", err)` umhüllt, erwartbare Fälle als Sentinel-/Typfehler im `core` modelliert, Fehler nie verschluckt.
7. **Jeder Endpunkt und Service bekommt Tests**, inklusive Rechte-Fall (erlaubt/verboten), tabellengetrieben wo sinnvoll.
8. **Vor dem Abschluss immer ausführen:** `gofmt -l .`, `go vet ./...`, `golangci-lint run`, `go test -race ./...`.
9. **Sicherheitsrelevantes** (Auth, Sessions, Uploads, Rich-Text, SQL, `template.HTML`) wird besonders sorgfältig umgesetzt und im Pull Request explizit erwähnt.
10. **Unklarheiten benennen, nicht raten.** Bei Konflikt mit diesem Dokument zuerst nachfragen.
11. **Namen:** Code, Bezeichner und Commit-Nachrichten auf Englisch, Dokumentation und Benutzeroberfläche zweisprachig (Deutsch/Englisch).
12. **Keine Geheimnisse** (Passwörter, Schlüssel, Tokens) in Code, Tests, Logs oder Beispielen.
13. **Go-Konventionen:** `context.Context` als erster Parameter bei I/O, Interfaces dort definieren wo sie benutzt werden, Abhängigkeiten per Konstruktor, keine globalen veränderbaren Zustände, keine `init()`-Magie, Goroutinen immer mit klarem Ende (Kontext/`errgroup`).
14. **Verhalten dokumentieren:** Verhaltensänderungen und bewusste Abweichungen werden zuerst in diesem Dokument festgehalten, dann im Code umgesetzt.

---

## 20. Glossar

| Begriff | Bedeutung |
|---|---|
| TonkaGo-Studio | React-SPA unter `/admin` (Baum links, Multi-Tab-Workspace rechts); kommuniziert ausschließlich mit `/admin/api/v1` |
| Tab | Im Studio geöffnete Bearbeitungseinheit; ungespeicherte Änderungen blockieren das Schließen (dirty-Flag) |
| Dokument | Seite im Dokumentenbaum, hat Template, Editables, SEO- und Navigationsdaten |
| Editable | Im Template deklarierte, vom Redakteur bearbeitbare Stelle |
| Asset | Hochgeladene Datei (Bild, PDF, …) im Asset-Baum |
| Datenobjekt | Strukturierter Datensatz einer frei definierten Klasse |
| Klasse | Felddefinition für Datenobjekte, als JSON gespeichert |
| Workspace | Rechteregel pro Rolle, Elementtyp und Pfadpräfix |
| Entwurf | Autosave-Stand eines Benutzers in `version_drafts`, nicht Teil der Versionshistorie (§5.7) |
| Snippet | Wiederverwendbares Dokument (z. B. Footer), in Seiten eingebunden |
| Render-Kontext | Objekt, das beim Site-Rendern als `.` im Template liegt und die Helfer (`.Editable`, `.T`, …) bereitstellt |
