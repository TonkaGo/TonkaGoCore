# Deployment

Patina ships as a single binary with embedded migrations. Code and mutable data
are kept apart: the image is read-only, everything a deployment may change lives
under `PATINA_DATA_DIR` (`/data` in the image).

## Configuration

| Variable | Required | Default | Meaning |
|---|---|---|---|
| `PATINA_DATABASE_URL` | yes | – | PostgreSQL URL |
| `PATINA_SESSION_SECRET` | yes (serve) | – | ≥64 characters, random |
| `PATINA_BIND_ADDR` | no | `0.0.0.0:8080` | HTTP listen address |
| `PATINA_DB_MAX_CONNECTIONS` | no | `10` | Pool size |
| `PATINA_COOKIE_SECURE` | no | `true` | `Secure` session cookie; set `false` only for plain-HTTP local tests |
| `PATINA_DATA_DIR` | no | `./data` | Mutable data root (`/data` in the image) |
| `PATINA_LOG` | no | `info,patina=debug` | `slog` level; only the leading global level is applied, per-module directives are ignored |
| `PATINA_VERSIONS_KEEP_STEPS_DOCUMENTS` | no | `10` | Newest document versions the cleanup job always keeps |
| `PATINA_VERSIONS_KEEP_DAYS_DOCUMENTS` | no | `30` | Age in days for document versions outside the steps window |
| `PATINA_VERSIONS_KEEP_STEPS_ASSETS` | no | `10` | Newest asset versions the cleanup job always keeps |
| `PATINA_VERSIONS_KEEP_DAYS_ASSETS` | no | `30` | Age in days for asset versions outside the steps window |
| `PATINA_VERSIONS_KEEP_STEPS_OBJECTS` | no | `10` | Newest object versions the cleanup job always keeps |
| `PATINA_VERSIONS_KEEP_DAYS_OBJECTS` | no | `30` | Age in days for object versions outside the steps window |

The `KEEP_STEPS` window is absolute: the newest `KEEP_STEPS` versions of an
element are never deleted, regardless of their age, so a backup history
always remains. The `KEEP_DAYS` age rule applies only to versions outside
that window. Additionally protected (see ARCHITECTURE_GO.md §5.7, rule 9)
are pinned versions and the newest published version of an element.

Built-in templates are embedded in the binary; `PATINA_BUILTIN_TEMPLATES_DIR` is
no longer used. Overriding them works through `data/templates` alone.

Generate a session secret with `openssl rand -hex 48` (96 characters).

`PATINA_DATA_DIR` contains:

```
data/
├── templates/   # overrides built-in templates by file name
├── static/      # own static assets
├── storage/     # uploads/assets
└── extensions/  # extensions/plugins (post-v1)
```

Templates from the image are loaded first, then `data/templates` overrides files
with the same name. An update never overwrites user templates.

## Docker Compose

```bash
cp .env.example .env
# edit .env: set PATINA_SESSION_SECRET (>=64 chars) and, if needed, the database URL
docker compose up -d --build
docker compose ps
```

Create the first admin user (the password is read from the environment, never
from the command line):

```bash
docker compose exec -e PATINA_USER_PASSWORD='change-me-please' patina \
  /app/patina user create admin admin@example.com Administrator --admin
```

Open <http://localhost:8080/admin/login>. For a non-local deployment put a TLS
terminating reverse proxy in front and keep `PATINA_COOKIE_SECURE=true`.

The Compose file runs the container read-only with a writable `/data` volume and
a `tmpfs` for `/tmp`; PostgreSQL data is stored in the `postgres-data` volume.

## Updating and rolling back (Docker)

Migrations are embedded in the binary and run when `patina serve` starts (and
with `patina migrate`). They are forward-only.

```bash
# build or pull the new image tag
docker compose pull patina        # or: docker compose build
docker compose up -d
docker compose logs -f patina
```

Rollback by starting the previous image tag:

```bash
PATINA_IMAGE_TAG=0.1.0 docker compose up -d patina
```

Migrations are not reversed automatically. Keep the previous database backup
until the new version is verified.

## Migrating from the Rust version (sqlx to goose)

Databases provisioned by the Rust implementation carry their migration history
in `_sqlx_migrations`. The first `patina migrate` (or `patina serve` start) with
the Go binary performs a one-time transfer:

1. Successful rows of `_sqlx_migrations` are copied into the goose registry
   `goose_db_version` (original timestamps preserved, advisory-locked).
2. The legacy table `_sqlx_migrations` is dropped.
3. Remaining migrations are applied as usual.

`patina migrate status` afterwards lists the imported versions as `ok`.
Failed legacy rows are not imported; if any exist, inspect them before
migrating.

Side effects of the switch:

- **Sessions**: the `tower_sessions` table (migration 0002) is superseded by
  the `scs` sessions table (migration 0004). Existing sessions become invalid
  and every user logs in once more.
- **Password hashes** stay valid: Argon2id PHC hashes are read back with the
  parameters stored in the hash.
- **Templates**: built-in templates are embedded in the Go binary;
  `data/templates` overrides keep working unchanged.
- The `PATINA_BUILTIN_TEMPLATES_DIR` variable is ignored.

## Kubernetes (Helm)

Build and push the image, then create the secrets:

```bash
docker build -t registry.example.com/patina:0.1.0 .
docker push registry.example.com/patina:0.1.0

kubectl create namespace patina
kubectl -n patina create secret generic patina-secrets \
  --from-literal=database-url='postgres://patina:secret@postgres.example.com:5432/patina' \
  --from-literal=session-secret="$(openssl rand -hex 48)"
```

Install the chart:

```bash
helm upgrade --install patina deploy/helm/patina \
  --namespace patina \
  --set image.repository=registry.example.com/patina \
  --set image.tag=0.1.0 \
  --set secrets.existingSecret=patina-secrets \
  --set ingress.enabled=true \
  --set ingress.hosts[0].host=cms.example.com
```

The chart runs the container as UID/GID `10001` with a read-only root
filesystem, drops all capabilities and mounts a PVC at `/data`. Probes use
`/healthz` and `/readyz`.

On `helm upgrade`, a pre-upgrade Job runs `patina migrate` before the new
Deployment rolls out. On a fresh install the application migrates at startup.
Migrations are idempotent.

Rollback:

```bash
helm history patina -n patina
helm rollback patina 1 -n patina
```

The application image tag is part of the release, so `helm rollback` also
restores the previous image.

## Backups

Back up both persistent pieces:

- the database (`pg_dump` or your provider's snapshot),
- the `PATINA_DATA_DIR` volume (uploads, user templates, static assets).

Restore the database first, then the volume, and start the same or a newer
image. Because migrations are forward-only, restoring an old database with a
newer image is not supported; restore the matching image tag as well.

## Security checklist

- Terminate TLS outside Patina; keep `PATINA_COOKIE_SECURE=true`.
- Use a random `PATINA_SESSION_SECRET` of at least 64 characters and rotate it
  by logging everyone out.
- Keep database URLs and session secrets in a Secret, not in values or the
  repository.
- The image runs as non-root (`10001`); do not override the security context.
- Restrict database access to the application and backup jobs.
