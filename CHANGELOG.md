# Changes

## v0.2.0-beta.2

- Added [transactional migration folders](docs/updates.md) and per-bundle [action vetoes and events](docs/events.md). Existing flat migrations remain supported. Event names must start with the emitting bundle key followed by a dot.

## v0.2.0-beta.1

- One PostgreSQL baseline at version 81. Upgrade older deployments before moving to this release.
- Breaking Go import change to `github.com/TonkaGo/TonkaGoCore`. See [upgrade steps](docs/git.md).
- Core contains no installed project, theme, Studio or Bricks checkout. Docker and CI use external, pinned sources.
- Admin API v1 and Studio SDK v1 remain the integration contracts. Projects own their themes and bundles.
- Verify database backups and project files before upgrading. The release does not migrate local checkout layouts.
