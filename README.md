<p align="center">
  <img src="docs/git_header.jpg" alt="TonkaGo CMS: flexible, fast, written in Go" width="480">
</p>

**TonkaGo** is a self-hosted CMS written in Go. Editors change pages directly in
the preview, developers build templates, data models and their own logic in a
single binary.

[Quick start](#quick-start) · [Features](#features) ·
[What it looks like](#what-it-looks-like) · [Documentation](docs/README.md) ·
[Bundles](#bundles) · [Contributing](#contributing)

![Editing a page in the studio](https://raw.githubusercontent.com/TonkaGo/TonkaGoStudio/main/docs/images/dokument-editor.png)

[Schedule several reviewed versions](docs/scheduling.md) or
[build a form with time and date-time fields](docs/forms.md#time-and-date-time-inputs).

![Scheduling two saved page versions](https://raw.githubusercontent.com/TonkaGo/TonkaGoStudio/417b0993d0c3fc814eb91e0d86141c158634d5ac/docs/images/schedule-pages.png)

## Quick start

**New project:** The [skeleton](https://github.com/TonkaGo/skeleton) sets up the
database, the app and the admin user with one command. After that,
[Getting started](docs/getting-started.md) leads to your first own page.

**Just trying it out**, with Docker:

```bash
git clone --branch v1.0.0-rc.1 https://github.com/TonkaGo/skeleton.git my-site
cd my-site
bash scripts/quickstart.sh
```

Studio: <http://localhost:8080/admin>

## How it works

![Visitors, editors and developers use one TonkaGo server with one database](docs/images/how-tonkago-works.png)

[How TonkaGo works](docs/how-it-works.md) explains the picture.

## Features

| Area | What is included |
|---|---|
| **Pages** | editing in the preview, content blocks (bricks), snippets, navigation, SEO, static pages |
| **Data objects** | your own classes with 32 field types, relations, table with filters, CSV import and export |
| **Media** | image editor, thumbnails with variants per screen size, videos in several sizes |
| **Collaboration** | versions, schedule, edit lock, workflows, notes, recycle bin |
| **Languages** | translations with fallback languages, import and export as CSV or XLIFF |
| **Multiple websites** | own domains, templates and senders in one installation |
| **Forms and e-mail** | validation, bot protection, uploads, designed e-mails with a log |
| **Security** | rights per path, passkeys, second factor, OpenID Connect |
| **Extending** | controllers, template functions, events, cron jobs, bundles |

## What it looks like

A template with an editable headline, a free content area and a list of
products:

```html
{{ define "content" }}
<h1>{{ .Doc.Editable.Input "headline" }}</h1>
{{ .Doc.Editable.Area "content" }}

{{ $list := .Doc.Object.List "product" (dict "status" "active" "order" "title asc" "per_page" 12) }}
{{ range $list.Items }}
  {{ $.Doc.Asset.Image .Data.image "card" }}
  <h2>{{ .Data.title }}</h2>
  <p>{{ $.Doc.Money .Data.price "CHF" }}</p>
{{ end }}
{{ $list.Pager.Render }}
{{ end }}
```

You write your own logic in Go. One method is one page:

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

Ready-made extensions that are compiled into the binary:

| Bundle | Purpose |
|---|---|
| [TonkaGoAI](https://github.com/TonkaGo/TonkaGoAI) | AI assistant for pages, translation, image editing, automations |
| [TonkaGoNewsletter](https://github.com/TonkaGo/TonkaGoNewsletter) | signup, campaigns, throttled sending |
| [TonkaGoSEO](https://github.com/TonkaGo/TonkaGoSEO) | SEO check, analytics |
| [TonkaGoShop](https://github.com/TonkaGo/TonkaGoShop) | catalog, cart, orders, rental |
| [TonkaGoBricks](https://github.com/TonkaGo/TonkaGoBricks) | bricks to start with (no Go code) |

Your own bundles: [docs/bundles.md](docs/bundles.md).

## Documentation

The [index](docs/README.md) leads to all topics. Needed most often:

- [Getting started](docs/getting-started.md): a news page in six steps
- [Editables](docs/editables.md), [bricks](docs/bricks.md),
  [template functions](docs/template-helpers.md)
- [Data objects](docs/data-objects.md), [forms](docs/forms.md),
  [e-mails](docs/emails.md)
- [Operation](docs/deployment.md): configuration, updates, backups
- For editors: [guide to the studio](https://github.com/TonkaGo/TonkaGoStudio#guide)

## Verify a project after an upgrade

Run `tonkago version` and `tonkago migrate status` in the project environment. Check a public URL, a Studio preview and a published document with a restricted test account. For each [compiled bundle](docs/bundles.md), test one operation against real project data in a staging copy. Pay particular attention to saved filters and automations when a document type changes.

See the [deployment guide](docs/deployment.md) for backups and rollback, and the [CLI reference](docs/cli.md) for maintenance commands.

## Contributing

**Technology:** Go, chi, PostgreSQL (pgx, sqlc), goose; in the studio React,
TypeScript, Vite and SASS. Optional: Redis as cache and OpenSearch for the search.

For local development clone [the starter project](https://github.com/TonkaGo/skeleton)
next to Core as `../skeleton`, or point the theme path at your own project.
Compose uses `TONKAGO_THEMES_HOST_DIR` for the host path.

Start the backend without Docker:

```bash
bash ./scripts/dev.sh up -d postgres
export TONKAGO_DATABASE_URL='postgres://tonkago:tonkago@localhost:5432/tonkago'
export TONKAGO_SESSION_SECRET="$(openssl rand -hex 48)"
export TONKAGO_COOKIE_SECURE=false            # only for local HTTP
export TONKAGO_THEMES_DIR=../skeleton/templates TONKAGO_BRICKS_DIR=./bricks
export TONKAGO_ADMIN_DIST_DIR=./studio/dist   # the built studio
go run ./cmd/tonkago serve                    # http://localhost:8080
```

[studio/README.md](https://github.com/TonkaGo/TonkaGoStudio#development)
describes how to build the studio and run it with hot reload.

```bash
./scripts/test.sh       # gofmt, go vet, tests
./scripts/test-db.sh    # additionally tests with a throwaway database
sqlc generate           # after changes to queries or schema
```

```
cmd/tonkago/            entry point of the binary
internal/bootstrap/     search, scheduler, identity and restore wiring
internal/bundlehost/    Core implementation of public bundle services
internal/cli/           user and database migration commands
internal/core/          domain types, rights, field types (no input or output)
internal/service/       use cases and configuration
internal/store/         database (sqlc, pgx)
internal/render/, web/  website
internal/admin/         JSON API and delivery of the studio
site/                   interface for controllers
bundle/                 interface for bundles
openapi/                description of the admin API
migrations/             database migrations
deploy/helm/            Kubernetes
Studio and Bricks       separate repositories
```

Read these before larger changes: [ARCHITECTURE.md](ARCHITECTURE.md) (binding
rules), [THREAT-MODEL.md](THREAT-MODEL.md) and
[docs/git.md](docs/git.md) (repositories, submodules, commits).

## License

**Apache License 2.0**, see [LICENSE](LICENSE). The name "TonkaGo" and the
logos are trademarks, see [TRADEMARK.md](TRADEMARK.md). Contributions:
[CONTRIBUTING.md](CONTRIBUTING.md).
