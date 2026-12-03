# Port notes — Rust to Go

The Go port aims for functional parity with the original Rust implementation
(deleted after the completed port; its history lives in the git repository):
same endpoints, CLI commands, environment variables and database schema. This
file lists every deliberate deviation, in both directions — behaviour that is
stricter, looser or simply implemented differently than the Rust code.

## Sessions

| Topic | Rust | Go |
|---|---|---|
| Library | `tower-sessions` + `tower-sessions-sqlx-store` | `alexedwards/scs` + `pgxstore` |
| Cookie content | signed, opaque cookie with the session payload | only the random session ID; all data stays server-side |
| Cookie name | `id` | `session` |
| Expiry | 8 h inactivity only | 8 h inactivity plus a 24 h absolute ceiling (the scs default) |
| Rotation | not implemented | session token is renewed on every successful login (a documented requirement the Rust code did not implement) |

Consequences:

- The `tower_sessions` table (migration `0002`) is superseded by the `scs`
  table (`0004_scs_sessions.sql`); existing sessions become invalid and users
  log in once more.
- `PATINA_SESSION_SECRET` is still required and still validated for length
  (≥64 characters) to keep the deployment contract identical, but it no longer
  signs anything. It exists for configuration parity and future uses
  (e.g. CSRF token integrity or signed links).
- The `sessions` table stores **hashed** tokens (scs ≥ 2.9 hashes session
  tokens before storage), so database contents do not directly leak live
  session IDs.

## Password hashing

- Both implementations hash with Argon2id, `m=19456, t=2, p=1`, PHC string
  format, and read the parameters back from the stored hash, so hashes created
  by either side verify on the other. Verified cross-language against
  `argon2-cffi` (see the permanent test in `internal/service`).
- **Improvement:** when the username is unknown, the Go login verifies a
  dummy hash first so the response time matches a wrong-password attempt.
  The Rust code returned immediately; the architecture documents the
  dummy-hash behaviour, so the port follows the document.
- **Limitation of `golang.org/x/crypto/argon2`:** it implements only Argon2id
  version 19 (v=0x13). Stored hashes with a different algorithm (e.g.
  `argon2i`) or a different version are answered with a malformed-hash error
  instead of being recomputed as the Rust verifier would. Such hashes do not
  exist in either implementation's output.

## CSRF

- Rust compared tokens with plain `==`; Go uses
  `subtle.ConstantTimeCompare`. Both reject a missing session token with 403
  before any comparison.

## Templates

- Tera (Jinja-like) syntax became Go `html/template` syntax
  (`{% if error %}` → `{{ if .Error }}`). Anyone overriding built-in
  templates must port their files once; template *names* and the override
  mechanism (`data/templates` wins by relative file name) are unchanged.
- Template contexts are Go maps with exported keys (`CSRFToken`, `Username`,
  `DisplayName`, `Error`) instead of JSON objects with snake_case keys —
  Go templates cannot access `csrf_token` on a map key that differs in case.
- Built-in templates are embedded in the binary; `PATINA_BUILTIN_TEMPLATES_DIR`
  is accepted but ignored. The `data/templates` override is unchanged.
- Go's `html/template` auto-escapes contextually; Tera escaped only on filter.
  Values that were marked `| safe` in Tera templates would need
  `template.HTML` in Go — none of the shipped templates use it.

## Configuration and logging

- `PATINA_LOG` follows `tracing`'s filter syntax in Rust, including per-module
  directives. Go's `slog` has no equivalent: only the leading global level
  (`trace`, `debug`, `info`, `warn`, `error`, `off`) is applied; module parts
  such as `patina=debug` are ignored. The default value works as before.
- Config is read from `PATINA_*` environment variables exactly like the Rust
  implementation (including the same error messages). The planned `koanf`
  integration with optional `patina.toml` is deliberately deferred until that
  file type is actually introduced; env-only behaviour is the Rust parity.
- `patina.toml` from the Rust repository root was an unused example file and
  has no effect on either implementation.

## Migrations

- sqlx migrations moved to goose (`pressly/goose/v3`, embedded, forward-only).
  SQL statements are identical; the files gained `-- +goose Up` annotations and
  no Down sections (the schema doubles as sqlc's input).
- Migration `0002` (`tower_sessions`) is kept and marked superseded by `0004`
  so version history and the sqlx baseline stay intact.
- `patina migrate status` reads the goose registry; after the one-time
  sqlx→goose transfer it lists the imported versions with their original
  timestamps. The output format is close to, but not identical with, the Rust
  column layout.
- The transfer imports successful `_sqlx_migrations` rows into
  `goose_db_version`, drops the legacy table and applies pending migrations,
  advisory-locked. See `docs/deployment.md`.

## Web layer

- Rust used Axum with extractor-based handlers; Go uses `chi` with plain
  `net/http` handlers. Status codes, redirects (303) and response bodies match.
- `patina serve` performs a graceful shutdown on SIGINT/SIGTERM (10 s drain,
  then the pool closes). The Rust code served without shutdown handling; the
  architecture documents it, so the port follows the document.
- Static file serving (`/static/...`, favicon set) is not part of the ported
  scope yet; the assets live in `static/site/`.

## Archive and CI

- The complete Rust workspace lived under `legacy-rust/` during the port and
  was deleted after its completion (with explicit approval); every file is
  recoverable from the git history, and the 57 Rust tests stayed green up to
  the last verification.
- `scripts/test.sh` runs `gofmt`, `go vet` and tests; it falls back to running
  without `-race` when no C compiler is present (the development container has
  none). CI always runs with `-race`.
- `scripts/test-db.sh` starts a throwaway PostgreSQL 16 container; repository
  and service tests create a fresh, migrated database per test and skip when
  `TEST_DATABASE_URL` is not set.
