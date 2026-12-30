# TonkaGo architecture

This document governs development of the Go backend and the standalone TonkaGo Studio frontend. If the code conflicts with this document, agree on the architectural change and update this document before changing the implementation.

The schema excerpts illustrate design decisions. Use the [versioned migrations](migrations) to set up a database. See the [documentation index](docs/README.md) for installation and feature guides.

## 1. Goals and scope

TonkaGo is a self-hosted CMS written in Go with TonkaGo Studio:

- **Documents (Pages)** in a tree, with inline editing directly in the rendered page
- **Assets** (files, images) with folder structure, metadata and thumbnails
- **Data objects** with freely definable classes (field definitions)
- **User and role management** with rights per function and per path
- **Multilingualism** (translation of documents and objects, texts)
- **SEO** (Meta, Open Graph, Sitemap, Redirects)
- **Navigation** (generated from the document tree)
- **Versioning** for documents, assets and data objects (version list, comparison, restore, drafts, clean-up), see 5.7

### Non-goals (for now)

Deliberately not part of v1 to keep the scope small:

- No plugin system at runtime: bundles are compiled into the binary (§extensibility); no WASM/subprocess plugin loader
- No e-commerce and no workflow engine; general object inheritance is independent of this and provided for in §7.
- No page builder with drag-and-drop layouts outside defined editables
- No multi-tenant capability (one instance = one site group)
- No GraphQL (REST/JSON is enough)

### Extensibility (§Extensibility)

TonkaGo Core and Studio build the extension machinery (registries, descriptors, bridges); each additional extension does not need a core or studio change afterwards — like other editor plugins in its registries, but without their four registration layers per feature (PHP class → Config-Map → Index adapter →) React-Dynamic type. TonkaGo Cuts that down **A descriptive layer** (JSON/)Go-Descriptors, such as `brick.json`).

**Extension points matrix** (mandatory guardrail):

| Enlargement | Mechanism |
|---|---|
| Bundle (compiled, `WithBundle`) | Manifest + `AdminHandler`, optional interfaces: `HookProvider`, `WorkerProvider`, `PublicRouteProvider`, `MigrationProvider`, `HostAware`, `BrickProvider` (own bricks in the binary; project-`bricks/<key>` overwritten) |
| Host access | `bundle.Host` (public package `bundle`): right-scopedes object reading/writing, `Can`, classes, mails — no `*AppState` |
| Life cycle hooks | `internal/hooks` Registry; `WithHook(...)` and/or `HookProvider`; Events `Kind×Action` (create/save/publish/unpublish/delete/move/rename) |
| Object field types | Public `tonkago.RegisterFieldType` API; descriptor `{name, label, group, editor_kind, requires_options}` over `/admin/api/v1/fieldtypes` |
| Editables/Bricks | Folder bricks declarative (`brick.json`); manifest fields `css`/`scripts` for site assets; Editables registry (descriptive) |
| Studio | Descriptor-driven widgets, iframe pages with the `postMessage` bridge and trusted native modules using the Studio SDK |

**Hook semantics:** `Before*` hooks run synchronously in registry sequence; the first error stops the mutation (`func(ctx, Event) error` — no exception cancel as in Editor). `After*` hooks are best-effort; errors are logged and do not affect the completed mutation. The order is deterministic (registration order, duplicate names rejected). The Studio SSE hub (`internal/events`) remains separated. Version recovery counts as `save`, Trash restore as `create`; System actions carry `UserID 0`.

** Security status of bundle admin routes:** Session check (`GetInt64` user ID), CSRF obligation for all non-reading methods (`X-CSRF-Token`) and Manifest-`Permissions` (global role rights) before each trader call.

**Native Studio modules (D4).** Trusted bundles may register native tabs, actions and widgets through the existing Studio SDK when descriptors or iframe pages cannot provide the integration. The host supplies React and an independently versioned `sdk.ui` component catalog. Studio owns the components. Bundles own their views, translations and server logic. Existing SDK v1 modules and iframe pages remain supported. A native module executes in the Studio origin. Treat it as trusted application code and enforce permissions, workspace boundaries and site scope on the server.

The Go package `plugin` remains excluded (only Linux/macOS, exactly the same toolchain, not compatible with static binary).

### Guiding principles

1. **Simply before flexible.** Better one feature less, but clean.
2. **Type security where it keeps the data model stable**, flexibility (JSONB), where content is variable.
3. **A Binary, a database.** Operation via Docker Compose, no mandatory additional services.
4. **Server side rendering for the site, TonkaGo Studio for the backend.** Public documents render the Go application server-side; the Studio (Admin) is a standalone React SPA that communicates exclusively via the JSON API.
5. **Security is standard**, not addition (see Section 13).
6. **Static Binary.** Build with `CGO_ENABLED=0`; dependencies that force cgo require a conscious decision (§17).

---

## 2. Technology stack

| Area | Elections | Note: |
|---|---|---|
| Language | Go (current stable version) | Version fixed in `go.mod`; `gofmt`, `go vet` and `golangci-lint` are mandatory |
| HTTP router | `chi` | Middleware stack for sessions, logging, rate limits, request ID |
| Database | PostgreSQL | JSONB, full text, optional `ltree` |
| DB drivers | `pgx` v5 (`pgxpool`) | |
| Queries | `sqlc` | SQL is in `internal/store/queries/`, generated code is checked in; `sqlc diff` in CI |
| Migrations | `goose` | Embedded by `embed`, only forward, see §15 |
| Front-end templates | `html/template` | Loadable at runtime (override from `data/templates`), context-dependent autoescaping |
| Admin templates | – | The studio is a SPA and renders client-side; `html/template` remains only for the site (§6) |
| Admin UI | React + TypeScript + Vite | SPA in `TonkaGoStudio/`; `bun` as package manager, `zustand` for tabs/state; communication exclusively via `/admin/api/v1` (§14) |
| API types | `openapi/admin-v1.yaml` + `openapi-typescript` | The typed client is generated from the specification |
| Rich text editor | TipTap (JS) | Runs in studio (browser), not self-built |
| Password | `golang.org/x/crypto/argon2` (Argon2id) | PHC hash format; the parameters are in the hash and are thus preserved |
| Sessions | `scs` with `pgxstore` | Cookie: HttpOnly, Secure, SameSite=Lax |
| CSRF | Own small implementation | Token per session, header + form field |
| HTML cleanup | `bluemonday` | For stored rich text |
| Pictures | `imaging` / `golang.org/x/image` (pure Go) | Thumbnails; libvips (cgo) only after decision, §17 |
| MIME detection | `mimetype` | Content based, not by file extension |
| File memory | Own `Storage` interface | Local implementation first, S3-compatible (`aws-sdk-go-v2`) later |
| Serialisation | `encoding/json` | |
| Validation | Own schema validation in `core`, `validator` for simple inputs | |
| Error | Standard library (`errors`, `fmt.Errorf` with `%w`) | Sentinel and Type Defects in the `core` |
| Logging | `log/slog` | Structured, request ID per request |
| Caches | In-memory (e.g. `otter` or `ristretto`) | Documents, navigation, translation texts |
| Rate limitation | `httprate` (chi) | Login per IP and per username |
| Config | `knadh/koanf` | Env with prefix `TONKAGO_` + optional `tonkago.toml` (M0 decided, §17), 12-factor |
| CLI | Standard library (`flag`) | Subcommand switch, decided in M0 (§17) |
| Tests | `testing`, table-driven tests, fixed test postgres (script locally, service containers in CI, no test containers) | API testing per endpoint; Golden Files for site HTML only |

Concrete versions are created by `go get` determined and in `go.mod`/`go.sum` They are deliberately not in this document.

---

## 3. Project structure

TonkaGo is editor-like in **Bundles**: the **Core Package** (this Repo, Go module `github.com/TonkaGo/TonkaGoCore` — Clients require it as a dependency), the **TonkaGo-Studio** (React-SPA, in the separate TonkaGoStudio repository, in image as `admin-dist`) and **Extensions** (Bricks `TonkaGo/TonkaGoBricks`, Editables, Themes — project-specific). The customer project starts with `TonkaGo/skeleton`: `cmd/tonkago/main.go` bootstrapt `tonkago.Run`, the theme is under `templates/`, the Data-Dir is `var/` (`TONKAGO_DATA_DIR`, editor-like).

Page controllers are registered for a template path at startup with `WithDocumentController`. GET and Studio preview receive document-related data under `.Controller`; the preview is set to `Preview`. The public renderer resolves the effective page and form controllers per site and published document before cache lookup. Matching controllers, form bricks and rendered brick actions keep that page dynamic with a default of `no-store`. Unrelated pages remain eligible for caching. Reading object helpers return only published objects. Optionally registered form controllers receive POSTs only after checking a browser-bound CSRF token and a database-based rate limit. The preview does not trigger form actions. Form helpers can create validated unpublished objects as a system; the version history distinguishes system actions from user actions and unknown authors. Form controllers can release published email documents to explicit recipients with template data (`.Data`)
Send; the email log identifies system actions; a debug recipient replaces the actual recipients; missing SMTP confirmation or failed log after acceptance is considered unclear; a repetition can create duplicates; object and mail actions are not transactionally linked.

**Newsletters and consents** belong to Bundle TonkaGoNewsletter (consent per site and address, double opt-in, persistent queue with frozen mails, schedule, throttling). The Core provides only general components: rendering email documents, sending and logging individual mails, reading objects with rights, cron jobs, events (`bundle/hosts.go`). The first `newsletter_*` tables still come from core migrations, changes to them are in the bundle. The mails contain personal content and must be protected and stored accordingly.

```
tonkago/                          # Core repo (= Go module)
├── go.mod
├── embed.go                      # Package tonkago: exported embedded file systems (see below)
├── app.go                        # tonkago.Run: the public CLI API (serve, migrate, user, cache)
├── ARCHITECTURE.md
├── AGENTS.md
├── docker-compose.yml
├── sqlc.yaml
├── openapi/
│   └── admin-v1.yaml         # API specification of the studio (Source of Truth)
├── migrations/               # goose migrations (forward only, numbered)
├── bundle/                  # Public contracts for independently maintained bundles
├── site/                    # Public template and controller APIs
├── studio/                   # TonkaGo Studio (Vite + TypeScript, bun)
│   ├── src/
│   │   ├── styles/           # _variables.scss, _mixins.scss, _base.scss main.scss
│   │   ├── api/              # Types generated + fetch client (VITE_API_BASE_URL)
│   │   ├── studio/           # StudioLayout, Tree, Multi-Tab Workspace (state)
│   │   └── ui/               # Modal Dialogues, Icons, Material Symbol Subset
│   └── vite.config.ts
├── cmd/
│   └── tonkago/               # thin main.go → tonkago.Run
├── internal/
│   ├── bootstrap/            # Search, scheduler, identity and recycle bin wiring
│   ├── bundlehost/           # Internal implementations of bundle services and access checks
│   ├── cli/                  # Account and migration commands
│   ├── core/                 # Domain types, errors, authorization logic (no I/O)
│   ├── core/fields/          # Schema world: Field registry, one file per field type
│   ├── core/versioning/      # Canon JSON, Hash, Diff, Cleanup Rule
│   ├── store/                # Repositories (sqlc/pgx), pool, migrator, all SQL statements
│   ├── service/              # Use-Cases, Config, AuthService, AppState; orchestrates Repos + Storage + Rights
│   ├── render/               # Template Setup, Render Context, Editables, Navigation, SEO Helpers
│   ├── web/                  # Site routing and delivery (+ SSR output cache)
│   ├── admin/                # Admin JSON API (/admin/api/v1) + SPA delivery + SSE/Jobs
│   ├── cache/                # Cache interface: in-mem default, Redis (TONKAGO_CACHE_URL)
│   ├── events/               # Studio Event Hub SSE /admin/api/v1/events
│   ├── jobs/                 # Background Job Engine (Progress, Cancel)
│   ├── editables/            # Editable definitions and brick loading
│   ├── storage/              # Content-Addressed Storage (local, S3 later)
│   └── imaging/              # Thumbnail/image processing (pure Go)
├── deploy/helm/tonkago/
├── docs/
└── .github/workflows/
```

Keep the root package as the public entry point for projects. It owns run options, bundle declarations and registration. Group implementation details and their tests in the internal package responsible for each feature. The public `bundle/` package defines contracts. The internal `bundlehost/` package implements them. Applications and external bundles keep their existing import paths. Site-specific assets and templates belong to the project repository.

**Note about `embed.go`:** `go:embed` cannot reach into parent directories. Therefore, `embed.go` is in the repository root and exports `MigrationsFS` (only embedded source); site templates and static assets load at disk runtime (`TONKAGO_THEMES_DIR`, Override `data/templates`) so that projects can modify them without rebuild. The built Studio (`studio/dist/`) is **not** embedded but shipped as a folder in the image and found via `TONKAGO_ADMIN_DIST_DIR` (§15.1).

### Dependency rules (strict)

```
core      ←  store
core      ←  service  ←  render
service   ←  web
service   ←  admin
cmd/tonkago → tonkago.Run → internal/bootstrap, internal/cli, internal/bundlehost
```

- `internal/core` Imported **None** other project packages and neither `pgx`, `chi` still `html/template`.
- SQL is **only** in `internal/store` (and `migrations/`).
- Handlers in `web`/`admin` include **no business logic**, they call services.
- Rights verification happens **in the service**, not in the trader.
- `service` defines the repository/storage interfaces it needs; `store` implements them. `service` does not import `store` directly, the application wires these services in `app.go` and `internal/bootstrap/`.
- Everything under `internal/` is not importable for third-party projects (wanted, TonkaGo is an application).

---

## 4. Application layers

```
HTTP-Handler  →  Service (internal/service)  →  Repository (internal/store)  →  PostgreSQL
                     ↓
                 Storage (Interface)
```

- **Handler:** Request parse, read `CurrentUser` from context, call service, build response.
- **Service:** Check rights, validation, transaction limits, versioning, events.
- **Repository:** Pure data access, returns domain types, no rights.
- **Transactions:** Services launch them via a `TxRunner` interface; repositories work with the `sqlc`-`Queries`, which are tied either to the pool or to a transaction.
- **Context:** `context.Context` is the first parameter for everything with I/O and is passed through.

Dependencies are transferred by constructor and in a `AppState` It's not a global changeable state.

---

## 5. Data model (PostgreSQL)

General conventions:

- Primary key: `BIGINT GENERATED ALWAYS AS IDENTITY` (simple for trees and paths)
- Time stamps: `TIMESTAMPTZ`, always UTC, columns `created_at`, `updated_at`
- Tree elements: `parent_id`, `key` (segment), `path` (full path, e.g. `/news/2026/artikel`), `sort_index`
- Path is redundantly stored (Materialized Path) with Index `text_pattern_ops` for prefix queries
- When moving/renaming, all descendant paths are updated in **a transaction**
- Variable contents: `JSONB`

### 5.1 Users and rights

```sql
CREATE TABLE users (
  id            BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
  username      TEXT NOT NULL UNIQUE,
  email         TEXT NOT NULL UNIQUE,
  password_hash TEXT NOT NULL,
  display_name  TEXT NOT NULL,
  language      TEXT NOT NULL DEFAULT 'de',     -- Language of the admin interface
  is_admin      BOOLEAN NOT NULL DEFAULT FALSE, -- Superuser, bypasses all exams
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

-- Rights per element type and path (workspaces)
CREATE TABLE role_workspaces (
  id           BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
  role_id      BIGINT NOT NULL REFERENCES roles(id) ON DELETE CASCADE,
  element_type TEXT   NOT NULL CHECK (element_type IN ('document','asset','object')),
  path_prefix  TEXT   NOT NULL,                   -- e.g. '/' or '/news'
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

**Eligibility resolution (in `internal/core`, purely functional, fully tested):**

1. `is_admin = true` Allows everything.
2. Global rights: Uniting all `role_permissions` of the user’s roles.
3. Element rights: All `role_workspaces` of the matching `element_type` whose `path_prefix` is a prefix of the element path (at segment boundaries: `/news` does not apply to `/newsletter`). The **most specific** (longest) prefix wins **per role**; between several roles, the **unification** applies (a right granting any role applies).
4. No suitable entry → forbidden (Default Deny).

### 5.2 Languages

```sql
CREATE TABLE languages (
  code         TEXT PRIMARY KEY,        -- 'de', 'en', 'fr' ...
  name         TEXT NOT NULL,
  is_default   BOOLEAN NOT NULL DEFAULT FALSE,
  active       BOOLEAN NOT NULL DEFAULT TRUE,
  fallbacks    JSONB NOT NULL DEFAULT '[]', -- Ordered alternative languages
  is_mandatory BOOLEAN NOT NULL DEFAULT FALSE
);
```

**Fallbacks and mandatory languages (system settings, §extensibility):** Fallback chains serve only the **Display** — Missing localized object field values and translation texts (`.T`) render from the substitute languages, stored values remain unaffected; self-references, foreign codes and cycles are rejected by the service. **When publishing** The translation debug output is filled in every mandatory language (error with field and language). (`translations.debug`) Identifies `[schlüssel]` Missing translation infrastructure in the studio is not faked — the switch affects the site translations.
### 5.3 Documents

```sql
CREATE TABLE documents (
  id                   BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
  parent_id            BIGINT REFERENCES documents(id),
  key                  TEXT NOT NULL,                 -- URL segment
  path                 TEXT NOT NULL UNIQUE,          -- '/de/ueber-us'
  type                 TEXT NOT NULL CHECK (type IN ('document','snippet','link','folder','email')),
  template             TEXT,                          -- e.g. 'site/documents/default.html'
  language             TEXT REFERENCES languages(code),
  translation_group_id BIGINT,                        -- same group = translations from each other
  published            BOOLEAN NOT NULL DEFAULT FALSE,
  sort_index           INTEGER NOT NULL DEFAULT 0,
  -- SEO
  seo_title            TEXT,
  seo_description      TEXT,
  seo_canonical        TEXT,
  seo_robots           TEXT,                          -- e.g. 'index,follow'
  og_image_asset_id    BIGINT,                        -- FK on assets (later)
  -- Navigation
  nav_name             TEXT,
  nav_title            TEXT,
  nav_hidden           BOOLEAN NOT NULL DEFAULT FALSE,
  nav_target           TEXT,
  -- Link document
  link_target          TEXT,
  created_by           BIGINT REFERENCES users(id),
  created_at           TIMESTAMPTZ NOT NULL DEFAULT now(),
  updated_at           TIMESTAMPTZ NOT NULL DEFAULT now(),
  UNIQUE (parent_id, key)
);
CREATE INDEX documents_path_prefix ON documents (path text_pattern_ops);
CREATE INDEX documents_translation ON documents (translation_group_id);

-- Contents of the Editables (published status)
CREATE TABLE document_editables (
  document_id BIGINT NOT NULL REFERENCES documents(id) ON DELETE CASCADE,
  name        TEXT   NOT NULL,                        -- For example, 'headline' or 'content:1.text'
  type        TEXT   NOT NULL,                        -- 'input', 'textarea', 'wysiwyg', 'image', 'link', 'block',...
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
  path        TEXT NOT NULL UNIQUE,                   -- Logical path in the asset tree
  type        TEXT NOT NULL CHECK (type IN ('folder','image','document','video','audio','other')),
  mime_type   TEXT,
  size_bytes  BIGINT,
  checksum    TEXT,                                   -- SHA-256, for deduplication/integrity
  storage_key TEXT,                                   -- Key in storage (not the path!)
  width       INTEGER,
  height      INTEGER,
  metadata    JSONB NOT NULL DEFAULT '{}',            -- Alt texts per language, copyright, EXIF extract
  created_by  BIGINT REFERENCES users(id),
  created_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
  updated_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
  UNIQUE (parent_id, filename)
);
CREATE INDEX assets_path_prefix ON assets (path text_pattern_ops);
```

Thumbnail configurations (name, group, description, width/height, mode, format, quality and responsive variants) are in `thumbnail_configs`. In the pipeline mode, transformations per variant can differ; an empty transformation list is given 1× the original size. Quality, format, pixel density and extended image options are generally set in the studio. Old size/mode settings and variant overrides of these options remain effective for compatibility reasons until a confirmed conversion. Missing variant overrides inherit standard processing. Generated thumbnails are generated as required and cached in storage.

A final watermark is composited after density scaling and before encoding. The logo checksum participates in the cache key.

### 5.5 Data objects

```sql
CREATE TABLE object_classes (
  id         BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
  name       TEXT NOT NULL UNIQUE,                    -- 'Product', 'NewsArticle'
  definition JSONB NOT NULL,                          -- Field definitions, see 7.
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
  data       JSONB NOT NULL DEFAULT '{}',             -- Field values, localized fields nested
  sort_index INTEGER NOT NULL DEFAULT 0,
  created_by BIGINT REFERENCES users(id),
  created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
  updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
  UNIQUE (parent_id, key)
);
CREATE INDEX objects_data_gin ON objects USING GIN (data jsonb_path_ops);

-- Relationships so that backward queries (“where is X used?”) are fast
CREATE TABLE relations (
  source_type TEXT   NOT NULL,                        -- 'object', 'document'
  source_id   BIGINT NOT NULL,
  field_name  TEXT   NOT NULL,
  target_type TEXT   NOT NULL,                        -- 'object', 'asset', 'document'
  target_id   BIGINT NOT NULL,
  position    INTEGER NOT NULL DEFAULT 0,
  PRIMARY KEY (source_type, source_id, field_name, target_type, target_id)
);
CREATE INDEX relations_target ON relations (target_type, target_id);
```

### 5.6 Translation texts, redirects, audit (see versions 5.7)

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
  source      TEXT NOT NULL,                          -- Path or regex (see is_regex)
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

### 5.7 Versioning

Documents, assets and data objects are **unified** versioned: each storage leaves a version, editors see the history, compare booths, restore old booths, and a cleanup job keeps the amount of data small. The infrastructure is the same for all three element types and is built once (Phase 2, first for objects).

```sql
CREATE TABLE versions (
  id             BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
  element_type   TEXT    NOT NULL CHECK (element_type IN ('document','object','asset')),
  element_id     BIGINT  NOT NULL,
  version_number INTEGER NOT NULL,                    -- Consecutively per element
  kind           TEXT    NOT NULL CHECK (kind IN ('save','publish','unpublish')),
  user_id        BIGINT  REFERENCES users(id) ON DELETE SET NULL,
  note           TEXT,                                -- Optional editor’s note
  restored_from  INTEGER,                             -- Version number from which this status was restored
  schema_version INTEGER NOT NULL,                    -- Format of the snapshot (for later changes)
  content_hash   TEXT    NOT NULL,                    -- SHA-256 of the canonical snapshot
  snapshot       JSONB   NOT NULL,
  pinned         BOOLEAN NOT NULL DEFAULT FALSE,      -- Excluded from cleaning
  created_at     TIMESTAMPTZ NOT NULL DEFAULT now(),
  UNIQUE (element_type, element_id, version_number)
);
CREATE INDEX versions_element ON versions (element_type, element_id, version_number DESC);
CREATE INDEX versions_created ON versions (created_at);

-- Autosave design: exactly one per item and user, no part of the version history
CREATE TABLE version_drafts (
  element_type TEXT   NOT NULL CHECK (element_type IN ('document','object','asset')),
  element_id   BIGINT NOT NULL,
  user_id      BIGINT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  base_version INTEGER,                               -- Version on which the draft is based
  snapshot     JSONB  NOT NULL,
  updated_at   TIMESTAMPTZ NOT NULL DEFAULT now(),
  PRIMARY KEY (element_type, element_id, user_id)
);
```

**What a snapshot contains (and does not contain):**

| Type | In the snapshot | Not in the snapshot |
|---|---|---|
| Documentation | Type, template, language, publishing status, SEO and navigation fields, link destination, **all editables** | Path, key, parent element, sorting (structure) |
| Data object | Class name, publication status, `data` (incl. localized fields) | Path, key, parent element, sorting |
| Assets | Metadata and **File reference** (`storage_key`, checksum, size, MIME type, dimensions) | Filename, path, parent element |

Structural changes (displacement, renaming) **None** Version, but end up in the audit log, so a restore never changes an element's path. (`type = 'folder'`) shall be: **not** versioned; link documents already.

Two conventions on this:

- The object snapshot saves the **class name**, not the class ID. When restored, the name is resolved against the current class; an unknown class cancels recovery with an understandable message.
- `schema_version` starts at `1`. The constant and the snapshot format per type are in `internal/core/versioning`; a format change increases the version and requires a reading path for old statuses.

**Rules:**

1. **When a version is created:** For each explicit *store* (`save`), *publish* (`publish`) and *withdraw* (`unpublish`). The number is assigned in the same transaction that locks the element line with `FOR UPDATE` so that parallel storage operations do not generate duplicate numbers. The latest and last released versions are never deleted, therefore numbers are never reused. A `unpublish` status secures the live status ** at the moment of withdrawal** (the status that goes offline with it).
2. **Live status and employment status:** Delivery always shows the **Live stand** (document/object/asset tables). *Save* of a published item creates only one version and leaves the live status untouched. *Publish* writes the snapshot to the live status and puts a `publish`-Version on. **never published** Element (`published = false`) also writes *save* to the live stand, because it does not overwrite anything public. **Latest version**, if it is newer than the live stand. The "Live" marking in the version panel corresponds to the latest version for documents and objects with `kind = 'publish'` (a separate column for this is not necessary), for assets of the latest version in total. **Exception Assets:** Assets do not have a publish workflow in v1 (the table) `assets`
   does not know `published`Each save writes the live stand directly and generates a `save`-version; `unpublish` Not applicable to assets.
3. **Drafts (Autosave):** The editor stores periodically in `version_drafts`, one draft per item and user. It is private, does not appear in the version list and is discarded the next explicit save. When opened, an existing, newer draft is offered ("continue or discard").
4. **Duplicate saves**. Compare `content_hash` with the latest version before recording a `save`. Hash the canonical content so that equivalent snapshots compare equal.
5. **Recover:** An old version is loaded into the editor as a **working status** (not immediately live). *Save* creates a new version with `restored_from = N`, *publish* makes it live. The history is never rewritten. As an abbreviation there is "Publish this version" (Recover + Publish, needs `can_publish`).
6. **Compatibility:** Before recovering, the snapshot is checked against the **current** scheme (`internal/core`). For data objects, fields that no longer exist in the class are discarded, new fields are given default values, in case of type conflicts, recovery is terminated with an understandable message. The result of the check is displayed in the UI before loading. After recovering an object, the `relations` entries are re-mirrored.
7. **Compare:** A diff of two versions (or version against live stand) is calculated field by field (`internal/core/versioning`): added, removed, changed, with old and new values. Rich text is displayed in the UI as a word comparison. For assets, metadata is compared and file changes are shown as an old/new thumbnail image.
8. **Preview:** Document versions can be displayed in the renderer via `/__tonkago/preview/documents/{id}/versions/{n}` (write-protected, `noindex`, only with `can_view`). The renderer setup corresponds to edit mode, only without editors. Object and asset versions show the data view first.
9. **Clean up:** Per element type, `keep_steps` (number of newest versions) and `keep_days` (age in days), defaults are suggested: 10 versions, 30 days. In the configuration, they are called `TONKAGO_VERSIONS_KEEP_STEPS_{DOCUMENTS,ASSETS,OBJECTS}` and `TONKAGO_VERSIONS_KEEP_DAYS_{DOCUMENTS,ASSETS,OBJECTS}`. A version is only deleted if it **** is not among the latest `keep_steps`, **** is younger than `keep_days`, **** is pinned (`pinned`), **** is the last released version. The `keep_steps` window is absolute: These versions are preserved regardless of age, `keep_days` only reaches outside the window. The job runs periodically in the process and via CLI (`tonkago versions cleanup --dry-run`). For several instances, a Postgres advisory lock ensures that only one cleans up.
   The same job also removes outdated designs from `version_drafts` (standard: older than 30 days).
10. **Files of assets:** Because `storage_key` is formed from the checksum, versions simply refer to
    Existing files, a replaced file is thus preserved in the history.
    one of the following: **Garbage Collection** only files that are not referenced by an asset or version, with a
    Waiting time against Race Conditions on upload.
11. **Delete elements:** The service deletes the versions and drafts of the element in the same
    Transaction (there is no foreign key because `element_type` is polymorphic).
    Recycle bin comes with restoration, is open (§17).
12. **Parallelism:** The store sends the `base_version` There is now a newer version of an
    other user, the server responds with 409 and the UI offers comparison or overwriting
    (Supplement to the Optimistic Locking from §14).
13. **Rights:** Version List and View Require `can_view`, Save and Restore `can_save`,
    Publish `can_publish`, pin and note `can_save`. Deleting individual versions requires that
    Global law `versions.delete`. The examination is carried out in the service (Default Deny).

**Implementation in the code:**

- `internal/core/versioning`: Snapshot types, canonical serialization and hash, diff, cleanup rule (pure functions without I/O, table-driven tested).
- `internal/store`: `VersionRepository` (create, read, list, delete, draft) with `sqlc` queries.
- `internal/service`: a `VersionService` for all three types; each element type implements a small interface (e.g. `Versionable` with `Snapshot()` and `ApplySnapshot()`) that the service uses; the element services (documents, objects, assets) call it every time the content changes.
- All content changes run **exclusively** via the element services, so that no storage passes the versioning (see §19).

---

## 6. Documents, templates and editables

### 6.1 Principles

**The template declares** which positions are editable. The developer creates templates, editors fill the editables.

Go templates have no inheritance via `extends`. Instead, a separate template set of `layout.html` and the page file is parsed per page template. The layout defines placeholders with `{{ block "content" . }}{{ end }}`, the page file fills them with `{{ define "content" }}`.

```html
{{/* templates/site/documents/default.html */}}
{{ define "content" }}
  <h1>{{ .Editable "input" "headline" }}</h1>
  <div class="lead">{{ .Editable "wysiwyg" "intro" }}</div>
  {{ .Editable "image" "hero" (opts "thumbnail" "hero") }}
  {{ .Editable "block" "sections" }}
{{ end }}
```

### 6.2 Editable types (v1)

`input`, `textarea`, `wysiwyg`, `checkbox`, `select`, `image`, `link`, `relation` (for document/asset/object), `block` Others (areablock, video, table) will come later.

### 6.3 Implementation in the renderer

- **Helpers are methods of render context** (`.Editable`, `.T`, `.Navigation`, `.Breadcrumbs`, `.SEOHead`), not entries of global `FuncMap`Reason: Functions in the `FuncMap` are not bound to a single request, the render context (`*render.Context`) The template set does not have to be cloned per request, but only stateless helpers (e.g. `opts`) Come into the `FuncMap`.
- The render context knows the **mode**: `Live` or `Edit`.
  - **Live:** outputs the stored value. Rich text has been cleaned up during storage and is output as `template.HTML`, all other values are escaped from `html/template`.
  - **Edit:** outputs a wrapper element with data attributes, such as
    `<div data-tonkago-editable data-name="headline" data-type="input">…Wert…</div>`.
    Names, types and values are explicitly escaped because the method returns `template.HTML`.
- Editables in `block` repeats get hierarchical names (`sections:0.title`).
- Area bricks can declare `settings` with select and asset folder fields; the settings are in the brick data and are edited separately in the studio. The brick template explicitly passes the folder to a render helper if it needs its direct images; the names of the fields do not trigger automatic image processing or link processing. Asset access rights apply when saving. Changes to the folder content affect the rendered page; remote folders result in an explicit render error.
- The same editable renderers and options are available in pages and bricks. The storage and playback of existing Brick data is retained; adjustments to older Brick templates are made explicitly. Selection filters distinguish element types and their respective subtypes. Navigation nodes remain accessible without being automatically selectable; UI filters do not replace server-side checking or access rights.
- During rendering, the renderer collects which editables the template actually uses, which is the basis for “cleaning up unused editables”.
- **Template resolution:** Standard templates come from the embedded file system, files of the same name in `data/templates` overwrite them (see §15.1). Parsed template sets are cached and reloaded when changing override files.

### 6.4 Inline processing (execution)

1. Admin clicks a document in the tree → Admin UI loads an **iframe** with `GET /__tonkago/edit/{document_id}`.
2. This endpoint requires a valid admin session and `can_view`; it renders the page in **Edit mode** and integrates `editor.js`.
3. `editor.js` initializes the appropriate editor per `data-tonkago-editable` (contenteditable, TipTap, image selection dialog, ...).
4. Changes are collected **in the browser**. Autosave periodically sends a **draft** (`PUT /admin/api/v1/documents/{id}/draft`) → stored in `version_drafts` (one draft per document and user, see 5.7).
5. **Storage** (`POST …/save`) Creates a new version (`save`) and discards the draft. If a document is published, the live status is unaffected.
6. **Publishing** (`POST …/publish`) lays down a `publish`-Version on, writes the snapshot `document_editables` and in the document fields, `published` It disables the cache.
7. The live page only shows the live status from `document_editables`. When opened in the editor, the latest version (or a newer own draft) is loaded.
8. The **Versions panel** in the admin shows the history (number, type, user, time, note, live marking) and offers preview, comparison, restore, “Publish this version”, note and pinning.

Communication iframe ↔ admin shell over `postMessage` (with origin verification).

---

## 7. Data objects and classes

Classes are defined in the admin UI and stored as JSON.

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

- **Field types v1:** `input`, `textarea`, `wysiwyg`, `number`, `checkbox`, `date`, `select`, `multiselect`, `asset`, `assets`, `relation`, `relations`. **Extended (Editor comparison):** `firstname`, `lastname`, `email`, `gender`, `datetime`, `time`, `newsletteractive`, `newsletterconfirmed`, `fieldcollection`, `country`, `countries`, `password`, `slider` (options) `min`/`max`/`step`), `color` (RGBA), `urlslug`, `language`, `languages`, `daterange` (`{from,to}`), `quantityvalue` (`{value,unit}`), `link` All with registry descriptor (http(s)/site-relative).`label`/`group`/`editor_kind`) and studio widget.
- **Localized fields** are stored nested in `objects.data`: `{"title": {"de": "…", "en": "…"}}`.
- **Class layout:** `layout` arranges fields via references in groups, panels and tabs; headings, hints and separators are also possible. Each field must occur exactly once. Classes without `layout` remain displayable as flat forms. Layout changes do not change the `objects.data` or snapshot form.
- **Location of the representation:** Fields can use a static fallback (`title`/`tooltip`) and key (`title_key`/`tooltip_key`) from table `translations`. The object editor shows language-dependent field values only for fields with `localized: true`; other values remain the same across languages.
- **Validation** takes place on the server side using the class definition (`internal/core/fields`), never only in the browser. The field types are modeled in Go as a closed set (own type with constants and a validation function per type), unknown types are rejected.
- **Class changes:** Removal/Type change shows data loss analysis and requires explicit confirmation. Layout changes are pure display changes and do not require data migration.
- **Versioning:** Each storage of an object generates a version (see 5.7). When restoring old versions after a class change, the snapshot is checked against the current class definition (discarded removed fields, new fields with default values, type conflicts lead to a message).
- **Relationships** are also mirrored in `relations` (updated synchronously when saving).
- Relation fields accept previous numerical object IDs and typed references `{"type":"object|asset|document","id":123}`. During creation, storage, publishing and restoration, target, reading rights and configured types, object classes or subtypes are checked; incorrect targets prevent the action. This also applies to localized fields and relations in field collections. Separate checking of stock values when changing the definition and migration of stored old values have not yet been implemented.
- Asset fields continue to store numeric asset IDs; their allowed types are checked during storage as they are for relationships.
- **Quest in template/code:** A `ObjectQuery` builder (class, path, conditions on JSONB, sorting, limit), no raw SQL in the template.

### Object inheritance

- Inheritance must be explicitly unlocked per class and turned off by default for existing classes. Subordinate objects of the same class can overwrite individual fields. The existing version history remains separate from them; versions store only their own overrides, not recopied parent values.
- Own values and inherited values must remain distinguishable: an explicitly empty value, `false` or `0` is an overwrite. An action in the studio restores inheritance for a field. Localized fields are overwritten separately for each language.
- The studio shows the origin of the values. Changes to the parent object affect unoverwritten child values; multi-level inheritance must also be considered. Public reading paths may only use published parent values and never disclose drafts.
- Effective values are consistently resolved for single retrieval, lists, filtering and sorting. Validation, mandatory languages, relationships, erasure protection, access rights and restoration take into account the parent chain. ** Mandatory fields and mandatory languages are only checked at publishing** — Drafts (create, save, restore) may remain incomplete; shape and types (shape, options, date formats) shall also be validated in the draft so that valid values are not accidentally stored. Moving inherited objects shall be rejected because their parent reference may not change by changing their folder. Their sorting may only be changed within the full sibling list of their fixed parent object; the sorting operation never changes `parent_id`. Changes to field definitions of a class of inherited objects shall be made until
secure migration of their overrides rejected; pure layout changes remain possible.

---

## 8. Assets

- **Upload:** Multipart, size limit configurable, streaming to storage (no complete loading to RAM).
- **Validation:** MIME type by content recognition (`mimetype`), not by file extension. Permission list configurable.
- **Storage:** Files are located under `storage_key` (e.g. `ab/cd/<sha256>.<ext>`), the logical path is database-only thing. Renaming/moving does not affect storage. Access only via the `Storage` interface.
- **Metadata:** Image size, EXIF statement, per language alt text/title, copyright.
- **Thumbnails:** On-demand under `/thumb/{config}/{asset_id}/{filename}`, cached in storage. Configurations in `thumbnail_configs`. Simultaneous requests for the same thumbnail are summarized (`singleflight`) to avoid multiple counting. The number of parallel image processing is limited (semaphore) to avoid memory peaks.
- **Delivery:** via the application server with correct cache headers (ETag), `Cache-Control`Optional later delivery directly via the reverse proxy or CDN.
- **Proof of use:** Using the `relations` table (“Where is this asset used?”). Deletion of a used asset is blocked or explicitly confirmed.
- **SVG:** Only with cleanup (remove scripts) or excluded.
- **Versions:** Replacing a file and changing metadata creates an asset version (see 5.7). Old files remain in storage as long as a version refers to them. A garbage collection only removes files without reference (neither asset nor version), with waiting time. Thumbnails are tied to the checksum (ETag), so a restored file immediately provides the appropriate preview images.

---

## 9. Localization

- **Languages** are configured (`languages`) records with standard language and optional fallback.
- **Documents:** Each language version is a separate document in the tree (e.g. `/de/...`, `/en/...`). Connected versions share a `translation_group_id`, resulting in `hreflang` links and the voice switch.
- **Objects/asset metadata:** Localized fields in JSON (see 7).
- **Static texts:** Table `translations`, in template via `{{ .Doc.Translation.T "footer.imprint" }}` with fallback to the standard language.
- **Admin interface:** language per user (`users.language`); UI texts in language files (embedded TOML/JSON files or `go-i18n`, decision when installing the second admin language).
- **Speech determination in the frontend:** From the path prefix, never from `Accept-Language` alone. The start page `/` may forward to the appropriate language via header.

---

## 10. SEO

- Per document: title, description, canonical, robots, open-graph image.
- Renderer generates a `<head>` fragment (`{{ .SEOHead }}`) with Title, Meta, Canonical, Open Graph, Twitter Card, `hreflang` Alternates.
- **Sitemap:** `/sitemap.xml` from all published, indexable documents (with `lastmod`, language alternatives. In large quantities as a sitemap index.
- **robots.txt:** Generated from the configuration.
- **Redirects:** Table `redirects`, checked **before** document resolution. Automatic redirect entry when renaming/moving a published document.
- **Structured data (JSON-LD):** Later, via render context helpers.

---

## 11. Navigation

- The navigation is generated **from the document tree**, not maintained separately.
- Relevant fields per document: `nav_name`, `nav_title`, `nav_hidden`, `nav_target`, `sort_index`.
- Render context helpers: `{{ .Navigation "/de" 2 }}` provides a tree (structure, the active side is known from context), the markup remains in the template. `{{ .Breadcrumbs }}`.
- Only **published, non-hidden** documents appear.
- The navigation tree per language is **cached** and invalidated with each change to documents.

---

## 12. Public request lifecycle

```
1. Match redirects by exact path and then by regex priority.
2. Resolve the site and document for the requested path.
3. Return 404 for missing or unpublished content outside authorized previews.
4. Determine the document language.
5. Resolve the document template and controller.
6. Load the content needed to render the page.
7. Render into a buffer and send the result only after successful rendering.
8. Apply the appropriate cache headers.
```

- **Sites and domains:** Each home page can have its own site with uniquely assigned domains. If the domain is known, the path is resolved under their home page. Unallocated domains show the default home page independently of the requested path; this is selectable; otherwise, the first home page in document tree order applies. The navigation is generated relative to the visited site. ID-based link documents to another site use their main domain with HTTPS (loopback with HTTP); without main domain, the site-relative path is used.
- **Caching:** In-memory cache for documents, navigation, translation texts; disability at Publish/Move/Delete.
- **Error pages:** 404/500 are documents of type `snippet` or templates, configurable per language.
- **Panic protection:** A cover middleware intercepts unexpected panics, logs them with request ID and responds with 500.

---

## 13. Security

- **Passwords:** Argon2id, parameters configurable, PHC format. No plain text, nowhere. For unknown users, a dummy hash is compared to keep the time behavior the same.
- **Sessions:** Stored on the server side (`scs` + `pgxstore`), Cookie `HttpOnly; Secure; SameSite=Lax`. Session rotation (`RenewToken`) at login. Idle and absolute timeout.
- **CSRF:** Token for all state-changing studio requests (`X-CSRF-Token` header of the SPA; for site forms form field), comparison in constant time (`subtle.ConstantTimeCompare`).
- **Login protection:** Rate limit per IP and per username (`httprate`), generic error message, audit log.
- **Login methods:** Password (Argon2id), OpenID Connect (Authorization Code + PKCE), `coreos/go-oidc`; identity linked by subject, JIT only via verified e-mail, provisioned SSO accounts without password login, WebAuthn passkeys`go-webauthn`; Registration/Login as a 2nd factor or passwordless — RP-ID must be a domain, not an IP) and email code as a second factor (hated, valid for 10 min, 5 attempts, single-use; Either Factor policy with passkey). `pending_user_id` in the unauthenticated session — protected routes remain unreachable.`service.DefaultPasswordPolicy` + `AssessPasswordStrength`, score 0–4): ≥12 characters, special characters mandatory, ≥3 character classes, common password patterns, no account tokens, no obvious patterns (sequences) `123456`/`abcd`, repetitions `aaaa`/`abcabc`, keyboard runs `qwertz`Score <2 is rejected on the server side; the studio reflects the rules live in the strength meter (policy values via `password_policy` in `/auth/login-options`The password login is global (`TONKAGO_PASSWORD_LOGIN_DISABLED`) and per user (`users.password_login_disabled`) switched off.
- **Rich text:** Indicate **Storage** with `bluemonday` clean (permission list of tags/attributes/protocols), not only at the time of issue.
- **Template escaping:** `html/template` escaped contextually. Types `template.HTML`, `template.JS`, `template.URL`, etc. are only used for already adjusted values and checked separately in code reviews.
- **Uploads:** Content-based type checking, size limit, random storage keys, **None** user-controlled file paths in the file system (exclude path traversal), `filepath.Clean` Malicious code protection is two-stage and applies to all upload paths (single, chunk, replace and folder upload): (1) Extension block list (including double endings such as `job.php.txt`); (2) content testing of buffered bytes (`validateUploadContent`): native Executable Magic (MZ/ELF/Mach-O), generic ZIP/JAR/APK containers (only pass real Office Open XML types), Shebang scripts and Server/HTML markers (`<?php`, `<%`, `<script`, `javascript:`) are rejected. SVG remains allowed sanitized.
- **Delivery of uploads:** `X-Content-Type-Options: nosniff`, matching `Content-Disposition` for non-representable types.
- **Header:** CSP (restrictive, editor-iframe excluded and separately secured), `X-Frame-Options`/`frame-ancestors` only allowed for the admin original, HSTS (on reverse proxy), `Referrer-Policy`.
- **SQL:** Exclusively parameterized queries over `sqlc`/`pgx`. No string building with user input (not even for `ORDER BY`; there permission list).
- **Authorization:** Default Deny, checked in service, with tests for each rights combination.
- **Secrets:** Only over environment variables/secret files, never in the repository, never in logs.
- **Audit log:** Login, failed attempts, publishing, deletion, rights changes.
- **Dependencies:** `govulncheck` in CI, `go.sum` checked in.

---

## 14. API and routing conventions

- **Site (SSR):** `/{pfad…}` (Catch-All, resolves documents), `/thumb/…`, `/sitemap.xml`, `/robots.txt`
- **Studio (SPA):** `/admin/**` delivers the built `studio/dist/` (history fallback to `index.html`) when `TONKAGO_ADMIN_DIST_DIR` is set
- **Admin API (JSON):** `/admin/api/v1/…`, versioned — the only source of truth for the studio
- **Auth in Studio:** Session cookie (`scs`, unchanged) + `X-CSRF-Token` header for all mutations; `POST /auth/login` is CSRF-free and rotates the session token after success
- **CORS:** `TONKAGO_CORS_ALLOWED_ORIGINS` (default blank = off) allows the Vite-Dev instance to access the API
- **Editor-iframe:** `/__tonkago/edit/{id}` (renders server-side in edit mode; the studio shell around it is React)
- Resources in plural, JSON in `snake_case`.
- **Fault format (JSON):**
  ```json
  { "error": { "code": "validation_failed", "message": "…", "fields": { "title": ["required"] } } }
  ```
- Use HTTP status correctly: 400 validation, 401 not logged in, 403 no permission, 404, 409 conflict (e.g. key exists), 422 semantically invalid.
- **Optimistic Locking:** Editable elements deliver a `updated_at`/version field; Save with outdated status → 409.
- **Pagination:** Cursor- or offset-based, standard limit, maximum enforced.
- **Error mapping:** Services return errors from the `core` (`ErrNotFound`, `ErrForbidden`, `ErrConflict`, `ValidationError`); a central function in the handler layer maps them to status and JSON via `errors.Is`/`errors.As`.

---

## 15. Configuration, operations and deployment

- **Configuration:** Environment variables with prefix `TONKAGO_` (e.g. `TONKAGO_DATABASE_URL`, `TONKAGO_DATA_DIR`, `TONKAGO_SESSION_SECRET`). Optional file `tonkago.toml` for non-secret. Commands that only need the database (`migrate`, `user`) do not require `TONKAGO_SESSION_SECRET`, only `serve` does.
- **Docker:** Multi-level image (build with `CGO_ENABLED=0` → slim runtime image), container runs as a non-root user (UID/GID 10001), root file system read-only, `/data` as volume, `/tmp` as tmpfs. `docker-compose.yml` with `tonkago` + `postgres`; volumes for database and assets (or S3 configuration).
- **Reverse Proxy:** TLS termination outside the application. Application trusts `X-Forwarded-*` only from configured proxies.
- **Migrations:** Optional at startup (`tonkago migrate` or Flag).Only forward, never change existing migrations. `goose` reads them from the embedded file system.Down migrations are optional and never part of a productive rollback (rollback runs via image tag and backup).
- **Health:** `/healthz` (process), `/readyz` (database accessible).
- **Backups:** Database dump plus asset storage. A documented recovery process belongs to v1.
- **Observability:** `slog` with structured logs, request ID per request, optional metrics (Prometheus).
- **Graceful Shutdown:** `serve` intercepts SIGTERM/SIGINT, ends running requests with timeout and closes the pool.
- **Storage limits in the container:** Set `GOMEMLIMIT` just below the container limit.
- **CLI:** `tonkago serve`, `tonkago migrate`, `tonkago migrate status`, `tonkago version`, `tonkago user create|reset-password|list`, `tonkago cache clear`, later `tonkago reindex`. Passwords are only passed over `TONKAGO_USER_PASSWORD`, never as an argument.

### 15.1 Separation of Application, Templates and Extensions

In order to keep updates and subsequent migrations clean, **code** and **changeable data** are strictly separated:

- **Application (Image):** unchangeable code, including the supplied standard templates (per `embed` **In the binary**) and the built studio (`studio/dist/`The image can run read-only.
- **Data (`TONKAGO_DATA_DIR`, standard `/data`):** persistent volumes with `storage/` (assets), `templates/` (rewriteable **site** templates), `static/` (own assets) and `extensions/` (extensions/plugins, after v1).
- **Template resolution:** First standard templates from the embedded file system, then user templates from `data/templates` with the same name (overwrite). The override only affects the site — the studio is a SPA and is updated via new image releases. User templates are never overwritten by an update.
- **Extensions:** are exclusively in `data/extensions`, not in the image. The plugin mechanism is decided according to v1 (§17), but the directory and API separation is already available.
- **Updates:** roll out new image → `tonkago migrate` (embedded) → User data and templates remain untouched; rollback via image tag.

### 15.2 Compatibility of existing installations

- **Migrations:** Databases of older TonkaGo versions migrate automatically — the first `tonkago migrate` transfers an existing migration history to the goose version table and then continues regularly (see `docs/deployment.md`).
- **Password hashes:** Argon2id in PHC format; the parameters are in the hash, old hashes remain valid.
- **Sessions:** Session data is on the server side; a change of session implementation makes old sessions invalid, users log in again.

---

## 16. Testing strategy

- **Unit tests:** Especially in `internal/core` (Eligibility resolution, schema validation, path logic). Table transmissions, high coverage here is mandatory.
- **Repository tests:** With real Postgres instance (fixed instance by script locally, service container in CI, no test containers), each test with its own database (Goose migrations) or transaction with rollback.
- **Service testing:** With real database, including rights checking (allowed/forbidden).
- **HTTP tests:** Router directly with `net/http/httptest`, without network.
- **API tests:** Per studio endpoint (401 without session, 403 without right/CSRF, 409 conflict, happy path); page tests of the server-rendered era migrated into API tests.
- **Template testing:** Golden Files (`testdata/*.golden`) for rendered site HTML outputs (Live and Edit mode).
- **Frontend checks:** `bun run typecheck` (tsc) and `bun run build` in the CI; component/E2E tests follow with the studio expansion.
- **Security testing:** Each endpoint has at least one test “without login → 401” and “without right → 403”.
- ** Sideways:** Tests run with `-race`.
- **CI:** `gofmt -l .` (without edition), `go vet ./...`, `golangci-lint run`, `go test -race ./...`, `sqlc diff`, `govulncheck ./...`, Docker build with cache, frontend job with bun.

---

## 17. Decisions

### Open (deciding before the respective start)

| Topic | Options | Decision until |
|---|---|---|
| Image processing | Pure Go (`imaging`, static binary) vs. libvips over cgo (faster, WebP/AVIF, but no `CGO_ENABLED=0`) | Phase 3 |
| Path storage | `text` + prefix index vs. `ltree` | Phase 2 |
| Full-page cache | Application vs. Reverse Proxy | Stage 6 |
| Search | Postgres full text vs. Meilisearch | Stage 6 |
| Two-factor login | v1 or later | Phase 1 (remained open) |
| Plugin mechanism | WASM (`wazero`) vs. Subprocess with RPC | to v1 |

### Decided

| Topic | Decision |
|---|---|
| Studio UX | Everything can be edited by click/input: list overviews with sorting, forms from the class definition, internal search in the tree; assets with folder organization, image editing and thumbnail focus |
| Editable bricks | Bricks as **separate extensions** (template + data + optional component CSS/JS), built into the page template by name; repeatable/sortable; studio assets completely separate from the customer side |
| Implementation language | Go |
| Studio UI | **React + TypeScript + Vite** as an independent SPA in `TonkaGoStudio/`; `bun` as a package manager; `zustand` for Tabs/Dirty-State; the typed API client is switched off `openapi/admin-v1.yaml` Generated (`openapi-typescript`)The server-side studio pages (html/template) have been removed; the site continues to render on the server side |
| Studio delivery | `studio/dist/` as a folder in the image (`TONKAGO_ADMIN_DIST_DIR`), not via `embed` — Studio updates require a new image or dist-mount (dev: `docker-compose.studio-dist.yml`), but no Go binary growth |
| Template helpers | Methods of render context instead of global `FuncMap` (§6.3) |
| Data access | `pgx` + `sqlc`, migrations with `goose` |
| Sessions | `scs` with `pgxstore`; cookie contains only the session ID (server-side store), own CSRF check in constant time |
| Config | `koanf`: Env with prefix `TONKAGO_`, optionally `tonkago.toml` (M0) |
| CLI | Standard library `flag` with subcommand switch (M0) |
| Plugin technology | Go package `plugin` excluded (§1) |

---

## 18. Roadmap

**Phase 1: Foundation** (completed)
- [x] Migrations, database connection, configuration, logging
- [x] Users, roles, permission logic, login/logout, session, CSRF
- [x] CLI `user create|reset-password|list`, `migrate`, `cache clear`
- [x] Dockerfile, Compose, Helm-Chart, CI with vulnerability check
- [ ] Audit log basis

**Phase 2: Data Objects**
- [x] Class definitions (validation, editor)
- [x] Object tree, validation via the fields scheme
- [x] Relationships, versions (save/publish/restore/clean up)
- [x] Studio Replacement React: `openapi/admin-v1.yaml` → JSON-API `/admin/api/v1` → SPA (bun/Vite/SCSS/condition) → Tree + Multi-Tab Studio → Server-side Studio Pages Removed → Docker/CI with `dist/`

**Phase 3: Assets**
- [x] Upload, folder tree, list overviews, storage abstraction
- [x] Metadata: Alt text/title per language, copyright, SEO texts
- [x] Thumbnails with **focus point** per image (detail around the set point) and transformation chains
- [x] Direct image editing in the studio ( cropping/rotating, new version instead of file overwriting)
- [ ] Proof of use
- [ ] Internal search via the asset tree (name, metadata)

**Phase 4: Documents and inline editing**
- [x] Document Tree, Templates, Editables (input, wysiwyg, image, link, block)
- [x] **Bricks as own extensions:** Folder Bricks declarative (template + data + optional settings/fields), built into the page template by name; repeatable and sortable. Studio-CSS/JS remains completely separate from the customer page
- [x] Edit mode in renderer, editors in TonkaGo Studio, drafts, publishing
- [x] Frontend delivery with SSR cache

**Phase 4b: Class Tools**
- [x] Class export/import as JSON package (definition + field types), including warning in case of type conflicts

**Phase 5: Multilingualism, SEO, Navigation**
- [x] Languages, translation groups, voice switches
- [x] SEO fields per document (title, description, canonical, robots, OG image)
- [x] Navigation, breadcrumbs, static translation texts
- [ ] `hreflang`, Sitemap, robots.txt, redirects from the studio (redirects exist on the server side)

**Phase 6: Fine grinding (continuous)**
- [ ] Internal search (documents/objects: OpenSearch quality), backups, metrics, performance, security review, documentation

---

## 19. Rules for AI-assisted development

These rules apply to every prompt/session:

1. **First read, then write.** Read this document and the relevant files before editing.
2. **Small vertical slices.** One feature complete (Migration → sqlc-Query → Repository → Service → Handler → Template → Test), not entire modules at once.
3. **Follow layer rules** (sections 3 and 4). No SQL outside of `internal/store`, no logic in handlers, no project imports in `internal/core`.
4. **No new dependencies without question.** If a module is necessary, give reasons and alternatives. The standard library has priority.
5. **Data model changes only per new migration** with prior agreement. Never edit existing migrations. Run `sqlc generate` after SQL changes and check in the generated code.
6. **No `panic` in the production code** (except for initialization with clear justification). Errors are wrapped with `fmt.Errorf("…: %w", err)`, expected cases are modeled as sentinel/type errors in `core`, error never swallowed.
7. **Every endpoint and service gets tests**, including rights case (allowed/forbidden), table-driven where appropriate.
8. **Always execute before closing:** `gofmt -l .`, `go vet ./...`, `golangci-lint run`, `go test -race ./...`.
9. **Security-relevant** (auth, sessions, uploads, rich text, SQL, `template.HTML`) is implemented particularly carefully and explicitly mentioned in the pull request.
10. **Name ambiguities, do not guess.** In case of conflict with this document, ask first.
11. Write source identifiers, commit messages and documentation in English. Localize user-facing messages through the translation catalogs.
12. **No secrets** (passwords, keys, tokens) in code, tests, logs or examples.
13. **Go conventions:** `context.Context` as the first parameter in I/O, define interfaces where they are used, dependencies per constructor, no global changeable states, no `init()` magic, goroutines always with a clear end (context/`errgroup`).
14. **Documenting behavior:** Behavioral changes and deliberate deviations are first recorded in this document, then implemented in the code.

---

## 20. Glossary

| Definitions | Description |
|---|---|
| TonkaGo Studio | React-SPA under `/admin` (tree left, multi-tab workspace right); communicates exclusively with `/admin/api/v1` |
| Tabs | Editing unit open in the studio; unstored changes block closure (dirty flag) |
| Documentation | Page in the document tree, has templates, editables, SEO and navigation data |
| Editable | Declared in the template, workable by the editor |
| Assets | Uploaded file (image, PDF, ...) in the asset tree |
| Data object | Structured data set of a freely defined class |
| Category | Field definition for data objects, stored as JSON |
| Workspace | Rights rule per role, element type and path prefix |
| Draft draft | AutoSave status of a user in `version_drafts`, not part of the version history (§5.7) |
| Snippet | Reusable document (e.g. footer), embedded in pages |
| Render context | Object that lies in the template as `.` when site rendering and provides the helpers (`.Editable`, `.T`, ...) |
