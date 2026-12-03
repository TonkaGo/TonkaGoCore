# AGENTS.md — Arbeitsstand Patina (Go-Port)

Dieses File ist die **laufende Statusdatei**. Es wird nach jeder
Arbeitseinheit aktualisiert: aktueller Stand, was erstellt wurde, was als
Nächstes kommt, welche Entscheidungen gelten.

> Verbindliche Architektur: `ARCHITECTURE.md` (bei Konflikt gilt das Dokument,
> nicht der Code). Lizenz: MIT (Open Source).

## Projektstatus

- **Stand:** 2026-12-03
- **Aktuelle Phase:** Port abgeschlossen (M0–M8) und Doku konsolidiert:
  `ARCHITECTURE.md` ist jetzt das **einzige** verbindliche Architektur-
  dokument (Go-Backend + React-Studio-Zielbild inkl. JSON-API `/admin/api/v1`,
  SPA-Auslieferung via `PATINA_ADMIN_DIST_DIR`, bun/Vite/zustand);
  `ARCHITECTURE_GO.md` wurde mit dem Inhalt verschmolzen und gelöscht.
  Nächste Arbeit: Studio-Ablösung React gemäß §18.
- **Ziel:** Port von Rust nach **Go** mit funktionaler Parität (gleiches
  Verhalten, dieselben Endpunkte/CLI-Befehle/Env-Vars/Datenbank-Schema) —
  erreicht und verifiziert; der Rust-Stand wurde nach Freigabe entfernt.
- **Milestones:** M0 Plan (✓) → M1 Gerüst (✓) → M2 `internal/core` (✓) →
  M3 Store (✓) → M4 Render+Web+Admin (✓) → M5 CLI (✓) →
  M6 Docker+Deployment (✓) → M7 CI (✓) → M8 Doku/Abnahme →
  Doku/ARCHITECTURE-Update, `docs/port-notes.md`, Aufräumen.
  DoD je Milestone: `gofmt -l .` leer, `go vet ./...`, `golangci-lint run`,
  `./scripts/test.sh` grün, Tests laufen, Abweichungen notiert.

## Dev-Umgebung (WSL, kein sudo)

- Go **1.27.4** unter `/home/manuel/.local/go` (PATH-Zeile in `.bashrc`
  gescheitert → Skripte und Commands nutzen absolute Pfade):
  `/home/manuel/.local/go/bin/go`
- Tools in `/home/manuel/go/bin`: `golangci-lint` (2.15.0), `sqlc` (1.31.1),
  `govulncheck` (1.10.0)
- **Kein C-Compiler** → `go test -race` lokal nicht möglich;
  `scripts/test.sh` fällt ohne `-race` zurück (CI auf ubuntu-latest läuft
  mit `-race`).

## Bereits erstellt

- [x] M0: Portplan + Rust→Go-Zuordnungstabelle, Stack-Festlegungen (unten)
- [x] M1: Go-Modul `github.com/patina-cms/patina` (`go.mod`, Go 1.27.4),
      Verzeichnisstruktur `cmd/patina`, `internal/{core,store/queries,service,
      render,web,admin}`
- [x] M1: Rust-Bestand unverändert nach `legacy-rust/` verschoben
      (Cargo.*, crates/, migrations/, templates/, Dockerfile, .dockerignore,
      .cargo/, rust-toolchain.toml, rustfmt.toml, AGENTS.md-Altstand,
      CI-Workflow, ci-docker.sh); `docker-compose.yml` baut aus
      `context: ./legacy-rust` (verified: `docker compose config`,
      57 Rust-Tests grün)
- [x] M1: Tooling — `.golangci.yml` (v2, standard), `sqlc.yaml`
      (schema `migrations/`, queries `internal/store/queries`, out
      `internal/store/sqlc`, pgx/v5), `scripts/test.sh`
      (gofmt/vet/test, race-fallback), Go-CI-Skeleton
      (fmt/vet/test; DB-Service kommt mit M3)
- [x] M1: README auf Port umgestellt
- [x] M2: `internal/core` komplett — `permission.go` (14 Tests: 11 Rust-Parität
      + Randfälle leerer Pfad, doppelte Slashes als dokumentierte Rust-Parität,
      Groß/Kleinschreibung), `schema.go` (16 Tests, `UseNumber`-Konvention für
      serde_json-Parität, Rust-Quirks bewahrt), `query.go` (8 Tests, FilterOp,
      FilterValue, Builder). Commits 3b0feb4, ff3930c, 6c5f889
- [x] M3: Store — root `migrations/` (0001-0003, SQL identisch, Up-only
      Goose-Annotationen, 0002 als „superseded by 0004" markiert), Commit
      ffe3b4a; `internal/store` mit goose-Migrator inkl. sqlx→goose-Transfer
      (`_sqlx_migrations` → `goose_db_version`, exakte goose-v3-DDL +
      Zero-Version-Baseline, advisory-locked Tx, Drop der Alt-Tabelle),
      sqlc-Queries (`users`, `access`, pgx/v5, generierter Code committet),
      Repositories `Users`/`Access` (Conflict/NotFound-Mapping wie
      `map_sqlx_error`), Commit 6b1b623; 10 DB-Tests (frische DB je Test via
      `newTestDB`/`TEST_DATABASE_URL`, PATINA_KEEP_TEST_DB zum Debuggen),
      `scripts/test-db.sh` (Throwaway-Postgres 16), Postgres-Service in der
      CI, Commit 6e0994a
- [x] M4: `service`+`render`+`web`+`admin` — Config (alle `PATINA_*`-Vars,
      Rust-parity), Argon2id PHC (Parameter aus dem Hash, constant-time,
      Dummy-Hash-Timing bei unbekanntem User, Cross-Language-Test gegen
      argon2-cffi), AuthService über Interfaces, Sessions scs+pgxstore
      (Migration `0004`, Idle 8h + absolut 24h, Session-Rotation beim
      Login), Render-Engine html/template mit `data/templates`-Override,
      Admin-Templates Tera→Go, `/healthz`+`/readyz` (chi), Admin-UI
      Login/Logout/Dashboard mit constant-time CSRF; Commits b131471,
      b7fa3e7, b2dab2f, 606af53
- [x] M5: CLI — `cmd/patina` mit stdlib `flag`-Stil Subcommand-Switch
      (`serve`, `migrate [status]`, `version`, `user
      create|reset-password|list`, `cache clear`), root `embed.go`
      (MigrationsFS/TemplatesFS), ServeMux-Verdrahtung (admin auf `/admin`,
      web sonst), slog aus `PATINA_LOG` (nur Global-Level, Abweichung),
      Graceful Shutdown (SIGINT/SIGTERM, 10s Drain, Pool-Close); 6 Tests
      inkl. Migrate/Status/User-Lifecycle und Serve-Smoke-Test (free port,
      healthz/readyz/admin-redirect, Shutdown); Commit 2882dac
- [x] M6: Docker — Multi-Stage Dockerfile (Go-Builder mit Cache-Mounts,
      CGO_ENABLED=0, bookworm-slim, curl, UID/GID 10001, HEALTHCHECK),
      Render-Engine auf `fs.FS` (Templates embedded, Override
      `data/templates`), Compose aus Root-Kontext, Helm-Chart bereinigt
      (BUILTIN_TEMPLATES_DIR entfällt), `docs/deployment.md` erweitert
      (sqlx→goose-Transfer, Sessions invalid, Hashes kompatibel);
      Compose-Smoke-Test grün; Commit 6d592d3
- [x] Studio-Ablösung (1/6): REST-API — `openapi/admin-v1.yaml`
      (Vertrag: Session-Cookie + `X-CSRF-Token`, snake_case, §14-Envelope)
      + `internal/admin/api.go` (`/admin/api/v1`: auth login/logout/me,
      classes CRUD, objects inkl. save/publish/unpublish/restore/delete)
      über die bestehenden Services; PasswordHash verlässt das Backend
      nie; 3 API-Tests (401/403/CSRF/409/400-Feldfehler, Lifecycle bis
      Version 4); Commit 206bb03. `ARCHITECTURE.md` ist jetzt das einzige
      Architektur-Dokument (Rust-Architektur + ARCHITECTURE_GO.md
      verschmolzen, Commit fad3223)
- [x] M7: CI — `test`-Job (gofmt/vet/golangci-lint 2.15.0/govulncheck/
      `sqlc diff`/`go test -race` mit Postgres-Service) plus parallele
      Jobs Docker-Build (Buildx + GHA-Cache) und `helm lint`+`template`;
      Commit f310fa1
- [x] Branding: Favicon-/Logo-Set unter `static/site/` (Manifest-Pfade
      angepasst; Auslieferung von statischen Dateien ist noch nicht
      Teil des Ports); Commit b2a53dd; Logo in der README (d1ee979)
- [x] M8 (Teil 1): `docs/port-notes.md` — alle Abweichungen dokumentiert
      (Sessions, Hashing, CSRF, Templates, Config/Logging, Migrationen,
      Web, Archiv); Commit 41fd22c
- [x] M8 (Teil 2): `legacy-rust/` nach Freigabe gelöscht (Git-History
      behält alles; README, port-notes, ARCHITECTURE_GO und AGENTS
      aktualisiert); Commit ddc51fd
- [x] Phase 2 (1/4): `internal/core/versioning` — kanonisches JSON +
      SHA-256-Content-Hash, Diff feldweise, Aufräumregel (keep_steps/
      keep_days/pinned/neueste publish-Version); 9 Tests; Commit 251e495.
      Migrationen `0005_versions` + `0006_version_drafts`, sqlc-Queries,
      `Versions`-Repository (Insert/Get/List/Cleanup/Delete, Drafts
      inkl. Stale-Cleanup), 5 DB-Tests; Commit f3a9176. Retention je
      Elementtyp konfigurierbar (`PATINA_VERSIONS_KEEP_STEPS_/DAYS_…`).
      `.env` ist jetzt eine echte Datei (umbenannt von `env.local`,
      Symlink `.env → .env.local` für Compose)
- [x] Phase 2 (2/4): Field-Registry in neuem Paket `internal/core/fields`
      (ein File pro Typ, `RegisterFieldType` für Custom-Types,
      `RequiresOptions`, Schema-Welt mit übersiedelt); Commits 129fc7d,
      86777d6 (keep_steps absolut). Store: `ObjectClasses`/`Objects`
      (transaktionales SaveVersion mit Lock, No-Duplicate, Live-Regeln,
      Relations-Mirror); Service: `ClassService`, `ObjectService`
      (Create/Save/Publish/Unpublish/Restore/Delete, Optimistic Locking,
      Allowed-Classes), `VersionService` (Cleanup je Elementtyp mit
      Dry-Run); 9 Service-Tests; Commit 3f74bf6
- [x] Phase 2 (3/4): Rechte in den Services (can_create/save/publish/
      view/list/delete je Pfad, classes.manage global) + Admin-Seiten:
      Klassen (Liste/Editor), Objektbaum (Anlegen Ordner/Objekt) und
      Objekt-Detail (Formular, Publish/Unpublish, Versions-Historie mit
      Restore); CSRF auf allen Formularen; 2 E2E-Seiten-Tests; Live-Check
      im Compose-Container (Klasse+Ordner+Objekt über die UI angelegt);
      Commits f039945, b7ba3c2

## Entscheidungen (M0, verbindlich)

| Thema | Entscheidung |
|---|---|
| Module-Pfad | `github.com/patina-cms/patina` |
| HTTP | `go-chi/chi/v5` |
| DB-Treiber | `jackc/pgx/v5` (+pgxpool) |
| SQL | **nur sqlc** (Queries in `internal/store/queries/`, generierter Code committet, `sql_package: pgx/v5`) |
| Migrationen | `pressly/goose/v3` mit `embed`; erste `patina migrate` importiert erfolgreiche `_sqlx_migrations`-Zeilen → `goose_db_version`, droppt alte Tabelle, dokumentiert in `docs/deployment.md` |
| sqlx→goose | Alt-Migrationen wandern nach `legacy-rust/migrations/`; root `migrations/` entsteht in M3 **inhaltlich identisch** + Goose-Annotationen |
| `0002_sessions.sql` | bleibt unverändert, wird „superseded by 0004" markiert; `0004` = scs/pgxstore-Schema |
| Sessions | `alexedwards/scs/v2` + pgxstore; Cookie enthält Session-ID statt signiertem Cookie (Abweichung, ≥64-Zeichen-Regel bleibt) — in `docs/port-notes.md` festhalten |
| CSRF | eigene Implementierung, **`subtle.ConstantTimeCompare`** (bewusste Verbesserung vs. Rust `==`) |
| Passwörter | Argon2id via `golang.org/x/crypto/argon2`, PHC-Format, Parameter **aus dem Hash parsen** (Argon2::default(): id, m=19456, t=2, p=1) — alte Hashes bleiben gültig |
| Templates | `html/template` + `embed.FS`, Override `data/templates` (Tera → Go, M4) |
| Config | `knadh/koanf` (env `PATINA_` + optional `patina.toml`) |
| CLI | stdlib `flag` + Subcommand-Switch (M5) |
| Logging | `log/slog` |
| Phase-2-WIP | wird mitportiert (schema/query ~57 Tests als Ziel statt 34) |
| Toolchain | Go-Tarball nach `~/.local` (kein sudo); Tools in `~/go/bin` |
| DB-Tests | feste Test-Postgres (Skript/CI-Service) + frische DB je Test mit Goose (kein testcontainers) |
| Runtime-Image M6 | debian:bookworm-slim + curl, UID 10001 (Parität mit Rust-HEALTHCHECK) |

## Als Nächstes

- Studio-Ablösung React (§18): `openapi/admin-v1.yaml` → REST-API
  `/admin/api/v1` (JSON-Handler über die bestehenden Services) →
  SPA-Gerüst in `frontend/` (bun/Vite/SCSS/zustand) → Baum +
  Multi-Tab-Studio → server-seitige Studio-Seiten entfernen →
  Docker/CI mit `PATINA_ADMIN_DIST_DIR`
- Danach fachliche Phasen (Phase 3: Assets, Phase 4: Dokumente/
  Inline-Editing, Phase 5: Mehrsprachigkeit/SEO/Navigation) gemäß
  `ARCHITECTURE.md` §18.

## Build/Test-Befehle

```bash
# Go (IMMER diese Pfade, kein gcc auf dem Host):
export PATH=/home/manuel/.local/go/bin:/home/manuel/go/bin:$PATH
cd /var/www/patina
gofmt -l .                 # muss leer sein
go vet ./...
./scripts/test.sh          # gofmt + vet + tests (race, wenn Compiler da)
golangci-lint run
sqlc generate              # nach Query-/Schema-Änderungen
./scripts/test-db.sh       # wie test.sh + Throwaway-Postgres für DB-Tests

# Legacy-Rust: nur über die Git-History abrufbar (Port abgeschlossen).
```

## Arbeitsregeln (Go, aus ARCHITECTURE §3/§19)

1. Erst lesen, dann schreiben. Kleine vertikale Scheiben, kleine Commits.
2. Schichten: `core` importiert nichts aus dem Projekt und macht kein I/O;
   SQL nur über sqlc in `internal/store`; keine Logik in Handlern.
3. `context.Context` als erster Parameter bei I/O; Fehler mit
   `fmt.Errorf("…: %w", err)`; kein `panic` in Produktionscode; keine
   veränderbaren Globals; Interfaces direkt bei Verwendung definieren.
4. Parameter: Ausdrücke in sqlc/Query-Parametern, keine Rohwerte.
5. Keine neuen externen Dependencies ohne Rückfrage.
6. Sicherheitsrelevantes (Cookies, CSRF, Argon2, Headers, generische
   Login-Fehler, Dummy-Hash-Timing, Session-Rotation) 1:1 aus dem
   Rust-Verhalten portieren und erwähnen.
7. Jeder Endpunkt/Service bekommt Tests (inkl. 401/403); DoD je Milestone.
8. Unklarheiten benennen, nicht raten. Abweichungen → `docs/port-notes.md`.
9. Code/Bezeichner/Commits Englisch; Doku/UI Deutsch/Englisch.
10. Keine Geheimnisse in Code, Tests, Logs oder Beispielen.

## Referenz-Dateien (Rust, nur über Git-History)

- `crates/patina-app/src/config.rs` — alle `PATINA_*`-Env-Vars
- `crates/patina-app/src/password.rs` — Argon2id-PHC
- `crates/patina-admin/src/lib.rs` — Login/CSRF/Session-Layer
- `crates/patina-core/src/{permission,schema,query}.rs` — M2-Port
- `crates/patina-cli/src/main.rs` — CLI-Parität M5

(Ursprüngliche Pfade im Commit-Bereich vor dem Lösch-Commit.)
