# Deployment

TonkaGo ships as a single binary with embedded migrations. Code and mutable data
are kept apart: the image is read-only, everything a deployment may change lives
under `TONKAGO_DATA_DIR` (`/data` in the image).

## Configuration

| Variable | Required | Default | Meaning |
|---|---|---|---|
| `TONKAGO_DATABASE_URL` | yes | – | PostgreSQL URL |
| `TONKAGO_SESSION_SECRET` | yes (serve) | – | ≥64 characters, random |
| `TONKAGO_BIND_ADDR` | no | `0.0.0.0:8080` | HTTP listen address |
| `TONKAGO_DB_MAX_CONNECTIONS` | no | `10` | Pool size |
| `TONKAGO_PUBLIC_SCHEME` | no | `https` | Scheme of absolute links built without a request, e.g. in mails; set `http` only for local tests |
| `TONKAGO_COOKIE_SECURE` | no | `true` | `Secure` session cookie; set `false` only for plain-HTTP local tests |
| `TONKAGO_DATA_DIR` | no | `./var` | Mutable data root (`/data` in the image); project folders see [below](#project-folders) |
| `TONKAGO_AUTO_MIGRATE` | no | `true` | Run migrations on start, see [Running migrations by hand](#running-migrations-by-hand) |
| `TONKAGO_ADMIN_DIST_DIR` | no | – | Folder of the built studio, served under `/admin`; set in the image |
| `TONKAGO_FRONTEND_DIST_DIR` | no | – | Vite build of the project; the server copies it to `static/` in the data folder when it starts |
| `TONKAGO_STUDIO_CONFIG` | no | `config/studio.yaml` | [Colour styles of the Studio](#studio-colour-styles). An explicitly configured path must exist. |
| `TONKAGO_STUDIO_STYLE` | no | – | Key of the default colour style. Takes precedence over the system setting and `config/studio.yaml`; an unknown key stops the start. |
| `TONKAGO_WORKFLOWS_FILE` | no | `<data>/config/workflows.json` | [Workflow definitions](documents.md#workflows) |
| `TONKAGO_CACHE_URL` | no | – | Redis URL of the shared cache, see [Cache](#cache-redis); empty = cache in the process |
| `TONKAGO_SSR_CACHE_TTL` | no | `300` | Lifetime of rendered pages in seconds; `0` = off |
| `TONKAGO_SEARCH_URL` | no | – | OpenSearch URL, e.g. `http://opensearch:9200`; empty = no search engine |
| `TONKAGO_CORS_ALLOWED_ORIGINS` | no | – | Comma-separated origins that may call the [admin API](api.md) from a browser; empty = none |
| `TONKAGO_TRUSTED_PROXIES` | no | – | Comma-separated CIDR prefixes whose `X-Forwarded-For` is trusted |
| `TONKAGO_FORM_RATE_LIMIT` | no | `10` | Form submissions per IP and page in one window |
| `TONKAGO_FORM_RATE_WINDOW_SECONDS` | no | `60` | Length of that window |
| `TONKAGO_MAILER_CONFIG` | no | `config/mailer.yaml` | [Named SMTP profiles](emails.md#named-transports). An explicitly configured path must exist. |
| Variables named by `dsn_env` | per profile | – | One authenticated SMTP DSN per configured profile |
| `TONKAGO_SMTP_HOST` | no | – | Single-server mode only. With no profiles and no host, sending is disabled. |
| `TONKAGO_SMTP_PORT` | no | `587` | Port in single-server mode |
| `TONKAGO_SMTP_USERNAME`, `TONKAGO_SMTP_PASSWORD` | no | – | Login in single-server mode |
| `TONKAGO_SMTP_FROM` | no | – | Sender when neither the mail nor the site sets one |
| `TONKAGO_SMTP_REQUIRE_TLS` | no | `true` | Single-server mode only. Named profiles always require STARTTLS. |
| `TONKAGO_MAIL_DEBUG_TO` | no | – | Send every mail to this address instead of its recipients |
| `TONKAGO_SECURITY_NOTICES` | no | `on` | Daily check for [security updates and new versions](security.md#how-you-hear-about-it); `off` turns it off |
| `TONKAGO_LOG` | no | `info,tonkago=debug` | `slog` level; only the leading global level is applied, per-module directives are ignored |
| `TONKAGO_VERSIONS_KEEP_STEPS_DOCUMENTS` | no | `10` | Newest document versions the cleanup job always keeps |
| `TONKAGO_VERSIONS_KEEP_DAYS_DOCUMENTS` | no | `30` | Age in days for document versions outside the steps window |
| `TONKAGO_VERSIONS_KEEP_STEPS_ASSETS` | no | `10` | Newest asset versions the cleanup job always keeps |
| `TONKAGO_VERSIONS_KEEP_DAYS_ASSETS` | no | `30` | Age in days for asset versions outside the steps window |
| `TONKAGO_VERSIONS_KEEP_STEPS_OBJECTS` | no | `10` | Newest object versions the cleanup job always keeps |
| `TONKAGO_VERSIONS_KEEP_DAYS_OBJECTS` | no | `30` | Age in days for object versions outside the steps window |
| `TONKAGO_VERSIONS_KEEP_STEPS_EMAILS` | no | `100000` | Mails the e-mail log keeps at most |
| `TONKAGO_VERSIONS_KEEP_DAYS_EMAILS` | no | – | Age in days after which a logged mail is deleted; empty = no age limit |
| `TONKAGO_OIDC_ISSUER` | no | – | OpenID Connect issuer URL; empty disables SSO login |
| `TONKAGO_OIDC_CLIENT_ID` | no | – | OIDC client id (with issuer set) |
| `TONKAGO_OIDC_CLIENT_SECRET` | no | – | OIDC client secret (empty for public PKCE clients) |
| `TONKAGO_OIDC_PROVIDER_KEY` | no | issuer host | Identity namespace in `auth_identities` |
| `TONKAGO_OIDC_ALLOW_EMAIL_JIT` | no | `true` | Link/provision by verified email on first SSO login |
| `TONKAGO_PASSWORD_LOGIN_DISABLED` | no | `false` | Turn the password step off globally (SSO/passkey only) |
| `TONKAGO_WEBAUTHN_RP_ID` | no | derived | Passkey relying-party ID (domain; IPs are refused by WebAuthn) |
| `TONKAGO_WEBAUTHN_RP_ORIGIN` | no | derived from bind addr | Passkey origin, e.g. `https://cms.example.com` |
| `TONKAGO_WEBAUTHN_RP_NAME` | no | `TonkaGo Studio` | Display name shown by authenticators |
| `TONKAGO_FORM_UPLOAD_MAX_MB` | no | `20` | Max. request size of a site form with file fields (1–200) |
| `TONKAGO_CAPTCHA_PROVIDER` | no | – | `recaptcha-v3`, `recaptcha-v2`, `turnstile` or `hcaptcha`; empty = no captcha (forms that require one refuse submissions) |
| `TONKAGO_CAPTCHA_SITE_KEY` | with provider | – | Public captcha key |
| `TONKAGO_CAPTCHA_SECRET` | with provider | – | Secret captcha key (server-side verification) |
| `TONKAGO_CAPTCHA_MIN_SCORE` | no | `0.5` | Minimum score for `recaptcha-v3` |

The `KEEP_STEPS` window is absolute: the newest `KEEP_STEPS` versions of an
element are never deleted, regardless of their age, so a backup history
always remains. The `KEEP_DAYS` age rule applies only to versions outside
that window. Additionally protected (see ARCHITECTURE.md §5.7, rule 9)
are pinned versions and the newest published version of an element.

Users with the save right can also delete single versions in the version
history of documents, objects and assets. The newest version, the newest
published version, pinned versions and versions a schedule waits for are
protected.

Every edit of an image saves the picture again. The **originals**, the first
upload and every new version uploaded later, therefore never disappear by
themselves: the cleanup skips them, also when many versions follow. Deleting one
by hand needs an extra confirmation and the delete right.

The content of a deleted asset version is removed from the disk with it, unless
another asset, version or an entry of the trash uses the same content. Content
saved within the last hour stays until `cleanup-orphans` runs.

### Server diagnostics

The CMS service writes structured events to stdout. The supplied Compose
configuration rotates the application container's JSON log at 10 MB and
keeps up to three files, including the active one. Recreate the application
container to apply the settings. Other services, external collectors and
backups have independent retention rules. Restrict Docker and log reader
access to trusted operators. Studio roles do not control Docker access.

The Core handler keeps static event messages, selected IDs, counts, audit
identifiers and error types. It omits raw errors, panic values, request
payloads, paths and arbitrary structured fields. HTTP server diagnostics
use a fixed message. Background job failures use a generic status in
Studio and the event bus. Scheduler history holds up to 200 entries in
memory. Core schedules require an administrator. Bundle schedules follow
the permissions declared by the bundle.

Use constant `slog` messages and stable, non-sensitive identifiers for jobs,
events, operations and system access reasons. Never put secrets in messages
or progress reports. Direct writes to stdout or stderr, separate loggers
and custom storage bypass the Core handler. Rotation does not remove
sensitive data already copied to another system.

### E-mail log

**Communication → E-mail log** stores every mail with sender, recipients,
parameters, attachment names and rendered HTML. Access requires installation-wide
`settings.manage`. A grant restricted to one site is insufficient. Recognized
credential fields and sensitive links are masked before storage. Login code
messages omit content. New delivery failures store a fixed status message.
Attachments are not stored. Free text, addresses and subjects may still
contain personal information. Existing database records are unchanged.

The log keeps the newest 100,000 mails. Change the number (and, if needed, an
age in days) under **Settings → Versions** or with the two `EMAILS`
variables above; the hourly job `core:emaillog-cleanup` deletes the rest. Plan
storage for it: a typical HTML mail takes 10 to 50 KB.

The log holds personal data. Set an age in days when your privacy rules
require one.

### Domains with a port

A site can have a domain with a port, e.g. `localhost:8080` for a local
installation. Requests are matched by host name only; the port is used for the
links the system creates.

## Authentication (OIDC, passkeys, second factor)

Migration 0085 records whether a passkey
credential can sync between devices. A credential created before this upgrade
gets its value from the first successfully verified assertion. Later sign-ins
must match the recorded value. Users keep their existing passkeys.

A 401 from `auth/me` before sign-in indicates an unauthenticated session.
A 401 at `auth/passkey/login/finish` means the assertion was rejected. Check
the deployed Core version, the configured origin and the selected account.
Avoid sharing credential payloads or session cookies.

Besides the password login, the core supports three more sign-in
methods, all optional and disabled until configured:

- **OpenID Connect (SSO):** Authorization Code flow with PKCE against
  any OIDC provider (Keycloak, Authentik, Entra ID, …). First login
  links by subject; with `TONKAGO_OIDC_ALLOW_EMAIL_JIT` a *verified*
  provider email also links an existing account or provisions a new
  SSO-only user (password login disabled for that account). The
  callback is `<origin>/admin/api/v1/auth/oidc/callback`.
- **Passkeys (WebAuthn):** users register credentials in the studio
  profile; login works username-less or as second factor after the
  password. Requires a real domain as RP ID — IP addresses are
  refused by the WebAuthn spec, so on `127.0.0.1` passkeys stay
  disabled with a startup warning.
- **Email code (second factor):** after the password (or OIDC) step,
  a 10-digit code is mailed (10 min valid, 5 attempts, single use,
  stored hashed). Either-factor policy: with both email code and a
  passkey configured, one verified factor completes the login.
  SSO logins ask for the same second factor, passkeys included.
- **Reset by an admin (lost device):** Studio → Users → user → "Reset 2FA"
  (`POST /admin/api/v1/users/{id}/twofa/reset`) switches the email code
  off and deletes all passkeys of that user. Admin only, never for the
  own account, requires a recent sign-in (password confirmation) and is
  logged (`second factor reset by admin`, actor and target).

Password policy (create/reset/change): at least 12 characters, a
symbol is mandatory, at least three character classes mixed, no
common password, no username/email token and no obvious patterns
(sequences like 123456/abcd, repetitions like aaaa/abcabc, keyboard
walks). The studio login shows a live strength meter (score 0-4 plus
checklist) driven by the same rules, mirrored via `password_policy`
in `/auth/login-options`; the server score decides acceptance.
`TONKAGO_PASSWORD_LOGIN_DISABLED=true` removes the password step for
everyone (keep a break-glass admin via CLI `user reset-password` in
mind — it sets a password but login stays SSO/passkey-only while the
switch is on).

Generate a session secret with `openssl rand -hex 48` (96 characters).

### Project folders

`TONKAGO_DATA_DIR` contains:

```
var/
├── templates/   # default location of the active theme (TONKAGO_THEMES_DIR)
├── static/      # own static assets
├── storage/     # uploads/assets
└── cache/       # local cache files
```

Project-owned paths are configurable (editor style — a project owns its
theme, bricks and data while the CMS core is a Go dependency):

| Variable | Default | Content |
|---|---|---|
| `TONKAGO_DATA_DIR` | `./var` | Mutable data (storage, cache, static) |
| `TONKAGO_THEMES_DIR` | `<data>/templates` | Active site theme (customer-owned, core never writes here) |
| `TONKAGO_BRICKS_DIR` | `<data>/bricks` | Bricks of the project |
| `TONKAGO_EDITABLES_DIR` | `<data>/editables` | Additional editable types (base types are fixed in the core) |

Templates of bundles are loaded first, then the theme directory overrides files
with the same name. The Core has no templates of its own. An update never overwrites user templates.

### Multisite themes

With multiple sites, a site can override individual templates of the
default theme: put files under `templates/sites/<site-key>/` using the
same relative paths (e.g. `sites/shop/site/layout.html`). Resolution
per site is: the site theme file wins, otherwise the default theme
file applies. Sites without a `sites/<key>` directory (and single-site
installs) use the default theme unchanged. Page/form controllers can
be scoped to one site the same way (`tonkago.WithSiteDocumentController` /
`tonkago.WithSiteDocumentFormController` in project code, keyed by the
site key from the sites table); unscoped registrations serve every
site. Project code usually groups registrations per template area in
its own controller folders (`controllers/<area>/`, multisite projects
under `controllers/sites/<site-key>/<area>/`) and wires them with
`tonkago.WithActions` / `tonkago.WithSiteActions` (action controllers:
one struct per area, one method per page — see `docs/controllers.md`)
or the lower-level `tonkago.WithControllers` /
`tonkago.WithSiteControllers` — page and
form controllers may also register separately (form-only is allowed;
the registry merges per site + template). A page can also pin one
registered controller key in its settings (the document's `controller`
field, independent of the template — validated for the page's site
only; the studio lists the site's controllers via `GET /controllers`). A registration can also fix
the rendered view and layout (`tonkago.WithView(...)` /
`tonkago.WithLayout(...)` options, or the `View`/`Layout` fields of
`site.Registration`) and fixed parameters (`tonkago.WithParams(...)`,
handed to the controller as `DocumentRequest.Params` /
`DocumentFormRequest.Params`); site-scoped values win over global ones, while
runtime query/form values stay separate. The former `WithPage…` /
`Page…` spellings remain available as aliases. The template listing endpoints (`/document-templates`,
`/email-templates`, document areas) accept an optional `?site_id=` to
resolve against that site's theme.

### Static page generation

A document can opt into static rendering in its settings (toggle +
lifetime in minutes; 0 = no time limit, dependency checks still apply). The first
public request after a publish renders the page, stores it under
`static-pages/<document-id>.html` in the asset storage and stamps
`static_generated_at`; fresh requests serve the stored file. Pages
with a form controller always render dynamically (per-request CSRF
tokens must never be baked into a shared file).

### Studio cache actions

Open the document content settings under **Static page generator**.
Studio shows the last known generation time and the saved cache mode.
Automatic entries use the main domain. Expired entries may have no timestamp.
The page and site actions mark HTML stale using the same PostgreSQL markers
as content changes. Existing files can remain until the next eligible render.
Browser caches keep their normal lifetime.

Regeneration runs the public renderer in process with a fresh anonymous
GET for the configured main domain. It sends no network request. It checks
the resolved site and document again before rendering. Forms, controllers,
dynamic bricks, redirects and named routes can prevent warming. A successful
write warms the configured backend. With process-local memory only the
instance handling the request receives the new automatic entry.

The optional warm switch applies to publications from that open Studio
tab. Scheduled and API publications retain lazy generation. See the
[cache API](api.md#document-cache).

## Cache (Redis)

The server can reuse rendered HTML for plain GET requests on a configured
domain. Each entry is scoped to the site, host, request path, document ID
and published revision. Both the shared SSR cache and static files
use [dependency checks](performance.md#html-cache-dependencies). The next
eligible request rebuilds stale HTML. The server does not pre-render pages
when content is saved. Browser and proxy caches can reuse previously
served HTML for the advertised 60 seconds.

To check a page, request the same URL twice without a query string.
A server cache hit includes `X-Tonkago-Cache: hit`. Named routes,
passthroughs, authorization headers, form flows, flash messages and
[dynamic controllers](controllers.md) bypass the output cache. Pages
with static generation enabled use their own file and lifetime.
A file hit returns `X-Tonkago-Cache: static-hit`. Both hit paths skip
template rendering, including tree helpers, brick rendering and object
lookups performed by the template. Routing and publication checks still
run. If brick submit handlers are registered the server can read editable
rows before a hit to detect forms.

Use the automatic cache for pages that depend on frequently updated
content. Choose the static page generator for stable public pages. The
first eligible request writes the file. A lifetime of zero keeps it until
the page is invalidated. Changes to tracked menus, CMS content and
translations invalidate stored HTML even when the lifetime is zero. A positive lifetime
in minutes bounds staleness. Avoid visitor-specific output in custom
template helpers because the server cannot infer their dependencies.
Clear cached output after changing templates or registering new brick
actions. Regenerate affected static pages by republishing them.

Without configuration an in-process memory cache is used; set
`TONKAGO_CACHE_URL=redis://host:6379` to share the cache across
instances. `TONKAGO_SSR_CACHE_TTL` (seconds, default 300, 0 = off)
limits the page lifetime. `tonkago cache clear` empties the Redis cache
(prefixed keys only). The studio cache actions (clear cache /
reload extensions) also reload the templates from disk, so the
studio template listing always matches the theme directory without
a restart. For production set a Redis password
(`redis://:password@host:6379`).

## Quickstart (fresh server, Docker)

For a first installation on a fresh server, the Skeleton has an installer. It
writes a generated `.env`, builds the project, starts the stack and
creates the first admin user:

```bash
git clone https://github.com/TonkaGo/skeleton.git
cd skeleton
bash scripts/quickstart.sh --dry-run   # preview
bash scripts/quickstart.sh            # install + start
```

Requires Docker with Compose v2. `ADMIN_USER` / `ADMIN_PASSWORD`
env vars override the defaults; generated passwords print once.
For new versions see [Updating TonkaGo](#updating-tonkago).

## Docker Compose

```bash
test -f .env.local || cp .env.example .env.local
# TONKAGO_SESSION_SECRET must be set to a fresh secret. Compose uses postgres as the database host.
bash ./scripts/dev.sh
bash ./scripts/dev.sh ps
```

Create the first admin user (the password is read from the environment, never
from the command line):

```bash
bash ./scripts/dev.sh exec -e TONKAGO_USER_PASSWORD='change-me-please' tonkago \
  /app/tonkago user create admin admin@example.com Administrator --admin
```

Open <http://localhost:8080/admin/login>. For a non-local deployment put a TLS
terminating reverse proxy in front and keep `TONKAGO_COOKIE_SECURE=true`.

Public form controllers default to 10 attempts per IP and document per 60
seconds. Set `TONKAGO_FORM_RATE_LIMIT` and
`TONKAGO_FORM_RATE_WINDOW_SECONDS` to positive integers to adjust this.
Set `TONKAGO_TRUSTED_PROXIES` to a comma-separated list of trusted proxy CIDR
prefixes before relying on `X-Forwarded-For`. Without it, only the direct
connection address is used. Restrict direct access to the application and
ensure each trusted proxy removes or correctly appends untrusted forwarding
headers. Otherwise the address limit may be bypassed or all visitors may
share one limit. Use TLS and secure cookies in production.

The Compose file runs the container read-only with a writable `/data` volume and
a `tmpfs` for `/tmp`; PostgreSQL data is stored in the `postgres-data` volume.

### Limits

Give the application container a memory and process limit, so that a runaway job
cannot take the whole host. `/tmp` is a `tmpfs` and counts as memory. The Skeleton
uses 4 GB and 512 processes (`TONKAGO_MEMORY_LIMIT`, `TONKAGO_PIDS_LIMIT`). Four
images of 108 megapixels processed at once were measured at 2.6 GB.

### Monitoring

Let an external monitor call `/readyz`. It returns 503 when the database cannot
be reached. `/healthz` only shows that the process answers, so a stopped database
stays unnoticed there. Container health checks keep using `/healthz`, because
`/readyz` also returns 503 in maintenance mode. A restart would not help in either
case.

### Local email tests with Mailpit

**Check the active SMTP configuration first.** The override changes
single-server variables only. Named profiles can still deliver through
their real servers. Use a separate test installation without an active
`config/mailer.yaml` and leave `TONKAGO_MAILER_CONFIG` unset.

For a local test installation, opt in to the Mailpit override.

```bash
docker compose --env-file .env.local -f docker-compose.yml -f docker-compose.mailpit.yml up -d
```

Mailpit captures SMTP messages instead of delivering them. Its web UI is
available at <http://127.0.0.1:18025>; set `TONKAGO_MAILPIT_HTTP_PORT`
to change the host port. SMTP is reachable only inside the Compose network.
The override points TonkaGo at Mailpit, clears SMTP credentials and uses
`no-reply@example.test` as the default sender. The UI has no login: use
synthetic data only. Mailpit's inbox is temporary and is lost on recreation.
It also clears `TONKAGO_MAIL_DEBUG_TO` so local confirmations go only to
their synthetic Mailpit recipients. The base Compose configuration passes
the SMTP and debug settings through from its environment; setting an SMTP
host there enables real delivery after the service is recreated.
`TONKAGO_MAIL_DEBUG_TO`, when set, replaces recipients in both the SMTP
envelope and message headers for Studio and form sends. It does not replace
the SMTP server: use Mailpit for isolated testing. An unconfirmed SMTP DATA
response or a logging failure after acceptance is an unknown delivery outcome;
retrying may produce duplicates.

Newsletter confirmation and unsubscribe links contain bearer tokens in their
query strings. Configure reverse proxies and access logs to omit or redact
the query string for `/b/newsletter/confirm` and `/b/newsletter/unsubscribe`
(older mails use `/_tonkago/newsletter/*`); do not place third-party resources on
these pages. Public token actions use the form rate-limit and trusted-proxy
settings above. Project forms must validate explicit consent and pass the
displayed text to the newsletter helper. For confirmation mail the site's
main domain is required. Links in mails use `TONKAGO_PUBLIC_SCHEME` (default
`https`; set `http` for local development only).

Bulk delivery belongs to the TonkaGoNewsletter bundle. Its sending speed,
daily limit and sending window are set in the Studio;
`TONKAGO_NEWSLETTER_HOURLY_LIMIT` is the default hourly limit (60) and `0`
turns bulk delivery off. Publish SPF, DKIM and DMARC records for the sender
domain before the first campaign, otherwise mailbox providers file bulk mail
as spam.

The command recreates TonkaGo with the test SMTP configuration. Do not use
this override in production or with real recipients. To return to the
normal Compose configuration, recreate TonkaGo without the override; its
normal SMTP configuration must then be supplied separately.

## Updating TonkaGo

In a project based on the Skeleton, one command of the
[project tool](project-tool.md) finds the newest version, makes
a backup and updates the site:

```bash
tonkago update --check   # only show the new versions
tonkago update
```

The command raises Core, Studio and the bundles in `go.mod` and the images in the
`Dockerfile`, builds the project and calls `scripts/update.sh`.

Each part has its own [version](versions.md), recorded in `go.mod` of the project:

| Part | Package | Update on its own |
|---|---|---|
| Core | Go module and image `ghcr.io/tonkago/core` | `tonkago update core` |
| Studio | image `ghcr.io/tonkago/studio` and Go module with its texts | `tonkago update studio` |
| Bundles | one Go module each | `tonkago update forms` |

The Core image contains the server and the programs for images and videos.
Bricks and templates belong to the project. Studio and bundles name the lowest
versions they need. `tonkago version --check` compares them on the new image
before the site is touched.

The [Skeleton guide](https://github.com/TonkaGo/skeleton#upgrade) describes the
options and what happens when an update fails.

## Updating and rolling back (Docker)

Migrations are embedded in the binary and run when `tonkago serve` starts (and
with `tonkago migrate`). Core and every bundle have their own version table
(`goose_db_version`, `goose_bundle_<key>`).

### Running migrations by hand

```bash
tonkago migrate status                      # applied (last 5) and pending, core + bundles
tonkago migrate                             # apply everything pending (core, then bundles)
tonkago migrate up --to 75                  # up to and including version 75 (core)
tonkago migrate up --one --bundle shop      # only the next pending migration of a bundle
tonkago migrate apply 75 up                 # run exactly one version (e.g. after a failed run)
tonkago migrate down --yes                  # revert the latest migration (core)
tonkago migrate down --to 70 --yes          # revert down to 70 (70 stays applied)
tonkago migrate redo --yes                  # revert and re-apply the latest one
```

`down`, `redo` and `apply <v> down` revert schema changes and can lose
data; they need `--yes`, so take a `pg_dump` backup first. The base schema
(version 1) is never reverted, and migrations without a `Down` section
cannot be reverted (the command reports the error). With
`TONKAGO_AUTO_MIGRATE=false` the server does not migrate on start: run
`tonkago migrate` yourself before starting a new version (the server then
only warns).

In Docker: `docker compose run --rm tonkago /app/tonkago migrate status`.

```bash
# build or pull the new image tag
docker compose pull tonkago        # or: docker compose build
docker compose up -d
docker compose logs -f tonkago
```

Rollback by starting the previous image tag:

```bash
TONKAGO_IMAGE_TAG=2026.12.0 docker compose up -d tonkago
```

Migrations are not reversed automatically. Keep the previous database backup
until the new version is verified.

## Migrating from older TonkaGo versions

Databases provisioned by an older TonkaGo release may carry their migration
history in a legacy table. The first `tonkago migrate` (or `tonkago serve`
start) performs a one-time transfer:

1. Successful entries of the legacy history are copied into the goose
   registry `goose_db_version` (original timestamps preserved,
   advisory-locked).
2. The legacy table is dropped.
3. Remaining migrations are applied as usual.

Bundle migrations keep their own registry per bundle
(`goose_bundle_<key>`); versions a bundle previously recorded in
`goose_db_version` are adopted into it once on the first start.

`tonkago migrate status` lists the imported versions as `ok`. Failed legacy
entries are not imported; if any exist, inspect them before migrating.

Core ships one baseline, `migrations/0081_initial/up.sql`. Empty databases apply
it once. An existing version 81 database retains its history and data.
Older installations must back up and finish migration 81 with Core commit
`4569abb` before upgrading. Never delete migration records to force a rerun.
The baseline cannot be reverted.
Each bundle retains its own migration directory and version table.

Password hashes stay valid: Argon2id PHC hashes are read back with the
parameters stored in the hash. If a session-store schema changed between
releases, existing sessions become invalid and users log in once more.

## Kubernetes (Helm)

Build and push the image, then create the secrets:

```bash
docker build -t registry.example.com/tonkago:2026.12.0 .
docker push registry.example.com/tonkago:2026.12.0

kubectl create namespace tonkago
kubectl -n tonkago create secret generic tonkago-secrets \
  --from-literal=database-url='postgres://tonkago:secret@postgres.example.com:5432/tonkago' \
  --from-literal=session-secret="$(openssl rand -hex 48)"
```

Install the chart:

```bash
helm upgrade --install tonkago deploy/helm/tonkago \
  --namespace tonkago \
  --set image.repository=registry.example.com/tonkago \
  --set image.tag=2026.12.0 \
  --set secrets.existingSecret=tonkago-secrets \
  --set ingress.enabled=true \
  --set ingress.hosts[0].host=cms.example.com \
  --set tonkago.trustedProxies=10.0.0.0/8
```

With the ingress enabled, `tonkago.trustedProxies` is required (the
CIDR of the ingress controller pods): otherwise every request appears to
come from the controller, and the per-client login and form limits
would lock out all users together.

The chart runs the container as UID/GID `10001` with a read-only root
filesystem, drops all capabilities and mounts a PVC at `/data`. Probes use
`/healthz` and `/readyz`.

On `helm upgrade`, a pre-upgrade Job runs `tonkago migrate` before the new
Deployment rolls out. On a fresh install the application migrates at startup.
Migrations are idempotent.

Rollback:

```bash
helm history tonkago -n tonkago
helm rollback tonkago 1 -n tonkago
```

The application image tag is part of the release, so `helm rollback` also
restores the previous image.

## Media tools and derived files

Video assets need `ffmpeg` and `ffprobe` in the image (the official image
carries them). They read width, height and duration after an upload, a
replaced file or a restored version, and render the video renditions and
posters from the configured thumbnail sizes (never upscaled). Image
thumbnails and video renditions are generated ahead of time after saves and
edits; `POST /admin/api/v1/thumbnails/rebuild` (settings right) regenerates
all of them and backfills missing video metadata. Derived files live under
`TONKAGO_DATA_DIR` (`thumbs/`, `video-thumbs/`) and are removed with their
asset.

## Translations after an update

The studio catalog and the translation tables are installed from the image
on the first start, and again after a catalog change:

```bash
docker compose exec tonkago /app/tonkago translations install
docker compose exec tonkago /app/tonkago cache clear
```

`cache clear` drops the rendered pages; `references migrate` rewrites stored
internal links once after upgrading from versions before the reference
format (`document:<id>` / `asset:<id>`).

## Backups

Back up both persistent pieces:

- the database (`pg_dump` or your provider's snapshot),
- the `TONKAGO_DATA_DIR` volume (uploads, user templates, static assets).

Restore the database first, then the volume, and start the same or a newer
image. Because migrations are forward-only, restoring an old database with a
newer image is not supported; restore the matching image tag as well.

## Security checklist

- Terminate TLS outside TonkaGo; keep `TONKAGO_COOKIE_SECURE=true`.
- TonkaGo sets the baseline headers on every response (`X-Content-Type-Options:
  nosniff`, `Referrer-Policy: strict-origin-when-cross-origin`, and on the
  public site `X-Frame-Options: SAMEORIGIN`). `Strict-Transport-Security` is
  the TLS terminator's job: add it there.
- Use a random `TONKAGO_SESSION_SECRET` of at least 64 characters and rotate it
  by logging everyone out.
- Keep database URLs and session secrets in a Secret, not in values or the
  repository.
- The image runs as non-root (`10001`); do not override the security context.
- Restrict database access to the application and backup jobs.

## Repository boundaries

Core owns the runtime, storage, APIs and built-in editable renderers.
Studio is a separate image with its own version. Bricks are files of the project.
Project themes, site-specific controllers and sample content
belong in the project or demo. Skeleton supplies a small runnable starting
point. Bundles should provide their own domain logic and assets.

Core does not ship a website theme. Development Compose mounts
`../skeleton/templates` at `/app/templates` by default. Set
`TONKAGO_THEMES_HOST_DIR` to the project directory containing `site/`
to override it. For a standalone binary, set `TONKAGO_THEMES_DIR` to
the path visible to the process. Before upgrading, copy customized
layouts, pages and icons into your project. Retain the template names
used by published pages.

The built-in editable renderers under `internal/editables/embedded` stay
in Core. Project templates declare their own brick areas, including the
home and default pages. Site-specific overrides take precedence.

## Related guides

[Cron jobs](cron-jobs.md) · [Scheduled publishing](scheduling.md)

## Studio colour styles

Every user chooses a colour style on the profile page. The Studio ships
TonkaGo, Espresso, Slate, Forest, Berry and Graphite. Add the colours of a
company in `config/studio.yaml`:

```yaml
studio:
  default: acme          # for users without a choice, and the login page
  hide_builtin: false    # true offers only the styles below
  styles:
    - key: acme
      name: Acme
      accent: "#0a7d5a"
      neutral: "#5f6b66" # optional, tint of surfaces and text
      light: {}          # optional, replaces single colours
      dark:
        bg: "#101815"
```

The Studio computes surfaces, text and hover colours for light and dark
mode from `accent`. It darkens or lightens the accent until text on it is
readable (WCAG AA). Values under `light` and `dark` are used as written, so
check their contrast. Their names are the `--tonkago-color-*` properties of
the Studio without the prefix. Colours have the form `#rrggbb`.

The default applies on the login page and to every user who has not chosen a
style. It comes from the first of these that is set:

1. `TONKAGO_STUDIO_STYLE`, for example `forest` or `acme`
2. **Default colour style** in the system settings of the Studio
3. `default` in `config/studio.yaml`
4. TonkaGo

A style with the key of a shipped one replaces it. The file is read at the
start; an invalid file stops the start with the reason. The values are
public because the login page uses them.
