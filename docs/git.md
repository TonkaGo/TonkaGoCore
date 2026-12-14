# Git-Workflow — TonkaGo

Diese Datei beschreibt den verbindlichen Git-Workflow für Core, Studio
und Skeleton. **Sie wird nach jeder Arbeitseinheit aktualisiert** — neue
Workflows, neue Konventionen und entfernte Altlasten sofort nachziehen
(siehe Arbeitsregel 11 in `AGENTS.md`).

## Verzeichnis

1. [Repositorien & Submodule](#1-repositorien--submodule)
2. [Branches](#2-branches)
3. [Commit-Konventionen](#3-commit-konventionen)
4. [Arbeitseinheit: der Standard-Loop](#4-arbeitseinheit-der-standard-loop)
5. [Submodule: Studio & Bricks](#5-submodule-studio--bricks)
6. [Skeleton (Kundenprojekt)](#6-skeleton-kundenprojekt)
7. [Tests vor dem Commit](#7-tests-vor-dem-commit)
8. [Troubleshooting](#8-troubleshooting)

---

## 1. Repositorien & Submodule

| Repo | Pfad (lokal) | Remote | Zweck |
|---|---|---|---|
| **Core** | `/var/www/tonkago` | `github.com/TonkaGo/tonkago` | Go-Backend, Studio-Quellcode (als Submodule eingebettet), Migrationen, Bricks-Seeds, Doku |
| **Studio** | `/var/www/tonkago/studio` | `github.com/TonkaGo/TonkaGoStudio` | React-SPA (eigene Repo-Historie, als Gitlink in den Core eingebettet) |
| **Bricks** | `/var/www/tonkago/bricks` | `github.com/TonkaGo/TonkaGoBricks` | Mitgelieferte Brick-Seeds (Submodule) |
| **Skeleton** | `/var/www/skeleton` | `github.com/TonkaGo/skeleton` | Kundenprojekt-Vorlage: eigenes Theme (`templates/site/`), `cmd`-Main, Demo-Setup — **getrennt vom Core** |
| **Dev-Meta** | `/var/www/tonkago-dev` | `github.com/TonkaGo/TonkaGoDev` | Meta-Repo: pinnt Core/Studio/Skeleton/Bricks als Submodule (Übersicht/Demo an einem Ort, keine Duplikate) |

- Der Core bettet Studio und Bricks als **Submodule** ein: der Core-Commit
  referenziert nur den Gitlink (`git add studio` nach einem Studio-Commit).
- Das Skeleton ist ein **eigenständiges Repo** außerhalb des Cores; seine
  Tests dürfen den Core über die `replace ../tonkago`-Direktive nutzen.
- **Dev-Meta (`TonkaGoDev`)** pinnt nur die Gitlinks der Einzelrepos
  (`git submodule update --remote` + Bump-Commit nach jedem Push in den
  Einzelrepos). Die Quelle der Wahrheit bleiben die Einzelrepos selbst;
  im Meta-Repo wird nie Code dupliziert (Arbeitsregel 15 in `AGENTS.md`).

## 2. Branches

- **`main`** — jederzeit auslieferbarer Stand. Direct pushes sind ok
  (Solo-Projekt); jede Arbeitseinheit landet als eigener Commit auf `main`.
- **Feature-Branches** optional für riskante Umbauten
  (`git switch -c feat/<thema>`), Merge per Fast-Forward zurück auf `main`.
- Ein unvollständiger Zwischenstand kann auf ausdrücklichen Wunsch auf einem
  `snapshot/`-Branch lokal gesichert werden. Er ist nicht als auslieferbarer
  `main`-Stand zu verstehen; ein Remote-Push ist ein separater Schritt.
- **Kein Rebase von publizierten Historien**, kein Force-Push auf `main`.
- Die Studio- und Bricks-Submodule haben eigene `main`-Branches und werden
  **vor** dem Core-Commit gepusht/committet (siehe §5).

## 3. Commit-Konventionen

- **Englische Messages**, imperative Form, erste Zeile ≤ 72 Zeichen:
  ```
  Studio round 2: quick search endpoint, e2e script; docs status
  DB hardening: drop dead session table, role class whitelist, migration 0029
  ```
- **Eine Arbeitseinheit = ein Commit** (vertikale Scheibe: Feature +
  Tests + Doku-Update zusammen). Keine gemischten Commits („wip", „fixes").
- Keine Geheimnisse (`.env.local`, Passwörter, Tokens) — `.gitignore`
  deckt `.env.local` ab; `.env` nur mit Platzhalterwerten committen.
- **Neutrale Autoren-Identity:** Commits erscheinen öffentlich — niemals
  privaten Namen/Adressen verwenden. Pro Repo setzen (einmalig):
  ```bash
  git config user.name "TonkaGo"
  git config user.email "dev@tonkago.dev"
  ```

## 4. Arbeitseinheit: der Standard-Loop

1. **Stand prüfen:** `git status --short` in Core **und** `studio/` —
   fremde/uncommittete Änderungen anderer Sessions zuerst klären.
2. Implementieren (kleine vertikale Scheibe, siehe AGENTS-Arbeitsregeln).
3. **DoD erfüllen:** `gofmt -l .` leer, `go vet ./...`,
   `golangci-lint run`, Tests grün (`scripts/test.sh`, DB-Tests via
   `scripts/test-db.sh`), Studio: `bun run typecheck && bun run build`.
4. **Doku mitziehen:** `AGENTS.md` (Status) **und** `docs/git.md` (falls
   der Workflow sich geändert hat) — Pflicht, nicht optional.
5. **Commit-Reihenfolge bei Submodul-Änderungen:**
   ```bash
   cd studio && git add -A && git commit -m "..."   # 1. Submodule zuerst
   cd .. && git add -A && git commit -m "..."       # 2. dann Core (Gitlink + Rest)
   ```
6. **Sicherung in allen Repos (bis zum Beta-Ende verbindlich):** jede
   Arbeitseinheit endet mit Commits **und Push** in allen berührten
   Repos — Submodule zuerst (Studio, Bricks), danach Skeleton (falls
   berührt) und Core (`main`/`master`); Zwischenstände auf
   `snapshot/`-Branches werden mitgepusht. Damit ist der Stand über
   einen Arbeitsplatzverlust hinaus gesichert.

## 5. Submodule: Studio & Bricks

- Nach einem Studio-/Bricks-Commit zeigt der Core auf den **neuen
  Gitlink**: `git status` zeigt `M studio` → im Core `git add studio`
  + Commit (oder `git add -A` zieht den Pointer mit ein).
- **Achtung:** ein Core-Commit ohne aktualisierten Studio-Pointer
  deployed den alten Studio-Stand (das Image baut `studio/` aus dem
  Arbeitsverzeichnis).
- Submodule klonen/aktualisieren:
  ```bash
  git submodule update --init --recursive
  git submodule update --remote   # auf neuesten Submodule-Stand
  ```
- Bricks sind **nie über den Core-Commit** zu ändern — sie sind
  kundeneigen und werden per `TONKAGO_BRICKS_DIR`/Host-Mount geladen.

## 6. Skeleton (Kundenprojekt)

- Liegt unter `/var/www/skeleton` (eigenes Repo, Branch `master`).
- Theme, Demo-Seiten und Demo-Setup-Skript leben **ausschließlich hier** —
  keine Theme-Dateien im Core.
- Der Compose-Stack des Cores bindet das Skeleton-Theme optional ein:
  ```bash
  # .env.local:
  TONKAGO_THEMES_HOST_DIR=../skeleton/templates
  TONKAGO_BRICKS_HOST_DIR=../tonkago/bricks
  ```
- Die Demo-Seite ist per `skeleton/scripts/demo-setup.sh` reproduzierbar
  anlegbar (verlangt laufenden Server + Zugangsdaten).

## 7. Tests vor dem Commit

```bash
# Core (ohne DB-Tests):
export PATH="$HOME/.local/go/bin:$HOME/go/bin:$PATH"
cd /var/www/tonkago
gofmt -l .          # muss leer sein
go vet ./...
golangci-lint run   # 0 issues
./scripts/test.sh   # gofmt + vet + tests

# DB-Tests (Throwaway-Postgres via Docker):
./scripts/test-db.sh

# Studio:
cd studio && bun run typecheck && bun run build

# E2E gegen laufenden Server:
TONKAGO_BASE=http://127.0.0.1:8099 TONKAGO_USER=admin \
  TONKAGO_PASSWORD=... bash scripts/e2e-studio-check.sh
```

## 8. Troubleshooting

| Problem | Ursache / Lösung |
|---|---|
| `Author identity unknown` beim Commit | WSL hat keine globale Git-Identity → `-c user.name=… -c user.email=…` pro Command setzen (siehe §3). |
| Studio-Änderungen fehlen in der gebauten Instanz | Image neu bauen (`scripts/dev.sh up -d --build`) — `studio/dist` ist nicht Teil des Core-Repos; das Dockerfile baut das Studio selbst. |
| `M studio` bleibt nach Commit stehen | Der Submodule-Pointer wurde im Core noch nicht committet → `git add studio && git commit`. |
| Migrationszähler-Tests schlagen fehl | Neue Migration hinzugekommen → erwartete Zahl in `internal/store/migrator_test.go` und `migrator_legacy_test.go` erhöhen. |
| Fremde/uncommittete Änderungen im Tree | Es kann eine parallele Session arbeiten: Änderungen **nicht** reverten oder übercommitten — Status klären, dann gemeinsam committen. |
| Docker-Build schlägt mit TS-Fehler fehl | Der Build kompiliert den aktuellen Arbeitsstand — flüchtige Fehler einer laufenden anderen Session abwarten und erneut bauen. |
