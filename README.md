<p align="center">
  <img src="docs/git_header.jpg" alt="TonkaGo CMS – flexibel, performant, in Go" width="480">
</p>

**TonkaGo** ist ein CMS in Go zum Selbsthosten. Redakteure bearbeiten Seiten
direkt in der Vorschau, Entwickler bauen Templates, Datenmodelle und eigene Logik
in einem einzigen Binary.

[Schnellstart](#schnellstart) · [Funktionen](#funktionen) ·
[So sieht das aus](#so-sieht-das-aus) · [Dokumentation](docs/README.md) ·
[Bundles](#bundles) · [Mitentwickeln](#mitentwickeln)

![Seite im Studio bearbeiten](https://raw.githubusercontent.com/TonkaGo/TonkaGoStudio/main/docs/images/dokument-editor.png)

## Schnellstart

**Neues Projekt:** Das [Skeleton](https://github.com/TonkaGo/skeleton) richtet
Datenbank, App und Admin-Benutzer mit einem Befehl ein. Danach führt
[Erste Schritte](docs/getting-started.md) zur ersten eigenen Seite.

**Nur ausprobieren**, mit Docker:

```bash
git clone --recurse-submodules https://github.com/TonkaGo/TonkaGoCore.git tonkago
cd tonkago
cp .env.example .env.local        # TONKAGO_SESSION_SECRET ersetzen: openssl rand -hex 48
bash ./scripts/dev.sh             # baut und startet alles

export TONKAGO_USER_PASSWORD='…'  # mindestens 12 Zeichen, mit Sonderzeichen
bash ./scripts/dev.sh exec -e TONKAGO_USER_PASSWORD tonkago \
  /app/tonkago user create admin admin@example.com Administrator --admin
```

Studio: <http://localhost:8080/admin>

## Funktionen

| Bereich | Das ist drin |
|---|---|
| **Seiten** | Bearbeiten in der Vorschau, Bausteine (Bricks), Snippets, Navigation, SEO, statische Seiten |
| **Datenobjekte** | eigene Klassen mit 32 Feldtypen, Relationen, Tabelle mit Filter, CSV-Import und -Export |
| **Medien** | Bildeditor, Thumbnails mit Varianten pro Bildschirm, Videos in mehreren Grössen |
| **Zusammenarbeit** | Versionen, Zeitplan, Bearbeitungssperre, Workflows, Notizen, Papierkorb |
| **Sprachen** | Übersetzungen mit Ersatzsprachen, Import und Export als CSV oder XLIFF |
| **Mehrere Websites** | eigene Domains, Vorlagen und Absender in einer Installation |
| **Formulare und E-Mail** | Validierung, Bot-Schutz, Uploads, gestaltbare E-Mails mit Protokoll |
| **Sicherheit** | Rechte pro Pfad, Passkeys, zweiter Faktor, OpenID Connect |
| **Erweitern** | Controller, Template-Funktionen, Ereignisse, Cron-Jobs, Bundles |

## So sieht das aus

Ein Template mit bearbeitbarer Überschrift, freiem Inhaltsbereich und einer
Liste von Produkten:

```html
{{ define "content" }}
<h1>{{ .Doc.Editable.Input "headline" }}</h1>
{{ .Doc.Editable.Area "content" }}

{{ $list := .Doc.Object.List "product" (dict "status" "aktiv" "order" "title asc" "per_page" 12) }}
{{ range $list.Items }}
  {{ $.Doc.Asset.Image .Data.image "card" }}
  <h2>{{ .Data.title }}</h2>
  <p>{{ $.Doc.Money .Data.price "CHF" }}</p>
{{ end }}
{{ $list.Pager.Render }}
{{ end }}
```

Eigene Logik schreibst du in Go. Eine Methode ist eine Seite:

```go
type News struct{ site.Controller }

func (News) Detail(c *site.Context) error {
	item, err := c.Objects.ByID(c, c.ParamInt("id"))
	if err != nil || item == nil {
		return c.NotFound()
	}
	return c.Render(site.Vars{"item": item})
}
```

```go
tonkago.Run(os.Args[1:], os.Stdout,
	tonkago.WithActions(News{}),
	tonkago.WithBundle(newsletter.Bundle()),
)
```

## Bundles

Fertige Erweiterungen, die ins Binary kompiliert werden:

| Bundle | Zweck |
|---|---|
| [TonkaGoAI](https://github.com/TonkaGo/TonkaGoAI) | KI-Assistent für Seiten, Übersetzung, Bildbearbeitung, Automatisierungen |
| [TonkaGoNewsletter](https://github.com/TonkaGo/TonkaGoNewsletter) | Anmeldung, Kampagnen, gedrosselter Versand |
| [TonkaGoSEO](https://github.com/TonkaGo/TonkaGoSEO) | SEO-Prüfung, Analytics |
| [TonkaGoShop](https://github.com/TonkaGo/TonkaGoShop) | Katalog, Warenkorb, Bestellungen, Vermietung |
| [TonkaGoBricks](https://github.com/TonkaGo/TonkaGoBricks) | Bricks für den Start (kein Go-Code) |

Eigene Bundles: [docs/bundles.md](docs/bundles.md).

## Dokumentation

Der [Index](docs/README.md) führt zu allen Themen. Am häufigsten gebraucht:

- [Erste Schritte](docs/getting-started.md): in sechs Schritten zur News-Seite
- [Editables](docs/editables.md), [Bricks](docs/bricks.md),
  [Template-Funktionen](docs/template-helpers.md)
- [Datenobjekte](docs/data-objects.md), [Formulare](docs/forms.md),
  [E-Mails](docs/emails.md)
- [Betrieb](docs/deployment.md): Konfiguration, Updates, Backups
- Für Redakteure: [Anleitung zum Studio](https://github.com/TonkaGo/TonkaGoStudio#anleitung)

## Mitentwickeln

**Technik:** Go, chi, PostgreSQL (pgx, sqlc), goose; im Studio React, TypeScript,
Vite und SASS. Optional Redis als Cache und OpenSearch für die Suche.

Backend ohne Docker starten:

```bash
bash ./scripts/dev.sh up -d postgres
export TONKAGO_DATABASE_URL='postgres://tonkago:tonkago@localhost:5432/tonkago'
export TONKAGO_SESSION_SECRET="$(openssl rand -hex 48)"
export TONKAGO_COOKIE_SECURE=false        # nur für lokales HTTP
go run ./cmd/tonkago serve                # http://localhost:8080
```

Das Studio mit Hot Reload beschreibt
[studio/README.md](https://github.com/TonkaGo/TonkaGoStudio#entwicklung).

```bash
./scripts/test.sh       # gofmt, go vet, Tests
./scripts/test-db.sh    # zusätzlich Tests mit einer Wegwerf-Datenbank
sqlc generate           # nach Änderungen an Abfragen oder Schema
```

```
cmd/tonkago/            Einstieg des Binarys
internal/core/          Fachtypen, Rechte, Feldtypen (ohne Ein- und Ausgabe)
internal/service/       Anwendungsfälle und Konfiguration
internal/store/         Datenbank (sqlc, pgx)
internal/render/, web/  Website
internal/admin/         JSON-API und Auslieferung des Studios
site/                   Schnittstelle für Controller
bundle/                 Schnittstelle für Bundles
openapi/                Beschreibung der Admin-API
migrations/             Datenbank-Migrationen
deploy/helm/            Kubernetes
studio/, bricks/        Submodule
```

Vor grösseren Änderungen lesen: [ARCHITECTURE.md](ARCHITECTURE.md) (verbindliche
Regeln), [THREAT-MODEL.md](THREAT-MODEL.md) und
[docs/git.md](docs/git.md) (Repos, Submodule, Commits).

## Lizenz

**Apache License 2.0** – siehe [LICENSE](LICENSE). Der Name "TonkaGo" und die
Logos sind Marken, siehe [TRADEMARK.md](TRADEMARK.md). Beiträge:
[CONTRIBUTING.md](CONTRIBUTING.md).
