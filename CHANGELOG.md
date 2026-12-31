# Changes

## 2026.12.8-beta

- **Removing or renaming a field of a class** also changes the newest version of its objects. Before, that version kept the old field, so publishing, an import or a change of single fields failed with "unknown_field". A renamed field keeps the value of a draft. Older versions stay as they are.
- Renaming a field and changing a single selection into a multiple one work again. Both failed with a database error, the class stayed unchanged.
- Bundles: the notice bar of an admin page (`#notice`) appears as a popup of the Studio when the page loads `controls-v1.js`. Needs Studio 2026.12.6.

## 2026.12.7

- All parts are written alike: `TonkaGoCore` and `TonkaGoStudio`, like the bundles. The dashboard, the update hint and new passkeys show these names.
- New editable `AreaBrick`: one brick at a fixed place of a template, `{{ .Doc.Editable.AreaBrick "hero" "headline" }}`. Editors change its content and its settings, but cannot add, move or remove it. Needs Studio 2026.12.5.

## 2026.12.6

- A page with a selected **controller** shows the own view of the controller, `site/documents/<action>.html`, as described in the documentation. Before, the template of the page was used. The template is still the fallback when that file does not exist. To keep another template, name it in the action with `c.RenderView` or in `ViewFor`.
- The saved tabs of a user remember which of them are pinned.
- The preview in the Studio shows the view and the layout that a controller chooses with `RenderView` and `Layout`, like the public page.
- Uploaded **originals** are protected: the automatic cleanup never deletes the first upload or a new version uploaded later, however often the image is edited. Deleting one in the version history needs an extra confirmation and the delete right.
- The settings for **old versions of assets** now have an effect. Before, only documents and objects were cleaned up. The first run after the update only writes the number of candidates to the log; the next one, an hour later, deletes them. Check **Settings → Versions** before the update.
- Deleting a file version frees its space on the disk, unless another file or the trash needs the same content.
- `tonkago assets cleanup-orphans` keeps the files of trash entries. Before, a restore could fail after it.
- The open tabs of a user are saved again when the overview of select options or field collections is open. After a reload the last tab stays active, also for languages and lists with a text key.
- The lock in the version history needs Studio 2026.12.4. No migration.

## 2026.12.5

- **Trash: days to keep** now has an effect. Before, entries were always deleted after 30 days. Check the value under **Settings** before the update: with a lower number the next cleanup deletes older entries. An empty field means 30 days.
- The dashboard can show the installed versions of the core, the Studio and all bundles and whether they are current (`/dashboard/versions`, administrators only).
- **Entries per tree page** and other numbers show their default when the field is empty.
- Changing an image text of one language in the asset list keeps a text that was stored for all languages.
- The dashboard panel for the versions needs Studio 2026.12.3. No migration.

## 2026.12.4

- `tonkago update` raises the versions itself. Before, it needed `scripts/upgrade.sh` of the project, so an improvement never reached existing projects. The tool can be installed with Docker alone, without Go. See [project tool](docs/project-tool.md#update).
- The server installs the frontend of the project when it starts (`TONKAGO_FRONTEND_DIST_DIR`). Projects need no script of their own for this.
- The guide to [themes with Vite, SCSS and email templates](docs/frontend.md) moved from the Skeleton to this documentation.
- Built with Studio 2026.12.1. No migration.

## 2026.12.3

- Administrators see on the dashboard when a newer version of the core, the Studio or a bundle is available. The server compares its versions once a day with a public list and sends no data about itself. `TONKAGO_SECURITY_NOTICES=off` turns this off too.
- The storage figures of the dashboard contain the backups that the update script of the project makes. The server reads only their size, never the backups.
- Built with Studio 2026.12.1. No migration.

## 2026.12.2

- Administrators get a notification in Studio when an installed version has a known security hole. The server looks up a public list once a day and sends no data about itself. `TONKAGO_SECURITY_NOTICES=off` turns it off. See [security updates](docs/security.md).
- Bundles can bring functions for templates, for example `shopPrice` (`bundle.TemplateFuncProvider`). A function of the project with the same name replaces it. See [your own helpers](docs/template-helpers.md#your-own-helpers).
- Bricks can use all global functions and the helpers of the project. Before, only five functions worked there.
- A project overrides the brick of a bundle file by file. A folder with only `render.html` keeps the rest of the bundle. Before, the folder had to be complete.
- `tonkago.WithTemplateFuncs` can be used more than once, and `tonkago version --check` finds invalid functions before an update goes online.
- `tonkago bricks` shows, copies and updates bricks in a project, also from repositories of other authors. Bricks that you changed stay as they are, and the tool warns when one of them has a known security hole. See [project tool](docs/project-tool.md#bricks).
- Built with Studio 2026.12.0. No migration.

## 2026.12.1

- A command line tool for developers adds, removes and updates bundles: `tonkago require shop`, `tonkago remove shop` and `tonkago update`. It registers the bundle, sets matching versions, builds the project and puts all files back when a step fails. See [project tool](docs/project-tool.md).
- `tonkago migrate bundles` lists the bundles with migrations.
- Built with Studio 2026.12.0. No migration.

## 2026.12.0

First stable version. TonkaGo leaves the beta.

- [Versions](docs/versions.md) now name the year and the month of a release. Core, Studio and all bundles start together with 2026.12.0. In `go.mod` this version is `v1.202612.0`, import paths stay the same.
- The images are `ghcr.io/tonkago/core:2026.12.0` and `ghcr.io/tonkago/studio:2026.12.0`, without a leading `v`. The Helm chart uses the same tag.
- Built with Studio 2026.12.0. No migration.

## v1.0.0-rc.16

- A brick that fails no longer takes the page down. Visitors see the page without it, the studio preview shows a notice in its place, and the log names the brick and the line. Emails with a failing brick are still not sent. See [error handling](docs/error-handling.md#error-in-a-brick).
- `.Doc.Editmode` also works in the template of a brick.
- No migration.

## v1.0.0-rc.15

- Every version is published as the image `ghcr.io/tonkago/core:v<version>` for amd64 and arm64. It contains the server without Studio, bricks, templates or bundles. Projects build on it and add the parts they need, each with its own version. See [updating](docs/deployment.md#updating-tonkago).
- `tonkago version --check` prints the versions of Core, Studio and bundles and fails when one needs a newer version of another. The Studio can name the lowest Core version it needs.
- The Helm chart uses this image. **Breaking:** without `image.tag` it now asks for the tag with a leading `v`. Set `image.repository` and `image.tag` if you use your own image.
- No migration.

## v1.0.0-rc.14

- A form submission is processed once. A reload after an error, the back button or a second click without JavaScript no longer creates a second object or email. Changed content and forms with validation errors can be sent as before. See [forms](docs/forms.md#security-against-bots). No migration.
- Built with Studio v1.0.0-rc.4, whose reference field for bundles also takes assets, objects and paths of folders.

## v1.0.0-rc.13

- The dashboard shows how much of the used memory, processor and disk belongs to TonkaGo. For the disk, the server counts the files of the data directory in the background every ten minutes (`app_disk_bytes` in `GET /admin/api/v1/dashboard/server`).
- `.Doc.Translation.T` behaves like `.Doc.T`: it accepts a domain, records a missing text under **Translations** and prints its key. **Breaking:** until now a missing text was empty. Use `.Doc.T` in new templates. See [translations](docs/translations.md).
- A visitor who leaves the studio while a request is running no longer causes an error in the log. Real errors are still logged.
- Built with Studio v1.0.0-rc.3. The tab **Properties** no longer reports unsaved changes for inherited properties, and folders in the element picker carry no publishing state.

## v1.0.0-rc.12

- Table editables appear on the website, and an empty table can be filled in Studio. Until now the saved rows were not printed.
- Multiselect editables take their entries from the option `store`. Until now they always offered three examples.
- Numeric editables print zero and write large numbers without an exponent.
- `.Doc.Editable.Value` also returns the value of checkbox, date, numeric and multiselect editables.
- The [function reference](docs/function-reference.md) lists every function for templates and controllers with an example. The [editables guide](docs/editables.md) describes the options and the stored value of each type.
- `.Doc.T "key" "domain" (dict …)` is the short form of `.Doc.Translation.Translate` in pages, layouts, emails and bricks, `c.T` the same in page, form and brick actions. Existing calls keep working. See [translations](docs/translations.md).
- The dashboard shows administrators the size of the database with its largest tables, and memory, processor and disk of the server (`GET /admin/api/v1/dashboard/server`). Memory, processor and disk are available on Linux only.
- Built with the Studio that gives the dashboard its own address and shows the server load there.

## v1.0.0-rc.11

- `SchemaHost.InstallSchema` can add fields to a class with its own layout. The new fields appear at the end of the layout. Until now the whole change was refused.
- Built with the Studio that keeps dialogs with input open on a click beside them.

## v1.0.0-rc.10

- Placeholders such as `{{ firstname }}` are also filled in the input, textarea and WYSIWYG fields of [e-mail templates](docs/emails.md) under `site/emails/`. Until now they appeared in the mail as typed.
- An object can be saved when an optional email, date, time, select, gender, country or color field is empty. Until now the cleared input was refused as an invalid value. A required field still has to be filled before publishing, and spaces around an email address are removed.
- Built with the Studio that shows the label of every object field above its control.

## v1.0.0-rc.9

- The video tools (`ffprobe`/`ffmpeg`) are restricted to the `file` and `pipe` protocols and a whitelist of real container formats, so a crafted upload cannot make them follow a playlist or reference to another file.
- Bundles can declare the lowest core and studio version they need (`min_core`, `min_studio` in the manifest). The core compares them at startup, warns in the log and shows a notice on the plugin page; it never blocks startup.
- Bundles read the visitor address behind a trusted proxy through [`bundle.ClientAddressHost`](docs/bundles.md) instead of `r.RemoteAddr`.
- The website search only lists pages and links of the requested website, no longer emails, snippets or pages of other websites.
- The maintenance lock of a website also applies to its pages when they are opened through a website that starts at the top page.
- A finished form flow cannot be continued with an old cookie. Forms bound to an object keep the drafts and the other languages of its fields.
- At most two videos are rendered at the same time, further ones wait. Each rendition is rendered once, also with parallel requests.
- The error log can be filtered by source, the event log offers the bundles of the visible events.
- Bundles can read published documents by ID or path with the rights of the user through the optional `PublishedContentHost`.
- A new sign-in code by email is sent once a minute at most. Users without administrator rights can share assets 60 times an hour.

## v1.0.0-rc.8

- Forms can use their own [translation domain](docs/forms.md) with `TranslationDomain`. Bundles register the texts of their editors there with `bundle.TranslationHost`.
- The Studio preview shows translated form texts like the website.

## v1.0.0-rc.7

- Visitors only get the thumbnails of the [images on a page](docs/assets.md#originals-of-images). The original opens when a template or controller outputs its address, or when a published page links the file. Before, `/asset/<ID>` opened the original of every image on a published page. Templates that contain `/asset/…` for an image must use `.Doc.Asset.URL`. Images in emails sent before the update are no longer shown.
- Website settings that name an asset and `.Doc.Tree.Assets` return a signed address where one is needed.

## v1.0.0-rc.6

- The [top page](docs/documents.md) can be locked and unlocked again like every other page. Without a lock it still cannot be moved or deleted. After an update from rc.4 or older it starts locked.

## v1.0.0-rc.5

- The [top page](docs/documents.md) always stays locked and cannot be unlocked. Its content stays editable. The Studio no longer shows a lock icon or lock entries for it.

## v1.0.0-rc.4

- The [top page](docs/documents.md) stays above every other page. Pages created, moved or copied without a parent go below it, and it can never be deleted.
- Emails of a website below another one use its own default sender and SMTP profile, not those of the parent website.

## v1.0.0-rc.3

- Folders appear in the [menu](docs/documents.md) without being published and lead to their first page. Their own address redirects there. Folders that were not published before the update stay hidden; show them in the settings of the folder.
- Snippets no longer appear in the menu.
- The Studio preview uses the layout that a page names with `extends`. Pages of a website below another one appear with their own theme, menu and page tree, like for visitors.
- Canonical links, `.Doc.URL`, `.Doc.Path` and the redirect after renaming or moving a page use the address that visitors see, also on a website that starts below the top page. Before, they contained the path of the start page and led to an error page.
- The redirect of a moved page no longer hides a new page at the old address.
- The page tree in the Studio keeps the top page as first row when a website below it is the default.
- Form fields take their colors from `--tf-background` and `--tf-color`, for [forms on dark pages](docs/forms.md).

## v1.0.0-rc.2

- Visitors see images and files of [asset properties](docs/assets.md#files-of-properties-and-folders) without a second reference on the page. The page signs the address when a template or controller outputs the file.
- Galleries and sliders with a selected folder show its images to visitors. Run `tonkago references migrate` once, or publish these pages again.
- Editors can only choose a folder for a page if they may view every file in it.

## v1.0.0-rc.1

Release candidate for 1.0. Core, Studio, Bricks, Skeleton and all bundles share this version number. The API has not changed since v0.3.0-beta.1; update as usual with `scripts/update.sh`.

- Fuzz tests check the HTML and SVG sanitizers and the import of translations.
- Errors are recognized when another error wraps them.
- The Shop refuses negative prices and prices that are too large.

## v0.3.0-beta.1

Core, Skeleton and all bundles share one version number from here on. There is no change to the API since v0.2.0-beta.31; update as usual with `scripts/update.sh`.

Main additions since v0.2.0-beta.1:

- [Maintenance mode](docs/maintenance.md) for one website or all of them, also during updates.
- Filters that can be saved, [bulk edits](docs/data-objects.md#filter-and-edit-several-objects) and lists that follow changes for documents, objects and assets.
- Field rules, completeness per language, and the [status of translations](docs/documents.md#translation-status).
- [Time-limited links](docs/documents.md#time-limited-links) to pages, emails and files.
- Licences with an end date and duplicate detection for [assets](docs/assets.md).
- Error log, color styles and profile pictures in Studio.
- Form fields side by side, own field types and CAPTCHA settings for [forms](docs/forms.md).
- Host interfaces for bundles: imports with a trial run, stored object states and hidden navigation entries, see [bundles](docs/bundles.md).

`tonkago version` reports the real version again.

## v0.2.0-beta.31

- A document folder has the same **Filter** as the object and asset lists: type, status, tag and modification date, with [saved filters](docs/documents.md#filter-the-list-of-a-folder).
- Open lists of documents, objects and assets show new, changed and deleted entries without a reload of the page.
- Dragging a column edge follows the pointer; the other columns keep their width.

## v0.2.0-beta.29

- A document or website with a language that is not set up, or a document for an unknown website, is refused with a clear message instead of a server error.

## v0.2.0-beta.28

- Form fields stand side by side with [`form.Width`](docs/forms.md#fields-side-by-side). The layout follows the room of the form, not the window.
- [`form.Mail.Optional`](docs/forms.md#email-and-placeholders) keeps a submission successful when its mail cannot be sent.
- An administrator sets the [CAPTCHA](docs/forms.md#captcha) in Studio through a bundle, with [`bundle.CaptchaHost`](docs/bundles.md). The secret key is stored encrypted. `TONKAGO_CAPTCHA_*` still wins.
- A brick setting offers the objects of a class in a searchable list with [`"display": "select"`](docs/controllers.md#field-options).

## v0.2.0-beta.27

- Projects and bundles add [own form field types](docs/forms.md#own-field-types) with `form.FieldType` and `Definition.Custom`.
- A brick shows a complete form definition with [`BrickContext.Form`](docs/controllers.md#brick-controller-form-in-a-brick), including spam protection and CAPTCHA.
- Leaving a form field with a mistake no longer swallows the click on the next field or button.

## v0.2.0-beta.26

- A bundle can hide its own Studio entries while a feature is switched off, with [`bundle.NavigationFilter`](docs/bundles.md).

## v0.2.0-beta.25

- Add standalone time and local date-time inputs with server validation.
- Add task and review note types under the existing element permissions.
- Update the Studio catalog for content checks and editorial tools.

## v0.2.0-beta.24

- A project ships its own texts with [`tonkago.WithTranslations`](docs/translations.md#catalogs). `translations install` adds them and keeps edited ones.
- `translations install` fills in texts that a page only recorded with their key. Until now they counted as edited and stayed untranslated.
- The page editor, the text editor and uploads of the Studio follow the language of the user everywhere. Some labels were always German.

## v0.2.0-beta.23

- Update golang.org/x/net to v0.64.0 and golang.org/x/crypto to v0.60.0.
- Test session isolation and gallery behavior. Each local database test run
  uses its own disposable PostgreSQL container and loopback port.
- No database schema changes since beta.22.

## v0.2.0-beta.22

Security fixes from a review of all changes since beta.11.

- A time-limited link no longer shows changes in embedded snippets that its creator has not saved. Templates on a shared page find only published pages and objects, and the page itself.
- `ClassDetail` gives a bundle only those choices of an object list that the user may view.
- CSV exports also protect against formulas after a comma, semicolon, tab or line break, which matters for spreadsheets with another list separator. The export of translations and redirects had no protection. The imports remove the added apostrophes. Bundles use `bundle.CSVText` and `bundle.CSVValue`.
- The version comparison of the Studio shows changed targets of links and images, and long texts no longer block the browser.

## v0.2.0-beta.21

- Bundles can suggest texts and tags for an image with [`Integration.AssetTextTools`](docs/bundle-integration.md). The user chooses what to take over.

## v0.2.0-beta.20

- Translation status: **Localization → Translation status** shows missing, unchecked and outdated translations of pages and snippets. Migration `0089`. See [documents](docs/documents.md#translation-status).
- `translations install` updates catalog texts that nobody edited. Until now a corrected text never reached existing installations. Migration `0090`.
- `GET /objects/{id}` returns the newest saved state as `working_data`. The Studio opened a published object with its published values and dropped a newer draft with the next save.
- Time-limited links end at a chosen time of day.
- The version history compares any two versions of a page or an object and marks the changed words.

## v0.2.0-beta.19

- `bundle.ObjectQuery` has `Inherited`: `EachObject` then adds the published values that a variant takes from its parents. A variant is left out when the user may not view its parents.

## v0.2.0-beta.18

- Bundles can read drafts and inherited values with `bundle.ObjectStateHost`. `bundle.ClassDetail` tells whether a class allows inheritance, `bundle.ClassField` has the choices of select fields and marks locked fields. See [bundles](docs/bundles.md#drafts-and-variants-bundleobjectstatehost).
- The dry run of an import notices that an object which inherits values cannot be published before its parent.

## v0.2.0-beta.17

- A time-limited link ends on a day chosen in the calendar, at most 90 days ahead. The API takes `expires_at` (RFC 3339) instead of `days`.
- The date picker of the Studio shows months and weekdays in the language of the user.

## v0.2.0-beta.16

Run the migrations: `0088_share_links` adds one table.

- Pages, emails and files can be shared with a time-limited link, with an optional password. Visitors need no account. The link ends with its date, when it is ended in the Studio, or when its creator loses the right to publish. See [documents](docs/documents.md#time-limited-links).
- The events `security.share_create` and `security.share_delete` record who created or ended a link.
- The Studio sets the language of its page after sign-in, so dates and screen readers follow the language of the user.

## v0.2.0-beta.15

- Bundles can import objects with `bundle.ObjectImportHost`: every row is checked completely before it is written, a dry run writes nothing. See [bundles](docs/bundles.md#importing-objects-bundleobjectimporthost).
- `bundle.ClassInfo` has the `ID` of the class, `bundle.ClassField` tells whether a field is `Required`.

## v0.2.0-beta.14

Run the migrations: `0087_asset_licenses` adds one index and one table.

- Assets have a licence with an end date. The list filters by it, and administrators and the uploader are notified 30 days before the end and after it. Files stay online. See [assets](docs/assets.md#licences).
- The studio reports files with the same content after an upload, on the asset page and with a filter in the list. See [assets](docs/assets.md#duplicates).

## v0.2.0-beta.13

- Class fields have rules: `min` and `max` for numbers, `min_length`, `max_length` and `pattern` for texts. They are checked when publishing, drafts can always be saved. See [data objects](docs/data-objects.md#rules).
- The object editor and the object list show the completeness per language. Required fields count, other fields can be marked with `completeness`. See [data objects](docs/data-objects.md#completeness).
- The Studio names the field and the reason of a validation error in every language.

## v0.2.0-beta.12

Run the migrations: `0086_grid_filters` adds one table.

- The object and asset lists have a filter with field conditions, tags, publication state, modification date and missing information. Each user can save filters in the profile. See [data objects](docs/data-objects.md#filter-and-edit-several-objects) and [assets](docs/assets.md#filter-and-edit-several-assets).
- **Edit** changes all selected rows together: one field, asset texts, tags or publication. Every element keeps its own permission checks, validation and version.
- The CSV export follows the filter of the list.

## v0.2.0-beta.11

- Administrators choose the default colour style of the Studio in the system settings. `TONKAGO_STUDIO_STYLE` sets it for an installation and takes precedence.
- `InstallSchema` adds missing options to existing select fields and lists, so an installed bundle receives new choices.
- Hooks and the event log name the changed fields for objects that a bundle or a form saves, for edits in the object grid and for restored versions. Until now only the object editor did.

## v0.2.0-beta.10

- Migration 0085 preserves passkey backup eligibility and supports existing synced credentials. The last-used date also updates for authenticators with a zero counter.

## v0.2.0-beta.9

Run the migrations: `0084_user_avatar` adds one column and one table.

- Users set a profile picture on their profile page, independent of the assets. It is stored in the database with the user. The server never keeps the uploaded file: it reads the pixels and draws a new PNG of 256 x 256 pixels. See [profile pictures](docs/api.md#profile-pictures).
- Fixed page form controllers that read an object and wrote it back: number fields were refused.
- `BrickContext.Language` gives brick controllers the language of the page. See [controllers](docs/controllers.md).
- Bundles set the subject of an email document (`DocumentSettingsPatch.EmailSubject`). `InstallSchema` takes over `allow_inheritance` when the stored class does not say anything about it. `bundletest.CheckSchema` finds mistakes in the classes of a bundle. See [bundles](docs/bundles.md#setting-up-and-removing-data-bundleschemahost).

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
