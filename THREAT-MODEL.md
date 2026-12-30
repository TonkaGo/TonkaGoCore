# Threat model: TonkaGo CMS
<!-- threat-model-format: 1 -->

## System
TonkaGo is a self-hosted CMS: a Go binary (`cmd/tonkago`) serving a public
website (SSR via `html/template`), a JSON admin API under `/admin/api/v1`,
and a React SPA studio under `/admin`. PostgreSQL (JSONB data model, sqlc),
session auth (Argon2id, CSRF header, OIDC, WebAuthn passkeys, email 2FA),
asset uploads with content validation, and compiled-in bundles/plugins.
Single-tenant per instance, multi-site (domains) inside one instance.
Operated by the project owner; TLS terminates at a reverse proxy (assumed).
The studio lives in the TonkaGoStudio repository, bundles in their own.
Not shipped: `TonkaGoStudio/tests/`, `scripts/`, `backups/`,
test fixtures, `docs/`.

## Principals
- P1 Anonymous visitor: HTTP requests to the public site, forms, newsletter
  links, login. Controls: URL path, query, headers, form bodies, tokens in
  links. Trusted for: nothing.
- P2 Authenticated studio user (editor role): every `/admin/api/v1` request
  with a session. Controls: request bodies, IDs, paths, upload content.
  Trusted for: content edits within granted rights.
- P3 Administrator: P2 plus `settings.manage`, user/role management, plugin
  permissions. Trusted for: configuration and all rights.
- P4 Bundle/plugin developer: code compiled into the binary via `WithBundle`
  (manifest, handlers, studio modules, bricks, migrations). Trusted for:
  running code inside the process; scoped by the bundle Host API.
- P5 Operator: environment config, theme templates and bricks on disk
  (`TONKAGO_THEMES_DIR`, `TONKAGO_BRICKS_DIR`), database, reverse proxy.
  Trusted for: deployment shape; template/brick content is operator code.
- P6 OIDC provider (when configured): identity assertions returned to the
  callback. Trusted for: subject/email claims only after ID-token
  verification.
- P7 Reverse proxy: sets `X-Forwarded-For`. Trusted for: client IP only when
  listed in `TONKAGO_TRUSTED_PROXIES` (assumed: one trusted proxy in front).
- P8 Content that reaches a language model (TonkaGoAI bundle): page and
  object texts, form entries, webhook bodies, provider answers. Written by
  P1, P2 or third parties. Trusted for: nothing. A model can follow
  instructions inside it, so its answer has the trust of its worst input.

## Assets
- A1 Unpublished content: drafts, autosave drafts, unpublished documents/
  objects/assets must not reach P1.
- A2 Content integrity of the public site (no stored XSS, no template
  injection into rendered pages or the studio).
- A3 Server filesystem: no arbitrary write/read beyond content-addressed
  storage and declared brick assets; no executable content served.
- A4 Credentials and sessions: password hashes, 2FA challenges, session
  tokens, CSRF tokens, passkey/OIDC state.
- A5 Rights model: per-path view/save/publish rights and global permissions.
- A6 Newsletter PII: consent emails, unsubscribe tokens, recipient lists.
- A7 Availability of the admin API and public site (rate limits, body caps).

## Wanted
- W1 An anonymous visitor reads unpublished documents, drafts, or asset
  content that has no published reference. Where: S1, S2, S4. Why: core
  publishing boundary. (assumed)
- W2 A non-admin studio user gains a right they lack (settings, users,
  another path's view/save) or reads grid/search/event data of paths they
  cannot view. Where: S4, S9. Why: default-deny model. (assumed)
- W3 Stored XSS: an editor stores markup that executes on the public site
  or in the studio. Where: S1, S4, S6. Why: sanitization is the only layer.
  (assumed)
- W4 Malicious or executable content is uploaded and later served or
  executed. Where: S5. Why: upload validation is the only gate. (assumed)
- W5 Authentication bypass: login, 2FA, OIDC or passkey flow completes
  without the second factor or for the wrong user. Where: S3. (assumed)
- W6 CSRF: a state-changing admin request succeeds without a valid
  `X-CSRF-Token`. Where: S4. (assumed)
- W7 Path traversal or arbitrary file access via asset keys, brick asset
  names, template names, or chunk uploads. Where: S5, S7. (assumed)
- W8 SQL injection through any parameter reaching sqlc queries. Where: S9.
  (assumed)
- W9 Prompt injection with an effect: text of P8 makes an AI feature
  publish, delete, send, call another system, or show data to someone
  without the right to read it. Where: S10. Why: models cannot separate
  data from instructions.

## Not wanted
No class is excluded. Owners add classes here after closing a finding of
that class as not actionable, with the reason.

## Validation
- V1 Every finding names the principal, the concrete request or input, the
  handler path to the sink, and the invariant ID (I*/G*) it breaks.
- V2 Authorization findings are checked against the existing test suite:
  each endpoint is expected to have 401/403 tests (`./scripts/test.sh`,
  DB-backed: `./scripts/test-db.sh > /tmp/testdb-<agent>.log 2>&1`).
- V3 An XSS finding shows the stored value, the sink that emits it without
  sanitization, and why `internal/core/htmlsan` does not neutralize it.
- V4 An upload finding shows bytes that pass `validateUploadContent` and an
  extension not on the blocklist, plus how the content is later served.
- V5 A DoS counts only if one unauthenticated (or single-session) request
  causes it; body limits and rate limits are assumed in place.

## Surfaces
### S1 Public site rendering
- paths: `internal/web/router.go`, `internal/web/sitemap.go`, `internal/render/**`
- reached by: P1
- input: request path, Host header, Accept-Language, query (search)
- invariants:
  - I1 Only published documents are rendered; drafts and unpublished
    documents are never served. Enforced: `internal/service/documents.go`
    `GetPublishedByPath` (Published check), `ListEditablesPublished`.
  - I2 The SSR output cache is keyed only for known sites or localhost and
    only for parameter-less GETs. Enforced: `internal/web/router.go`
    `ssrCacheKey`.
  - I3 `/brick-assets` serves only declared `css`/`js` files of registered
    brick types (name pattern + manifest whitelist). Enforced:
    `internal/web/router.go` `brickAsset`, `brickAssetFilePattern`.
  - I4 Page HTML is produced by `html/template` context escaping;
    `template.HTML` is used only for already-sanitized values. Enforced:
    `internal/render/engine.go` `RenderLayout`, `internal/core/htmlsan`.
- sinks: template rendering, redirect targets (`documentReference`,
  site redirects), cache writes.

### S2 Public forms and newsletter actions
- paths: `internal/web/forms.go`, `internal/service/form_security.go`,
  `internal/service/client_limit.go`, `site/**`; newsletter: `consent.go` and
  `links.go` in the TonkaGoNewsletter bundle
- reached by: P1 (form values), P5 (controller code in `site/`, trusted)
- input: POST form bodies, `_csrf` field, token query params, email addresses
- invariants:
  - I5 Form POST requires an HMAC-SHA256 token bound to nonce + host +
    document ID, verified with `hmac.Equal`. Enforced:
    `internal/service/form_security.go` `VerifyToken`; called from
    `internal/web/forms.go` `submitForm`.
  - I6 Form and newsletter POSTs are rate-limited per client IP, with
    `X-Forwarded-For` honored only from configured trusted proxies.
    Enforced: `internal/web/forms.go` `submitForm`,
    `internal/service/form_security.go` `RateKey`,
    `internal/service` `FormClientIP`, `internal/service/client_limit.go`
    `AllowClient` (public bundle routes). Exception: the one-click
    unsubscribe POST of mail programs (RFC 8058) is not limited, because
    mailbox providers send it from few addresses; it needs a valid token.
  - I7 Newsletter confirm/unsubscribe: GET shows a form, the state change
    requires POST; tokens are 32 random bytes stored only as SHA-256
    digests and are single-use. Enforced: TonkaGoNewsletter `consent.go`,
    `store.go`.
  - I8 Form bodies are capped (64 KiB forms, 1 KiB newsletter) and
    `application/x-www-form-urlencoded` only. Enforced: `internal/web/forms.go`
    `formBodyLimit`, TonkaGoNewsletter `consent.go`.
  - I52 Page and form controllers change objects, assets and documents with
    the system identity. Project code decides who may do so: a page action
    runs on plain GET requests without CSRF, rate limit or bot checks, so
    changes a visitor triggers belong in a form action. Studio previews and
    e-mail rendering are read-only. Enforced: `internal/service/page_content.go`
    `ReadOnly`, `internal/admin/preview_api.go`, `app.go`.
- sinks: object, asset and document changes via system identity
  (`site/objects.go`, `site/assets.go`, `site/documents.go`), mail sending,
  consent rows.

### S3 Authentication and sessions
- paths: `internal/admin/api.go`, `internal/admin/security_api.go`,
  `internal/service/auth.go`, `internal/service/password.go`,
  `internal/service/session.go`, `internal/service/security.go`,
  `internal/service/oidc.go`, `internal/service/webauthn.go`,
  `internal/service/ratelimit.go`
- reached by: P1 (login, 2FA, OIDC, passkey), P2/P3 (profile, passkeys)
- input: username/password, email OTP codes, OIDC code/state, WebAuthn
  assertions, profile fields
- invariants:
  - I9 Password verification uses Argon2id and compares a dummy hash for
    unknown usernames; login is rate-limited per IP and username with
    generic errors. Enforced: `internal/service/auth.go` `Login`,
    `internal/service/ratelimit.go` `LoginRateLimiter`.
  - I10 Every completed login renews the session token, stamps the current
    password hash and issues a fresh CSRF token; a stale stamp or
    deactivated user ends the session. Enforced:
    `internal/admin/security_api.go` `issueSession`,
    `internal/admin/api.go` `apiUser`.
  - I11 Session tokens are stored hashed; cookie is HttpOnly/Secure/
    SameSite=Lax. Enforced: `internal/service/session.go`
    `NewSessionManager` (`HashTokenInStore = true`).
  - I12 Mid-login (first factor done, second pending) parks only
    `pending_user_id`; `sessionUserID` stays empty so no protected route is
    reachable. Enforced: `internal/admin/security_api.go` `pendingLogin`.
  - I13 Email OTP: hashed payload, 10-minute TTL, 5 attempts, single-use,
    constant-time compare. Enforced: `internal/service/security.go`
    `BeginEmailOTP`/verify path.
  - I14 OIDC uses state + PKCE S256 and verifies ID-token signature,
    issuer, audience, expiry and nonce; JIT provisioning only via verified
    email. Enforced: `internal/service/oidc.go` `AuthCodeURL`/`Exchange`.
  - I15 Password policy (length, classes, common/pattern lists, score) is
    enforced server-side on every create/reset/change path. Enforced:
    `internal/service/password.go` `DefaultPasswordPolicy`,
    `AssessPasswordStrength`.
- sinks: session store writes, user rows, mail sending (OTP).

### S4 Admin API (studio JSON)
- paths: `internal/admin/*_api.go`, `internal/admin/router.go`,
  `internal/admin/api.go`, `internal/admin/spa.go`
- reached by: P2, P3
- input: JSON bodies, URL params, upload metadata, SSE subscription
- invariants:
  - I16 Every handler resolves the session user through `apiUser` (401 when
    missing, inactive, or password stamp stale). Enforced:
    `internal/admin/api.go` `apiUser`.
  - I17 Every state-changing route is wrapped in `apiWithCSRF`
    (constant-time compare of `X-CSRF-Token`). Enforced:
    `internal/admin/api.go` `apiWithCSRF`, route table in `apiRouter`.
  - I18 Rights are checked in the service layer, default-deny, per path and
    kind. Enforced: `internal/core/permission.go` `HasPermission`,
    `internal/service/*.go` (e.g. `documents.go`, `objects.go`, `assets.go`).
  - I19 Grid, search, quick-search and SSE event streams filter results by
    the caller's view rights; non-admins get emptied event `data` and only
    their own jobs. Enforced: `internal/admin/search_api.go`,
    `internal/admin/events_api.go` `apiEvents`,
    `internal/admin/objects_grid_api.go`.
  - I20 Preview/editmode responses are session + can_view gated, `noindex`,
    `no-store`, `frame-ancestors 'self'`. Enforced:
    `internal/admin/preview_api.go` `apiDocumentPreview`. The only way to
    see a draft without a session is a time-limited link (I45).
  - I45 A time-limited link (`/_tonkago/share/<token>`) opens one page or
    file for at most 90 days. The token has 256 random bits and only its
    hash is stored. Creating, listing and ending need the publish right on
    the element. Every request checks again that the creator is active and
    still has this right. Unknown, expired and revoked links look the same.
    Files of a page need a signature bound to the link, file and size.
    Passwords use Argon2id. Attempts are counted per link, so changing the
    client address does not help; someone with the address can block the
    form for a while. Answers are `noindex` and `no-referrer`. The page is
    rendered with the rights of its creator for a visitor without an
    account: it never contains autosaved drafts, also not of embedded
    snippets, and its trees, lists and lookups return only published pages
    and objects and the shared page itself. A snippet or page that somebody placed
    on it is shown in its saved state, and a template that lists an asset folder shows the files
    that the creator may view (intended for draft galleries). Enforced: `internal/service/share_links.go`,
    `internal/admin/share_public.go`, `internal/admin/preview_api.go`
    `previewScope`, `internal/service/render_tree.go` `BindSharedTrees`.
  - I46 Saved drafts (`working_data`), versions and the translation status
    need the view right on the element. Grid filters and bulk changes check
    the rights of every element; password fields cannot be filtered.
    Enforced: `internal/service/objects.go`, `internal/service/documents_versions.go`,
    `internal/service/translation_status.go`,
    `internal/service/grid_conditions.go`, `internal/service/bulk.go`.
- sinks: database writes, cache invalidation, mail sending, file storage,
  job queue.

### S5 Asset upload and delivery
- paths: `internal/admin/assets_api.go`, `internal/admin/chunk_api.go`,
  `internal/admin/replace_api.go`, `internal/service/assets.go`,
  `internal/service/asset_replace.go`, `internal/storage/**`,
  `internal/imaging/**`
- reached by: P2, P3
- input: uploaded bytes, filenames, chunk indices, replace payloads
- invariants:
  - I21 All upload paths (single, chunk, replace) pass the extension
    blocklist (incl. double extensions) and `validateUploadContent`
    (executable magic, containers, shebangs, script markers). Enforced:
    `internal/service/assets.go` `validateFilename`, `validateUploadContent`.
  - I21a Profile pictures are never stored as uploaded: raster formats
    only, size limits before decoding, new PNG from the pixels, and own
    picture only unless `users.manage` is held. Where: `service/avatar.go`.
  - I22 Request bodies are capped (64 MiB single/replace, 65 MiB per chunk
    with a total cap). Enforced: `internal/admin/assets_api.go`,
    `internal/admin/chunk_api.go`, `internal/admin/replace_api.go`.
  - I23 Storage keys are content-addressed (`ab/cd/<sha256>.<ext>`); no
    user-controlled filesystem path is used. Enforced:
    `internal/storage/storage.go` `Key`, `Save`.
  - I24 Public delivery sends `nosniff` and `attachment` for `text/html`;
    public access requires a published reference. Files of published
    objects, of properties and of selected folders also need the signature
    of a page that outputs them. The original of an image needs that signature
    or a link in published content. Editors must be allowed to view every file
    they release this way. Enforced: `internal/service/asset_links.go`,
    `asset_reference_access.go`,
    `internal/web/router.go` `assetDownload`,
    `internal/service/assets.go` `OpenContentPublic`/`HasPublicReference`.
- sinks: filesystem writes, image/video transcoding (ffmpeg, librsvg),
  thumbnail cache.

### S6 Studio SPA
- paths: `TonkaGoStudio/src/**`
- reached by: P2, P3 (their browsers)
- input: API responses, editor input, plugin bridge messages, URL fragments
- invariants:
  - I25 All API access goes through `TonkaGoStudio/src/api/client.ts` (no raw
    `fetch`), and the iframe bridge accepts only same-origin
    `postMessage` envelopes. Enforced: `TonkaGoStudio/src/api/client.ts`,
    `TonkaGoStudio/src/studio/pluginBridge.ts` `PluginBridgeHost`.
  - I26 HTML sinks (`innerHTML`, `dangerouslySetInnerHTML`) receive only
    WYSIWYG values that were sanitized server-side on save. Enforced:
    `TonkaGoStudio/src/studio/wysiwyg.ts`, `internal/core/htmlsan/sanitize.go`
    `Sanitize` (applied in `internal/service/documents.go` save/publish).
- sinks: DOM injection, iframe `src` assignment, dynamic module import of
  bundle studio modules.

### S7 Bundles and plugins
- paths: `bundle/bundle.go`, `internal/bundlehost/`, `integration.go`,
  `fieldtype.go`, `hooks.go`, `internal/admin/router.go` (plugin guard),
  `internal/editables/**`
- reached by: P4 (code), P2/P3 (requests to plugin routes)
- input: manifest declarations, plugin HTTP handlers, studio module JS,
  brick manifests/assets, hook callbacks
- invariants:
  - I27 Every `/admin/plugins/<key>` route requires a session, the
    password-stamp check, CSRF for non-GET/HEAD/OPTIONS, and all manifest
    permissions. Enforced: `internal/admin/router.go` `Router` (protected
    handler).
  - I28 Bundles reach the host only through the rights-scoped `bundle.Host`
    interface (no `*AppState`). `bundle.Access` is opaque: bundles obtain it
    only via `AccessFromRequest`, `UserAccess` (current rights of an
    existing, active user) or `SystemAccess(reason)` (logged per write);
    a zero value is rejected. The import (`ObjectImportHost`), saved states
    (`ObjectStateHost`), inherited values (`ObjectQuery.Inherited`) and the
    choices of `ClassDetail` follow the rights of the caller, including
    hidden parents. Enforced: `internal/bundleaccess`,
    `bundle/bundle.go` `Host`, `internal/bundlehost/`.
  - I47 Texts in CSV exports cannot run as a formula, also with another list
    separator. Enforced: `internal/core/csvtext.go`.
  - I48 The PIM import reads files that often come from suppliers. Excel
    files are read as a stream: size, unpacked size, tags, sheets, shared
    strings, cells and time are limited, and only needed parts are unpacked.
    Enforced: TonkaGoPIM `importer/workbook.go`.
  - I29 Plugin HTML is framed same-origin only; generated integration JS is
    served by the host, never by bundle handler code. Enforced:
    `internal/admin/router.go` (CSP `frame-ancestors 'self'`,
    `IntegrationJS` branch).
  - I30 Brick field manifests are validated at load; unknown field types
    are skipped, disk bricks override bundle bricks by key only. Enforced:
    `internal/editables/editables.go` `LoadAreaBricks`.
  - I31 Site forms (`site/form`) validate every field server-side against
    the Go definition (allowed choices only, one value per field, no
    control characters, length limits); the browser check is advisory.
    Bot checks run before any processing: honeypot (silent fake success),
    time trap from the signed CSRF token, optional JS token and captcha
    verified server-side (fail closed when required but unconfigured).
    Redirects are local only; mail recipients from fields must be email
    fields. Enforced: `site/form/validate.go`, `site/forms.go` `Handle`,
    `internal/web/forms_guard.go`, `internal/service/captcha.go`.
  - I50 The CAPTCHA set in Studio needs `settings.manage`. The secret key is
    sealed with a key derived from the session secret, never returned and
    never sent to another provider than the one it was entered for. The
    provider addresses are fixed in the code. `TONKAGO_CAPTCHA_*` wins.
    Enforced: `internal/service/captcha_settings.go`.
  - I51 The maintenance mode needs `settings.manage` for the website, for all
    websites without a restriction to single ones. Texts are plain text and
    escaped. Only a valid Studio session of a user who manages the settings
    or may view pages of the website passes the lock. The check only reads
    the session. When the setting cannot be read, the last known state stays.
    The lock hides pages and stops forms; it does not protect files or the
    public routes of bundles. Enforced: `internal/service/maintenance.go`,
    `internal/web/maintenance.go`, `internal/admin/maintenance_api.go`.
  - I32 Form uploads are allowlisted by extension *and* content (signature
    sniffing, UTF-8 text check, image header decode with pixel cap; no SVG
    or HTML), size/count-limited per field and per request, renamed to safe
    names and stored as private system assets. Mail placeholders are
    HTML-escaped and header values stripped of CR/LF. Enforced:
    `site/form/files.go`, `internal/service/assets.go` `CreateSystemAsset`,
    `internal/service/mail_placeholders.go`, `internal/service/mail.go`.
  - I33 Form flows bind several steps to one draft object only through a
    signed, expiring HttpOnly cookie (HMAC over name/id list, 6 h
    sliding, max. 5 entries); object ids never appear in pages or form
    fields. Enforced: `internal/service/form_security.go` `SignFlows`/
    `VerifyFlows`, `internal/web/forms_flow.go`, `site/forms.go`.
- sinks: in-process code execution, database via Host, mail via Host,
  public routes registered by bundles.

### S8 Configuration and deployment
- paths: `internal/service/config.go`, `cmd/tonkago/main.go`,
  `migrations/**`, `Dockerfile`, `docker-compose*.yml`
- reached by: P5
- input: `TONKAGO_*` environment variables, migration files, compose files
- invariants:
  - I36 `serve` requires `TONKAGO_SESSION_SECRET` (>= 64 chars); secrets
    come only from the environment, never from the repository or logs.
    Enforced: `internal/service/config.go` `requiredEnv`,
    documented in `docs/deployment.md`.
  - I37 `X-Forwarded-*` is honored only from `TONKAGO_TRUSTED_PROXIES`
    prefixes. Enforced: `internal/service/config.go` (proxy parsing),
    `internal/service` `FormClientIP`. Bundles read the visitor address
    through `bundle.ClientAddressHost`, never from `r.RemoteAddr`.
  - I38 Migrations are forward-only, embedded, and applied with
    out-of-order allowed so the squashed registry never blocks startup.
    Enforced: `embed.go` `MigrationsFS`, migration runner in
    `internal/store`.
- sinks: process configuration, database schema.

### S9 Data layer
- paths: `internal/store/**`
- reached by: P2, P3 (via services), P1 (via public read paths)
- input: all persisted values (JSONB object data, paths, keys, tokens)
- invariants:
  - I34 All SQL is parameterized sqlc-generated code; no string-built
    queries with user input, `ORDER BY` via allowlists. Enforced:
    `internal/store/queries/*.sql` + generated `internal/store/*.go`
    (project rule, ARCHITECTURE.md §13).
  - I35 Subtree path rewrites (move/rename) use ESCAPE-secured LIKE
    patterns so `%`/`_` in keys cannot rewrite foreign subtrees. Enforced:
    `internal/store/queries/move.sql`, `internal/store/queries/tree_ops.sql`.
- sinks: PostgreSQL.

### S10 AI features (TonkaGoAI bundle)
- paths: TonkaGoAI `flow_engine.go`, `automations_api.go`,
  `actions_api.go`, `pagebuilder_api.go`, `theme_api.go`,
  `internal/automation/**`, `provider/**`
- reached by: P8 (content), P1 (flow webhooks), P2/P3 (AI permissions)
- input: prompts, stored content, webhook bodies, model answers, flow graphs
- invariants:
  - I39 Flows run with the current rights of their owner. No node touches
    users, roles, credentials or settings. Enforced: `automations_api.go`
    `flowAccess`, `internal/automation/validation.go`.
  - I40 After a model was asked in a run, publishing, deleting, live page
    settings, mail and HTTP steps stop unless the stored step approves it.
    Expressions and AI drafts cannot approve. Enforced: `flow_engine.go`
    `visit`, `internal/automation/catalog.go` `ActsOutside`,
    `flow_templates.go`. The system prompts also mark input as content,
    which lowers the risk but is no boundary.
  - I41 `mail.send` needs view and publish rights on the mail document and
    the SMTP profile right of its website. Enforced: `flow_engine.go`
    `mailProfile`.
  - I42 Webhooks need a random token of at least 32 characters, compared in
    constant time. Calls are limited per flow, unknown tokens per client.
    Enforced: `automations_api.go` `serveWebhook`, `webhook_limit.go`.
  - I43 Outbound requests check the resolved address; private targets need
    an administrator. Enforced: `bundle/outbound`, `automations_api.go`.
  - I49 Suggested texts and tags for images are model answers, so untrusted:
    limited to known languages and existing tags, shown as plain text and
    saved only when a person chooses them. Enforced: `assets_api.go`.
  - I44 The theme assistant writes only theme files and only after a person
    applies the proposal. Enforced: `theme_api.go`, `ProjectFilesHost`.
- sinks: content writes, mail, HTTP requests, provider costs, theme files.
- known limits: a flow reacting to a saved draft starts a new run without
  the mark of I40. A template file is trusted code once applied.

## Global invariants
- G1 Authorization is default-deny and enforced in the service layer;
  handlers contain no business logic. Enforced: `internal/core/permission.go`,
  `internal/service/*.go` (ARCHITECTURE.md §13).
- G2 Rich-text/WYSIWYG values are sanitized with an allowlist on save
  (and again on the render path for wysiwyg-shaped values). Enforced:
  `internal/core/htmlsan/sanitize.go` `Sanitize`,
  `internal/service/documents.go`, `internal/core/fields/field_wysiwyg.go`.
- G3 Every endpoint has at least one 401 (no session) and 403 (no right)
  test. Enforced: `internal/admin/*_test.go`, `scripts/test.sh`,
  `scripts/test-db.sh` (ARCHITECTURE.md §16).
- G4 No secrets in code, tests, logs, or examples; the event log covers
  login, failed attempts, publish, delete, and account and role changes.
  Entries are best effort and expire after 30 days. Enforced: project rule
  (ARCHITECTURE.md §13), `internal/admin/events_log.go`
  `emitSecurityEvent`, `internal/admin/account_events_test.go`.