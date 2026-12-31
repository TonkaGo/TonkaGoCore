# Project tool

`tonkago` adds and removes bundles in a project based on the
[Skeleton](https://github.com/TonkaGo/skeleton). It needs Docker, and Git for
the commits. The commands of the server itself, such as `tonkago migrate`, are
in [another guide](cli.md).

Install it with Go:

```bash
go install github.com/TonkaGo/TonkaGoCore/cli/tonkago@latest
```

Run it anywhere inside the project:

```bash
tonkago require shop newsletter
bash scripts/update.sh
```

| Command | What it does |
|---|---|
| `tonkago require shop` | adds the newest version of a bundle |
| `tonkago require shop@2026.12.0` | adds this version |
| `tonkago require github.com/company/bundle` | adds a bundle of another author |
| `tonkago remove shop` | takes a bundle out |
| `tonkago update` | raises Core, Studio and all bundles, as [`scripts/upgrade.sh`](deployment.md#updating-tonkago) does |
| `tonkago update shop --check` | shows the new version of one part |

The short names are `ai`, `forms`, `headless`, `newsletter`, `pim`, `seo` and
`shop`.

## What require changes

1. It registers the bundle in `cmd/tonkago/bundles.go`. The tool writes this
   file, so do not edit it. Your own code stays as it is.
2. It adds the version to `go.mod`, the only list of versions. If the bundle
   needs a newer Core, Core and Studio are raised too.
3. It sets the matching images in the `Dockerfile`, builds the project and
   compares all versions.
4. It commits the changed files.

If a step fails, all files go back. The running site changes only when you run
`bash scripts/update.sh`, which makes a backup and creates the tables of the
bundle.

`remove` leaves tables, objects and files in place, so you can add the bundle
again later. Pages stay online without the bricks of that bundle.

## Bundles of other authors

A bundle is compiled into the server. It can read and change the whole website,
its database and its passwords. The tool asks before it adds one. For scripts,
`--trust` answers that question.

A bundle works with `require` when its package has the function
`Bundle() tonkago.Bundle`. See [bundles](bundles.md#build-a-first-bundle).

## Existing projects

A project from before this tool needs one preparation. In `cmd/tonkago/main.go`
pass the bundles to `Run`:

```go
tonkago.Run(os.Args[1:], os.Stdout, append(bundles(), tonkago.WithActions(controllers.News{}))...)
```

Then copy
[`cmd/tonkago/bundles.go`](https://github.com/TonkaGo/skeleton/blob/master/cmd/tonkago/bundles.go)
and [`scripts/database.sh`](https://github.com/TonkaGo/skeleton/blob/master/scripts/database.sh)
from the Skeleton. Bundles that you register yourself with your own settings can
stay in your code.
