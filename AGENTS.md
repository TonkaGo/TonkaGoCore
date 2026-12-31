# AGENTS.md — Arbeiten an TonkaGo

Regeln und aktueller Stand für alle, die am Code arbeiten, ob Mensch oder
KI-Werkzeug. Die Datei wird in jeder Sitzung geladen und bleibt kurz.
Abgeschlossenes steht in `STATUS-HISTORY.md`, neueste Einträge oben.

- Architektur: `ARCHITECTURE.md`. Bei Widerspruch gilt sie, nicht der Code.
- Git, Commits und Releases: `docs/git.md`. Versionen: `docs/versions.md`.
- Studio: `README.md` und `docs/` im Repo TonkaGoStudio.
- Lizenz: Apache-2.0.

## Sicherheit zuerst

1. Jede Änderung wird vor dem Pull Request geprüft: Rechte, Eingaben von aussen,
   HTML-Ausgabe, Pfade und Links, Netzwerkzugriffe. Das Ergebnis steht im Pull
   Request.
2. Jeder Endpunkt und jeder Service hat Tests, auch für 401 und 403.
3. Cookies, CSRF, Argon2id, Header, Anmeldefehler und Sitzungswechsel nur mit
   besonderer Sorgfalt ändern und die Änderung nennen.
4. Keine Geheimnisse in Code, Tests, Logs und Beispielen. Keine Kundendaten,
   privaten Pfade oder Angaben zu Servern in den öffentlichen Repos.
5. Schritte bei einer Sicherheitslücke: `docs/security.md`.

## Stand

- Core und Studio werden seit 2026.12.0 stabil veröffentlicht, mit
  Kalenderversionen. Der letzte Stand steht in `CHANGELOG.md`.
- **Feste Adressen:** `docs.tonkago.com/security.json` und `releases.json` fragt
  jeder Server ab (`service/security_notices.go`, `service/updates.go`). Sie
  dürfen sich nie ändern.
- **Aufteilung:** Core, Studio, Bricks, Skeleton, Docs und die Bundles sind eigene
  Repos. Bundles nutzen nur die öffentlichen Schnittstellen. `TonkaGoDev` pinnt
  alle gemeinsam.
- **Projekte:** `cli/tonkago` ist das Werkzeug für Entwickler, läuft ausserhalb des
  Servers und nutzt nur die Standardbibliothek. Das Skeleton enthält weder Bundles
  noch Bricks noch Anleitungen und nur die Skripte `quickstart.sh`, `update.sh`
  und `database.sh`.
- **Anleitungen** für Entwickler stehen hier in `docs/`. Die Online-Doku holt sie
  von dort.
- **Migrationen:** Ausgangspunkt ist `0081_initial`, neue ab 0092.
- **Websites:** Ein Push auf `main` eines Website-Repos liefert sie aus.
- **Screenshots:** helle Ansicht, Studio auf Englisch.
- **Offen:** echte E-Mail-Programme, CAPTCHA- und Zahlungsdienste prüfen.

## Entscheidungen

| Thema | Entscheidung |
|---|---|
| HTTP | `go-chi/chi/v5` |
| Datenbank | PostgreSQL mit `jackc/pgx/v5`; SQL **nur über sqlc** (`internal/store/queries/`, generierter Code im Repo) |
| Migrationen | `pressly/goose/v3` mit `embed`, nur vorwärts |
| Datenmodell | JSONB (`objects.data`) mit Relations-Mirror statt dynamischer Tabellen |
| Studio | React, TypeScript, Vite; Ordner im Image (`TONKAGO_ADMIN_DIST_DIR`), nicht per `embed` |
| Sessions | `alexedwards/scs/v2` mit pgxstore; 8 h Leerlauf, 24 h absolut |
| CSRF | eigene Implementierung, Header `X-CSRF-Token`, Vergleich in konstanter Zeit |
| Passwörter | Argon2id im PHC-Format, Parameter aus dem Hash |
| Templates | `html/template` vom Datenträger; eingebettet sind nur Migrationen und Übersetzungen |
| Konfiguration | Umgebungsvariablen `TONKAGO_*` |
| Logging | `log/slog` |
| Image | debian:bookworm-slim, UID/GID 10001 |
| Oberfläche | Deutsch, Englisch, Französisch, Italienisch, Spanisch, unabhängig von den Seitensprachen; Voreinstellung Englisch |

## Regeln

1. Erst lesen, dann schreiben. Kleine Schritte, kleine Commits. Unklarheiten
   nennen, nicht raten.
2. `core` importiert nichts aus dem Projekt und macht kein I/O. Keine Logik in
   Handlern.
3. `context.Context` ist bei I/O der erste Parameter. Fehler mit
   `fmt.Errorf("…: %w", err)` weitergeben. Kein `panic`, keine veränderbaren
   globalen Variablen. Interfaces dort definieren, wo sie gebraucht werden.
4. Neue Abhängigkeiten nur nach Rückfrage.
5. Servertexte brauchen Einträge in `internal/messages/messages.json` (de, fr, it,
   es), Studio-Texte in allen fünf Katalogen.
6. Code, Bezeichner, Commits und `docs/` auf Englisch.
7. Kein KI-Werkzeug als Autor oder Co-Autor, keine `Co-Authored-By`-Zeile.
8. Fertig heisst: Format, `vet`, `golangci-lint` und Tests grün, `CHANGELOG.md` und
   `docs/` nachgeführt. Diese Datei nur ändern, wenn sich eine Regel oder der Stand
   ändert.

### Daten schützen

- Nie `docker compose down -v`, `docker volume rm`, `docker system prune`,
  `DROP DATABASE`, `DROP TABLE` oder `pg_restore --clean` auf einer Installation
  mit Daten. Installation und Migration nur an einer Wegwerf-Datenbank testen.
- Vor jedem Eingriff in eine Datenbank ein frischer `pg_dump`, danach die Anzahl der
  Einträge vergleichen.
- Code, Templates und Konfiguration gehören ins Git, nie nur in einen Container
  oder ein Volume.

### Für KI-Werkzeuge

- Denselben Befehl höchstens zweimal versuchen, dann anders vorgehen oder melden.
- Gezielt suchen statt den ganzen Code zu inventarisieren.
- Parallele Läufe schreiben in eigene Logdateien.

## Prüfen

```bash
gofmt -l .               # muss leer sein
go vet ./...
golangci-lint run
sqlc generate            # nach Änderungen an Abfragen oder Schema
./scripts/test-db.sh     # alle Tests mit eigener Wegwerf-Datenbank

# TonkaGoStudio
bun run typecheck && bun run test && bun run build
```

Ohne C-Compiler läuft `go test` lokal ohne `-race`; GitHub prüft mit `-race`.
E-Mail-Tests brauchen `TEST_MAILPIT_SMTP` und `TEST_MAILPIT_API`.
