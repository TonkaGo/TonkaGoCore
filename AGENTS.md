# AGENTS.md — Arbeitsstand Patina

Dieses File ist die **laufende Statusdatei** für die Entwicklung. Es wird nach
jeder Arbeitseinheit aktualisiert: Was ist der aktuelle Stand, was wurde
erstellt, was kommt als Nächstes, welche Entscheidungen gelten.

> Verbindliche Architektur: `ARCHITECTURE.md` (bei Konflikt gilt das Dokument,
> nicht der Code). Lizenz: MIT (Open Source).

## Projektstatus

- **Stand:** 2026-12-03
- **Aktuelle Phase:** W7 abgeschlossen — bereit für Phase 1 (Inhalte)
- **Ziel:** Selbst gehostetes Rust-CMS nach `ARCHITECTURE.md`, betreibbar per
  Docker **und** Kubernetes, update-fähig (eingebettete Migrationen,
  expand/contract, Rollback über Image-Tags).
- **Build-Umgebung:** WSL-Ubuntu 24.04 hat Rust (rustup 1.100.1), aber keinen
  C-Linker (`cc`/`libc6-dev`) und `sudo` ist passwortgeschützt. Builds/Tests
  laufen deshalb im offiziellen `rust`-Docker-Image. Host-Setup optional:
  `sudo apt-get install -y build-essential pkg-config`.

## Bereits erstellt

- [x] `AGENTS.md` (dieses File)
- [x] Cargo-Workspace mit 7 Crates gemäß §3:
      `patina-core`, `patina-db`, `patina-app`, `patina-render`,
      `patina-web`, `patina-admin`, `patina-cli`
- [x] `patina-core`: Berechtigungsmodell (§5.1) inkl. Unit-Tests
      (Admin, globale Rechte, längster Präfix pro Rolle, Union über Rollen,
      Default Deny, Segmentgrenzen)
- [x] Root-Konfiguration: `rust-toolchain.toml`, `rustfmt.toml`, `.gitignore`,
      `.gitattributes`, `.env.example`, `patina.toml.example`
- [x] `ARCHITECTURE.md` ergänzt: Abschnitt „Erweiterbarkeit“ (Plugins/Extensions
      nach v1, stabile Traits + Hooks + versionierte API als Vorbereitung)
- [x] Verzeichnisstruktur: `migrations/`, `templates/{site,admin}`,
      `static/{site,admin}`, `deploy/helm/patina`, `.github/workflows`, `tests/`
- [x] W3: `migrations/0001_initial.sql` (users, roles, user_roles,
      role_permissions, role_workspaces), `migrations/0002_sessions.sql`
      (`tower_sessions`-Schema); `patina-db` mit Pool, eingebettetem Migrator
      (`sqlx::migrate!`) und Repositories `users`/`access` (9 Tests)
- [x] W4: `patina-app` (Config inkl. `PATINA_DATA_DIR`-Trennung, Argon2id,
      AuthService, AppState, Session-Store), `patina-render` (Tera, Image-Standard
      + `data/templates`-Override), `patina-web` (`/healthz`, `/readyz`),
      `patina-admin` (Login/Logout/Dashboard, CSRF, signed Session-Cookie,
      4 Tests), Admin-Templates `templates/admin/{login,dashboard}.html`
- [x] W5: `patina-cli` (`serve`, `migrate`, `migrate status`, `version`,
      `user create|reset-password|list`, `cache clear`; Passwort nur über
      `PATINA_USER_PASSWORD`)
- [x] Verifikation: `fmt --check`, `clippy --all-targets -D warnings`, Tests
      grün (34 Tests: 11 core, 9 db, 7 app, 2 render, 1 web, 4 admin)
- [x] W6: `Dockerfile` (multi-stage, non-root UID/GID 10001, read-only Root,
      `/data`-Volume, `/tmp`-tmpfs), `docker-compose.yml` (patina + postgres),
      Helm-Chart `deploy/helm/patina` (Deployment, Service, Ingress, PVC, Secret,
      Pre-Upgrade-Migrationsjob, Probes, securityContext), `docs/deployment.md`
- [x] W6-Verifikation: `docker build` erfolgreich; Compose-Smoke-Test
      (`/healthz`, `/readyz`, Login-Redirect, `user create`), `docker compose
      config`, `helm lint`, `helm template` (Chart-Secret und `existingSecret`)
- [x] CLI-Härtung: `DatabaseConfig` — `migrate`/`user` benötigen kein
      `PATINA_SESSION_SECRET` (nur `serve`); Helm-Job braucht nur die DB-URL
- [x] W7: `.github/workflows/ci.yml` (fmt, clippy `-D warnings`, Tests mit
      Postgres-Service, `cargo audit`, Docker-Build mit Buildx-Cache),
      `.cargo/audit.toml`
- [x] W7-Verifikation: lokale Äquivalente grün; `cargo audit` ohne
      Vulnerabilities (3 erlaubte „unmaintained"-Warnungen: chrono/chrono-tz);
      `libsqlite3-sys` ist nur optionale Lock-Dependency von `sqlx-sqlite`
      (nicht gebaut), Advisory `RUSTSEC-2026-0459` mit Begründung ignoriert

## Entscheidungen (§17)

| Thema | Entscheidung |
|---|---|
| Admin-Templates | **Tera** (einheitlich mit Frontend) |
| Pfad-Speicherung | **text + `text_pattern_ops`-Präfixindex** (ltree später) |
| Kubernetes | **Helm-Chart** |
| Startumfang | Phase 0 + 1 |
| Lizenz | MIT, bleibt Open Source |
| Erweiterbarkeit | Plugins/Extensions **nach v1**; jetzt schon Traits, Service-Hooks, versionierte Admin-API als stabile Erweiterungspunkte |
| Trennung Code/Daten | Image = read-only Code + Standard-Templates; `PATINA_DATA_DIR` (`/data`) = `storage/`, `templates/`, `static/`, `extensions/` (Volumes, update-fest) |
| SQLx | **0.9**, Laufzeit-Queries (`query`/`query_as`); compile-time `query!` + `.sqlx`-Cache später als Härtung |
| Sessions | `tower-sessions` 0.15 + `tower-sessions-sqlx-store` 0.16 (Postgres), signiertes Cookie |
| Session-Secret | `PATINA_SESSION_SECRET` **≥64 Zeichen** (cookie `Key::from`) |
| Runtime-Image | Debian `bookworm-slim`, UID/GID `10001`, read-only Root, `/data`-Volume, `/tmp`-tmpfs |
| Migrationen im Chart | Pre-Upgrade-Hook-Job; Erstinstallation migriert `patina serve` beim Start (idempotent) |

## Als Nächstes

- Phase 1: Inhalte/Workspaces/Admin-API gemäß `ARCHITECTURE.md` (Migration →
  Repository → Service → Handler → Template → Test, vertikal)
- CI läuft auf GitHub; bei neuen Dependencies `cargo audit` prüfen und
  `.cargo/audit.toml` nur mit Begründung erweitern

## Build/Test-Befehle

```bash
# Immer im Container (Host ohne Linker); startet temporäres Postgres:
wsl -e bash /var/www/patina/scripts/ci-docker.sh

# Formatierung auf dem Host:
wsl -e bash -lc "cd /var/www/patina && /home/manuel/.cargo/bin/cargo fmt"

# Mit C-Toolchain auf dem Host:
cargo fmt --check
cargo clippy --all-targets -- -D warnings
cargo test
```

## Arbeitsregeln (Kurzfassung aus §19)

1. Erst lesen, dann schreiben. 2. Kleine vertikale Scheiben.
3. Schichtenregeln: kein SQL außerhalb `patina-db`, keine Logik in Handlern.
4. Keine neuen externen Crates ohne Rückfrage.
5. Datenmodell nur per neuer Migration; bestehende nie ändern.
6. Kein `unwrap()`/`expect()` in Produktionscode.
7. Jeder Endpunkt/Service bekommt Tests (inkl. 401/403).
8. Vor Abschluss: `fmt`, `clippy -D warnings`, `test`.
9. Sicherheitsrelevantes sorgfältig umsetzen und erwähnen.
10. Unklarheiten benennen, nicht raten.
11. Code/Bezeichner/Commits Englisch; Doku/UI Deutsch/Englisch.
12. Keine Geheimnisse in Code, Tests, Logs oder Beispielen.
