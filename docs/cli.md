# Command-line reference

The skeleton exposes the same commands as the core through `tonkago.Run`. Replace `<command>` with one of the commands below. For the local demo, run

```bash
docker exec tonkago-demo-tonkago-1 /app/tonkago <command>
```

## Commands

```
tonkago serve
tonkago migrate [status|up|down|redo|apply|bundles]   (tonkago migrate help)
tonkago version [--check]
tonkago user create <username> <email> <display-name> [--admin]
tonkago user reset-password <username>
tonkago user list
tonkago maintenance on|off|status|serve [--site <key>] [--until <time>]
tonkago cache clear
tonkago extensions reload
tonkago translations install [--overwrite]
tonkago assets cleanup-orphans [--apply]
tonkago references migrate
tonkago help
```

| Command | Purpose |
|---|---|
| `serve` | Starting servers (web, studio, jobs). |
| `migrate` | Inspect and apply core and bundle migrations. See `tonkago migrate help` for supported operations. `migrate bundles` lists the bundles with migrations and needs no database. |
| `version` | Version of the binary (overwriteable via `-ldflags`). |
| `version --check` | Versions of core, studio and bundles. Fails when one of them needs a newer version of another. Needs no database, so it can test a new image before an update. |
| `user create` | Create user; `--admin` for admin rights. |
| `user reset-password` | Reset the password. |
| `user list` | Listing users. |
| `maintenance on`, `off`, `status` | Lock websites for visitors or open them. See [maintenance.md](maintenance.md#command-line). |
| `maintenance serve` | Answer every address with the maintenance page. `scripts/update.sh` uses it while the application is stopped. |
| `cache clear` | Clear cached content and reload templates. |
| `extensions reload` | Reload project files (bricks, templates) without restart; validated in advance. |
| `translations install [--overwrite]` | Transfer delivered translation catalogues to the DB; adds missing keys and updates unedited texts, with `--overwrite` also replacing edited ones. |
| `assets cleanup-orphans [--apply]` | Review orphaned files and expired uploads. Read the [cleanup precautions](assets.md#manual-cleanup) before using `--apply`. |
| `references migrate` | Follow up on content references. |

## Setting passwords

Passwords are read **never** as an argument, but from the environment variable `TONKAGO_USER_PASSWORD`:

```bash
TONKAGO_USER_PASSWORD='…' docker exec -e TONKAGO_USER_PASSWORD tonkago-demo-tonkago-1 \
  /app/tonkago user create max max@example.com "Max Mustermann" --admin
```
