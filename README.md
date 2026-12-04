<p align="center">
  <img src="static/site/logo.png" alt="TonkaGo CMS – flexibel, performant, in Go" width="480">
</p>

**TonkaGo** ist ein selbst gehostetes CMS in **Go** mit einem React-basierten
**TonkaGo-Studio** (Admin-Oberfläche): Dokumente, Assets und Datenobjekte in
einem Baum, frei definierbare Klassen, Versionierung mit Wiederherstellen
und Aufräumen, Benutzer/Rollen mit Rechten pro Pfad.

- **Backend:** Go · chi · PostgreSQL (pgx + sqlc) · goose-Migrationen · scs-Sessions · Argon2id
- **TonkaGo-Studio:** React 18 · TypeScript · Vite · SCSS · zustand · bun
- **Lizenz:** MIT (Open Source)

---

## Schnellstart (Docker)

```bash
cp .env.example .env          # TONKAGO_SESSION_SECRET setzen (>= 64 Zeichen)
docker compose up -d --build  # baut Backend + TonkaGo-Studio
```

Ersten Benutzer anlegen (Passwort kommt aus der Umgebung, nie als Argument):

```bash
docker compose exec -e TONKAGO_USER_PASSWORD='change-me-please' tonkago \
  /app/tonkago user create admin admin@example.com Administrator --admin
```

TonkaGo-Studio öffnen: <http://localhost:8080/admin>

## Lokale Entwicklung

### Backend

```bash
export PATH=/home/manuel/.local/go/bin:$PATH   # je nach Installation
go build -o /tmp/tonkago ./cmd/tonkago

# Datenbank starten
docker compose up -d postgres

# konfigurieren (Auswahl)
export TONKAGO_DATABASE_URL='postgres://tonkago:tonkago@localhost:5432/tonkago'
export TONKAGO_SESSION_SECRET='64+ zufällige Zeichen'
export TONKAGO_COOKIE_SECURE=false              # nur für lokales HTTP

# Server starten (migriert beim Start)
/tmp/tonkago serve                              # http://localhost:8080
```

### TonkaGo-Studio (React-Dev-Server)

```bash
cd frontend
bun install
bun run dev                                    # http://localhost:5173
```

`frontend/.env.local` (Beispiel steht in `frontend/.env.example`):

```
VITE_API_BASE_URL=http://localhost:8080
```

Der Studio-Login läuft über die JSON-API `/admin/api/v1` des Backends;
CORS dafür mit `TONKAGO_CORS_ALLOWED_ORIGINS=http://localhost:5173` am
Backend freigeben (siehe `docs/deployment.md`).

## Tests

```bash
./scripts/test.sh          # gofmt, go vet, go test (mit -race, wenn Compiler da)
./scripts/test-db.sh       # wie test.sh + Throwaway-PostgreSQL für DB-Tests
golangci-lint run
sqlc generate              # nach Query-/Schema-Änderungen
```

Frontend:

```bash
cd frontend
bun run typecheck          # tsc --noEmit
bun run build              # Produktionsbuild nach dist/
```

## CLI

```
tonkago serve                             # Server (mit Migrationen beim Start)
tonkago migrate [status]                  # Migrationen ausführen/Status zeigen
tonkago version
tonkago user create <name> <email> <anzeigename> [--admin]
tonkago user reset-password <name>
tonkago user list
tonkago cache clear
```

Passwörter werden immer über `TONKAGO_USER_PASSWORD` übergeben, nie als Argument.

## Konfiguration

Alle Einstellungen come als `TONKAGO_*`-Umgebungsvariablen; die komplette
Tabelle und Betriebsthemen (Docker, Helm, Backups, Versionierung-Retention)
stehen in [`docs/deployment.md`](docs/deployment.md). Die verbindliche
Architektur beschreibt
[`ARCHITECTURE.md`](ARCHITECTURE.md).

## Projektstruktur

```
cmd/tonkago/          CLI (serve, migrate, user, …)
internal/core/       Domänentypen, Rechte, Query-Builder, Versionierung (kein I/O)
internal/core/fields Field-Registry (ein File pro Feldtyp)
internal/store/      Repositories (sqlc/pgx), Migrator
internal/service/    Use-Cases, Config, Rechteprüfungen
internal/render/     Site-Templates (SSR)
internal/admin/      JSON-API /admin/api/v1 + SPA-Auslieferung
frontend/            TonkaGo-Studio (React + Vite + SCSS)
openapi/             API-Spezifikation (Source of Truth)
migrations/          goose-Migrationen
deploy/helm/         Kubernetes-Chart
```
