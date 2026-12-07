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

- **Stand:** 2026-12-07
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
    zusätzliche CRM-/Datum-/E-Mail-Feldtypen
  - Studio-Navigation: Dokumente, Assets und Objekt-Klassentabs nutzen
    die gemeinsame Abschnittsnavigation; Objekt-Tabs spiegeln die
    Klassenvorgaben und zeigen Kategorien beschriftet
  - Sicherheit: Argon2id, CSRF, Login-Rate-Limiter, WYSIWYG-
    Allowlist-Sanitizer (`internal/core/htmlsan`), Session-Rotation
- **Dev-Runtime:** Docker-Compose (Postgres, Redis, OpenSearch),
  Theme-/Bricks-Mounts env-basiert (`TONKAGO_THEMES_HOST_DIR`/
  `TONKAGO_BRICKS_HOST_DIR` — aktuell auf das Skeleton-Theme
  „Tonka-Rösterei" umgestellt), Demo-Seite via
  `skeleton/scripts/demo-setup.sh` reproduzierbar anlegbar.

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
| Templates | `html/template` + `embed.FS` für die Site, Override `data/templates` |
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
