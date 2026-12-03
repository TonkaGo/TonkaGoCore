# Patina – Architektur

> Status: Entwurf v0.1 (Arbeitstitel „Patina", früher „RustPIM")
> Zweck: Dieses Dokument ist die verbindliche Leitplanke für Entwicklung und KI-Unterstützung.
> Bei Konflikten zwischen Code und diesem Dokument wird zuerst das Dokument bewusst geändert, dann der Code.

---

## 1. Vision und Scope

Patina ist ein selbst gehostetes, in Rust geschriebenes CMS, das sich am Aufbau von ReferenceCMS orientiert:

- **Dokumente (Pages)** in einem Baum, mit Inline-Bearbeitung direkt in der gerenderten Seite
- **Assets** (Dateien, Bilder) mit Ordnerstruktur, Metadaten und Thumbnails
- **Datenobjekte** mit frei definierbaren Klassen (Felddefinitionen)
- **Benutzer- und Rollenverwaltung** mit Rechten pro Funktion und pro Pfad
- **Mehrsprachigkeit** (Übersetzung von Dokumenten und Objekten, Texte)
- **SEO** (Meta, Open Graph, Sitemap, Redirects)
- **Navigation** (aus dem Dokumentenbaum generiert)

### Nicht-Ziele (vorerst)

Bewusst nicht Teil von v1, um den Scope klein zu halten:

- Kein Plugin-/Bundle-System zur Laufzeit (Erweiterbarkeit wird aber vorbereitet, siehe unten)
- Kein E-Commerce, kein Workflow-Engine, keine Produktvarianten
- Kein Page-Builder mit Drag-and-drop-Layouts außerhalb definierter Editables
- Keine Multi-Mandanten-Fähigkeit (eine Instanz = eine Site-Gruppe)
- Kein GraphQL (REST/JSON reicht)

### Erweiterbarkeit (Vorbereitung für später)

Plugins und Erweiterungen sind **nach v1** geplant. Damit sie ohne Umbau
möglich werden, gelten schon jetzt diese Leitlinien:

- Stabile Traits an den Schichtgrenzen (Repositories, Storage, Renderer, Hooks)
  statt konkreter Typen.
- Ein Service-Hook-/Event-Bus (z. B. `before_save`, `after_publish`) als
  definierter Erweiterungspunkt; Handler bleiben frei von Logik.
- Versionierte Admin-API (`/admin/api/v1`), damit Erweiterungen dagegen
  entwickeln können.
- Der konkrete Plugin-Mechanismus (dynamische Bibliotheken, WASM oder
  Subprozess) wird erst nach v1 entschieden (siehe §17).

### Leitprinzipien

1. **Einfach vor flexibel.** Lieber ein Feature weniger, dafür sauber.
2. **Typsicherheit, wo es das Datenmodell stabil hält**, Flexibilität (JSONB), wo Inhalte variabel sind.
3. **Ein Binary, eine Datenbank.** Betrieb per Docker Compose, keine Pflicht-Zusatzdienste.
4. **Server-Side-Rendering zuerst.** JavaScript nur dort, wo es echten Nutzen bringt (Editor, Baum, Upload).
5. **Sicherheit ist Standard**, nicht Zusatz (siehe Abschnitt 13).

---

## 2. Technologie-Stack

| Bereich | Wahl | Anmerkung |
|---|---|---|
| Sprache | Rust (stable) | Edition aktuell, `cargo clippy` + `cargo fmt` sind Pflicht |
| Async-Runtime | Tokio | |
| Web-Framework | Axum | Tower-Middleware für Sessions, Tracing, Rate-Limits |
| Datenbank | PostgreSQL | JSONB, Volltext, optional `ltree` |
| DB-Zugriff | SQLx | Laufzeit-Queries (`query`/`query_as`); compile-time `query!` + `.sqlx`-Cache als Härtung später, Migrationen via `sqlx migrate` |
| Frontend-Templates | Tera | Zur Laufzeit ladbar, damit Templates ohne Neukompilierung änderbar sind |
| Admin-Templates | Tera | Einheitlich mit Frontend (entschieden, §17) |
| Admin-UI | HTMX + Alpine.js | Wenig JS, SSR-Partials für Baum, Formulare, Listen |
| Rich-Text-Editor | TipTap (JS) | Läuft im Browser, nicht selbst gebaut |
| Passwörter | `argon2` | |
| Sessions | `tower-sessions` mit Postgres-Store | Cookie: HttpOnly, Secure, SameSite=Lax |
| HTML-Bereinigung | `ammonia` | Für gespeicherten Rich-Text |
| Bilder | `image` + `fast_image_resize` | Thumbnails, später WebP/AVIF |
| Datei-Speicher | `opendal` | Abstraktion über lokal und S3-kompatibel |
| Serialisierung | `serde`, `serde_json` | |
| Validierung | `validator` | |
| Fehler | `thiserror` (Bibliotheken), `anyhow` (Binary/CLI) | |
| Logging | `tracing`, `tracing-subscriber` | |
| Config | `config` oder `figment`, Umgebungsvariablen | 12-Factor |
| Tests | `#[sqlx::test]`, `insta` (Snapshots für HTML), `tokio::test` | |

Konkrete Versionen werden beim Anlegen per `cargo add` bestimmt und im `Cargo.lock` fixiert. Sie stehen bewusst nicht in diesem Dokument.

---

## 3. Workspace-Struktur

```
patina/
├── Cargo.toml                # Workspace
├── ARCHITECTURE.md
├── docker-compose.yml
├── migrations/               # SQLx-Migrationen (nur vorwärts, nummeriert)
├── templates/
│   ├── site/                 # Frontend-Templates (Tera)
│   └── admin/                # Admin-Templates
├── static/
│   ├── admin/                # htmx, alpine, tiptap-Bundle, editor.js, CSS
│   └── site/
├── crates/
│   ├── patina-core/          # Domänentypen, Traits, Fehler, Berechtigungslogik (kein I/O)
│   ├── patina-db/            # Repositories (SQLx), alle SQL-Statements
│   ├── patina-app/           # Services / Use-Cases, orchestriert Repos + Storage + Rechte
│   ├── patina-render/        # Tera-Setup, Editables, Navigation, SEO-Helfer
│   ├── patina-web/           # Axum: Frontend-Routing und Auslieferung
│   ├── patina-admin/         # Axum: Admin-UI und Admin-API
│   └── patina-cli/           # Binary: serve, migrate, create-user, reindex ...
└── tests/                    # Integrationstests über mehrere Crates
```

### Abhängigkeitsregeln (strikt)

```
patina-core   ←  patina-db
patina-core   ←  patina-app  ←  patina-render
patina-app    ←  patina-web
patina-app    ←  patina-admin
patina-cli    →  alle
```

- `patina-core` hat **keine** Abhängigkeit zu SQLx, Axum oder Tera.
- SQL steht **nur** in `patina-db`.
- Handler in `patina-web`/`patina-admin` enthalten **keine Geschäftslogik**, sie rufen Services auf.
- Rechteprüfung passiert **im Service**, nicht im Handler.

---

## 4. Schichtenmodell

```
HTTP-Handler  →  Service (patina-app)  →  Repository (patina-db)  →  PostgreSQL
                     ↓
                 Storage (opendal)
```

- **Handler:** Request parsen, `CurrentUser` extrahieren, Service aufrufen, Response bauen.
- **Service:** Rechte prüfen, Validierung, Transaktionsgrenzen, Versionierung, Events.
- **Repository:** Reine Datenzugriffe, gibt Domänentypen zurück, keine Rechte.
- **Transaktionen:** Services öffnen sie, Repositories bekommen `&mut Transaction` bzw. einen Executor.

Alle Services sind über einen `AppState` (mit `Arc`) erreichbar. Kein globaler veränderbarer Zustand.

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

-- Rechte pro Elementtyp und Pfad (analog zu ReferenceCMS-Workspaces)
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

**Berechtigungsauflösung (in `patina-core`, rein funktional, vollständig getestet):**

1. `is_admin = true` → alles erlaubt.
2. Globale Rechte: Vereinigung aller `role_permissions` der Rollen des Users.
3. Elementrechte: Alle `role_workspaces` des passenden `element_type`, deren `path_prefix` ein Präfix des Elementpfads ist. Der **spezifischste** (längste) Präfix gewinnt **pro Rolle**; zwischen mehreren Rollen gilt die **Vereinigung** (ein Recht, das irgendeine Rolle gewährt, gilt).
4. Kein passender Eintrag → verboten (Default Deny).

### 5.2 Sprachen

```sql
CREATE TABLE languages (
  code       TEXT PRIMARY KEY,        -- 'de', 'en', 'fr' ...
  name       TEXT NOT NULL,
  is_default BOOLEAN NOT NULL DEFAULT FALSE,
  active     BOOLEAN NOT NULL DEFAULT TRUE,
  fallback   TEXT REFERENCES languages(code)
);
```

### 5.3 Dokumente

```sql
CREATE TABLE documents (
  id                   BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
  parent_id            BIGINT REFERENCES documents(id),
  key                  TEXT NOT NULL,                 -- URL-Segment
  path                 TEXT NOT NULL UNIQUE,          -- '/de/ueber-uns'
  type                 TEXT NOT NULL CHECK (type IN ('page','snippet','link','folder')),
  template             TEXT,                          -- z. B. 'site/pages/default.html'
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

Thumbnail-Konfigurationen (Name, Breite/Höhe, Modus, Format, Qualität) liegen in einer Tabelle `thumbnail_configs`. Erzeugte Thumbnails werden bei Bedarf generiert und im Storage gecacht.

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

### 5.6 Versionen, Übersetzungstexte, Redirects, Audit

```sql
CREATE TABLE versions (
  id           BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
  element_type TEXT   NOT NULL,                       -- 'document','object','asset'
  element_id   BIGINT NOT NULL,
  user_id      BIGINT REFERENCES users(id),
  is_draft     BOOLEAN NOT NULL DEFAULT FALSE,
  snapshot     JSONB  NOT NULL,                       -- kompletter Stand (Felder + Editables)
  note         TEXT,
  created_at   TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX versions_element ON versions (element_type, element_id, created_at DESC);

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

---

## 6. Dokumente, Templates und Editables

### 6.1 Prinzip

Wie bei ReferenceCMS **deklariert das Template**, welche Stellen editierbar sind. Der Entwickler legt Templates an, Redakteure füllen die Editables.

```html
{# templates/site/pages/default.html #}
{% extends "site/layout.html" %}
{% block content %}
  <h1>{{ editable(type="input", name="headline") }}</h1>
  <div class="lead">{{ editable(type="wysiwyg", name="intro") }}</div>
  {{ editable(type="image", name="hero", thumbnail="hero") }}
  {{ editable(type="block", name="sections") }}
{% endblock %}
```

### 6.2 Editable-Typen (v1)

`input`, `textarea`, `wysiwyg`, `checkbox`, `select`, `image`, `link`, `relation` (zu Dokument/Asset/Objekt), `block` (wiederholbare Gruppe).
Weitere (Areablock, Video, Tabelle) kommen später.

### 6.3 Umsetzung im Renderer

- `editable(...)` ist eine in Tera registrierte Funktion in `patina-render`.
- Der Render-Kontext kennt den **Modus**: `Live` oder `Edit`.
  - **Live:** gibt den gespeicherten Wert als sicheres HTML aus (Rich-Text ist bereits bereinigt).
  - **Edit:** gibt ein Wrapper-Element mit Datenattributen aus, z. B.
    `<div data-patina-editable data-name="headline" data-type="input">…Wert…</div>`
- Editables in `block`-Wiederholungen bekommen hierarchische Namen (`sections:0.title`).
- Der Renderer sammelt während des Renderns, welche Editables das Template tatsächlich verwendet. Das ist die Grundlage für „unbenutzte Editables aufräumen".

### 6.4 Inline-Bearbeitung (Ablauf)

1. Admin klickt ein Dokument im Baum → Admin-UI lädt einen **iframe** mit `GET /__patina/edit/{document_id}`.
2. Dieser Endpunkt erfordert eine gültige Admin-Session und `can_view`; er rendert die Seite im **Edit-Modus** und bindet `editor.js` ein.
3. `editor.js` initialisiert pro `data-patina-editable` den passenden Editor (contenteditable, TipTap, Bild-Auswahldialog, …).
4. Änderungen werden **im Browser gesammelt**. Autosave sendet periodisch einen **Entwurf** (`PUT /admin/api/v1/documents/{id}/draft`) → gespeichert als `versions.is_draft = true`.
5. **Speichern/Veröffentlichen** (`POST …/publish`) schreibt den Entwurf nach `document_editables`, setzt `published`, legt eine Version an, invalidiert den Cache.
6. Die Live-Seite zeigt immer nur veröffentlichte Inhalte aus `document_editables`.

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
  ]
}
```

- **Feldtypen v1:** `input`, `textarea`, `wysiwyg`, `number`, `checkbox`, `date`, `select`, `multiselect`, `asset`, `assets`, `relation`, `relations`.
- **Lokalisierte Felder** werden in `objects.data` verschachtelt gespeichert: `{"title": {"de": "…", "en": "…"}}`.
- **Validierung** erfolgt serverseitig anhand der Klassendefinition (`patina-core::schema`), nie nur im Browser.
- **Klassenänderungen:** Neue Felder sind unkritisch. Entfernen/Typwechsel brauchen ein Migrationswerkzeug (CLI) und eine Warnung in der UI.
- **Beziehungen** werden zusätzlich in `relations` gespiegelt (beim Speichern synchron aktualisiert).
- **Abfrage im Template/Code:** Ein `ObjectQuery`-Builder (Klasse, Pfad, Bedingungen auf JSONB, Sortierung, Limit), kein rohes SQL im Template.

---

## 8. Assets

- **Upload:** Multipart, Größenlimit konfigurierbar, Streaming in den Storage (kein komplettes Laden in den RAM).
- **Validierung:** MIME-Typ per Inhaltserkennung (`infer`), nicht per Dateiendung. Erlaubnisliste konfigurierbar.
- **Speicherung:** Dateien liegen unter `storage_key` (z. B. `ab/cd/<sha256>.<ext>`), der logische Pfad ist nur Datenbank-Sache. Umbenennen/Verschieben berührt den Storage nicht.
- **Metadaten:** Bildgröße, EXIF-Auszug, pro Sprache Alt-Text/Titel, Copyright.
- **Thumbnails:** On-demand unter `/thumb/{config}/{asset_id}/{filename}`, gecacht im Storage. Konfigurationen in `thumbnail_configs`.
- **Auslieferung:** Über den Anwendungsserver mit korrekten Cache-Headern (ETag, `Cache-Control`). Optional später Auslieferung direkt über den Reverse Proxy oder CDN.
- **Verwendungsnachweis:** Über die `relations`-Tabelle („wo wird dieses Asset verwendet?"). Löschen eines verwendeten Assets wird blockiert oder explizit bestätigt.
- **SVG:** Nur mit Bereinigung (Skripte entfernen) oder ausgeschlossen.

---

## 9. Mehrsprachigkeit

- **Sprachen** sind konfigurierte Datensätze (`languages`) mit Standardsprache und optionalem Fallback.
- **Dokumente:** Jede Sprachversion ist ein eigenes Dokument im Baum (z. B. `/de/...`, `/en/...`). Verbundene Versionen teilen eine `translation_group_id`. Daraus entstehen `hreflang`-Links und der Sprachumschalter.
- **Objekte/Assets-Metadaten:** Lokalisierte Felder im JSON (siehe 7).
- **Statische Texte:** Tabelle `translations`, im Template via `{{ t(key="footer.imprint") }}` mit Fallback auf die Standardsprache.
- **Admin-Oberfläche:** Sprache pro User (`users.language`); UI-Texte in Sprachdateien (`fluent` oder einfache TOML/JSON-Dateien).
- **Sprachermittlung im Frontend:** Aus dem Pfadpräfix, nie aus `Accept-Language` allein. Die Startseite `/` darf per Header zur passenden Sprache weiterleiten.

---

## 10. SEO

- Pro Dokument: Titel, Description, Canonical, Robots, Open-Graph-Bild.
- Renderer erzeugt ein `<head>`-Fragment (`{{ seo_head() }}`) mit Title, Meta, Canonical, Open Graph, Twitter Card, `hreflang`-Alternates.
- **Sitemap:** `/sitemap.xml` aus allen veröffentlichten, indexierbaren Dokumenten (mit `lastmod`, Sprachalternativen). Bei großen Mengen als Sitemap-Index.
- **robots.txt:** Aus der Konfiguration generiert.
- **Redirects:** Tabelle `redirects`, geprüft **vor** der Dokumentauflösung. Automatischer Redirect-Eintrag beim Umbenennen/Verschieben eines veröffentlichten Dokuments.
- **Strukturierte Daten (JSON-LD):** Später, über Template-Helfer.

---

## 11. Navigation

- Die Navigation wird **aus dem Dokumentenbaum** erzeugt, nicht separat gepflegt.
- Relevante Felder pro Dokument: `nav_name`, `nav_title`, `nav_hidden`, `nav_target`, `sort_index`.
- Template-Helfer: `{{ navigation(root="/de", depth=2, active=current.path) }}` liefert einen Baum (Struktur), das Markup bleibt im Template. Zusätzlich `breadcrumbs()`.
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
  7. Tera rendern (Live-Modus)
  8. Antwort mit Cache-Headern
```

- **Caching:** In-Memory-Cache (z. B. `moka`) für Dokumente, Navigation, Übersetzungstexte; Invalidierung bei Publish/Move/Delete. Optional später ein Voll-Seiten-Cache.
- **Fehlerseiten:** 404/500 sind Dokumente vom Typ `snippet` oder Templates, pro Sprache konfigurierbar.

---

## 13. Sicherheit

- **Passwörter:** Argon2id, Parameter konfigurierbar. Kein Klartext, nirgends.
- **Sessions:** Serverseitig gespeichert, Cookie `HttpOnly; Secure; SameSite=Lax`. Session-Rotation beim Login. Idle- und absolutes Timeout.
- **CSRF:** Token bei allen zustandsändernden Admin-Requests (HTMX-Header + Formularfeld).
- **Login-Schutz:** Rate-Limit pro IP und pro Benutzername (`tower-governor` o. ä.), generische Fehlermeldung, Audit-Log.
- **Optional später:** TOTP-Zwei-Faktor-Authentifizierung.
- **Rich-Text:** Beim **Speichern** mit `ammonia` bereinigen (Erlaubnisliste von Tags/Attributen/Protokollen), nicht erst bei der Ausgabe.
- **Tera-Autoescaping** ist aktiv. `|safe` nur für bereits bereinigtes HTML.
- **Uploads:** Inhaltsbasierte Typprüfung, Größenlimit, zufällige Storage-Keys, **keine** vom Benutzer kontrollierten Dateipfade im Dateisystem (Path-Traversal ausschließen).
- **Auslieferung von Uploads:** `X-Content-Type-Options: nosniff`, passende `Content-Disposition` für nicht-darstellbare Typen.
- **Header:** CSP (restriktiv, Editor-iframe ausgenommen und gesondert abgesichert), `X-Frame-Options`/`frame-ancestors` nur für die Admin-Origin erlaubt, HSTS (am Reverse Proxy), `Referrer-Policy`.
- **SQL:** Ausschließlich parametrisierte Queries über SQLx. Kein String-Bauen mit Benutzereingaben (auch nicht für `ORDER BY`; dort Erlaubnisliste).
- **Autorisierung:** Default Deny, geprüft im Service, mit Tests für jede Rechtekombination.
- **Secrets:** Nur über Umgebungsvariablen/Secret-Dateien, nie im Repository.
- **Audit-Log:** Login, Fehlversuche, Publish, Löschen, Rechteänderungen.

---

## 14. API- und Routen-Konventionen

- **Frontend:** `/{pfad…}` (Catch-All, löst Dokumente auf), `/thumb/…`, `/sitemap.xml`, `/robots.txt`
- **Admin-UI (HTML/HTMX):** `/admin/…`
- **Admin-API (JSON):** `/admin/api/v1/…`, versioniert
- **Editor-Iframe:** `/__patina/edit/{id}`
- Ressourcen im Plural, JSON im `snake_case`.
- **Fehlerformat (JSON):**
  ```json
  { "error": { "code": "validation_failed", "message": "…", "fields": { "title": ["required"] } } }
  ```
- HTTP-Status korrekt nutzen: 400 Validierung, 401 nicht eingeloggt, 403 keine Berechtigung, 404, 409 Konflikt (z. B. Schlüssel existiert), 422 semantisch ungültig.
- **Optimistic Locking:** Bearbeitbare Elemente liefern ein `updated_at`/Versionsfeld; Speichern mit veraltetem Stand → 409.
- **Paginierung:** Cursor- oder Offset-basiert, Standardlimit, Maximum erzwungen.

---

## 15. Konfiguration, Betrieb, Deployment

- **Konfiguration:** Umgebungsvariablen mit Präfix `PATINA_` (z. B. `PATINA_DATABASE_URL`, `PATINA_DATA_DIR`, `PATINA_SESSION_SECRET`). Optionale Datei `patina.toml` für Nicht-Geheimes.
- **Docker:** Mehrstufiges Image (Build → schlankes Runtime-Image), Container läuft als Nicht-Root-User. `docker-compose.yml` mit `patina` + `postgres`; Volumes für Datenbank und Assets (oder S3-Konfiguration).
- **Reverse Proxy:** TLS-Terminierung außerhalb der Anwendung. Anwendung vertraut `X-Forwarded-*` nur von konfigurierten Proxys.
- **Migrationen:** Beim Start optional (`patina migrate` oder Flag). Nur vorwärts, nie bestehende Migrationen ändern.
- **Health:** `/healthz` (Prozess), `/readyz` (Datenbank erreichbar).
- **Backups:** Datenbank-Dump plus Asset-Storage. Ein dokumentiertes Wiederherstellungsverfahren gehört zu v1.
- **Observability:** `tracing` mit strukturierten Logs, Request-ID pro Anfrage, optional Metriken (Prometheus).
- **CLI:** `patina serve`, `patina migrate`, `patina user create|reset-password`, `patina reindex`, `patina cache clear`.

### 15.1 Trennung von Anwendung, Templates und Erweiterungen

Damit Updates und spätere Migrationen sauber bleiben, sind **Code** und
**veränderliche Daten** strikt getrennt:

- **Anwendung (Image):** unveränderlicher Code, inklusive mitgelieferter
  Standard-Templates (`/app/templates`). Das Image kann read-only laufen.
- **Daten (`PATINA_DATA_DIR`, Standard `/data`):** persistente Volumes mit
  `storage/` (Assets), `templates/` (überschreibbare Templates),
  `static/` (eigene Assets) und `extensions/` (Erweiterungen/Plugins, nach v1).
- **Template-Auflösung:** Zuerst Standard-Templates aus dem Image, dann
  Nutzer-Templates aus `data/templates` mit gleichem Namen (überschreiben).
  Nutzer-Templates werden nie durch ein Update überschrieben.
- **Erweiterungen:** liegen ausschließlich in `data/extensions`, nicht im
  Image. Der Plugin-Mechanismus wird nach v1 entschieden (§17), die
  Verzeichnis- und API-Trennung steht aber schon.
- **Updates:** neues Image ausrollen → `patina migrate` (eingebettet) →
  Nutzerdaten und Templates bleiben unangetastet; Rollback über Image-Tag.

---

## 16. Teststrategie

- **Unit-Tests:** Vor allem in `patina-core` (Berechtigungsauflösung, Schema-Validierung, Pfadlogik). Hohe Abdeckung hier ist Pflicht.
- **Repository-Tests:** `#[sqlx::test]` mit echter Postgres-Instanz pro Test.
- **Service-Tests:** Mit echter Datenbank, inklusive Rechteprüfung (erlaubt/verboten).
- **HTTP-Tests:** Axum-Router direkt mit `tower::ServiceExt::oneshot`, ohne Netzwerk.
- **Template-Snapshots:** `insta` für gerenderte HTML-Ausgaben (Live- und Edit-Modus).
- **Sicherheitstests:** Jeder Endpunkt hat mindestens einen Test „ohne Login → 401" und „ohne Recht → 403".
- **CI:** `cargo fmt --check`, `cargo clippy -- -D warnings`, `cargo test`, `cargo sqlx prepare --check`, `cargo audit`.

---

## 17. Offene Entscheidungen

Diese Punkte sind **bewusst noch offen** und werden vor dem jeweiligen Phasenstart entschieden:

| Thema | Optionen | Entscheidung bis |
|---|---|---|
| Admin-Templates | Askama (typsicher) vs. Tera (einheitlich mit Frontend) | Phase 1 |
| Baum-Komponente im Admin | Eigene HTMX-Lösung vs. kleine JS-Bibliothek | Phase 2 |
| Pfad-Speicherung | `text` + Präfixindex vs. `ltree` | Phase 2 |
| Voll-Seiten-Cache | Anwendung vs. Reverse Proxy | Phase 6 |
| Suche | Postgres-Volltext vs. Meilisearch | Phase 6 |
| Zwei-Faktor-Login | v1 oder später | Phase 1 |
| Block-/Areablock-Konzept | Einfache Blocks vs. verschachtelte Areablocks | Phase 4 |
| Plugin-Mechanismus | Dynamische Bibliotheken vs. WASM vs. Subprozess | nach v1 |

---

## 18. Roadmap

**Phase 0: Entscheidungen und Gerüst (ca. 1 Woche)**
- [ ] Workspace, CI, Docker Compose, Konfiguration, Logging
- [ ] Namen und Verfügbarkeit klären (crates.io, GitHub, Domain)

**Phase 1: Fundament (2–3 Wochen)**
- [ ] Migrationen, Datenbankanbindung, `AppState`
- [ ] Benutzer, Rollen, Berechtigungslogik (`patina-core`), Login/Logout, Session, CSRF
- [ ] CLI `user create`, Audit-Log-Grundlage

**Phase 2: Datenobjekte (3–4 Wochen)**
- [ ] Klassendefinitionen (Editor in der Admin-UI)
- [ ] Objektbaum, Formulare aus der Klassendefinition, Validierung
- [ ] Beziehungen, Versionen

**Phase 3: Assets (ca. 2 Wochen)**
- [ ] Upload, Ordnerbaum, Metadaten, Storage-Abstraktion
- [ ] Thumbnails, Verwendungsnachweis

**Phase 4: Dokumente und Inline-Editing (4–6 Wochen)**
- [ ] Dokumentenbaum, Templates, Editables (input, wysiwyg, image, link, block)
- [ ] Edit-Modus im Renderer, `editor.js`, Entwürfe, Veröffentlichen
- [ ] Frontend-Auslieferung mit Cache

**Phase 5: Mehrsprachigkeit, SEO, Navigation (ca. 3 Wochen)**
- [ ] Sprachen, Übersetzungsgruppen, Sprachumschalter, `hreflang`
- [ ] SEO-Felder, Sitemap, robots.txt, Redirects
- [ ] Navigation, Breadcrumbs, Statische Übersetzungstexte

**Phase 6: Feinschliff (laufend)**
- [ ] Suche, Backups, Metriken, Performance, Sicherheits-Review, Dokumentation

---

## 19. Arbeitsregeln für KI-gestützte Entwicklung

Diese Regeln gelten für jeden Prompt/jede Session:

1. **Erst lesen, dann schreiben.** Vor jeder Änderung relevante Dateien und dieses Dokument lesen.
2. **Kleine vertikale Scheiben.** Ein Feature komplett (Migration → Repository → Service → Handler → Template → Test), nicht ganze Module auf einmal.
3. **Schichtenregeln einhalten** (Abschnitt 3 und 4). Kein SQL außerhalb von `patina-db`, keine Logik in Handlern.
4. **Keine neuen Abhängigkeiten ohne Rückfrage.** Wenn ein Crate nötig ist, Begründung und Alternativen nennen.
5. **Datenmodell-Änderungen nur per neuer Migration** und nur nach Abstimmung. Bestehende Migrationen nie bearbeiten.
6. **Kein `unwrap()`/`expect()` in Produktionscode** (außer bei Initialisierung mit klarer Begründung). Fehler über `thiserror`-Typen.
7. **Jeder Endpunkt und Service bekommt Tests**, inklusive Rechte-Fall (erlaubt/verboten).
8. **Vor dem Abschluss immer ausführen:** `cargo fmt`, `cargo clippy -- -D warnings`, `cargo test`.
9. **Sicherheitsrelevantes** (Auth, Sessions, Uploads, Rich-Text, SQL) wird besonders sorgfältig umgesetzt und im Pull Request explizit erwähnt.
10. **Unklarheiten benennen, nicht raten.** Bei Konflikt mit diesem Dokument zuerst nachfragen.
11. **Namen:** Code, Bezeichner und Commit-Nachrichten auf Englisch, Dokumentation und Benutzeroberfläche zweisprachig (Deutsch/Englisch).
12. **Keine Geheimnisse** (Passwörter, Schlüssel, Tokens) in Code, Tests, Logs oder Beispielen.

---

## 20. Glossar

| Begriff | Bedeutung |
|---|---|
| Dokument | Seite im Dokumentenbaum, hat Template, Editables, SEO- und Navigationsdaten |
| Editable | Im Template deklarierte, vom Redakteur bearbeitbare Stelle |
| Asset | Hochgeladene Datei (Bild, PDF, …) im Asset-Baum |
| Datenobjekt | Strukturierter Datensatz einer frei definierten Klasse |
| Klasse | Felddefinition für Datenobjekte, als JSON gespeichert |
| Workspace | Rechteregel pro Rolle, Elementtyp und Pfadpräfix |
| Entwurf | Gespeicherter, noch nicht veröffentlichter Stand (`versions.is_draft`) |
| Snippet | Wiederverwendbares Dokument (z. B. Footer), in Seiten eingebunden |
