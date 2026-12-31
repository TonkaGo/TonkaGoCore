# Project tool

`tonkago` manages bundles and bricks in a project based on the
[Skeleton](https://github.com/TonkaGo/skeleton). It needs Docker, and Git for
the commits. The commands of the server itself, such as `tonkago migrate`, are
in [another guide](cli.md).

Install it with Go:

```bash
go install github.com/TonkaGo/TonkaGoCore/cli/tonkago@latest
```

On a server without Go, Docker does the same and puts the program into
`~/.local/bin`:

```bash
mkdir -p ~/.local/bin
docker run --rm -u "$(id -u):$(id -g)" -e HOME=/tmp -e GOBIN=/out -e CGO_ENABLED=0 \
  -v "$HOME/.local/bin:/out" golang:1.27 \
  go install github.com/TonkaGo/TonkaGoCore/cli/tonkago@latest
```

Both ways compare the source with the public checksum list of Go.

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
| `tonkago update` | [raises](#update) Core, Studio and all bundles, makes a backup and puts the site online |
| `tonkago update shop --check` | shows the new version of one part |
| `tonkago bricks` | shows the bricks |
| `tonkago bricks add image gallery` | copies [bricks](#bricks) into the project |
| `tonkago bricks update` | updates the bricks that you did not change |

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

## Update

`tonkago update` shows the new versions and asks. Then it builds the project,
compares all versions, commits `go.mod`, `go.sum` and the `Dockerfile` and
starts `scripts/update.sh`, which makes the backup and updates the site.

| Option | Effect |
|---|---|
| `--check` | shows the new versions and changes nothing |
| `--prepare` | changes and builds the project without touching the running site |
| `--yes` | does not ask |

If a step fails before `scripts/update.sh` starts, all files go back and the
site keeps running. Older projects can delete their `scripts/upgrade.sh`.

## Bricks

Bricks belong to your project: the tool copies them to `bricks/`, and you can
change every file. A new project starts without any.

```bash
tonkago bricks add                                  # all bricks of TonkaGo
tonkago bricks add image gallery                    # only these two
tonkago bricks add github.com/company/bricks map    # from another repository
tonkago bricks add github.com/company/bricks@1.2.0  # a fixed version
```

Another repository needs one folder with a `brick.json` for each brick. The tool
takes its newest version tag, or the current state if there are no tags. A brick
with a name that your project uses already is never replaced.

The tool records the origin of each copy in `bricks/bricks.lock`. Commit this
file. With it, `tonkago bricks update` can tell your changes from its own copies:

| Brick | Update |
|---|---|
| as it was copied | replaced by the new version |
| changed by you | stays; the tool shows a link to compare |
| new version without a field that you may use | asks first, because the content of this field is no longer shown |
| written by you | never touched |

`--check` only shows the changes. `tonkago bricks update gallery --replace` gives
up your changes to one brick. If you copied bricks by hand before, run
`tonkago bricks add` once: identical copies receive updates from then on.

`tonkago update` does not touch bricks, because they decide how your pages look.

### Security updates

A repository can name the version that closed the last security hole of a brick in
`security.json`:

```json
{ "gallery": "2026.12.3" }
```

The update marks these bricks. If you changed one, it stays, but the command ends
with an error until you have replaced it. After you took over the fix by hand,
set `version` of this brick in `bricks/bricks.lock` to the fixed version.

## Bundles of other authors

A bundle is compiled into the server. It can read and change the whole website,
its database and its passwords. The tool asks before it adds one. For scripts,
`--trust` answers that question.

Bricks of other authors can contain scripts that run for visitors and in the
preview of the Studio. The tool asks here as well.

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
