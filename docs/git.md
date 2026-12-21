# Git workflow

This file describes the binding Git workflow for core, studio and skeleton.
**It is updated after every unit of work**: add new workflows and conventions
and remove outdated ones right away (see working rule 11 in `AGENTS.md`).

## Contents

1. [Repositories and submodules](#1-repositories-and-submodules)
2. [Branches](#2-branches)
3. [Commit conventions](#3-commit-conventions)
4. [Unit of work: the standard loop](#4-unit-of-work-the-standard-loop)
5. [Submodules: studio and bricks](#5-submodules-studio-and-bricks)
6. [Skeleton (customer project)](#6-skeleton-customer-project)
7. [Tests before the commit](#7-tests-before-the-commit)
8. [Troubleshooting](#8-troubleshooting)

---

## 1. Repositories and submodules

| Repo | Path (local) | Remote | Purpose |
|---|---|---|---|
| **Core** | `/var/www/tonkago` | `github.com/TonkaGo/TonkaGoCore` | Go backend, migrations, docs; embeds the studio and the starter bricks as submodules |
| **Studio** | `/var/www/tonkago/studio` | `github.com/TonkaGo/TonkaGoStudio` | React SPA (its own repository history, embedded in the core as a gitlink) |
| **Bricks** | `/var/www/tonkago/bricks` | `github.com/TonkaGo/TonkaGoBricks` | Starter bricks (submodule) |
| **Skeleton** | `/var/www/skeleton` | `github.com/TonkaGo/skeleton` | Customer project template: its own theme (`templates/site/`), `cmd` main, controllers, install and update scripts. **Separate from the core** |
| **Dev meta** | `/var/www/tonkago-dev` | `github.com/TonkaGo/TonkaGoDev` | Meta repository: pins core, studio, skeleton and bricks as submodules (overview in one place, no duplicates) |

- The core embeds studio and bricks as **submodules**: the core commit only
  references the gitlink (`git add studio` after a studio commit).
- The skeleton is an **independent repository** outside the core. Its tests may
  use the core through the `replace ../tonkago` directive in `go.mod`.
- **Dev meta (`TonkaGoDev`)** only pins the gitlinks of the individual
  repositories (`git submodule update --remote` plus a bump commit after every
  push in one of them). The individual repositories remain the source of truth.
  Code is never duplicated in the meta repository (working rule 15 in
  `AGENTS.md`).

## 2. Branches

- **`main`** can be shipped at any time. Direct pushes are fine (solo project);
  every unit of work lands on `main` as its own commit.
- **Feature branches** are optional for risky changes
  (`git switch -c feat/<topic>`). Merge them back into `main` with a
  fast-forward.
- On explicit request, an incomplete intermediate state can be saved locally on
  a `snapshot/` branch. It does not count as a shippable `main` state. Pushing
  it to the remote is a separate step.
- **No rebase of published history**, no force push to `main`.
- The project owner approved a one-time history rewrite on 2026-12-21. For this transition, save unpublished work separately and clone the affected repositories again with `--recurse-submodules`. Review local changes before applying them to the new history. Do not merge old branches back. Existing release tags may point to different commit IDs. The normal push rules still apply.
- The studio and bricks submodules have their own `main` branches. They are
  committed and pushed **before** the core commit (see §5).

## 3. Commit conventions

- **English messages** in the imperative, first line ≤ 72 characters:
  ```
  Studio round 2: quick search endpoint, e2e script; docs status
  DB hardening: drop dead session table, role class whitelist, migration 0029
  ```
- **One unit of work = one commit** (a vertical slice: feature, tests and doc
  update together). No mixed commits ("wip", "fixes").
- No secrets (`.env.local`, passwords, tokens). `.gitignore` excludes `.env`
  and all `.env.*` files; only `.env.example` with placeholder values is
  committed.
- **Neutral author identity:** commits are public. Never use private names or
  addresses. Set this once per repository:
  ```bash
  git config user.name "TonkaGo"
  git config user.email "dev@tonkago.dev"
  ```

## 4. Unit of work: the standard loop

1. **Check the state:** run `git status --short` in the core **and** in
   `studio/`. Clarify foreign or uncommitted changes from other sessions first.
2. Implement (a small vertical slice, see the working rules in `AGENTS.md`).
3. **Meet the definition of done:** `gofmt -l .` prints nothing, `go vet ./...`,
   `golangci-lint run`, tests pass (`scripts/test.sh`, database tests with
   `scripts/test-db.sh`), studio: `bun run typecheck && bun run build`.
4. **Update the docs:** `AGENTS.md` (status) **and** `docs/git.md` (if the
   workflow changed). This is mandatory, not optional.
5. **Commit order when submodules changed:**
   ```bash
   cd studio && git add -A && git commit -m "..."   # 1. submodule first
   cd .. && git add -A && git commit -m "..."       # 2. then the core (gitlink + rest)
   ```
6. **Save in all repositories (mandatory until the end of the beta):** every
   unit of work ends with commits **and a push** in all repositories it
   touched. Submodules first (studio, bricks), then the skeleton (if touched)
   and the core (`main`/`master`). Intermediate states on `snapshot/` branches
   are pushed as well. This way the work survives the loss of a workstation.

## 5. Submodules: studio and bricks

- After a studio or bricks commit, the core work tree points to the **new
  gitlink**: `git status` shows `M studio`. Run `git add studio` in the core
  and commit (or let `git add -A` include the pointer).
- **Caution:** the image builds `studio/` from the work tree. A core commit
  without the updated studio pointer ships the old studio to everyone who
  clones it, and to CI.
- Clone or update the submodules:
  ```bash
  git submodule update --init --recursive
  git submodule update --remote   # to the latest submodule commit
  ```
- **Never change bricks through a core commit.** They belong to the customer
  and are loaded through `TONKAGO_BRICKS_DIR` or the host mount.

## 6. Skeleton (customer project)

- Lives in `/var/www/skeleton` (its own repository, branch `master`).
- The project theme, project controllers and the install and update scripts
  live **only here**. Do not put project theme files into the core.
- The compose stack of the core can mount the skeleton theme:
  ```bash
  # .env.local:
  TONKAGO_THEMES_HOST_DIR=../skeleton/templates
  TONKAGO_BRICKS_HOST_DIR=../tonkago/bricks
  ```
- The skeleton contains no demo data. Its `scripts/` folder holds
  `quickstart.sh` (first installation), `update.sh` and `build-layout.sh`.

## 7. Tests before the commit

```bash
# Core (without database tests):
export PATH="$HOME/.local/go/bin:$HOME/go/bin:$PATH"
cd /var/www/tonkago
gofmt -l .          # must print nothing
go vet ./...
golangci-lint run   # 0 issues
./scripts/test.sh   # gofmt + vet + tests

# Database tests (throwaway Postgres in Docker):
./scripts/test-db.sh

# Studio:
cd studio && bun run typecheck && bun run build

# E2E against a running server:
TONKAGO_BASE=http://127.0.0.1:8099 TONKAGO_USER=admin \
  TONKAGO_PASSWORD=... bash scripts/e2e-studio-check.sh
```

## 8. Troubleshooting

| Problem | Cause and solution |
|---|---|
| `Author identity unknown` on commit | WSL has no global Git identity. Pass `-c user.name=… -c user.email=…` per command or set it per repository (see §3). |
| Studio changes are missing in the running instance | `scripts/dev.sh` without arguments mounts `studio/dist` from the host: run `cd studio && bun run build`. When the instance runs the built image, rebuild it (`scripts/dev.sh up -d --build`); the Dockerfile builds the studio itself. `studio/dist` is not part of the core repository. |
| `M studio` stays after the commit | The submodule pointer is not committed in the core yet: `git add studio && git commit`. |
| Foreign or uncommitted changes in the tree | A parallel session may be working. Do **not** revert or commit over the changes. Clarify the state first, then commit together. |
| Docker build fails with a TypeScript error | The build compiles the current work tree. Wait for transient errors of another running session to disappear, then build again. |
