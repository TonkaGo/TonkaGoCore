# Changes

## v0.2.0-beta.8

Run the migrations: `0083_error_log` adds one table.

- **Administration > Logs > Error Log** lists warnings and errors of the server for administrators, grouped by day and without private data. See [error log](docs/error-handling.md#error-log-in-the-studio). The event and e-mail logs moved to the same navigation group.
- The server log names the cause below wrapping errors, the SQLSTATE of database errors and the route of failed Admin API requests.
- Users choose a colour style on their profile page. Projects add company colours in `config/studio.yaml`, see [Studio colour styles](docs/deployment.md#studio-colour-styles).
- Fixed "Save tabs": the list was refused as soon as a profile, log or notes tab was open.
- Bundles can ship templates, page controllers and their own classes, read public document addresses and hide pages in the navigation. See [bundles](docs/bundles.md).

## v0.2.0-beta.7

- Theme changes from bundles are all or nothing: when a file cannot be written or the theme does not load, all files of the change get their previous content back.
- `.Document` is available in sent emails, too, and has the field `Language` in all previews and emails.
- All assets can be shown as tiles, like asset folders. Folders come first in the default order of a folder.

## v0.2.0-beta.6

- Every message of the Admin API is English in the code. Studio users get errors, job names, setting, permission and field type labels in their profile language (German, French, Italian, Spanish), the sign-in page follows the browser. See [error messages](docs/error-handling.md#message-language).
- Clients must rely on the error `code`. The `message` text changed from German to the language of the reader.
- Sign-in code emails use the profile language of the recipient.
- Studio folders use the same header, filter bar and pager for tiles and list. The French, Italian and Spanish Studio catalogs are complete.

## v0.2.0-beta.5

- Saving a role with its permissions and workspaces is one transaction. A failed save changes nothing.
- Account, role and sign-in changes write admin-only [security events](docs/events.md).
- Role administration in Studio states which rights a website selection does not limit.
- The [threat model](THREAT-MODEL.md) covers AI features. CI actions and tools use fixed versions.

## v0.2.0-beta.2

- Added [transactional migration folders](docs/updates.md) and per-bundle [action vetoes and events](docs/events.md). Existing flat migrations remain supported. Event names must start with the emitting bundle key followed by a dot.

## v0.2.0-beta.1

- One PostgreSQL baseline at version 81. Upgrade older deployments before moving to this release.
- Breaking Go import change to `github.com/TonkaGo/TonkaGoCore`. See [upgrade steps](docs/git.md).
- Core contains no installed project, theme, Studio or Bricks checkout. Docker and CI use external, pinned sources.
- Admin API v1 and Studio SDK v1 remain the integration contracts. Projects own their themes and bundles.
- Verify database backups and project files before upgrading. The release does not migrate local checkout layouts.
