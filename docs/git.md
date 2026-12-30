# Git and release workflow

## Repository ownership

Keep site-specific content and inherited property values in the website CMS. Test shared template helpers with the consuming site before updating its Core pin.

When changing Studio controls and their translations together, pin the matching Studio translations module in Core before testing the consumer build.

Core is the Go library, command, migrations, contracts, catalogs, tests and
operational tooling. Keep generated sites, runtime data, credentials, Studio,
Bricks and customer code outside it. Its root allowlist requires new top-level
packages to be reviewed in `.gitignore`. Only TonkaGoDev pins repositories
with submodules. The Skeleton is copied once per project. Each bundle owns
its translations, migrations and tests. Preserve site, workspace and role checks.

## Version numbers

Core, Studio, Bricks, Skeleton, Demo and all bundles start together at
v1.0.0-rc.1. A fix raises only the number of the repository it belongs to. Set `version` in
`app.go`, the Helm chart and the newest heading in `CHANGELOG.md` together; a
test compares them. Bundles state their version in the manifest.

## Beta upgrades

For v0.2.0-beta.1, start with fresh sibling clones. Save local data and
uncommitted edits first. Keep old credentials outside source control.
Use `github.com/TonkaGo/TonkaGoCore` as the Go import path (package name
`tonkago`). Replace legacy imports, drop sibling replacements and run
`go get github.com/TonkaGo/TonkaGoCore@v0.2.0-beta.1` followed by
`go mod tidy`. Pin compatible bundles in the same change. Run release
checks with `GOWORK=off` to exercise the exact published dependencies.
Use a development workspace only for coordinated edits.

When pinning Studio in a project, check compatibility with the pinned Core API. Studio versions using expires_at for shared links require Core beta.17 or later.

For a Shop update in the private demo, keep the public tag in go.mod, the vendor script, CI checkout and setup guide in sync. Refresh go.sum and verify the vendored build. Pin Studio by commit in the Dockerfile when the change needs new Studio assets. Check both touch and wheel input on a narrow plugin page after navigation changes.

For landing page changes, check both language routes and the preview editable names before pushing the website. Keep website assets and templates in the site repository.

## 2. Branches

- **`main`** can be shipped at any time. Every unit of work lands on `main` as
  its own commit, through a pull request. This applies to Core, Studio, Bricks,
  Skeleton and the bundles.
- **Feature branches** (`git switch -c feat/<topic>`) carry the change until its
  pull request is merged. Merge only when CI is green.
- On explicit request, an incomplete intermediate state can be saved locally on
  a `snapshot/` branch. It does not count as a shippable `main` state. Pushing
  it to the remote is a separate step.
- **No rebase of published history**, no force push to `main`.
- The project owner approved a one-time history rewrite on 2026-12-21. For this transition, save unpublished work separately and clone the affected repositories again with `--recurse-submodules`. Review local changes before applying them to the new history. Do not merge old branches back. Existing release tags may point to different commit IDs. The normal push rules still apply.
- The owner approved a second rewrite on 2026-12-24. It removed the AI attribution lines from the commit messages; files, dates and tag names did not change. Clone again or reset local branches to the new ones. Studio and Bricks keep the former commits under `refs/archive/20261224/`, because older Dockerfiles pin them.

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
- **Author identity:** commits are public and carry the GitHub profile name of
  the repository owner with the GitHub no-reply address. Never use a private
  email address. Set this once per repository:
  ```bash
  git config user.name "Manuel Kleinert"
  git config user.email "1038688+manuelkleinert@users.noreply.github.com"
  ```
- **No AI attribution:** commits, tags, releases and pull requests name no AI
  tool as author or co-author, and carry no generated-by lines.

## Release checks and order

For Skeleton email changes commit the Inky source, SCSS and generated
`.inky.html` together. Its CI compares the Docker build output with the
checked-in templates before building the runtime image. See the
[Skeleton email guide](https://github.com/TonkaGo/skeleton/blob/master/docs/frontend.md#build-email-templates).

CI of the Core and all Go bundles runs `golangci-lint` with the same
`.golangci.yml` and `go mod tidy -diff`. Parsers of untrusted input have fuzz
tests. Their seeds run with every `go test`; search for new cases with
`go test -run '^$' -fuzz '^FuzzSanitizeSVG$' -fuzztime 60s ./internal/imaging`.

Run `TONKAGO_TEST_LOAD=1 ./scripts/test-db.sh` for the 50-account
conflict test using a disposable PostgreSQL container. The default CI
run also checks the saved winner with two accounts and the separate
session permission test. For cross-bundle access changes run the
TonkaGoDev integration suite with a disposable database. Studio CI runs
`bun audit` on the locked dependencies. After router changes check
login, deep links, reload and history in a test installation.

Run `./scripts/test-db.sh` for a private PostgreSQL instance per run.
Use the [integration checklist](concurrency.md) for opt-in services and
record skipped tests separately from passing cases. Before deploying a project,
verify its image uses the tagged Core module and test the runtime with the
same filesystem permissions as production.


1. Inspect the diff in every affected repository. Keep unrelated changes out.
2. Test Studio with Bun, refresh schema and catalogs against the proposed
   Core, run TypeScript checks, tests and the production build. Publish
   Studio and Bricks independently. Pin their full commits in Docker and CI.
3. Run `go test ./...`, `go vet ./...` and CI with a disposable PostgreSQL
   database. Set `TONKAGO_TEST_BRICKS` and `TONKAGO_TEST_STUDIO` to absolute
   paths for the starter bricks and built Studio dist. Without external
   assets the smoke test serves a minimal SPA fixture and external brick
   cases require a sibling TonkaGoBricks checkout.
4. Update AGENTS.md (short current state), STATUS-HISTORY.md, changelogs and affected documentation, including Studio
   guides for UI changes. Commit and push each affected repository.
5. Publish an immutable Core prerelease tag, verify fresh module resolution,
   test and publish bundles and Skeleton, then update TonkaGoDev pins.
   Validate an isolated project build before deployment. Use a new version
   for corrections to published tags. Keep production deployments separate.

## Catalog releases

Release CSV changes in Studio under `translations/vX.Y.Z`. Update the
Core Go dependency and Studio build revision together. Use the matching
Newsletter bundle from beta.3 onwards for fresh Core installations.

## Website deployments

A Core push does not deploy a website. Each installation owns its release
workflow and pins the versions it consumes. For automatic deployments,
test the project and build its image before releasing a main-branch push.
Keep site credentials, operational backups, uploads and CMS records outside
the source transfer. Check the target directory and Compose project ownership before replacing
runtime files. Document host-specific setup in the installation repo.

Verify the pinned Studio build against the selected Core release. Check a
password-only account and an account with a registered passkey. Test the
upgrade on a separate database and compare record counts and sequences.
Keep one-time editorial imports separate from recurring deployments.
Include device-bound and synced passkeys in browser upgrade tests.
When changing a project template, test a document rename in the editor and public view. Keep URL redirects in site configuration.
For login form changes, test browser autofill across language changes.
Check interactive website examples in both page languages, including reduced motion and small screens.
