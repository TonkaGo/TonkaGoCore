# Status history

## Core 2026.12.7 (2026-12-31)

The core and the Studio carry their names without a space, like the bundles.
The new editable `AreaBrick` places one fixed brick that editors fill in.
Released together with Studio 2026.12.5. No migration.

## Core 2026.12.6 (2026-12-31)

Uploaded originals are protected, old versions of files follow the settings and
free their space, and a selected controller chooses the view of a page. The lock
in the version history needs Studio 2026.12.4. No migration.

## Core 2026.12.5 (2026-12-31)

The dashboard gets the installed versions of all parts, the trash keeps entries
for the days from the settings, and cleared number settings show their default.
The version panel needs Studio 2026.12.3. No migration.

## Core 2026.12.4 (2026-12-31)

`tonkago update` raises the versions itself, the server installs the frontend of
the project at start, and the frontend guide moved here from the Skeleton. Built
with Studio 2026.12.1. No migration.

## Core 2026.12.3 (2026-12-31)

Administrators see newer versions of the installed parts and the size of the
backups on the dashboard. Built with Studio 2026.12.1. No migration.

## Core 2026.12.2 (2026-12-31)

`tonkago bricks`, template functions of bundles, overriding bricks file by file,
notifications about security updates with a daily check of all repositories. Unused
code, scripts and notes removed. Built with Studio 2026.12.0. No migration.

## Core 2026.12.1 (2026-12-31)

Command line tool for projects in `cli/tonkago`: `require`, `remove` and `update`.
`tonkago migrate bundles` lists the bundles with migrations. No migration.

## Core 2026.12.0 (2026-12-31)

First stable version with calendar versions. The release workflow adds the Go tag
v1.202612.0 on the same commit. Built with Studio 2026.12.0. No migration.

## Core v1.0.0-rc.16 (2026-12-30)

A failing brick no longer takes the page down. Visitors see the page without it, the studio preview shows a notice in its place, and the log names the brick and the line. Emails with a failing brick are not sent. No migration.

## Core v1.0.0-rc.15 (2026-12-30)

Every version is published as the image `ghcr.io/tonkago/core:v<version>` for amd64 and arm64. It contains no Studio, bricks, templates or bundles. `tonkago version --check` compares the versions of all parts. The Helm chart uses it. No migration.

## Core v1.0.0-rc.14 (2026-12-30)

Repeated form submissions are recognised on the server and no longer processed
twice. The marks use the table of the form limits and expire with the form
token. Built with Studio v1.0.0-rc.4 (d36a102).

## Core v1.0.0-rc.13 (2026-12-30)

The dashboard separates the share of TonkaGo from the rest of the server,
including the files of the data directory. Both translation functions named `T`
now have one behaviour. Aborted studio requests are no longer logged as errors.
Built with Studio v1.0.0-rc.3 (ffb2b3d), the first tagged Studio since rc.1.

## Private Skeleton email output (2026-12-30)

Readable Inky sources now occupy the original template paths. The build
writes compiled HTML outside the checkout's source tree. Both templates
rendered identically to the previous build. Existing document keys remain valid.

## Contact email in the Skeleton (2026-12-30)

The Skeleton compiles contact and dispatch emails during the Docker build.
A PostgreSQL integration test covers template discovery and the editable
contact preview. The browser example uses fictional form values. No Core
runtime or website configuration changed.

## Block item editables (2026-12-29)

Items of a block have their own `.Editable` namespace, so templates need no IDs in field names. Added a label and nested blocks. Checked scoping, nesting and placeholders.

## Document snippets (2026-12-29)

Added edit-mode source links and read-only snippet rendering by document ID or property and the current year in preview and snippet templates. Verified inherited document properties in published pages and editor previews.

## Editable blocks (2026-12-29)

Added optional Studio bounds and repeatable item wrappers. Checked rendering, invalid options and preservation of existing rows.

## Thumbnail watermarks (2026-12-29)

Added text and image watermarks, output density handling and logo-dependent cache keys. Tested rendering, validation and asset replacement.

Work journal moved out of `AGENTS.md` on 2026-12-22, newest entry first.
It records what was done and checked at the time. Statements about open
work, paths and versions can be outdated. The current state is in
`AGENTS.md`, the rules there apply.

### 2026-12-30 — Version v1.0.0-rc.12, editables, function reference and server status

Writing the editables guide showed that table rows were stored under another name than the template read, that multiselect ignored
its options and that numeric fields hid zero. All are fixed and checked in Studio with an isolated copy. The new function reference
is compared with the code by a test. The dashboard shows administrators database size, memory, processor and disk.

### 2026-12-30 — Version v1.0.0-rc.11, schema fields in a class layout

A layout has to name every field, so a bundle could not add fields to a class with its own layout. New fields now go to the end of
the layout. Checked with the form builder in an isolated copy, also with users that lack the right to manage classes.

### 2026-12-30 — Version v1.0.0-rc.10, placeholders in e-mails and empty object fields

Placeholders typed into the text fields of an e-mail template were sent as they stood; they are filled now. An empty optional
email, date or select field no longer blocks saving an object. Both were reproduced in an isolated copy of a website and checked
there again after the change.

### 2026-12-29 — Version v1.0.0-rc.9, media hardening and version check

A security review and local pen test of the whole CMS found the rights, upload and delivery paths sound. Two changes: `ffprobe`/`ffmpeg` now run with a protocol and format whitelist so a crafted media file cannot pull in another file through an HLS/concat/DASH reference; bundles can declare `min_core`/`min_studio` and the core warns (never blocks) when the installed core or studio is older. The `bundle.ClientAddressHost` from the December audit is included. Verified in an isolated container and with `go test ./...`.

### 2026-12-29 — Version v1.0.0-rc.8, texts of forms

One form now serves all languages, so its texts need a place of their own. A form definition names its translation domain and falls
back to `messages`. `bundle.TranslationHost` writes only to the domain of the bundle key. Studio pages of bundles got the reference
field and the language switcher of the editors. The way from the page tree to the sent form was tested in a separate installation.

### 2026-12-28 — Version v1.0.0-rc.7, originals of images

A gallery released the full original of each photo at a guessable address. `OpenContentPublic` now asks for a signature or for a link in
the content (`AssetOriginalLinked`), and `AssetLinkSigner` signs the originals of images that pages output. SVG and all other file
types keep their plain address.

### 2026-12-28 — Version v1.0.0-rc.6, the lock of the top page is optional

The owner wants the lock of the page at `/` to work like on other pages. Moving and deleting stay refused without it. Migration 0093
is released and stays; it only sets the lock once.

### 2026-12-28 — Version v1.0.0-rc.5, the lock of the top page

The page at `/` could be unlocked and then renamed. `SetLocked` refuses that now, migration 0093 locks it in existing databases, and the
Studio shows no lock controls for it.

### 2026-12-28 — Version v1.0.0-rc.4, the top page

A page dropped on the first row of the tree got no parent and stood next to the page at `/`. `DocumentService` now puts it below, and
the page at `/` is protected from deletion even when no website uses it (`topPage`). Emails now resolve sender and SMTP profile
from the website they are on (`SiteOfDocument`).

### 2026-12-28 — Version v1.0.0-rc.3, folders in the menu

A folder appeared only when it was published, which new folders are not, and its address showed an empty page. It now leads to its first
page. The preview ignored `extends`, and form fields on dark pages had white text on white (`--tf-background`, `--tf-color`).

On a website that starts below the top page, canonical links, `.Doc.URL` and the redirects of moved pages contained the path of the start
page, and the preview used theme and menu of the parent website. `DocumentService.AddressOf` now gives website and address for all of them.

### 2026-12-28 — Version v1.0.0-rc.2, files of properties and folders

Images of an inherited property and of a gallery folder were missing for visitors. The page now signs their address like for data
objects (`AssetUsedByPublishedPage`). Editors need view rights for every file of a folder they choose. Checked with the full database
suite and a copy of a real website with its uploads.
### 2026-12-24 — Error log sources

Added administrator-only source filtering for retained errors and warnings, and a separate permission-scoped list of event bundle keys. Email is unchanged.

### 2026-12-24 ? Published content interface

Added an optional bundle interface with a PostgreSQL regression test for live values, permissions and unpublishing.

### 2026-12-24 — Version v1.0.0-rc.1

Release candidate for all repositories. All Go bundles use the linters of the Core, CI checks the bundle controls of Studio in a browser,
and the parsers for HTML, SVG, translations, prices, carts, masks and generated templates have fuzz tests. The Shop read "-0.50" as 0.50;
negative and too large prices are now refused. `gosec` reported no real problem after review. Coverage: Core 66 %, AI 59 %, Shop 75 %,
Newsletter 76 %, PIM 72 %, SEO 78 %, Forms 87 %.

### 2026-12-23 — Version v0.3.0-beta.1

One version for Core, Skeleton, Demo and all bundles. `tonkago version` still reported 0.2.0-beta.2; a test now compares it with the
changelog and the Helm chart. Commits carry the name of the owner and no AI attribution.

### 2026-12-23 — Filter and live refresh of the lists

A document folder that was already open stayed empty after documents were added, because only the trees followed changes. Documents,
objects and assets now reload through `useGridRefresh`; the reload waits while a cell is edited or rows are selected. Document folders
got the filter dialog with saved filters. The object list of a folder fills its panel. Checked with the full database suite, the Studio
tests, both grid browser checks and Chrome.

### 2026-12-23 — Maintenance mode

Administrators lock one website or all of them, with texts per language and an expected end. Visitors get status 503 with the
page of the theme (`site/maintenance.html`) or a plain one. Users who are signed in and may view the pages still see the website.
Files, share links and the public routes of bundles stay open. `update.sh` starts `tonkago maintenance serve` on the same port
while the application is stopped. Checked on a throwaway installation: a successful update (two gaps of about 1.3 seconds), a
failed backup (the application starts again) and a failed migration (the page stays). Full database suite and Chrome checks passed.

### 2026-12-23 — Slim bundle bar, section links and themed log console

AI beta.11, Newsletter beta.8, PIM beta.7, SEO beta.3, Shop beta.17 and Forms beta.5 replace the large page head with the
tab bar of the editors. Names appear on hover and focus, every section has its own link, and back and forward stay in one tab.
System health uses the full width, lists the bundle versions and links to the cron jobs. The cron log console and the
messages of SEO analytics (always German before) were corrected. The document editor and its preview have the Studio
scrollbar and square corners. Checked in Chrome with all six bundles on a throwaway instance. 32 manual pictures are new.

### 2026-12-23 — Website on Core beta.29

tonkago.com moved from Core beta.24 to beta.29 with Studio 663cceb through GitHub Actions. The update ran on the
local copy first. Both homepages were compared before and after.

### 2026-12-23 — Clear errors for unknown languages and websites

Core beta.29. The store turns a violated foreign key for a language or website into `core.ErrInvalid`
(`internal/store/errors.go`), so the admin API answers with 400 and a translated message instead of 500.
A database test covers documents, websites and translations.

### 2026-12-23 — Form builder with a list of forms, columns, steps and CAPTCHA

Core beta.27 and beta.28, Forms beta.3 and beta.4. The builder has the layout of the class editor: list,
structure, preview and the save buttons in the footer. Editors choose what happens with a submission:
save it as an object, send an e-mail document, run an action of the project, show a message or a page.
Administrators set Turnstile, reCAPTCHA or hCaptcha in the builder.

Tested on a throwaway instance with a script for rights, CSRF, drafts, submissions, recipients, header
injection, foreign redirects, the encrypted key, deletion and trash, and in Chrome with the editor, the brick
settings and the public page at 1440 and 390 pixels. Fixed on the way: a removed e-mail document stayed
in the form, a failed e-mail showed an error although the submission was saved, and select lists in
dialogs appeared too far to the right with an open sidebar.

Google and hCaptcha do not report a wrong secret key when it is saved, only with a real submission.

### 2026-12-23 — Security check of all bundles, one source for the guides

Read the changes since Core beta.22 (Core, Studio, AI, PIM, Shop, Demo, Skeleton) and the whole
Forms bundle. No new vulnerability in the code. `govulncheck` finds nothing in Core and the bundles.
A throwaway instance with all six bundles: 117 routes refuse visitors and users without rights, the
only open one is the AI webhook with its secret key. All writes need the CSRF token.

The build packages of the manual had known vulnerabilities; the critical ones are replaced. `domutils` and
`css-what` have no compatible fix yet and only read our own pages during the build. The Skeleton uses
the Studio with the updated router (v0.2.0-beta.25).

The shop guides and pictures moved from TonkaGoDocs to TonkaGoShop. AI, SEO, Newsletter and Shop refer to
the shared guide for texts and controls instead of repeating it.

### 2026-12-23 — Isolated permissions and concurrency checks

The Core tests now read the object draft after competing updates and check
concurrent administrator and editor sessions across logout. The isolated
race run included 50 writers, Redis, Mailpit and the Bricks checkout.
The five optional image cases passed separately in the runtime image.
Studio moved to React Router 7.18.8. Login, deep links, reload and history
passed in Chromium at 390 and 1440 pixels. No live services were tested.

### 2026-12-23 — Core beta.26, Shop beta.15 and beta.16, Newsletter beta.7

A bundle hides its Studio entries with `bundle.NavigationFilter`. Shop > Features switches eleven
parts of the shop on and off, in the navigation, the tabs, the pages and the forms. All but
several locations are on after the update.

Several locations are new: stock, delivery area, pickup and company per branch. Tested with two locations in
a fresh shop on PostgreSQL: orders by country, pickup, the invoice of the location, and
parallel orders for four pieces, of which exactly four were sold.

Found on the way: the frame of the Studio blocks browser dialogs, so changing the stock and deleting
in the Shop and cancelling a campaign did nothing. An order to a country without a shipping
method went through with free delivery. Both are fixed. Product page and checkout read only
the stock they need (5,000 products: 0.03 instead of 1 second). The catalog still reads all
products and needs about 1 second there. Demo beta.32.

Not included: splitting or moving an order, order numbers or rights per location.

### 2026-12-23 — Editorial checks and forms

Core validates local time inputs and accepts task and review notes on the
existing Save permission. Studio checks links, reuses page size controls
and schedules saved child versions. Verified in a disposable site copy.

### 2026-12-23 — Shop beta.14, shops in other countries

A payment gateway brings its own methods with names for the checkout. The field Price was
always read as CHF, so shops with another currency could not sell; it now follows the shop
currency. The setup creates tax and shipping for the country of the shop. Tested with a fresh
Dutch shop: order in EUR with 21 % VAT, iDEAL through a test gateway, a notification with a
wrong signature refused, the order paid after the real one. Demo beta.30. No real payment
service is connected. Amounts always have two decimals.

### 2026-12-23 — Shop beta.13, failed order mails

A failed order mail led to an error page although the order was stored, so visitors could
order twice, and an order paid by voucher stayed open. Order page and sign-in now show a
message. Tested with the mail server switched off, with the pages of the bundle and with the
templates of the manual. Demo beta.29. The separate test copy was removed.

### 2026-12-23 — Guide for a self-built shop, translated editors

The manual page `shop/build-your-shop.md` replaces every shop page from the product to the
order: own templates, a checkout in steps, an additional field and an own layout through the
template controller. All examples are built from the page itself and were tested with orders
with and without JavaScript, on a phone, with invalid input and with the link in the mail.
Core beta.24 adds `WithTranslations`; recorded placeholders count as not edited. Studio
7ec4b98 translates 120 fixed German texts. Skeleton beta.24, Demo beta.28, website beta.5.

### 2026-12-23 · Core beta.23

Updated Go dependencies and made the isolated PostgreSQL test script executable.
The website tests the published module with a read-only application filesystem.

### 2026-12-23 — Isolated regression and load checks

Updated the Go networking and cryptography modules. Verified session separation,
email codes, virtual passkeys, concurrent edits, simulated AI responses and
container restrictions. See [test scope and results](docs/concurrency.md).
Demo and Skeleton drop Linux capabilities and mount a read-only root filesystem.
The server was outside the test scope.

### 2026-12-23 — Manual pictures, Shop guide and website update

Shop beta.9 to beta.11, AI beta.9, Newsletter beta.6, Studio 2f64ccd, Skeleton
beta.23, Demo beta.27, website on Core beta.22. The manual has 80 pictures, taken
from a separate copy with fictional data, and a page about custom shop layouts.
The work on the pictures showed four faults, all fixed: shipping fees by weight,
the length and subcategories of the product list brick, day and month swapped in
typed dates, and German texts in the newsletter bundle. The website migrations were
rehearsed on a copy of the local database before the deployment.

### 2026-12-23 — Security review of all changes since beta.11

Core and Studio translations beta.22, PIM beta.5, Skeleton beta.20, Demo beta.22.
Three reviewers read every change in Core, Studio, AI, PIM and Shop, a fourth one
checked findings and fixes. Fixed: unsaved snippet drafts and unpublished tree
entries on time-limited links, object choices in `ClassDetail`, oversized Excel
files in the PIM import, formulas after another separator in CSV exports, hidden
link targets and slow texts in the version comparison. AI and Shop had no findings.
Static review with tests for every fix, no attack on a running system.

### 2026-12-22 — Clear messages for failed AI calls

AI beta.8 and Demo beta.21. Known causes such as a rejected key or used up
credit have fixed messages in five languages. Anthropic reports an empty
balance with status 400, which was not recognised before.

### 2026-12-22 — Image suggestions read plain lines

AI beta.7 and Demo beta.20. One of three pictures failed in the first test with
a real provider, because the JSON answer was not readable. The provider now
answers with plain lines. Three pictures passed afterwards.

### 2026-12-22 — Suggested texts and tags for images (step 8)

Core and Studio translations beta.21, AI beta.6, Skeleton and Demo beta.19.
Tested with a local stand-in for the provider, no real provider was called.
All eight approved steps of the PIM, DAM and CMS plan are done.

### 2026-12-22 — Translation status and version comparison (step 7)

Core and Studio translations beta.20, Skeleton and Demo beta.18. Two older
faults were found and fixed on the way: changed catalog texts never reached
existing installations, and the Studio opened a published object with its
published values, so the next save dropped a newer draft. Time-limited links
now end at a chosen time. The Demo workflow and vendor script read the shop
version from `go.mod`.

### 2026-12-22 — Output channels (step 6b of the PIM and DAM plan)

Core beta.19, PIM beta.4 with its first migration (940001), AI beta.5, Shop
beta.8, Skeleton and Demo beta.17. Published variants store only their own
values, so the core got a switch that adds the inherited ones. The same gap
made the shop stock list show variants as always available. The AI object
translation replaced source texts and started from the published state; it
now fills only empty languages of the saved draft.

### 2026-12-22 — Website platform copy

Removed the expandable roadmap from the English and German landing pages. Verified the platform example, links, language navigation and redirect locally. The three descriptions remain editable. No content migration.

### 2026-12-22 — Product variants (step 6a of the PIM and DAM plan)

Core beta.18, PIM beta.3, Skeleton and Demo beta.16. No migration. The page
uses the import of the core, so rights and rules are the same. The browser
check found that the dry run accepted variants of an unpublished product;
the core now checks this for imports too. Output channels (6b) are next.

### 2026-12-22 — End date for time-limited links

Core beta.17, Skeleton and Demo beta.15. A calendar replaces the fixed
durations, the list of links has its own layout. The shared date picker opened
behind dialogs and closed the dialog with Escape; both are corrected.
Full Core suite, Studio tests and a browser check on a copy passed.

### 2026-12-22 — Object footer

Separated language picker spacing from the multi-select popover. Studio cad47ee shows saved completeness beside the picker. Tested 281 Studio cases and checked complete and mixed language scores in Chromium.

### 2026-12-22 — Shared tab scrolling

Studio b4cdb8c shares wheel handling and hidden scrollbars between workspace tabs and section navigation. Tested vertical wheel input in both directions and a simulated touch swipe in the rebuilt demo.

### 2026-12-22 — Bundle section navigation

Shop beta.7 uses the shared horizontal navigation. Studio reveals the active section when loading bundle pages. Demo 37a77cb retains Core beta.16. Checked the setup summary at three widths and simulated a touch swipe at 390 px. All 279 Studio tests passed.

### 2026-12-22 — PIM page under Structure

PIM beta.2 and Demo beta.14. The user chose the Structure group, future PIM
pages follow through their parent entry. Checked in the browser on a copy.

### 2026-12-22 — Time-limited links (step 5 of the PIM and DAM plan)

Core beta.16 with migration 0088, Studio 69d77e0, Skeleton beta.14 and Demo
beta.13. Both preview handlers and the shared page now use one renderer. The
full Core suite with PostgreSQL and the Studio tests passed. A browser check on
a disposable demo copy covered pages, an email, files, passwords and ended
links; expiry, lost rights and throttling are covered by the Core tests. The
Studio also sets the page language after sign-in, which stayed German before.

### 2026-12-22 — Import with preview (step 4 of the PIM and DAM plan)

Core beta.15, the new bundle TonkaGoPIM beta.1, Demo beta.12 and Skeleton
beta.13. No migration. The browser keeps the rows of the file and sends them
in batches of 100, the server stores nothing between the requests. The full
Core suite with PostgreSQL, the bundle tests and browser checks with CSV,
JSON and Excel on a disposable demo copy passed; checking 5000 rows took
about 6 seconds there. Stored column assignments wait for the tables of step 6.

### 2026-12-22 — Asset licences and duplicates (step 3 of the PIM and DAM plan)

Core beta.14, Studio 6455e60, Demo beta.11 and Skeleton beta.12. Migration
0087 adds an index and the table `asset_license_notices`. The full Core
suite with PostgreSQL, the Studio tests and browser checks on a disposable
demo copy passed. The hourly notice job was tested in Go only. The local
Demo was updated with a backup, the record counts did not change.

### 2026-12-22 — Field rules and completeness (step 2 of the PIM and DAM plan)

Core beta.13, Studio 2030827, Demo beta.10 and Skeleton beta.11. No
migration, the rules are part of the class definition. The full Core suite
with PostgreSQL, the Studio tests and browser checks on a disposable demo
copy passed: refused pattern, saved rule, refused publication with field and
reason, saved draft, list column after an inline edit. Rules inside field
collections apply, their fields do not count for the completeness.

### 2026-12-22 — Grid filters and bulk edits (step 1 of the PIM and DAM plan)

Core beta.12, Studio 85270f5, Demo beta.9 and Skeleton beta.10. Migration
0086 adds `user_grid_filters`. The full Core suite with PostgreSQL, the
Studio tests and browser checks on a disposable demo copy passed: filter,
save, reload, bulk field, unpublish, missing alternative text. The export
calls the listing directly and therefore checks conditions itself. The
local Demo was migrated after a backup, element counts are unchanged.

### 2026-12-22 — Interactive platform example

Website release 25a88e7 shows how product data and images feed a page.
Both languages passed local PostgreSQL, Studio preview, responsive layout
and reduced-motion checks. No Shop dependency or database change.

### 2026-12-22 — Shop beta.5 with accounts, vouchers, returns and invoices

Core v0.2.0-beta.11, Shop v0.2.0-beta.5, Demo v0.2.0-beta.8 and Skeleton
v0.2.0-beta.9. Tested on a throwaway copy of the demo with a test-only
payment gateway: sign-in by mail, voucher sale and use, paid, failed and
mismatching payments, shipping, return, review, cancellation, refund, PDF
invoice, German and English pages, 390 px width, and the upgrade of a beta.4
shop. The QR code was read by an independent decoder. No real payment service
was used. The browser test found two defects that unit tests had missed: two
simultaneous orders could collide on their key, and hooks did not learn about
changes saved by a bundle.

### 2026-12-22 — Shop beta.4 and demo menu

Shop v0.2.0-beta.4 ships its pages, mails, controllers and setup. The setup
never deletes objects, classes or bricks. Purchases in German and English,
stock return, status mails, invoice, rental request and the setup were tested
on a throwaway copy of the demo. The demo runs Core beta.10 and Shop beta.4 and
builds its menu from the page tree. Record counts were unchanged by the update.
The shop content is not in the demo database yet: `scripts/shop.py` needs the
administrator password. Skeleton v0.2.0-beta.8 uses Core beta.10. The example
emails were checked at 360 and 700 px in light and dark mode.

### 2026-12-22 — Touch editing and browser autofill

Studio 87cd58a uses the existing grid editor for a single-tap redirect
target action. Chromium verified the save request with simulated touch.
A password-manager simulation filled the DOM without change events before
switching languages and completing password plus passkey login.

### 2026-12-22 — Language page renames

The private website now assigns its landing template to linked language documents. Local renames preserved all 42 stored fields. A PostgreSQL integration test verifies rendered content, links and editor markers across changes of case and a new slug. Studio manages the root redirect.

### 2026-12-22 — Synced passkeys

Chromium reproduced a 401 on synced credentials. Migration 0085 and the
WebAuthn adapter preserve backup eligibility. Two existing test credentials
survived the upgrade. Sign-in returned 200 before and after removing one.

### 2026-12-22 — Core beta.9 and Studio sign-in

Published Core beta.9 from 588c111. PostgreSQL 16 tests, vet and lint passed.
The isolated upgrade preserved data and sequence values. Both local projects
use Studio 7a2c104. Chromium verified registration, password plus passkey,
removal of one of two credentials and login with the other. The demo builds
with the public Shop release. Both language homepages passed the Lighthouse
link text and hreflang checks locally.

### 2026-12-22 — Website deployment scope

Private site fe82cd4 checks the physical project root and Compose ownership.
Tested rejection of a prior landing page and two isolated releases. All five
secret names exist. No server connection or deployment activation.

### 2026-12-22 — Installation deployment

Private site 9221d6e adds opt-in main deployments, an image revision
check and isolated proxy networking. Tested local PostgreSQL, Go tests,
vet, lint, Compose, initial setup and a second release on disposable
containers. GitHub billing blocked the runner. No remote server access
or live deployment. The operator manages backups and activation.

### 2026-12-22 — Website vector mark

Private website 039b9d5 shares four SVG paths between the platform,
header and footer. Verified both languages at desktop and mobile widths
at double pixel density. The browser favicon and live site are unchanged.

### 2026-12-22 — Profile pictures and form numbers

Core v0.2.0-beta.9 stores profile pictures with the user (0084_user_avatar,
`service/avatar.go`). Studio cuts them with the shared `ui/ImageCropDialog`.
Tested with polyglot, cut off, oversized and foreign files, without CSRF token
and as another user. Page form controllers can write back objects with number
fields, which fixed the order confirmation of the Shop. Full tests and lint
passed. Browser check: choose, move, resize, save, reload, remove.

### 2026-12-22 — Compact benchmark

Private site 1c77b2d keeps the test script under scripts. Confirmed all three
values in both languages and a 404 for the old static file locally.

### 2026-12-22 — Website benchmark

Private site 1f12090 compares three list renderers with byte-checked
HTML. Two local runs, site checks and bilingual browser checks at four
widths passed. The test does not measure CMS or page load speed.
Production is unchanged.

### 2026-12-22 — Localized site

Private site 7ee0d51 uses linked English and German homepages and four
1680 × 990 English light-mode demo captures. Tested both languages,
switch order and all tab dimensions across nine browser widths.
The local database holds the pages and root redirect. Live deployment is pending.

### 2026-12-22 — Website technology and previews

Private website commit 1b40b2c adds the publishing animation and sizes
each Studio tab to its screenshot. The local homepage has five new fields
and Go CMS search metadata. Verified social tags, all four tabs at seven
viewport widths, the image dialog and local stack. Production is unchanged.

### 2026-12-22 — Documentation favicon

TonkaGoDocs 5bd12e3 restores the original color PNG for browser tabs.
Logos within the pages remain unchanged.

TonkaGoDocs 83a9fd6 switches every route to the black mark on a white tile.
Checked browser rendering at 16, 32 and 80 pixels.

TonkaGoDocs 8ded728 adds the original Studio icon to all 66 manual pages.
Checked the generated Newsletter guide and the project base path.

### 2026-12-22 — Error log, colour styles and saved tabs

Core v0.2.0-beta.8. The error log stores records behind the privacy filter of
the server log in batches, one row per message and day, 30 days, at most
10,000 rows. Checked in Chrome with a real database error, the API with
anonymous, editor and administrator sessions. The tab type list of the server
is a format check now, a second list had refused seven Studio tab types.
Setting cards use CSS columns without gaps.

### 2026-12-22 — Website prototype

The private project has a German CMS homepage with light Studio previews,
the Studio logo and a Vite build. Reviewed the local website at five widths,
CMS editing markers, links and a Mailpit test. Verified the base Compose
configuration separately. The public domain was left unchanged.

### 2026-12-22 — Studio dark palette

Studio bd02475 uses slate blue surfaces, cool shadows and blue actions.
Verified the unchanged light tokens, contrast on common surfaces, production
build, 257 tests and browser checks for Studio and bundle frames.

### 2026-12-22 — Studio appearance

Studio 7ef4d22 shares a dark palette with same-origin bundle pages.
Checked 255 tests, the production build and browser behavior including
profile persistence, plugin switching and content preview isolation.
The demo was backed up and updated. Verified light mode after reload.
The manual retains its existing light screenshots.

### 2026-12-22 — SMTP configuration

Updated email, deployment and Newsletter guides. Checked the documented YAML
and environment examples against the Core loader and site permissions.
Newsletter tests passed. No delivery or installation changes.

### 2026-12-22 — AI automation illustration

TonkaGoDocs 9e2f393 replaces the automation screenshot with a 2780 × 1400
capture of the revised node positions. Both side panels were collapsed.
The flow remained disabled and was neither saved nor executed.

### 2026-12-22 — Studio examples and Shop documentation

Added 34 screenshots including the document assistant and AI image editor.
The demo includes a disabled automation, a field guide, two draft letters,
a published newsletter document and eight fictional readers without consent.
Newsletter preview and status labels use the Studio catalog. Schedule and
delivery statistics are explicitly simulated in the manual. Verified Docker,
a repeat import, PostgreSQL 16, newsletter tests and the public Pages build.
The public docs do not import the private Shop repository.

- **Bilingual team and project frontend** Demo controllers live under controllers/. Both language pages use localized Employee profiles with shared outdoor images. Added linked legal documents and a bilingual footer. Vite builds separate template, editor and Dispatch SCSS in Demo and Skeleton. Verified manifest installation, repeated mail builds, Docker builds, public and Studio views, controller and renderer tests. First six English screenshots prepared in the public manual. Remaining captures are tracked in screens.json. No Studio or Core runtime changes in this work.

### 2026-12-22: Open items closed, Core v0.2.0-beta.7

- Theme changes restore all files after a failed write or reload.
- AI v0.2.0-beta.4: long answers use the provider fallback chain, theme
  change codes are English, the French, Italian and Spanish texts of the AI
  pages were corrected.
- Shop v0.2.0-beta.3: page, mail and brick templates in five languages and
  an optional email document per language.
- Studio: tiles in the global asset grid through the components of the
  asset folders.

### 2026-12-22: Server messages in the reader's language, Core v0.2.0-beta.6

- The German texts of Core are English now, with a catalog of 676 rows for four
  more languages in `internal/messages`. A source scan in the tests keeps
  the catalog complete.
- Studio folder tiles use the header, filter bar and pager of the list. The
  old tile header and its styles are gone. 170 missing French, Italian and
  Spanish Studio texts were added.

### 2026-12-22: Security round, Core v0.2.0-beta.5 and AI v0.2.0-beta.3

- Roles are saved in one transaction. Account, role and sign-in changes
  write `security.*` events. The threat model covers AI features.
- AI flows: approval after AI steps, also across chained flows (migration
  `910012`), send rights for mail nodes, webhook limits.
- All texts of the AI bundle are English in the code with catalogs for
  four more languages. Studio, Bricks and the bundles have a CI workflow.
- Checked: Core and bundle tests with PostgreSQL, lint, sqlc diff,
  govulncheck and a security review of the diff. CI of the private
  repositories (Shop, Demo) does not start because of GitHub billing.

- **English demo content** The private demo uses SeoHead, a project favicon, inherited properties, linked route objects, tags, editorial notes and two inactive role examples. Verified seven English pages and their photo URLs, German page separation, repeat seed, role assignments, demo tests and Dispatch text colors in Chrome with dark styles enabled and disabled. No Core runtime changes, mail delivery or documentation screenshots. The next review is the English demo before taking screenshots.
- **Dispatch and inline editing** Hybrid mail rows inherited zero font size. Skeleton and the private demo set explicit type sizes. Studio reserves 80px for empty inline rich text, handles zero-size text and keeps hidden input measurements outside the preview. Updated docs/emails.md. Verified 255 Studio tests, type checking, the Chrome editing fixture, focused renderer tests, Skeleton and demo builds. The Alpine Journal sample stays a draft. Real mail clients and optional theme packaging remain open.
- **Template styling** Added an editor-only CSS example and a test for Studio and public markup. The private demo uses Alpine Journal colors for Dispatch, including the Outlook button fallback. No delivery to real recipients.
- **Named SMTP transports** Added site preferences, role keys and trusted mail routing. Newsletter pins profile names to campaigns. Studio shares a profile selector. Legacy single-server settings remain available. Verified the permission and campaign tests, PostgreSQL migrations, Studio build and 255 tests. The private demo uses beta.4. Seven bilingual page pairs, 15 public pages, 12 image URLs, an authenticated preview and four bundle views passed. Chrome checked narrow and desktop layouts. The mail example is inactive and no external email was sent.
- **Documentation search and mail design** Added a two-site sender example and a clearly marked transport proposal. Runtime SMTP remains installation-wide. The documentation site owns search and builds its index from the public manual.
- **Project guides** Added a full Inky source example, a minimal Go bundle and brick installation steps. Skeleton documents Vite, Sass and theme entries. The current SMTP transport is global. Tests cover sender precedence and site lookup errors. No external email delivery. Next decision is whether to add per-site SMTP profiles.
- **Beta preparation** Studio ships its CSV module. Newsletter owns the initial tables and campaign class. Core supports separate SQL pools for direct bundle access. Added tested template and controller examples. PostgreSQL and Newsletter tests passed. Verified fresh Skeleton and Demo, repeated upgrades of isolated database copies and both WSL applications. Runtime accounts have no superuser flag. AI, SEO and Newsletter have separate schemas. Admin preview, plugin pages and readiness passed. The browser slider fixture covered two widths. No real email or CAPTCHA service was exercised. Documentation images remain on hold.
- **Repository and feature review** Added separate Properties, Notes, Scheduled publishing and Cron guides and rendering coverage for eleven starter bricks. Review dedicated runtime and migration roles and Newsletter schema ownership before production. Screenshots remain pending.
- **Beta 2** Added versioned migration folders, compiled data and verification steps, Goose session locking and scoped bundle actions. Verified rollback, retry and repeat with PostgreSQL. The initial schema remains at version 81. Documentation screenshots await demo review.
- **Beta checks** Switched the Outlook pattern to a raw Go string, retaining its expression. Compared all 18 initial rows excluding timestamps and all sequence values. PostgreSQL suite passed with two package workers. Avoid parallel full-suite runs on the same database server.
- **Database baseline** Replaced Core migrations through 81 with 0081_initial/up.sql. Compared PostgreSQL 16 schema dumps, checked repeat installs and existing version 81. Bundle migrations stay independent. Continue at 0082.
- **Beta v0.2.0-beta.1** Core is a standalone Go module. Studio and Bricks are independent repositories. Use TonkaGoDev for joint work and Skeleton for installations. The old local demo was stopped and archived separately. Release order and test environment are in docs/git.md. Next verify the standalone customer installation.
- **Git maintenance (2026-12-22)** Archived previous local worktrees, refs and stashes before cleanup. Synced the standalone Studio checkout and Dev submodule branches. Demo tracks its brick files directly and has no remote. Its startup and logging changes are committed locally. Keep historical backups private and review individual changes before reuse.
- **Step 48 — Language trees and shared menus** Linked ancestors determine copy paths, regional language roots can be chosen explicitly, and public templates can list published counterparts. Studio uses a shared side menu for documents, assets and objects. AI reports per-node progress and keeps existing content. Local provider proxy returned HTTP 502. Test translations used a local stub, and existing demo documents were left untouched by the tests.
- **Optional Foundation Inky email** - Shared Core preview and delivery for precompiled .inky.html templates with static Outlook fallbacks. Studio identifies compiled templates. Skeleton and the local demo include Dispatch and its optional build script. Core tests, vet, Skeleton, Studio typecheck, 254 tests, Docker build and both examples in edit and delivery modes passed. Demo backed up and updated. Next, verify actual mail clients before campaigns. No real mail sent.
- **Step 47 — Concurrent editing** — Studio checks document base versions, refreshes lock ownership on conflicts and focus, and skips unchanged editor settings. Verified the PostgreSQL suite, vet, same-account and multi-user race tests, 50 editors, 254 Studio tests, type checking and build. Separate settings and personal drafts still require coordination. Browser interaction remains unverified.
- **Step 46 — Concurrent editing and recovery** Atomic takeover, foreign lock checks for document content and subtree deletion, cancellable local writes, bounded readiness and HTML cache operations. Local tests with 50 sessions, 500 cached page requests, database restore and paused dependencies. Results and remaining limits in docs/concurrency.md.
- **Step 41–45 — CMS review complete** Bounded public language catalogs, transactional refresh including Studio translations, language-first indexes (migration 0081), batched temporary cleanup and current gallery integration checks. PostgreSQL fresh install, upgrade from 80 with 20,000 rows, repeat migration, Core, public bundle integration, Skeleton, demo, Bricks and Studio checked. See docs/performance.md, docs/translations.md and docs/assets.md. No further optimization step scheduled.
- **Step 40 — Public rendering** Bounded per-render reads for pages, snippets and public trees. Reuse the current site and root where available. Six sample lookups need zero extra pool acquisitions on repetition. Tests cover unpublishing, preview rights, sort order, cache invalidation and multisite. See docs/performance.md. Next step subject to review.
- **Step 39 — Thumbnail cache** Image and video jobs select matching IDs in SQL. Equivalent responsive sizes and download-only changes reuse cached files. HTTP validators account for attachment delivery. The next background refresh rebuilds old marked preset folders once. See docs/assets.md. Next step subject to review.
- **Step 38 — Asset uploads and delivery** Shared signature and dimension checks before storage, bounded bundle image decoding, sandboxed SVG and consistent download headers for public and Studio assets including versions. See docs/assets.md. Next step subject to review.
- **Step 37 — Outbound HTTP** — Moved public network checks into bundle/outbound. Core CAPTCHA, OpenSearch and AI provider requests restrict redirects to the configured origin. AI HTTP nodes require fixed origins for custom headers and private targets. Anonymous media imports check resolved addresses. Local fixture tests, Core and AI builds, vet and installed bundle permission checks passed. No external AI requests.
- **Step 36 — AI server key rotation** — The AI bundle supports temporary TONKAGO_AI_PREVIOUS_SECRET_KEY during deployment. It authenticates the original provider row and verifies replacement credentials before one conditional update. Tested rotation, repeated reads, mixed keys, wrong or missing keys, damaged credentials and rejected database writes on disposable PostgreSQL. No Core runtime changes or live secret replacement.
- **Step 35 — Provider credentials (2026-12-21)** — Added bundle/secret for authenticated encryption with the existing enc:v1: format. AI now requires TONKAGO_AI_SECRET_KEY for non-empty database credentials and upgrades legacy plaintext on startup or read. Tested old and new envelopes, failed reads, missing and wrong keys, concurrent changes, response masking, bundle permissions and builds. Deployment must retain the original secret. Backup contents and credentials outside the dedicated field remain the operator's responsibility.
- **Step 34 — Assistant history (2026-12-21)** — AI migration 910011 keeps existing exchanges private. Authors can share or revoke one exchange in Usage & limits. Site, document and mode access remain required. Administrators can opt into age-based retention (0 off, 1–3650 days), with hourly cleanup. Tested isolation, sharing, expiry, per-author caps and cross-site role changes. The demo retained 12 private rows. No Core runtime or Studio SDK change.
- **Step 33 — Server diagnostics (2026-12-21)** — Core filters structured log attributes and HTTP diagnostics. Job failures and new mail log failures use fixed messages. Expanded mail credential masking and tested site-restricted access. Compose rotates application logs at 10 MB with three files in Core, Skeleton and local demo. Existing stored mail and shared AI panel history remain unchanged. Core and Skeleton tests, builds and vet passed, plus targeted race tests.
- **Step 32 — Error disclosure (2026-12-21)** — AI masks provider, action, media and automation errors and failed panel history. Newsletter limits validation text to catalog labels and masks delivery errors on read. SEO returns a localized settings error. Shop redemption errors already use a fixed sentinel. Tested simulated failures and all four bundle suites with the race detector. Existing database records were not rewritten.
- **Step 31 — Studio errors (2026-12-21)** — Added 147 bundle-owned Studio labels across AI, Newsletter, SEO and Shop. Request translations and named placeholders use the existing Core APIs. Verified bundle race tests, permission checks and non-overwriting catalog updates. Technical service details and some nested AI validation errors still use their original language.
- **Step 30 – Bundle package boundaries (2026-12-21)** TonkaGoAI groups automation, imaging, permissions, quotas, text conversion and theme checks under internal/. Public registration, labels and Studio contributions match the previous build. Newsletter, SEO and Shop retain their existing packages. The TonkaGoDev policy runner resolves the selected Core even when bundles have no sibling named tonkago. Verified database and race tests, with live AI and external media opt-in tests skipped.
- **Step 29 – Core package layout (2026-12-21)** Reduced root Go files from 39 to 15. Public imports and command entry points are unchanged. Internal packages now own bundle adapters, service setup and CLI code. PostgreSQL job locks live in store. Keep tests with their implementation. Admin test cleanup drains thumbnail work before storage is removed. All 51 original root tests retained. The current bundle checkout matrix, exported API comparison and demo smoke checks passed.
- **Step 28 – Role and multisite regression coverage (2026-12-21)** Added nested mixed-role document and batch checks to Core CI. TonkaGoDev now tests real SEO, Shop, AI and Newsletter routes in one login session against a disposable database. Run the separate integration script with all four bundle checkouts. Next review internal package boundaries.
- **Step 27 – Bundle UI (2026-12-21)** Studio now provides opt-in React grids, filters, search and simple submit buttons for iframe pages. SEO, AI, Shop and Newsletter use them with HTML fallbacks. The specialized order details, AI automation graph and editing dialogs retain their own behavior. Verified all four Go suites, 254 Studio tests, production build, Chromium fixtures and demo health. Shop product actions tested with mocked requests. Next check authenticated workflows across sites and roles.
- **Step 26.5 (2026-12-21)** — Native SDK v1 now exposes the versioned shared UI catalog with 18 Studio components and four dialog functions. Studio loads the SDK separately. Added English guides and a reading list example with five languages. Build, typecheck, 254 tests, five Chrome fixtures and Shop and Newsletter module registration and rendering passed. Demo backed up and updated, SDK asset verified over HTTP. No authenticated edits. Next step awaits approval.
- **Step 26.4 (2026-12-21)** — Unified Studio drag feedback, row placement and edge scrolling. Local tree moves check the source and reject nested self drops. English docs, typecheck, build, 250 tests and four Chrome fixtures passed. Local demo backed up, updated and checked over HTTP. No authenticated moves. Step 26.5 awaits approval.
- **Step 26.3 (2026-12-21)** — Standardized 25 delete confirmations and shared keyboard navigation across tree, grid, profile, copy and footer menus. Escape closes nested controls first. Document portal cascade stays separate. English docs, typecheck, build, 247 Studio tests and four Chrome fixtures passed. Local demo backed up and checked over HTTP. No authenticated edits. Step 26.4 awaits approval.
- **Step 26.2 (2026-12-21)** — Introduced StudioButton for 128 actions with shared icon, disabled and busy behavior. StudioPager now serves standard, grid and tree views. Updated English docs. Typecheck, build, 247 tests and four Chrome fixtures passed. Local demo backed up, updated and verified over HTTP. No authenticated edits. Step 26.3 awaits approval.
- **Step 26.1 (2026-12-21)** — Shared form controls in Studio feature editors, 24 select migrations, native thumbnail variant overlays retained. Fixed disabled actions, keyboard selection, repeated selection, required labels and inline tag errors. English docs updated. Typecheck, build, 247 tests and four Chrome fixtures passed. Local demo backed up, updated and checked over HTTP. No authenticated edits. Step 26.2 awaits approval.
- **Shared element grids (2026-12-21)** — Studio shares the grid shell and pager across document folders, assets and objects. Documents default to a paged list with saved tile preferences respected. Updated English docs, typecheck, build, 247 tests and two Chrome fixtures passed. Local demo backed up and updated.
- **Document folder overview (2026-12-21)** — Restore the overview tab in five languages. Locate clears sidebar search, follows the default home and selects the correct child page for documents, assets and objects. Updated Studio docs. Typecheck, build, 247 tests and two Chrome fixtures passed. Demo backed up and updated, folder 11 serves the new Studio.
- **Asset CSV visibility (2026-12-21)** — Hide both CSV actions in global and folder asset grids. Existing handlers and object import and export remain intact. Documentation, Chrome folder pagination check, typecheck, build and 247 Studio tests passed. Demo backed up and rebuilt.
- **Step 25 (2026-12-21)** — Core mounts a sibling project theme and discovers site areas. Skeleton now starts with a minimal theme. Examples stay in the local demo. Asset folders use the shared grid with scoped CSV export. Closing a dirty document can discard private autosaves through its write queue. Brick drops show a position line and scroll near the edges. PostgreSQL, isolated Skeleton installation and preview, bundles, lint, 247 Studio tests and Chrome fixtures passed. Demo backed up and rebuilt. No live authenticated edits. Next step awaits approval.
- **Step 24 (2026-12-21)** — Object tree class labels joined in SQL, administrator asset pages and incoming-link sorts paged in PostgreSQL. Shared Studio grid profiles for folder lists, per-class object folders and translation languages. Toolbar alignment checked in Chrome with simulated preferences. PostgreSQL, large read budget, Go, bundles, vet, sqlc, lint, 242 Studio tests and build passed. Demo backed up and rebuilt. Reviewed repository boundaries. Core Compose still mounts the tracked starter theme. Any theme move awaits approval.
- **Step 23 (2026-12-21)** — Administrator grids sort direct cross-site references before paging, including registered brick asset settings. Storage report measures local categories on demand. Hourly cleanup covers expired temporary files only. English guides and five catalogs updated. PostgreSQL suite, focused grid, access and expiry checks, Go, bundles, vet, sqlc, lint and 241 Studio tests passed. Demo backed up, rebuilt and checked with all 75 translated rows. No interactive browser check. Next step awaits approval.
- **Local AI profiles (2026-12-21)** ? Prepared keyless GPT 6.3 Astra (low) and GPT Image 2.5 Flare in the WSL demo. AI bundle 3647b00 skips pending public OpenAI profiles. Configured encrypted key storage, preserved Colibri, backed up the database, rebuilt and installed translations. Bundle tests, health and page checks passed. Next, enter a key in each profile and verify live requests.
- **Step 22 (2026-12-21)** — Thumbnail responses revalidate current rendition keys after authorization. Selective per-preset cleanup, explicit density handling, bounded duplicate renders and lower upload inspection allocations. Updated docs/assets.md and docs/performance.md. Full PostgreSQL suite plus focused tests after refinements, Go, bundles, vet, sqlc and lint passed. WebP and AVIF verified in the runtime image. Demo backed up and upgraded. Both live presets returned 200 then 304. Configuration changes and unpublishing tested in isolation. Next optimization awaits approval.
- **Step 21 (2026-12-21)** — PostgreSQL selects grid pages using effective workspace boundaries for non-inherited classes. Inherited data keeps ancestor checks and localized resolution. Updated docs/performance.md. Studio layouts with row gaps suppress the extra label margin, including transparent object fieldsets. Updated Studio docs and browser fixture. Chrome measured 32 to 16 px on representative object rows, plain labels retained their margin. PostgreSQL, Go, bundle, lint, Studio build and 241 tests passed. WSL demo backed up and rebuilt. Checked the deployed stylesheet without an authenticated editor session. Next optimization awaits approval.
- **Step 20 (2026-12-21)** — Studio document sidebar shows published HTML cache mode, last known generation, eligibility reasons and authorized page, site and regeneration actions. Optional per-tab warm after editor publish uses an anonymous in-process render. Added API, OpenAPI, English guides and 19 strings in five catalogs. PostgreSQL, Go, bundle, permission, CSRF, lint, Studio build and 241 Studio tests passed. Demo backed up, rebuilt and checked including translations and public hit. No interactive browser verification. Next optimization awaits approval.
- **Step 19 (2026-12-21)** — Migration 0080 tracks PostgreSQL changes for SSR and static HTML. Dependency checks cover site navigation, IDs, properties, collections and shared settings. Added bundle.InvalidatePage and English docs. Full database suite passed, then targeted migration, cache, tree and property tests plus Go, bundle, vet, sqlc and lint checks passed after refinements. Backed up and upgraded WSL demo. Verified hit, explicit invalidation, rebuild and hit on localhost. The second demo domain serves a dynamic contact form. Next optimization awaits approval.
- **Step 18 (2026-12-21)** — Added scoped document, asset and object readers for page and brick templates and actions with sorting, property menus and preview rights. Documented in docs/trees.md and deployment.md. Verified single render on repeated SSR and static hits, added static-hit header. PostgreSQL suite passed after rerunning the corrected tree fixture, Go, bundle, vet, sqlc and lint checks passed. Demo backed up and rebuilt, home cache hit verified. Existing global helpers retained. Next optimization awaits approval.
- **Step 17 (2026-12-21)** — Reduced repeated tree, localized listing and search permission queries and translation allocations. Added measurement details in docs/performance.md and a tested property menu in docs/template-helpers.md. PostgreSQL, Go suites, vet, sqlc and lint passed. Demo backed up, rebuilt and checked. Next proposal pending approval is site-aware property navigation and controller tree helpers.
- **Named translation values (2026-12-21)** — Templates, document and brick actions share the current translator and accept multiple named values. The common Go formatter also handles form limits. Studio tree and grid pagination and object imports use complete localized messages. Added English docs on object fields, language fallback, SDK and templates. PostgreSQL controller render and preview checks, Go suites, vet, sqlc, lint, typecheck, 241 Studio tests and build passed. Backed up and updated the demo without replacing overrides. Next optimization awaits approval.
- **Studio checkbox layout (2026-12-21)** — The translation language picker uses StudioCheckbox with the shared horizontal layout for direct checkbox labels in tabs. Text fields stay stacked and switches retain their own styling. Updated Studio README and architecture. Typecheck, 240 tests and build passed. Backed up and updated the demo. Chromium checked alignment at 1500 and 920 pixels, click and keyboard toggling with simulated data. Next optimization awaits approval.
- **Linked targets (2026-12-21)** — PostgreSQL regression test confirms only the deleted page enters the bin. The referenced object stays unchanged and the asset bytes remain readable. Updated docs/documents.md. No runtime change. Next is the requested Studio dropdown alignment.
- **Step 16 (2026-12-21)** — Restores use the unique recycle bin identity for documents, assets and objects at the verified path. Ordinary creation keeps automatic IDs. Existing references can resolve again. Restore required targets before retrying a dependent page. Updated docs/documents.md. PostgreSQL tests for identity, ambiguity and retry, Go suites, vet, sqlc and lint passed. Demo backed up, rebuilt and checked. Next change is the requested Studio language dropdown alignment.
- **Step 15 (2026-12-21)** — Document deletion archives working fields and own properties in the tree deletion transaction. Restore applies settings, validated draft content and reserved language groups. Legacy snapshots lack content and reliable group identity. Review references to recreated IDs manually. Updated docs/documents.md. PostgreSQL round trips, rollback and retry tests, Go suites, vet, sqlc and lint passed. Demo backed up, rebuilt and checked. Next optimization awaits approval.
- **Step 14 (2026-12-21)** — Admin-only restores check the recorded path, resolve recreated parents and refuse occupied destinations. New document snapshots record the effective website boundary. Older entries rely on the stored site ID. Manual restores and purges emit localized security events. Updated English docs. Targeted PostgreSQL tests, Go suites, vet, sqlc, lint, Studio typecheck, 240 tests and build passed. Demo backed up, updated and checked. Next optimization awaits approval.
- **Step 13 (2026-12-21)** — The event log resolves usernames, filters by user, bundle, site and date, and shows localized descriptions and expandable details. Existing scope checks remain in force. Updated Core and Studio docs. PostgreSQL checks, Go tests, 240 Studio tests, typecheck, build and a browser check with simulated events passed. The demo was backed up and updated. Next optimization awaits approval.
- **Step 12 (2026-12-21)** — Enriched existing element events with bundle operation, cron name and matching document site. Added admin-only records for permission denials, template changes, bundle drafts and manual schedule starts. Studio log readers need path and website access. Existing retention and scheduler logs remain in use. Updated English docs. Targeted PostgreSQL tests, Go suites, vet, sqlc and lint passed. Demo backed up, rebuilt and checked. Next optimization awaits approval.
- **Step 11 (2026-12-21)** — Applied manifest site requirements to authenticated plugin request identities and set no-store by default. Tested multiple roles, intersecting site permissions, changes during a session, scoped template writes and disabled background owners. Updated English bundle guidance on action checks and trusted code. Targeted PostgreSQL tests, Go suites, vet, sqlc and lint passed. Demo backed up, rebuilt and checked. Next optimization awaits approval.
- **Role workspace paths (2026-12-21)** — Document, asset and object paths now share the editable Studio picker and typed tree drop target without drag hints. Rights and persistence unchanged. Updated Studio docs. Type check, 237 tests, Docker build and demo checks passed. Chromium verified simulated drops, mismatched kinds and manual input against the deployed Studio with mocked role and element APIs. Next optimization awaits approval.
- **Step 10 (2026-12-21)** — Studio loads feature tabs on demand. Restored hidden document editors wait for their first activation and then stay mounted. Shared asset and profile helpers no longer import editor views. Local Vite gzip entry size fell from 302.85 to 141.75 kB. Type check and 235 Studio tests passed. Used temporary Vite output because dist/assets is root-owned. Full Docker build, demo backup, deployment and live login passed. Chromium exercised deployed chunks with a simulated session, including two document tabs. Updated Studio README and architecture. Next optimization awaits approval.
- **Step 9 (2026-12-21)** — Studio object grids select metadata pages before loading working versions. Editors retain path and ancestor checks before counting. Search includes inherited values across folder and publication boundaries and counts matches in the same pass on populated pages. Added restricted-access comparisons and a 10,000-row PostgreSQL test. Updated English documentation. Targeted DB suites, Go suites, vet, sqlc and lint passed. Demo backed up, rebuilt and checked. Next optimization awaits approval.
- **Step 8 (2026-12-21)** — Scoped SSR reuse to site, host, path and published revision after controller and form resolution. Deferred editable reads on hits without registered brick submissions. Dynamic actions, forms and visitor-specific responses bypass shared storage. Existing cross-site tag invalidation retained. Updated architecture and English docs. Targeted PostgreSQL tests, Go suites, vet, sqlc and lint passed. Backed up and rebuilt the demo. Verified home cache hit and no-store on both contact pages. Next optimization awaits approval.
- **Step 7 (2026-12-21)** — Added form archive directory and document checks, overflow-safe image limits and single-root SVG validation. Existing asset permissions and bundle interfaces remain unchanged. Updated English upload docs. Targeted PostgreSQL tests, Go suites, vet, sqlc and lint passed. Demo backed up, rebuilt and checked. Next step awaits approval.
- **Step 6 (2026-12-21)** — AssetCheckHost for optional availability checks in batches of 100. AI distinguishes denied and missing references, deduplicates per report and retains the individual fallback. Matching reports and rights tested. Local median for 10,000 asset records fell from 3.133 s to 40.1 ms, 10,000 reads to 100. Go, focused DB tests, vet, sqlc and lint passed. Demo backed up, rebuilt and verified. Storage integrity is outside the record lookup.
- **Step 5 (2026-12-21)** — Optional EditableBatchHost and AI page checks in batches of 100. Same saved draft precedence and per-document visibility. Rechecked ID/path pairs against moves. AI report parity including fallback tested. Local PostgreSQL median for 10,000 documents and 15,000 fields was 7.830 s and 25,000 queries individually versus 116.8 ms and 200 queries in batches. Focused DB tests, Go suites, vet, sqlc and lint passed. Demo backed up, rebuilt and verified. Potential next step is measuring repeated asset lookups.
- **Step 4 (2026-12-21)** — Optional bundle.DocumentIterator and bundle.EachDocument for AI and SEO. Projected SQL batches resume by unique path, resolve site roots once and preserve caller permissions. Local 10k listing median 3.719 s to 69.8 ms, 460 to 22 reads, 506.4 to 21.3 MiB allocated. See docs/bundles.md for conditions. Focused DB checks, Go tests, bundle tests, vet, sqlc and lint passed. Demo backed up, rebuilt and verified. Potential follow-up is batching per-document editable reads.
- **Role workspace paths (2026-12-21)** — Reused Studio ReferenceInput and ElementSelector for editable document paths, including folder drops and pending lookup protection. Asset and object rows unchanged. Isolated DOM check covered a folder, wrong element kind and invalid ID.
- **Step 3 (2026-12-21)** — Optional website limits in Roles, per-role document rights, nested roots, scoped bundle access and template overrides, AI proposal checks, Newsletter and SEO guards, Shop deployment binding. Shared objects and assets still need explicit workspaces. Existing assignments unchanged. Studio brand opens Dashboard without closing drafts. Core database suite, focused role and theme tests, 234 Studio tests, typecheck, bundle tests and demo build passed. Demo backed up and restarted. Follow up on independent catalog partitioning for multi-store projects.
- **Step 2 (2026-12-21)** — Optional site-aware bundle listings with longest matching site roots and workspace checks before pagination. AI checks and SEO reports offer site selection and preserve combined access. Tested nested roots, denied writes, separate publishing rights, delegated template edits and role checks. Demo backed up and rebuilt. Shared template, Shop and Newsletter administration remain project-wide. Next decision concerns finer-grained site permissions for shared resources.
- **Bundle packaging (2026-12-21)** — Embedded JSON catalogs now live in each bundle. Tested saved Studio labels with an administrator, a limited role and a denied account. Preserve multisite boundaries, profile language and role checks in every change. Studio labels are installation-wide. AI and SEO listings still span all accessible roots.
- **Step 1 (2026-12-21)** — Shared document types for SEO and AI, legacy automation handling, editable bundle labels in the existing Studio catalog. Skeleton installs missing translations during setup and updates. Core DB suite, vet, lint, sqlc, bundle tests and 233 Studio tests passed. Demo backed up and rebuilt with 1,930 AI, Newsletter and SEO entries across five languages. Shop tested separately. Remaining work includes dynamic messages and language review.
- **History maintenance (2026-12-21)** — Removed external product references from route documentation, tests, catalogs and historical Git objects. English guides are included. After this coordinated rewrite, use fresh clones and verify pinned submodules before release.
- **English documentation (2026-12-21)** — Translated the project guides, Studio reference, bundle documentation and demo instructions. Updated the document type, bundle compatibility notes, verification steps and renamed the Studio analysis and Shop feature guide. Keep API identifiers and localized UI examples intact. Next, resolve the documented legacy `page` filters in AI and SEO.
- **Review 2026-12-21** — Demo-Binary enthält SEO, AI und Newsletter. Shop separat getestet. Go-Tests und Modulprüfung in Core, Skeleton und vier Bundles sowie 231 Studio-Tests und Typprüfung grün. Offen sind der veraltete Dokumenttyp page in SEO und AI (Demo mit fünf veröffentlichten Dokumenten vom Typ document), wiederholte Vollscans in ListDocuments sowie Integrationstests über Bundle-Grenzen. Keine Laufzeitänderung.
- **Formular-Flows (2026-12-17):** `form.Definition.Flow(name, RequireFlow,
  FinishFlow, PublishOnFinish)` verbindet mehrere Formularseiten mit
  einem Entwurfsobjekt (ID nur im signierten Cookie `tonkago-flow`,
  `internal/web/forms_flow.go`, `FormSecurity.SignFlows`);
  `OnError(path)` leitet Fehler auf eine Seite. Studio: „Copy full
  path“ kopiert die öffentliche URL (Hauptdomain + Pfad unter dem
  Site-Root, `shared/publicUrl.ts`, `root_path` in `/documents/sites`).
- **Studio-Fixes (2026-12-17):** Rollen: Liste/Tab-Titel nach dem
  Speichern neu geladen (Umbenennung war erst nach Reload sichtbar).
  Benutzer: Admin kann die 2FA anderer Benutzer zurücksetzen
  (`SecurityService.ResetSecondFactor`, `GET /users/{id}/twofa`,
  `POST /users/{id}/twofa/reset`, Step-up, Log). Dokumentbaum:
  Create-Menüs übersetzt (`tree.kind_*`), dazu Tab "Versionen" und
  Element-Tab-Titel.
- **Formular-Builder (2026-12-17):** neues Paket `site/form`
  (Definition im Controller, Server- und Browser-Validierung, Rendering
  `.Form.Render/Start/Field/Submit/End`, eingebaute Meldungen
  de/en/fr/it/es, Übersetzungsschlüssel überall). `site/forms.go`:
  `Context.Form`, `FormContext.Handle`, mit Objekt anlegen/aktualisieren,
  Mails per Dokumentpfad mit `{{ platzhalter }}`, Reply-To und
  Anhängen, Hooks. Uploads mit Inhaltsprüfung, gespeichert als private
  System-Assets (`AssetService.UploadSystem`). Bot-Schutz
  (`internal/web/forms_guard.go`): Honeypot, Zeitfalle, JS-Token,
  Captcha (`internal/service/captcha.go`, reCAPTCHA v2/v3, Turnstile,
  hCaptcha), Link-Grenze, Wortsperre. Mail: multipart/mixed
  (`internal/mail`). Studio-Wysiwyg: Button „Platzhalter“ in
  E-Mail-Dokumenten. Doku `docs/forms.md`, THREAT-MODEL I31/I32,
  Env `TONKAGO_CAPTCHA_*`, `TONKAGO_FORM_UPLOAD_MAX_MB`. Demo:
  Kontaktformular mit allen Optionen. Studio-Generator: später als
  Bundle.
- **Core-Review-Umsetzung (2026-12-17):** (1) `bundle.Access` ist
  opak (`internal/bundleaccess`; nur `AccessFromRequest`, `UserAccess`,
  `SystemAccess(reason)`; Systemschreibvorgänge geloggt, Host pro
  Bundle via `forBundle`); TonkaGoAI-Automationen laufen mit den
  Rechten des Besitzers (`owner_user_id`, Migration 910004).
  (2) Bundle-Migrationen in `goose_bundle_<key>`
  (`internal/store/migrator_bundle.go`, übernimmt Altversionen aus
  `goose_db_version`); Host-API um `ListDocuments`,
  `DocumentEditables`, `GetAsset`, `Languages`, `DB()` erweitert,
  TonkaGoAI ohne eigenen Pool. (3) Action-Controller `site.Actions`
  mit `site.Context`/`FormContext`/`Response` (Redirect, 404, Status,
  Header, View/Layout) und `DocumentInfo` inkl. Properties;
  `tonkago.WithActions`/`WithSiteActions`; Demo + Skeleton ohne
  `sitekit`. (4) Area-Optionen `allowed`/`limit`/`label` (Render +
  Studio-Palette/Editor), Seitenlayout per
  `{{ define "extends" }}`. (5) Brick-Manifest `icon`, `category`,
  `translations` (Lokalisierung nach Nutzersprache), Brick-CSS/JS
  automatisch über `LayoutStyles`/`LayoutScripts`,
  `tonkago.WithBrickAction`; Starter-Bricks überarbeitet (Grid mit
  echten Spalten, CSS-Dateien, `richtext` als veraltet markiert).
  Doku: `docs/controllers.md`. Offen: Controller-Registrierung
  schaltet den SSR-Cache weiterhin site-weit ab;
  `internal/web/router.go` (~1500 Zeilen) aufteilen; verschachtelte
  Areas in Bricks.
- **Sicherheits-Review-Umsetzung (diese Sitzung):** Die gemeldeten
  Findings sind umgesetzt — Zeitpläne verlangen jetzt die
  aktionsspezifische Rolle (Publish/Delete statt Save), prüfen sie
  bei der Ausführung gegen die AKTUELLE Rechte des Planenden neu
  (fehlgeschlagene Zeilen werden mit Grund markiert, kein Admin-Fallback)
  und verwerfen Vergangenheitszeitpunkte (1-min-Toleranz);
  users.manage-Nicht-Admins dürfen Admin-Konten nicht mehr ändern
  (Update wie ResetPassword) und der letzte aktive Admin lässt sich
  nicht deaktivieren (Count-Query `CountActiveAdmins`, Migration
  entfällt — nur Query); statische Seiten werden nur noch ohne
  Query-String und ohne Flash-Meldung gespeichert (gleicher Guard
  für den SSR-Cache); Login-Throttling statt Hard-Lock: nach 5
  Fehlversuchen wachsender Aufschub (1 s → 60 s Cap, `DelayFor`),
  korrektes Passwort gelingt nach dem Warten, Helm-Value
  `tonkago.trustedProxies` + Startwarnung bei leerem
  TONKAGO_TRUSTED_PROXIES; HTTP-Server mit ReadHeaderTimeout 10 s
  und IdleTimeout 120 s (kein globales WriteTimeout wegen SSE);
  Beispiel-Session-Secret (change-me) wird abgewiesen; Dump-Dateien
  aus dem Git-Index entfernt (History-Rewrite = Betriebsentscheidung),
  backups/ in beiden .dockerignores und im Quickstart-Layout
  excluded, Rechte 700/600; Snippet-Lookups filtern unveröffentlichte
  Dokumente wie die Hauptseite. Lows: Passkey-Begin einheitlich
  discoverable (keine Account-Enumeration), Finish löst das Konto
  über Credential/UserHandle auf und bindet einen Pending-Faktor an
  dessen Konto; Register-Fix (Body-Envelope `{"name","credential"}`
  wird entpackt, bevor die WebAuthn-Bibliothek liest — Anmeldung war
  vorher immer fehlerhaft); Step-up-Auth (10 min) für E-Mail-Änderung,
  2FA-Deaktivierung und Passkey-Anlage/Löschung
  (`reauth_required`); öffentliche Suche listen nur Dokumente (keine
  Objekt-Keys/Paths, keine Assets); Chunk-Uploads erzwingen das
  10-GiB-Limit bereits beim Empfang (`chunkSessionTotal`,
  `saveChunk`-Limit statt ~650 GiB Staging); Zip-Exporte liegen
  unter data/cache/zips auf disk und der Download streamt (kein
  1-GiB-String im Cache); Redirects Listen/Export verlangen
  settings.manage; Event-Stream lädt Rechte pro Heartbeat neu und
  endet bei Logout/Deaktivierung; Quickstart-Compose nimmt
  POSTGRES_PASSWORD in die App-URL und bindet den Port nur an
  Loopback; Helm-Image auf ghcr.io/tonkago/tonkago korrigiert.
  Login-Seite: hartkodiertes „Anmelden" ersetzt durch
  `login.submit`/`login.submitting` (5 Kataloge), Demo-Instanz
  neu gebaut/ausgerollt, `translations install` ausgeführt
  (7470 Keys), Passkeys in der Demo aktiv
  (TONKAGO_WEBAUTHN_RP_ID=localhost, RP_ORIGIN http://localhost:8080;
  der SSO-Button erscheint automatisch, sobald OIDC konfiguriert
  ist). Tests: DB-Suite, Vet, golangci-lint (0 issues), sqlc diff,
  Helm lint/template, Studio-Tests (176) und Build grün.
- **E-Mail-Personalisierung über Controller (diese Sitzung):**
  E-Mail-Dokumente können jetzt ebenfalls einen Controller-Key
  pinnen (Validierung: nur Seiten/E-Mails, Key muss für die Site
  registriert sein); beim Versand (und in der Vorschau) führt der
  Mail-Renderer den Controller mit den Empfänger-Daten als
  `Params` aus und stellt das Ergebnis unter `.Controller` im
  Template bereit — Empfängerfelder (z. B. `name`) lassen sich so
  personalisiert ausgeben, wie Controller-Actions im
  Referenzprojekt. Skeleton-Test-Controller
  (`controllers/test/`: test.home/test.echo/test.form/test.email,
  nur lokal verdrahtet) machen die Auswahl in der Dev-Instanz
  sichtbar.
- **Inky-E-Mail-Markup optional (diese Sitzung):** E-Mail-Templates
  können optional Inky-Tags (`<container>`, `<row>`, `<columns>`,
  `<spacer>`, `<button>`, …) verwenden — `render.ConvertInky`
  (x/net/html-Tokenizer, keine neue Dependency) wandelt sie beim
  Mailversand und in der Vorschau in Tabellen-HTML um, sobald Tags
  vorhanden sind; ohne Tags unverändert (Layout-Umschaltung =
  Tag-Nutzung im Template). Zusätzlich Template-Funktion
  `{{ inky … }}` für Teilstücke. Skeleton-`newsletter.html` auf
  Inky umgestellt (gleiche Optik). Tests `inky_test.go`
  (Grid-Breiten/Spacer/Button/Passthrough), DB-Suite grün.
- **Fehlende Vorlage kennzeichnen (diese Sitzung):** Gespeicherte,
  aber nicht (mehr) existierende Template-/Controller-Werte zeigt
  das Studio jetzt als deaktivierte, durchgestrichene
  „(fehlt)“-Einträge — nicht mehr auswählbar, der aktuelle Wert
  bleibt aber sichtbar, bis ein existierender gewählt wird
  (betrifft Vorlage, E-Mail-Vorlage und Controller in den
  Dokument-Einstellungen). Die Listeneinträge selbst enthalten
  fehlende Werte nicht mehr — sie erscheinen nur noch als
  durchgestrichener aktueller Wert im geschlossenen Feld der
  betroffenen Seite (`StudioSelect missingLabel`).
- **Template-Reload über Cache-Aktion (diese Sitzung):**
  „Cache leeren“ (und Extensions-Reload) lädt jetzt auch die
  Templates neu (`ThemeResolver.Reload` + Default-Rebuild mit
  Fehlerantwort, Antwort zählt Templates) — die Template-Liste
  entspricht danach exakt dem Disk-Stand, wie bei Bricks/Editables,
  ganz ohne Neustart. Gespeicherte Alt-Werte in Dokumenten zeigt
  das Studio weiterhin als Rückfall-Option (Rendern liefert dann
  die freundliche 404). DB-Test `reload_templates_test.go`
  (neue Vorlage erscheint nach Reload ohne Neustart).
- **Fehlerseiten + Standalone-Start (diese Sitzung):** Öffentliche
  Fehler (u. a. fehlendes Template) zeigen jetzt eine gestylte
  Fehlerseite statt rohem „internal server error“-Text (404 mit
  Site-Fehlerdokument wenn konfiguriert, sonst eigenes 404; 500
  generisch nach Sprache; Details nur im Log). Die Editor-Vorschau
  meldet fehlende Templates gezielt („Das Template dieser Seite
  wurde nicht gefunden …“) statt JSON/500. Skeleton-Dockerfile
  fehlte `CMD ["serve"]` — der Standalone-Container ohne Kommando
  zeigte nur die Usage und beendete sich sofort; Image läuft jetzt
  eigenständig (Smoke-Test: frische DB, Admin-Login,
  Template-Liste aus dem Image).
- **Skeleton-Minimum (diese Sitzung):** Das Skeleton ist nur noch
  das Erstinstallations-Gerüst, das die Struktur liefert, die das
  CMS braucht: `cmd/main.go` minimal (ohne Controller-Verdrahtung),
  Theme mit Layout + `default.html`-Fallback +
  `editables-test.html` als einzige Beispielseite (ohne Bricks
  lauffähig), Installations-/Update-Skripte. Entfernt wurden die
  Demo-Pakete (`defaults/`/`sites/ca/`/`contact/`/`helpers/`/`forms/`
  inkl. Tests + Test-Templates A/B, Video/Gallery/Linktree-Platzhalter);
  `controllers/` enthält nur noch die README-Konvention — eigene
  Controller-Pakete legt der Entwickler im geklonten Projekt an.
  Die Newsletter-Mailvorlage bleibt als normale E-Mail-Vorlage im
  Skeleton-Theme (E-Mail-Dokumente und ihr Layout legt der
  Entwickler selbst an; kein festes Bundle-Template). Smoke-Test
  `editables_template_test.go` bleibt (grün auch gegen frische DB).
- **Skeleton aufgeräumt (diese Sitzung):** Keine Demo-Daten mehr im
  Skeleton — `scripts/demo-setup.sh`, Demo-Templates
  (controller-demo/demo/demo-form/newsletter-demo/survey-demo/Shop-Kopien)
  und die Demo-Controller (`demo`/`newsletter`/`survey`) entfernt.
  Neue Struktur wie im Referenzprojekt: `controllers/defaults/`
  (Default-Actions mit festen Views), `controllers/contact/`
  (Formular-Beispiel, Klasse `contact_request`),
  `controllers/sites/ca/` (CA-Site-Beispiel, nur lesende
  Page-Actions + Registration-Formular), `helpers/` (Template-Funcs).
  Einzige Beispielseite: `editables-test.html` mit allen Editables
  (läuft ohne Bricks — Bricks kommen aus dem separaten
  TonkaGoBricks-Repo und sind bei Erstinstallation nicht nötig).
  E2E-Test auf die Editables-Seite ohne Bricks umgestellt.
- **Statischer Seitengenerator (diese Sitzung):** Dokumente können
  serverseitiges statisches Rendering aktivieren (Toggle +
  Lebensdauer in Minuten, 0 = nur bei Publish neu; Migration
  `0071`). Lazy-Erzeugung: erster Public-Request nach Publish
  rendert, speichert unter `static-pages/<id>.html` im
  Asset-Storage und stempelt `static_generated_at`; frische
  Requests liefern die Datei direkt. Publish/Unpublish +
  Toggle-/Lebensdauer-Änderung invalidieren den Stempel; Dokumente
  mit Formular-Controller bleiben immer dynamisch (CSRF-Tokens).
  Studio-Abschnitt wie im Referenzprojekt (Toggle, Minuten-Feld,
  „Zuletzt generiert“). DB-Test `static_generation_test.go`.
- **Dokumentkonfiguration wie im Referenzprojekt (diese
  Sitzung):** Die Inhalts-Einstellungen heißen jetzt
  „Dokumentkonfiguration“ mit Controller **über** Vorlage (wie im
  Referenzprojekt): beide als durchsuchbare Combo-Boxen
  (`StudioSelect searchable`, Tooltip-Titel auf den Einträgen für
  gekürzte lange Namen), Controller-Liste mit „Auswahl löschen“
  (Standard) zuoberst und allen Site-Keys als volle Namen, Vorlage
  zeigt die vollen Template-Pfade; die Controller-Auswahl bleibt
  beim Template-Wechsel erhalten. Der Abschnitt
  „Statischer Seitengenerator“ ist nicht Teil dieser Scheibe
  (eigene Funktion, bei Bedarf als Folgescheibe).
- **Dokument-Controller wie im Referenzprojekt (diese Sitzung):**
  Die Controller-Auswahl in den Seiten-Einstellungen ist jetzt
  template-unabhängig (wie die Controller-Actions des
  Referenzprojekts, z. B. `DefaultController::homeAction` mit fester
  View): `GET /controllers` listet alle Keys der Site, die
  Validierung prüft nur Key + Site (`Registry.HasControllerKey(siteKey, key)`),
  feste View/Layout/Params des Keys gewinnen; das Template bleibt
  die Fallback-View ohne gesetzten Key. Tests angepasst
  (Cross-Template-Execute + Settings-Save), DB-Suite grün.
- **Komplett-Rename Page→Document (diese Sitzung):** Nach
  Nutzer-Entscheid ersatzlos umbenannt: DB-Typwert `page`→`document`
  (Migration `0070` + Squash `0001` mitgezogen, Legacy-Zähler 38),
  Template-Pfade `site/pages/`→`site/documents/`, alle
  `Page*`-Symbole → `Document*` **ohne** Aliase/Wrappers (Skeleton/
  Shop/AI/Studio mitgezogen und gebaut), UI-Texte in allen fünf
  Katalogen auf Dokument/Document (Pagination-`page` bleibt bewusst:
  Query-Parameter, JSON-Feld, „pro Seite“-Labels, Seitenverhältnis).
  Dev-DB per Backup + Goose-Neustart migriert und verifiziert
  (Typen/Pfade/Goose-Stand).
- **Dokument-Controller-Auswahl (diese Sitzung):** Seiten können in
  den Inhalts-Einstellungen einen registrierten Controller-Key
  pinnen (`documents.controller`, Migration `0069`): Lookup strikt
  pro Key (Site→global), leer = Template-Registrierung wie bisher;
  Validierung serverseitig (nur Seiten, Key muss für Template +
  Site registriert sein, fail-closed). Verdrahtet in Public-Render,
  Formularen (Issue/Submit), beiden Previews und Snippet-Resolvern
  (inkl. fester View/Layout-Auflösung pro Key). Neuer Endpoint
  `GET /controllers?template=&site_id=`
  (`Registry.ControllersFor`, OpenAPI + generierte Typen),
  Studio-Select in den Dokument-Einstellungen (wechselt mit dem
  Template zurück auf Standard; Template-Listen sind jetzt
  site-aware via `?site_id=`). Skeleton führt die Konvention mit
  Test-Templates A/B vor (`templates/site/documents/test-a.html`/
  `test-b.html`, Demo-Key `test-b` mit fester View).
- **Umbenennung Page→Document (diese Sitzung):** Die öffentliche
  Controller-API heißt jetzt `Document*` (`site.DocumentController`,
  `site.DocumentRequest`, `site.DocumentFormController`,
  `site.DocumentFormRequest`, `tonkago.WithDocumentController` /
  `WithDocumentFormController` / `WithSiteDocumentController` /
  `WithSiteDocumentFormController`, `DocumentControllerOption`);
  alle Altnamen bleiben als Typ-Aliase bzw. Wrapper erhalten —
  Skeleton und Shop kompilieren unverändert gegen die Altnamen
  (per Build verifiziert). Intern umbenannt: `AppState.PageControllers`
  → `DocumentControllers`, `pageTemplate()` → `documentTemplate()`.
  Bewusst stabil bleiben die DB-Typwerte (`page`), die
  Template-Pfade (`site/documents/…`) und `DocumentTypePage` — keine
  Breaking Changes für bestehende Projekte/Themes.
- **Feste View + Parameter für Template-Controller (diese
  Sitzung):** Registrierungen können jetzt eine feste View und ein
  festes Layout angeben (`Registration.View`/`Layout`, bequem per
  `tonkago.WithView(...)`/`WithLayout(...)` an den
  `With…Controller`-Funktionen) sowie fixe Parameter
  (`WithParams(...)` → `PageRequest.Params`/`FormRequest.Params`,
  site-scoped über global gemerged, Runtime-Query/Form-Werte bleiben
  separat). `Registry.Resolve(siteKey, template)` liefert die
  effektive View/Layout/Params (Site gewinnt); verdrahtet in
  Public-Render (Hauptrender + Snippets), beiden Admin-Previews inkl.
  Snippet-Preview. Validierung: View/Layout müssen saubere
  `.html`-Pfade ohne `..` sein, widersprüchliche Views pro Scope sind
  ein Startfehler. Tests: `controller_view_test.go`
  (Resolve-Präzedenz, Param-Merge/-Injektion, Validierung), volle
  DB-Suite + Lint grün.
- **Controller-Trennung (diese Sitzung):** Page- und
  Form-Controller sind jetzt unabhängig registrierbar (form-only
  möglich; Merge pro Scope statt Duplicate-Fehler,
  `site/controller.go`) und als Paket-Sets verdrahtbar
  (`tonkago.WithControllers` / `WithSiteControllers(siteKey, …)` in
  `bundle.go`, stempelt leere SiteKeys). Das Skeleton führt die
  Konvention vor: ein Ordner pro Template-Bereich unter
  `controllers/<area>/` (demo/contact/newsletter/survey, je
  `Registrations()` mit Page+Form zusammen, Tests inkl. gemeinsamem
  `controllerstest`-Fake mitgezogen); Site-Scope als
  `controllers/sites/<key>/<area>/` (`controllers/README.md` mit den
  Regeln, `controllers/sites/README.md` als Platzhalter);
  `main.go` verdrahtet nur noch. Bundles liefern wie bisher
  `Registrations()` (Shop-Muster) und können sie per
  `WithSiteControllers` pro Site verdrahten. Tests:
  `controller_merge_test.go`, Skeleton Build/Vet/Tests + Core
  DB-Suite/Lint grün.
- **Multisite-Templates + Controller-Scope (diese Sitzung):**
  Templates und Page-/Form-Controller sind jetzt multisite-fähig:
  `render.ThemeResolver` serviert pro Site-Key eine Engine, die
  `templates/sites/<key>/` über das Default-Theme schichtet (Override
  gewinnt, Rest fällt zurück; Bestand ohne `sites/`-Ordner
  unverändert abwärtskompatibel). Verdrahtet in Public-Render
  (inkl. Snippets), Formularen, beiden Admin-Previews,
  Template-Listen + Areas-Auflistung (`?site_id=`) und E-Mail-Render
  (Site-Key via `DocumentService.SiteKey`). Controller:
  `site.Registration.SiteKey` +
  `WithSitePageController`/`WithSitePageFormController` (Lookup
  site-spezifisch → global; `PageRequest`/`FormRequest.SiteKey`
  neu). Tests: `themes_test.go` (4), `controller_sites_test.go`
  (2), volle DB-Suite + Lint grün. Offen (optional): Bricks/
  Editables/WYSIWYG-Styles pro Site; der Studio-Template-Picker
  sendet `site_id` noch nicht (Backend unterstützt es).
- **DB-Init-Verifikation (diese Sitzung):** Frische Wegwerf-DB nur
  aus den Repo-Migrationen (`0001_init.sql` + `0047`–`0068`,
  23 Dateien) aufgebaut und das Schema katalogbasiert gegen die
  laufende Dev-DB verglichen (Tabellen, Spalten, Indizes,
  Constraints, Sequenzen, Extensions, Functions, Trigger, Enums,
  Views — 854 Zeilen, Diff leer). Einzige Abweichungen sind die
  bekannten Artefakte: `_sqlx_migrations` (Legacy-Importhistorie,
  nur in Bestands-DBs) und `goose_db_version` (wird beim App-Start
  per Goose auf frischen DBs identisch angelegt; in dieser Prüfung
  per psql angewendet, daher dort absent). Live-Goose: 69
  angewandte Zeilen, Max-Version 68 = Dateistand im Repo.
- **Bundle-Kompatibilitäts-Audit (diese Sitzung):** Bundles gegen
  die neuen Core-/Studio-Funktionen geprüft (Notifications,
  SettingsWorkspace/EditorShell/TabStrip-Layouts, Objekt-Funktionen
  inkl. Import/Export + sourced selects, Selector/Bridge,
  CodedError-Handling): keine strukturellen Anpassungen nötig —
  Host-API stabil (kein Notify; Notifications bleiben Core-intern),
  Studio-Module kompatibel (Shop/Newsletter via SDK-`init`,
  AI generiert aus der deklarativen Integration), CSRF in allen
  Bundle-UIs korrekt aus `/auth/me`, Shop nutzt die Bridge
  (`open`). Einziger Befund war das Fehler-Parsing: Shop zeigte
  bei Core-Fehlern `[object Object]`, AI rohes JSON — beide parsen
  jetzt das Envelope-Format (`error.message`, wie der Newsletter
  es schon tat). Layout-Komponenten (SettingsWorkspace & Co.) sind
  Studio-intern; eine SDK-Erweiterung wäre optional, kein Muss.
- **Gesamttest-Runde (diese Sitzung):** Keine Fehler gefunden,
  nichts zu beheben: Core gofmt leer, Unit-Tests + vet grün
  (20 Pakete), golangci-lint 0 issues, volle DB-Suite auf
  Throwaway-Postgres EXIT 0 (admin 121 s, service 155 s, store
  65 s), Studio Typecheck + 170 Tests + Build grün (nur der
  Chunk-Size-Hinweis >500 kB, kein Fehler), Skeleton Build/Vet/
  Tests grün, Shop/Newsletter/AI vet+test grün, Live-Instanz auf
  8080 healthz/admin/root 200, App-Container-Log (letzte 300
  Zeilen) ohne ERROR/Panic. Einzige Reibung: `scripts/test-db.sh`
  ohne Exec-Bit unter WSL/UNC → per `bash scripts/test-db.sh`
  gestartet. Browser-Konsolenfehler sind von WSL aus nicht
  prüfbar (CDP unerreichbar, s. u.).
- **Größen-Analyse + Flaggen-Duplikat entfernt (diese Sitzung):**
  Analyse (nichts gelöscht): getrackte Repos sind klein (Core 5,3 MB,
  Studio 6,7 MB, Skeleton 0,2 MB) — das Gewicht liegt in den
  Artefakten (Dev-Binary 48,8 MB un-stripped, Docker-Image ~241 MB
  v. a. Runtime-Tools ffmpeg/ExifTool/ImageMagick/librsvg/libavif,
  Studio-dist 3,5 MB). Gefunden: die 279 Flaggen-SVGs lagen zweimal
  im Studio-Repo (`public/flags/` und `src/studio/ui/flags/`,
  byte-identisch) — Laufzeit nutzt nur `public/flags/` per URL
  (FlagIcon), daher `src/studio/ui/flags/` entfernt (−279 Dateien,
  −2,2 MB tracked) und der veraltete Kommentar in `CountryPicker.tsx`
  korrigiert. Verifiziert: Typecheck, 170 Studio-Tests, Build grün.
  Offen (nur als Analyse notiert, nicht umgesetzt): optionale
  Image-Tools als Profil (Image evtl. ~140 MB), Lazy-Code-Splitting
  des Studio-JS, `-ldflags "-s -w"` im Dev-Build.
- **Papierkorb-Bereinigung (diese Sitzung):** Automatische
  Endlöschung gelöschter Elemente per Cron-Job
  `core:recyclebin-cleanup` (stündlich), konfigurierbar in den
  Systemeinstellungen (Abschnitt Papierkorb: aktiviert + Tage
  behalten, Default 30, 0 = sofort). Erster Lauf nur Bericht
  (Marker wie bei der Versionsbereinigung). Manuelles Löschen
  im Papierkorb bleibt unverändert.
- **Vollausbau-Runde (diese Sitzung):** Alle offenen Punkte als
  saubere Scheiben umgesetzt: Fehlercodes als Fundament
  (`core.CodedError` mit `CodeOf`, Admin-`mapServiceError` wertet
  Codes zuerst aus; Feldfehler-Codes im Studio lokalisiert über
  `fields.required/type/too_many/option/invalid`), Bulk-Import
  für Objekte (CSV → `ObjectService.ImportObjects` über den
  regulären validierten Create-Pfad inkl. Publishing pro Zeile,
  `POST /objects/import`, Studio-Button + Ergebnisliste im
  Objekt-Grid), Classification Store (Migration `0063`, sqlc +
  Service + API unter `/classifications/*` mit `classes.manage`,
  Zuweisung materialisiert Schlüssel als
  `cs_<gruppe>_<key>`-Felder über den regulären Klassen-Update-
  Pfad, Studio-Seite in der Struktur-Navigation), Mega-Datei-
  Splits (`app_search.go`/`app_restore.go`/`app_users.go`/
  `app_bundles.go` aus `app.go` — 1637→1086 Zeilen;
  `objectFieldValues.ts`/`iframeEditableHelpers.ts` aus
  ObjectTab/IframeLayoutEditor inkl. Unit-Tests),
  Lifecycle-/Entry-Point-Audit-Pass (einziger CSRF-freie
  Mutations-Endpunkt ist der Pre-Auth-Login; übrige Pre-Auth-
  Handler im Security-Modul mit eigenen Guards; neue Endpunkte
  guardiert). Verifiziert: DB-Suite EXIT 0 inkl. neuer
  Classification-/Import-Tests, Studio-Typecheck/Tests/Build,
  E2E grün.
- **Struktur-Konsolidierung + Skalierung (diese Sitzung):** Keine
  Flickschuster mehr: Core-Cron-Jobs zentral in `app_corejobs.go`
  registriert (ein Aufruf vor Scheduler-Start statt verstreuter
  Blöcke in `app.go`), Settings-Defaults einheitlich über
  `SystemSetting.Default` (`any`, inkl. Autosave — kein Sonderfall
  in `Catalog()`), Fehler-Lokalisierung im Studio code-basiert
  (`BACKEND_CODE_KEYS` in `messages.ts`; deutsche Backend-Texte
  bleiben Fallback, Deutsch zeigt weiter die Originaltexte),
  Cron-Leader-Election für Multi-Instance (Session-Advisory-Lock
  `cronLeaderLockID`, Follower überspringen fällige Läufe als
  `skipped (not leader)`, manueller Start bleibt möglich),
  Trigram-Suchindizes (Migration `0062`: Schlüssel/Pfade,
  `data::text`, Objekt-Version-Snapshots) und Objekt-Grid-
  Kandidaten-Vorfilterung in SQL (`StudioObjectCandidateIDs` als
  Obermenge inkl. Vorfahren-Arbeitswerten aus Daten + neuester
  Version, `ListStudioInheritanceNodesForIDs` mit rekursiver
  Elternkette) — Rechte/Vererbung exakt wie bisher, nur der
  geladene Graph schrumpft auf die Kandidatenketten. Offen als
  nächste Scheiben: Bulk-Import (Objekte), Classification Store,
  vollständige Backend-Error-Code-Migration (~262 Meldungen),
  Lifecycle-/Entry-Point-Audit-Pässe.
- **E2E-Regression + Cron-Cleanups (diese Sitzung):** Alle
  Hintergrund-Loops laufen jetzt als Core-Cron-Jobs
  (`core:editlock-janitor` 1 min,
  `core:version-cleanup`/`core:formlimit-cleanup`/
  `core:loginattempt-cleanup` je 1 h; ereignisgetriebene Consumer
  — Search-Indexierung, Cache-Invalidierung — bleiben
  Goroutinen). Live-E2E über die API
  (`scripts/e2e-regression.py`, im Core-Repo versioniert;
  Test-Admin `e2e-runner` per CLI angelegt): Login,
  Settings-Defaults (`keep_steps_*`=10 sichtbar),
  Cron-Registrierung aller Core-Jobs, Tab-Persistenz an/aus,
  Seitenanlage inkl. Sprachvererbung (Kind erbt `en`, Wurzel
  erbt Site-Default) + Publish-Render, Objekt-Roundtrip
  (`newsletter_campaign`), Asset-Ordner/Upload/Content,
  Thumb-Gating (404 ohne Referenz, Admin-Thumb 200),
  Relations-Sektion ohne Backend-Liste, Slider + Renderlet
  intakt — alle Checks grün, Testdaten werden per API-Cleanup +
  Orphan-Sweep entfernt. DB-Backup vor der Runde:
  `backups/pre-e2e-regression-*.sql.gz` (Host, nicht Container);
  Repo-Stände vor/nach der Runde sauber und gepusht (8 Repos),
  nichts nur im Container. Offen unverändert: Objekt-Grid-
  SQL-Pagination, Video-Retry-Attempts-Zähler,
  Lifecycle-/Entry-Point-Audit-Pässe, Core-i18n-Error-Codes
  (262 Meldungen).
- **Template-Relations-API + Controller-Editables + `max_items` (diese Sitzung):**
  Backend-Linkliste für `core/relation(s)` entfernt (öffentlich
  rendern sie nichts mehr; Templates loopen selbst): neu
  `.Doc.Editable.Relation(name)` (direkter Zugriff ohne Loop) und
  `.Relations(name)` (aufgelöste `TemplateReference`-Liste mit
  `Document`/`Asset`/`Object`-Payload), auch in Bricks. Neu
  `.Doc.BrickByID(id)`/`.Doc.Bricks(area)` (platzierte Bricks mit
  Daten für Custom-Logik/Weiterleitungen), `.Doc.Asset.ByID/.ByPath`
  (Service `AssetService.GetByPath`, öffentlich publik-referenz-
  gefiltert, Vorschau mit Caller-Rechten) — analog zu den
  bestehenden `.Doc.Document.ByID/ByPath/Children/Descendants`,
  `.Doc.Object.List` (Pagination/Filter/Order) und
  `.Doc.Asset.Children/Descendants` (Cap 1000). Page-/Form-
  Controller erhalten `Editables` (dekodierte Editable-Daten per
  Name) und `Bricks` (`site.BrickInstance`) auf ihren Requests
  (inkl. Helfern `Editable(name)`/`Brick(id)`; Verdrahtung in
  Web-Render, Form-Endpoint und beiden Preview-Pfaden).
  **`max_items`-Setting** für die Token-Listen-Komponente:
  Feldschema (`max_items` nur für relations/assets,
  Parser-Validierung), Validatoren (relations/assets +
  Brick-`assetlist`) erzwingen das Limit serverseitig,
  Klassen-Editor zeigt ein Zahlenfeld (nur relations/assets)
  inkl. Feldsammlungs-Roundtrip; Studio-Komponente
  `TokenListField` (Drag&Drop-Sortierung + Pfeile + Löschen +
  „+ Hinzufügen“) wird von Assetlist-, Element-, Ordner- und
  allen ReferenceInput-Feldern (einzeln per Cap 1) genutzt;
  Relations-Editables im Seiten-Editor sortieren jetzt per
  Drag&Drop (Chips). Live verifiziert: `/ssr-test` ohne
  Backend-Relationsliste, Slider + Renderlet weiter intakt.
  Commits: Core `efc66b5`, Studio `e6a15a6`, Meta `c903c9c`
  (+ AGENTS-Folgecommit). Offen: Objekt-Grid-SQL-Pagination,
  Video-Retry-Attempts-Zähler, Lifecycle-/Entry-Point-Audit-Pässe,
  Core-i18n-Error-Codes (262 Meldungen).
- **Slider als Settings-Brick + `assetlist`-Setting (diese Sitzung):**
  Der Slider konfiguriert sich jetzt über die Brick-Einstellungen
  (Zahnrad-Modal) statt über Inline-Felder: `folder_id`
  (`asset_folder`), `asset_ids` (`assetlist`, nur Bilder),
  `thumbnail` — Render wie die Gallery über `.Doc.Asset.Images`
  (Ordner-Modus gewinnt). Neuer Setting-Typ `assetlist` in Loader
  (`internal/editables`), Server-Validierung
  (`validateBrickSettings` → `validateBrickAssetField`) und
  `BrickSettingsModal` (Chips mit Pfaden, Mehrfachauswahl, Ordner
  ausgeschlossen); Render-Test `slider_brick_test.go` gegen das
  echte Bricks-Verzeichnis (-env-gated wie der Gallery-Test).
  Live auf `/ssr-test` verifiziert (Slider in Area `testmain` —
  das Template rendert diese Area, nicht `areas:content`;
  öffentlich nur publik referenzierte Bilder). Commits: Bricks
  `4cf0538`, Core `9235b26`, Studio `40d65b2`, Meta `7195666`.
- **Cross-Unit-Audit + Cron-Scheduler + Zeitplan-/Newsletter-Anbindung (diese Sitzung):**
  Cloudflare-Audit zu Ende geführt: Cross-Unit-Pass (3 Prüfer, 126 Items,
  20 neue Findings) + Second-Check auf finalem Stand (8 Prüfer);
  bestätigte Punkte behoben (Delete-Guard-Mitgliedersperren + Rechte-Gate
  vor Edge-Ausgabe, Chunk-Session-Owner-Bindung, Passwort-Stripping in
  Grid/Versionsdaten/Inheritance, Published-/Public-Reference-Filter in
  öffentlichen Lookups, flache Referenzen beim Speichern autorisiert,
  Notizen + Workflow-Transitionen nur mit Save-Recht, Renditions-View-Recht,
  Public-Search-Kind-Fallthrough geschlossen, Passkey-Dummy-Credential,
  OIDC-Vollissuer-Bindung, Settings-Allowlist, Quicksearch-Scanlimit,
  Video-Retry-Cooldown/-Dedup, ZIP-Einmalpufferung, Newsletter-Listen-Summary,
  numerische asset_ids im Delete-Guard). Neuer Core-Cron-Scheduler
  (`internal/jobs`): Bundles deklarieren `bundle.CronJob`
  (CronJobProvider), Projekt-Jobs via `tonkago.NewScheduler` +
  `WithScheduler`, Monitoring-API (`GET /jobs/schedules`,
  `POST /jobs/schedules/{name}/run`), `Host.Scheduler()`/`Host.Jobs()`;
  Newsletter-Dispatch (`core:newsletter-dispatch`, 10 s) und
  Element-Zeitplan-Dispatcher (`core:schedule-dispatch`, 30 s) laufen
  darüber, Studio zeigt die Cron-Jobs in den Systemeinstellungen
  (Abschnitt Cron-Jobs mit Jetzt-Ausführen). Newsletter-Versände werden
  als CMS-Objekte der Klasse `newsletter_campaign` (Migration 0058:
  Kampagne-ID, Status, Betreff/Absender, E-Mail-Vorlage,
  Empfänger-Relationen, Zähler) gespiegelt (Sync bei Start/Pause/Resume/
  autorisierten Lesen, best-effort), die Bundle-Kampagnenseite verlinkt
  das Objekt. Verifiziert: gofmt/vet, Unit-Tests (20 Pakete), DB-Suite
  EXIT 0, Studio Typecheck/146 Tests/Build, Skeleton- und Bundle-Vets,
  CI grün (u. a. Run 49499670313). Commits: Core `215121f`, `3f79a35`,
  `4eeaac0`, `c397f18`, Studio `1120e9d`, `d20b1e1`, Newsletter `5041a07`,
  Skeleton `9f423a8`, Meta `c25141c`, `ef9c2f2`. Offen: Objekt-Grid-
  SQL-Pagination, Video-Retry-Attempts-Zähler, Lifecycle-/Entry-Point-
  Audit-Pässe, Core-i18n-Error-Codes (262 Meldungen).
- **Abschluss-Sicherung + Gesamttest + Sperre (diese Sitzung, Ende):**
  Editable-Rettung abgeschlossen: Original-Templates aus Copilot-Session
  `21adb03d` (Windows `.copilot/session-store.db` + `events.jsonl`)
  wiederhergestellt inkl. `core/table|block`; Editmode-Flag erreicht die
  Templates (`RenderEditable`); Icon-Registry-Throw (`more_horiz` fehlte)
  war die Image-Todesursache — behoben inkl. toleranter Fallback-Funktion;
  Menü-Buttons (`•••`) oben rechts im Editable (Marker als Block,
  Figure-Margins genullt); Drag&Drop für Image/Video/PDF mit
  `dropEffect`-Verhandlung gegen die Cross-(document-Verweigerung),
  Platzhalter via `[hidden]`-CSS gegen `display:flex` ausgeblendet
  (kein leerer Player, keine stehenden Zonen); Crop/Marker-Crash behoben
  (`currentTarget` wurde im State-Updater gelesen — React gibt ihn nach
  dem Handler frei; `null.getBoundingClientRect` riss das Studio in die
  ErrorBoundary). Crop bleibt nicht-destruktiv (nur Prozent-Daten im
 Editor-`CropSettings`-Format, Originaldatei unverändert). Im echten
  Chrome (CDP) bewiesen: Menüs öffnen, Bild/Video laden über
  Admin-Routen (aktives Laden statt öffentlicher Thumb-404),
  Drop wechselt Werte, Crop/Marker zeichnen + speichern ohne Crash.
  Gesamttest grün: Go fmt/vet/lint 0 Funde (2 STYLE-Funde behoben),
  Unit-Tests (20 Pakete ok) + volle DB-Suite EXIT 0, Studio
  Typecheck/144 Tests/Build, Skeleton Build/Vet/Tests, Live-Instance
  200er; Security-Probes: Unauth 401, CSRF 403, generisches
  `invalid_credentials`, kein Open-Redirect (Ziel bleibt lokal),
  Exe-/PHP-Marker-/Doppel-Endungs-Uploads 400, harmloser Upload 201,
  SQLi-Probe 200 ohne 500, `X-Frame-Options: DENY`, Session-Cookie
  HttpOnly+SameSite=Lax. `opencode.json` verschärft: zusätzlich
  `docker rm`, `container rm`, `compose down/rm`, `docker rmi`,
  Container-/Image-/Builder-`prune`, `DROP SCHEMA`, `TRUNCATE`,
  `dropdb` verboten (wirksam nach OpenCode-Neustart; `scripts/dev.sh`
  nutzt keines davon — nur `up --force-recreate` + `volume create`).
  Commits der Sitzung: Studio `a6270d6`–`4105d6b`, Core `1f2fa90`–
  `c20acab` (inkl. Lint-Fixes), Meta `fdf9735`–`ec81ea0` — alle gepusht,
  alle Repos sauber, nichts mehr nur im Container.
- **Vorfall 14.12.2026: DB-Verlust durch fremde KI, Wiederherstellung,
  Schutzschichten + Root-ID 1 (diese Sitzung):** Eine parallele KI
  hat heute beim Testen neuer Setup-Skripte die Dev-Volumes gelöscht
  (Volumen 10:28 CET neu erstellt; Dev-DB mit 270+ Dokumenten/
  1000+ Objekten und die Asset-Dateien verloren). Wiederherstellung
  aus `var/backups/pre-site-restructure.sql` (11.12.: 38 Dokumente,
  416 Objekte, 4 User; danach Goose 47–56 angewendet); die heutige
  Frisch-DB ist als `backups/pre-repair-fresh-20261214_121006.sql`
  gesichert. **Schutz:** Compose-Volumes sind `external`
  (`docker-compose.yml`; `scripts/dev.sh` legt sie idempotent an) —
  `down -v` löscht sie nicht mehr; `opencode.json` verbietet
  `down -v`/`volume rm`/`DROP DATABASE` u. ä. für KI-Sitzungen
  (nach OpenCode-Neustart wirksam); Arbeitsregel 14. Repariert:
  Baum-Filter auf Startseiten entfernt (Startseiten bleiben
  Baumknoten mit Home-Icon, Sperren/Entsperren vorhanden, Löschen
  deaktiviert + Server-Guard), Publish-Label auf den vorhandenen
  Katalogschlüssel zurück, ErrorBoundary gehärtet (`error_boundary.*`
  in 5 Katalogen, keine Fehlerdetails im UI), Asset-Fehler-Platzhalter
  `AssetErrorPlaceholder` (`error`-Icon aus dem Subset) in
  Thumb/Video/Vorschau/Crop/Versionen/Bild-Dialog mit Tests (144
  Studio-Tests); Lade-Platzhalter (pulsierend) überbrücken jetzt
  die Zeit bis Thumbnail/Poster fertig ist. Heutige Junk-Dateien
  entfernt (Setup-Skripte,
  `0057_create_homepage.sql` mit `setval`-Reset, Doku-Duplikate,
  `temp_editables.sql`); `.gitignore` ohne `*.sql` (nur `/backups/`).
  **Root-ID-Tausch:** Im Restore war die Root ID 11, `/home/de`
  ID 1 — auf User-Entscheidung getauscht (Root jetzt ID 1,
  `/home/de` ID 11; Transaktion über FK-/polymorphe-/Relations-
  Tabellen mit Temp-ID, Backup
  `backups/pre-id-swap-20261214_123126.sql`, Sequenz 256, Zählungen
  gespiegelt verifiziert, `/` und `/home/de` 200). Admin-Passwort
  auf User-Wunsch neu gesetzt und Login verifiziert (nach 5
  Fehlversuchen greift die 5-Minuten-Lock-Sperre des Rate-Limiters).
  Offen/verloren: Asset-Dateien vom 11.12. (13 Assets nur als
  DB-Zeilen vorhanden, Platzhalter greift jetzt) und der DB-Stand
  12.–14.12. (nur Dumps vom 10./11.12. vorhanden). Suchindex per
  Admin-API neu aufgebaut (482 Elemente). **Root-Struktur final:**
  ID 1 (Schlüssel `start`, gesperrt) ist die alleinige Standard-Root
  und zugleich der aufklappbare `tree-main-node` (Kinder darunter,
  keine doppelte Knotenzeile; nur diese eine Root wird aus der
  Wurzelliste gefiltert); Site 2 („home“, test.ch, Root `/home`) als
  separate Home-Website wiederhergestellt — „Startseite bearbeiten“
  (Domains/404) steht am Hauptknoten und am Dokumentknoten.
  **Erstinstallation:** Der `0001`-Seed legt die Root-Seite jetzt
  fix mit ID 1 an (expliziter Insert + `setval`, an Wegwerf-DB
  verifiziert: nächste Dokument-ID ist 2). **Uploads:** Ordner-
  Lookup an der Wurzel gefixt (`listRootAssets` statt
  `parent_id=0`-400 — das war der „Demo Gallery konnte nicht
  angelegt werden“-Abbruch beim ersten Unterordner-Datei), Segment-
  Cache je Pfadpräfix, Hintergrund-Upload mit Sidebar-Panel +
  minimierbarem Modal + Abschluss-Toast + Abbrechen
  (AbortController), Chunk-Upload 64–256 MiB (DELETE-Session-
  Endpoint + 24h-Sweep gegen Reste, Kompensation beim
  Version-Insert), Refresh pro fertiger Datei; E2E direkt/gechunkt/
  cancel verifiziert. **GB-Uploads/Resume:** Chunk-Protokoll mit
  Status-Endpoint, Per-Chunk-SHA-256 + Sidecar-Verifikation,
  Lücken-/Größenprüfung beim Finalize (Session bleibt für Resume
  erhalten), Assemble-Temp unter `data/cache` (wird immer entfernt,
  vorher Leak im OS-Temp), Kappe 10 GiB, Streaming im
  `Upload`-Service statt RAM-Puffer (SVG-Ausnahme 64 MiB); Frontend
  mit Retry/Backoff je Chunk, localStorage-Session (Resume nach
  Abbruch/Neustart, 24h-Server-Sweep), Abbrechen = Session-DELETE —
  E2E mit 70-MiB-Datei (Abbruch→Resume→Hash-Abgleich) verifiziert;
  das Video aus dem gemeldeten Ordner-Fehler danach erfolgreich
  hochgeladen. Demo-Editable-Typen (`core/video|pdf|snippet|renderlet|
  checkbox|date|numeric|multiselect|relation|relations`) sind jetzt als
  eingebettete Core-Typen im Binary (`internal/editables/embedded/editables/`;
  Loader-Key-Pattern erlaubt Slash-Segmente) — vorher nur Volume-Kopien
  unter `/data/editables`, beim Volume-Verlust am 14.12. unwiederbringlich
  verloren, weil sie in keinem Repo (Core/Studio/Skeleton) je committet
  waren (Git-Historie: 0 Treffer; das Test-Template im Skeleton und die
  Editor-Branches im Studio sind committet und existieren weiter). Die
  Templates rendern nur Inhalt (ohne Inline-CSS/Dropzone-HTML); Dropzones,
  Menüs und Widgets baut das Studio selbst (`IframeLayoutEditor`), das
  ID-Seeding für Snippet/Renderlet im Renderpfad nachgezogen. Live
  verifiziert: Vorschau Dokument 3 mit allen 10 Typ-Markern, öffentlich
  ohne Dropzones; Go-Tests (editables/render), Studio-Typecheck/144
  Tests/Build grün (Core `1f2fa90`, Studio `a6270d6`, beide gepusht; Multiselect-`data-tonkago-values` + Relation-`data-tonkago-data`-Seeding nachgezogen; übriger Sitzungsstand ebenfalls committed+gepusht, Arbeitsregel 15 gegen Container-only-Artefakte ergänzt; Original-Templates aus Copilot-Session `21adb03d` (`.copilot/session-store.db` + `events.jsonl`) wiederhergestellt inkl. `core/table|block`, Editmode-Flag an Templates + gehärtete Injektion nachgezogen). Ersetzen läuft über denselben Chunk-Stream
  (`replace_id` im Finalize, Resume inklusive; `ReplaceFile`
  gestreamt wie `Upload`, SVG-Sanitisierung auch beim Ersetzen).
  **Video-Poster:** Default-Config `poster` per
  Migration 0057 geseedet (vorher 0 Configs — nie gerendert),
  Replace/RestoreVersion invalidiert Renditionen (E2E verifiziert);
  **Downloads:** Configs je Asset-Typ gefiltert (Bild→Image-Thumbs,
  Video→Renditions, sonst nur Original); **Löschen:** Force-
  Rückfrage bei referenzierten Assets in Baum/Tab/Grid
  (`delete_force_hint` ×5), fehlende Datei blockiert Löschen nie
  (Content jetzt 404 statt 500); **Orphan-Cleanup:**
  `tonkago assets cleanup-orphans` (Dry-Run default, `--apply`
  löscht Blob-/Rendition-/Thumb-Leichen + Chunk-Sessions; einmal
  angewendet: 16 Dateien, 73,7 MB). **Sicherheit
  (Audit-Nachprüfung):** Redirect-Ziele nur lokal (Open-Redirect-
  Fix + Runtime-Guard im Web-Router), JSON-Body-Limit 16 MiB in
  `decodeJSON`, Dev-Secrets rotiert (Session/DB/Shop, Login
  verifiziert). **Studio-Feinschliff:** Asset-Grid mit Baum-
  Kontextmenü, Fehlerlog-Icon nur bei Fehlern, Profil-Speichern
  schließt Modal + Toast, letzter nativer `window.prompt` durch
  `uiPrompt` ersetzt; Toasts landen im sichtbaren Editor-Host
  (versteckte Tabs übersprungen, über Modalen) — tote Inline-
  Error-States (AutoSave/Brick) auf Toasts umgestellt. Mehr-Punkt
  (⋯) an allen Baumzeilen + Grid
  mit denselben Menüs (`TreeContextMenu`); neue Asset-Punkte: Neue
  Version hochladen, Vorschaubilder löschen (`DELETE
  /assets/{id}/thumbnails`), Über Benachrichtigungen teilen (`POST
  /assets/{id}/share`); Asset-Grid mit ID-Spalte; Asset-Footer mit
  Reload-Button (wie Dokumente) + `AssetMoreMenu` (gleiche
  `document-more-*`-Klassen wie `DocumentMoreMenu`, Popover öffnet
  nach oben) mit Umbenennen/Löschen/Neue Version hochladen/
  Herunterladen/Vorschaubilder löschen/Teilen.
  **Render-Degradierung:** Fehlende Asset-Referenzen verhalten
  sich wie leere Editables (öffentlich leer ohne Fehlertext, im
  Studio Dropzone + Hinweis „Datei nicht mehr vorhanden“ zum
  Wiederbefüllen; VideoThumbnail degradiert ebenfalls leer statt
  500; Doc 2 `/home/en` danach öffentlich 200). DB-Suite wieder grün (Seed-Anpassung im
  Slash-Root-Test, Legacy-Zähler 25 mit 0057).
  Verifiziert: gofmt/vet, Go-Tests (DB-Suite EXIT 0),
  Studio-Typecheck/144 Tests/Build, Skeleton-Binary gebaut,
  Instanz via `scripts/dev.sh` auf 8080 (healthz/admin/root 200).

- **Bild-Editor komplett (diese Sitzung):** Der Asset-Tab hat
 jetzt den editor-typischen **Bild-bearbeiten**-Bereich: Drehen
  (90° links/rechts, 180°, Reset; CSS-Vorschau), per Ziehen
  aufgezeichneter **Zuschnitt** im rotierten Bild, Zielmaß
  (Breite/Höhe). „Als neue Version speichern“ im Footer ruft
  `POST /assets/{id}/edit` ( inkl. `rotate` ) — jede Bearbeitung
  legt eine **neue Version** an; das Original bleibt in der
  Historie. Der **Fokuspunkt** sitzt in der Vorschau: Dot-Button
  toggelt den Setz-Modus, Klick aufs Bild verschiebt den Punkt,
  übernommen wird er erst mit dem Metadaten-Speichern im Footer.
  **Versionen wie bei Dokumenten:** Vorschau-Thumb links
  (`GET /assets/{id}/versions/{version}/content`), Restore als
  neue Version (`POST .../restore`). Backend: Rotation in
  Imaging/Core/Service (vor dem Crop), `OpenVersionContent` +
  `RestoreVersion` im Service. Live auf 8080 verifiziert
  (Asset 11: Drehen + Speichern → Version 2 „edit“, Liste mit
  beiden Versionen + Vorschau + Restore; Test-Version danach
  wieder entfernt). Commits: Studio `f9177ad`, Core `992b007`.

- **Footer- + Layout-Vereinheitlichung (diese Sitzung):** Alle
  drei Editoren nutzen jetzt dieselbe `ActionFooter`-Komponente
  (Objekte: eigener `object-action-footer` ersetzt, Sprach-Picker
  in der Info-Zeile, alte Styles entfernt) und dieselbe
  Seiten-Struktur: Subnav-Kopfzeile über die volle Breite mit
  `ElementIdJump` rechts, darunter Content links + einklappbare
  `SettingsSidebar` rechts (bei Assets: Download), Footer
  darunter. Asset-Layout: `asset-tab-head`/`asset-panel-content`/
  `asset-edit-layout` analog Dokumenten; ID-Sprung öffnet
  Asset-Tab, Locate über `tonkago:show-section` + `tonkago:locate-asset`.
  Backend dazu: `rotate` im Image-Edit-DTO verdrahtet,
  `OpenVersionContent` + `RestoreVersion` im Asset-Service
  (neue Version, Historie bleibt). Verifiziert: Typecheck,
  136 Tests, Build grün; live auf 8080: Asset 11 (Subnav +
  ID-Feld + Sidebar + Footer), Objekt 44 (neuer Footer),
  Dokument 62 unverändert.

- **Tags wie andere Editoren: Konfigurator + Zuweisung (diese Sitzung):**
  Unter Einstellungen gibt es jetzt die **Tag Konfiguration**
  (Baum mit Wurzel „Alle Tags“, Suche oben rechts, + Neu,
  Rechtsklick-/Zeilenaktionen Unter-Tag/Bearbeiten/Löschen,
  Inline-Edit wie im Bild). Die Element-Ansicht (Dokument/
  Asset/Objekt) folgt dem zweiten Bild: links Tag-Baum mit
  Checkboxen + Suche, rechts **Zugewiesene Tags** (Pfad |
  Entfernen), oben **„Tags auf Kinder anwenden …“** — Backend
  `AssignTagsToChildren` (BFS über `ListChildren`, Save-Recht
  am Element) + `POST /elements/{kind}/{id}/tags-children`.
  13 neue Schlüssel in fünf Sprachen (1249 je Sprache, DB:
  6250 Zeilen). Commits: Studio `3b1e031`, Core `04a223c`.



- **Baum-Kontextmenüs wie andere Editoren + Copy/Cut/Paste +
  Anlege-Dialoge (diese Sitzung):** Alle drei Bäume haben
  strukturierte Menüs mit Gruppen, Trennlinien, Icons und
  „Erweitert"-Untermenü (`SidebarSection.MenuItem`:
  icon/disabled/separator). Kopieren/Ausschneiden/Einfügen
  über eine gemeinsame Clipboard-Ablage
  (`tree/clipboardStore.ts` + `clipboardActions.ts`); Cut =
  move über die bestehenden Move-Endpunkte, Copy über neue
  rekursive `/copy`-Endpunkte (Dokumente/Assets/Objekte,
  Eltern zuerst, eindeutige Schlüssel mit `-2/-3`-Suffix,
  eigene Teilbäume und Site-Roots werden abgewiesen,
  referenzierte Assets/Objekte werden nie mitkopiert oder
 -gelöscht). Anlege-Dialoge folgen Editor: Typ/Klasse wird
  im Menü gewählt, der Dialog fragt nur noch Name — bei
  Dokumenten zusätzlich Titel (`seo_title`) und Navigation
  (`nav_name`), Schlüssel wird live als Pfad angezeigt;
  `core.NewDocument` trägt `SeoTitle`/`NavName` bis in den
  Insert. Dokumentmenü: „Startseite bearbeiten" statt „Zur
  Startseite umwandeln", wenn das Dokument schon eine
  Startseite ist, plus „Startseite entfernen" (Root wird
  geleert, Seite bleibt; die oberste Startseite `/` der
  effektiven Standard-Site ist geschützt). Folgeslice
 (Dokument-Kontextmenü wie andere Editoren, siehe Eintrag unten)
  ist enthalten. Verifiziert: komplette Go-DB-Suite
  (service/store/admin auf Throwaway-Postgres), 89
  Studio-Tests, Typecheck/Build (`index-CzYui4bN.js`);
  Live-Roundtrip auf 8080: Ordner kopieren (`-2`/`-3` mit
  Kind), Seite mit Titel/Navigation anlegen, zur
  Startseite umwandeln und wieder entfernen — alles sauber
  aufgeräumt. Commits: Studio `b0a10e2`, Core `ac308a5`
  (inkl. Submodule-Zeiger), gepusht.
- **Dokument-Kontextmenü im Editor-Stil (diese Sitzung):**
  Das Rechtsklick-Menü der Seiten folgt jetzt dem
  Referenzbild: oben die Anlage-Einträge direkt (**Neuer
  Ordner · Neue Seite (Untermenü Seite/Snippet/E-Mail) ·
  Neuer Link · Neuer Hardlink**), dann **Umbenennen, Kopieren,
  Ausschneiden, Einfügen, Veröffentlichung zurücknehmen
  (neu: `POST /documents/{id}/unpublish`), Löschen, In neuem
  Fenster öffnen**, **Erweitert**-Untermenü (**Konvertieren zu**
  (Snippet/E-Mail/Link), **Sperren** (einzeln oder *und auf
  Kinder übertragen* — neu: `SetLockedSubtree` + `subtree`-
  Flag, Rechte pro Knoten), **Als Site verwenden /
  Startseite bearbeiten**), und **Aktualisieren** ganz unten.
  Zwölf neue Schlüssel in fünf Sprachen (1232 Zeilen, DB:
  6200). Verifiziert: gofmt/vet + volle Core-Suite +
  Studio-Typecheck/136 Tests/Build grün, healthz 200.
  Commits: Studio `bc9ee5b`, Core `90c833c`.

- **Properties über die Seite speichern (diese Sitzung):** Der
  separate „Speichern“-Button in der Eigenschaften-Ansicht ist
  **entfernt**. Property-Änderungen (Anlegen/Ändern/Löschen)
  sind jetzt Teil des **Seiten-Dirty-State**: sie setzen das
  Tab-`*` und die Schließen-Warnung wie Editables, und der
  **Seiten-Save/Publish** flusht den gestageten Diff im selben
  Save mit (versioniert wie Editables — keine neue Funktion,
  die Seiten-Funktionen werden erweitert). Verdrahtung:
  `ElementExtras` meldet Dirty (`onPropertiesDirtyChange`) und
  registriert einen Flush (`propertiesSaveRef`); Document-,
  Object- und Asset-Tab setzen/flushen an ihren bestehenden
  Save-Stellen. Verifiziert: Typecheck + 136 Tests + Build
  grün, `index-BzfhIplK.js` live. Commits: Studio `c1a0c8a`,
  Core `1a439e8`.

- **Ordner als Referenz-Werte + `.Doc.Property` (diese
  Sitzung):** Ordner (Seiten-/Asset-/Objekt-Ordner) lassen sich
  jetzt in **alle** Referenz-Properties ziehen/wählen
  (`document`/`asset`/`object`) — vorher lehnte das Studio sie
  ab; im Template neu: **`.Doc.Property "key"`** gibt die
  aufgelöste Property zurück (eigene + geerbte), bei
  Ordner-Referenzen mit `IsFolder` + `Children` (ID/Key/Path/
  Type/Published) zum Durchloopen — z. B.
  `{{ range .Children }}…{{ end }}`, auch in Bricks. Resolver
  in Web + Admin-Vorschau verdrahtet, Doku in
  [docs/editables.md](docs/editables.md). Verifiziert:
  gofmt/vet + volle Core-Suite (inkl. neuem Render-Test
  `TestPropertyFolderChildren`) + Studio-Typecheck/136
  Tests/Build grün, healthz 200. Commits: Studio `e7f11a0`,
  Core `6431c1c`.

- **Notizen & Ereignisse im Editor-Stil (diese Sitzung):** Die
  Notizen-Ansicht folgt jetzt exakt den Referenzbildern:
  Kopfzeile **„Notizen & Ereignisse“ + „+ Neu“**, jede Notiz als
  aufklappbare Karte (**Titel | Autor** mit Chevron, rechts
  **Typ-Badge** (z. B. `notice`), Datum und Löschen, darunter
  der Beschreibungstext). Anlegen über ein Modal **„Neue
  Notiz“** mit **Typ** (globales StudioSelect: content, seo,
  warning, notice, event), **Titel \*** und **Beschreibung**,
  Footer Cancel/Speichern. Backend akzeptiert die
 Editor-Typen (content/seo/warning/notice + event; `note`
  bleibt als Alias gültig — kein Funktionsverlust). Acht neue
  Schlüssel in fünf Sprachen (1220 Zeilen, DB installiert:
  6140). Verifiziert: gofmt/vet + volle Core-Suite +
  Studio-Typecheck/136 Tests/Build grün, healthz 200.
  Commits: Studio `16d8d05`, Core `48364db`.

- **Startseiten-Knoten als Referenz-Quelle (diese Sitzung):**
  Der virtuelle Hauptknoten „Startseite“ im Dokumenten-Baum war
  `draggable={false}` — er konnte nicht in Einstellungsfelder
  (Properties, Link-Ziele, Bricks) gezogen werden. Jetzt ist er
  als **Drag-Quelle** aktiviert (setzt die Home-ID,
  `effectAllowed=copyMove`), **ohne** im Baum verschiebbar zu
  sein (der Hauptknoten bleibt unverrückbar; Baum-Moves von
  Home-Dokumenten lehnen die bestehenden Handler weiterhin ab).
  Echte Home-Dokumente im Baum waren schon ziehbar und werden
  von Referenzfeldern angenommen. Verifiziert: Typecheck +
  136 Tests + Build grün, `index-Dsrlehxq.js` live. Commits:
  Studio `5778881`, Core `f89709e`.

- **Reference-Drag&Drop final gefixt (diese Sitzung):** Zwei
  Ursachen, warum Baum-Drops in properties (`document`/
  `asset`/`object`) nicht übernommen wurden bzw. „Verboten“
  zeigten: (1) Der Window-Listener rief die **veraltete
  `choose`-Closure** vom Mount auf (`references`/`emit`
  eingefroren) — der Drop verpuffte; jetzt hält `chooseRef`
  immer die frischeste Closure. (2) **Effekt-Konflikt**: Bäume
  deklarierten `effectAllowed="move"`, das Feld antwortete
  `dropEffect="link"` → Browser `none` (Verboten-Zeichen trotz
  passendem Typ). Jetzt einheitlich `copyMove` (Quelle) /
  `copy` (Ziel) in allen drei Bäumen + ReferenceInput;
  `dragover` meldet in der Host-Zelle (`closest("td")`) auch bei
  Typ-Mismatch `preventDefault`, sodass der Drop sicher ankommt
  (Mismatch → Toast). Neuer Vertragstest
  `tests/reference-drop.test.tsx` (136 Tests). Verifiziert:
  Typecheck + 136 Tests + Build grün, `index-fZ74b9jw.js`
  live. Commits: Studio `a3078d8`/`75d739a`, Core
  `ba10e6f`/`7ce48e0`. Live-Klick-Test im geteilten Browser
  nicht möglich (Login ohne Session) — bitte im Studio
  gegenprüfen (Seite in `document`-Property ziehen → Chip +
  Staging-Leiste, dann Speichern).

- **Abhängigkeiten im Editor-Stil (diese Sitzung):** Die
  Abhängigkeits-Ansicht ist jetzt zweispaltig wie im
  Referenzbild: links **Benötigt** (was das Element verwendet),
  rechts **Benötigt von** (wer das Element verwendet), je als
  Tabelle **Untertyp (Icon) | Pfad | Öffnen** mit Öffnungs-Icon
  pro Zeile (Klick öffnet den Ziel-Tab; Feldname als Hinweis).
  Jede Seite paginiert unabhängig (Standard 20/Seite per
  StudioSelect „Insgesamt N Einträge · 20 / Seite“ wie im Bild).
  Leerzustände wie bisher („Noch keine Daten verfügbar.“).
  Sechs neue Schlüssel (`dependencies.subtype/path/open_column`,
  `open_element`, `total_entries`, `per_page`) in fünf Sprachen
  (1212 Zeilen, DB installiert: 6100). Verifiziert: Typecheck +
  133 Tests + Build grün, healthz 200. Commits: Studio
  `2eb2e98`, Core `9c6663e`.

- **Alle vier Zeitplan-Aktionen wie andere Editoren (diese Sitzung):**
  Das Aktions-Select kennt jetzt **Veröffentlichen ·
  Veröffentlichung aufheben · Löschen · Version
  veröffentlichen**. Backend: Konstanten `delete`/
  `publish_version`, Validierung (publish_version braucht eine
  gepinnte Version), Dispatcher (delete → Element löschen;
  publish_version → `PublishVersion` bzw. Pin als Basis),
  Migration `0056` (CHECK erweitert, live angewendet).
  Studio: Version-Spalte wird bei „Version veröffentlichen“
  Pflicht; Speichern ohne Version zeigt einen Alert statt
  zu speichern. Drei neue Schlüssel in fünf Sprachen (1206
  Zeilen, DB installiert: 6070). Verifiziert: gofmt/vet +
  volle Core-Suite + Studio-Typecheck/133 Tests/Build grün,
  healthz 200. Commits: Studio `66dfaac`, Core `f68cc34`.

- **Gespeicherte Zeitpläne editierbar (diese Sitzung):** Wie in
 Editor lassen sich gespeicherte (ausstehende) Zeitplan-
  Einträge direkt in der Tabelle anpassen — Datum & Uhrzeit
  (globaler DateTimePicker), Aktion (StudioSelect) und Version
  (StudioSelect) sind inline editierbar, Änderungen werden wie
  Properties gestaged („Geplante Aufgaben speichern“ /
  Verwerfen). Backend: `UpdateElementSchedule` (sqlc) +
  Service-`Update` + `PUT /elements/{kind}/{id}/schedules/{id}`
  (save-Recht, validiert Aktion/Zeit/Version; ausgeführte
  Einträge bleiben unveränderlich → 404, Archiv-Löschen bleibt
  erlaubt). API-Test erweitert (Update + Persistenz +
  Executed-Update 404 + Archiv-Delete weiterhin OK). Verifiziert:
  gofmt/vet + volle Core-Suite + Studio-Typecheck/133 Tests/
  Build grün, healthz/admin 200. Commits: Studio `4c1f551`,
  Core `0dafde5`.

- **Picker-Portal + zentrierter Switch (diese Sitzung):** Das
  Kalender-Popover wird jetzt per **Portal direkt an `<body>`**
  gerendert (`position: fixed`, Position aus dem Feld-Rect,
  folgt bei Scroll/Resize, klappt nach oben wenn unten kein
  Platz) — kein `overflow`-Container (Tabelle/Panel) kann es
  mehr abschneiden. Zusätzlich: Schedule-**Archiv** wie in
 Editor (Sektion „Archiviert“ + „Alle bereinigen“ unter der
  Tabelle, sichtbar bei „Alle geplant“; Backend erlaubt jetzt
  das Löschen ausgeführter Einträge) und der **Aktiv-Switch**
  ist per Flex mittig zentriert (Pill + Zelle). Verifiziert:
  Typecheck + 133 Tests + Build grün, `index-DiPt_i7v.js` live,
  healthz 200. Commits: Studio `25b282a`/`4b5ca02`, Core
  `e3bdfc3`/`955846b`.

- **DateTimePicker im Feld + Flip-Up (diese Sitzung):** Der
  Picker öffnet jetzt **aus dem Eingabefeld selbst** (Klick/
  Fokus aufs Feld, Kalender-Icon rechts *im* Feld wie bei
 Editor) — der separate Toggle-Button ist entfernt. Fehlt
  unten Platz (< 340 px bis zum Viewport-Rand), klappt das
  Popover nach **oben** auf, statt abgeschnitten zu werden
  (`.opens-up`). Gilt für alle Einsatzorte (Zeitplan,
  Objekt-Datumsfelder). Verifiziert: Typecheck + 133 Tests +
  Build grün. Commits: Studio `f04f1f6`, Core `fdeb42e`.

- **Globale Form-Elemente + Schedule-Versionen (diese Sitzung):**
  Alle Form-Elemente als globale Studio-Komponenten
  **ohne Funktionsverlust** (gleiche Props/Attribute wie nativ):
  `StudioSelect` (eigenes Dropdown mit Label+Beschreibung,
  optionaler Suche, voller Tastaturnavigation, Type-Ahead,
  hidden-input für `name`, required/disabled), `StudioInput`/
  `StudioCheckbox` (dünne Wrapper, alle Attribute durchgereicht),
 `StudioSwitch` (Editor-Toggle) und `StudioField` — plus der
  `DateTimePicker` aus der Vor-Sitzung. **Zeitplan-Versionen**
 wie im Editor-Bild: Spalte „Version“ mit StudioSelect
  (`16 | manuelkleinert` + Datum als Beschreibung, „Neueste
  Version“ = bisheriges Verhalten). Backend: Migration `0055`
  (`element_schedules.version_number` nullable), sqlc, Service-
  `Add(versionNumber)`, Dispatcher veröffentlicht die gepinnte
  Version (`PublishVersion` für Dokumente, Pin als Basis-Version
  für Objekte), NULL = bisheriges „latest“. Migration live
  angewendet, Kataloge installiert (6035 Zeilen, 1199 je
  Sprache). Verifiziert: gofmt/vet + volle Core-Suite + Studio-
  Typecheck/133 Tests/Build grün, healthz 200. Commits: Studio
  `0713248`, Core `b35d792`. Offen (Folge-Slices, ohne
  Funktionsverlust): übrige native Selects (Objektfelder,
  Property-Editoren, Toolbar-Dropdowns) sukzessive auf
  `StudioSelect` migrieren.

- **Zeitplan im Editor-Stil + globaler DateTimePicker (diese
  Sitzung):** Neue Komponente `ui/DateTimePicker.tsx` (Modi
  `date`/`datetime`, Kalender-Popover mit Monatsnavigation,
  Stunden-/Minuten-Spalten, Now/OK, Esc/Außenklick schließt) —
  **ein** Element für alle Datumsfelder: Objektfelder `date`,
  `datetime`, `daterange` (Von/Bis) und der Zeitplan nutzen ihn
  jetzt; native `<input type=date/datetime-local>` sind aus dem
  Studio entfernt (Iframe-Editable `core/date` bleibt nativ, da
  es im gerenderten Seiten-iframe lebt). Der **Zeitplan** wurde
  nach den Screenshots neu aufgebaut: Toolbar mit „+ Neu“ +
  „Geplante Aufgaben speichern“ (primär), Segment
  **Bevorstehend | Alle geplant**, Schalter **Nur aktive**
  (rechte Seite) und Tabelle **Datum & Uhrzeit | Aktion |
  Version | Aktiv | Löschen**; neue Zeilen werden gestaged
  (wie Properties) und erst per Speichern angelegt/gelöscht.
  22 neue Schlüssel (`datetime.*`, `schedule.*`) in fünf
  Sprachen (1198 Zeilen, DB installiert: 6030 Zeilen).
  Verifiziert: Typecheck + 133 Tests + Build grün, healthz 200.
  Commits: Studio `703d300`, Core `08904d4`.

- **Property-Änderungen erst beim Speichern (diese Sitzung):**
 Wie in Editor wirken Anlegen, Ändern und Löschen von
  Eigenschaften **nicht sofort**, sondern erst beim Speichern:
  `PropertyList` hält einen lokalen Entwurf (`draft` +
  `removedKeys`); Wert-/Vererbbar-Edits, Vordefinierte-Dropdown
  und „Neue benutzerdefinierte Eigenschaft“ stagen nur lokal.
  Bei offenen Änderungen erscheint eine Leiste („N Änderung(en)
  noch nicht gespeichert — Speichern übernimmt sie, Verwerfen
  stellt den Stand wieder her“) mit **Verwerfen** und
  **Speichern**; Speichern schreibt den Diff (Removes zuerst,
  dann dirty Upserts). Versehentliches Löschen ist damit
  verwerfbar. Katalogschlüssel `extras.properties_saved`/
  `extras.properties_staged_hint` in fünf Sprachen (1176 Zeilen,
  in DB installiert). Verifiziert: Typecheck + 133 Tests + Build
  grün, healthz 200. Commits: Studio `a78a134`, Core `ac1b787`.

- **Fehler als Alerts statt Inline-Text (diese Sitzung):** Alle
  Fehler in den Element-Panels (Eigenschaften/Extras, Referenz-
  Felder mit Drag&Drop/Picker, Objekt-/Dokument-/Asset-Tab)
  erscheinen jetzt als **Toast-Alert** (`pushErrorToast`: Titel +
  optional Detailzeile, 8 s sichtbar, wird ins Fehlerprotokoll
  gespiegelt) statt als roter Inline-Text im Panel. Inline bleibt
  nur der Feld-Hinweis für defekte gespeicherte Relationen
  (`parseError`). Betroffen: `ElementExtras`, `ReferenceInput`,
  `ObjectTab`, `DocumentTab`, `AssetTab`. Verifiziert: Typecheck
  + 133 Tests + Build grün, `index-B_i3UB2O.js` live. Commits:
  Studio `a774456`, Core `76d7fd6`.

- **Einheitliche Panel-Abstände (diese Sitzung):** Alle
  Einstellungs-Panels im Dokumenten-Tab (Eigenschaften, Versionen,
  Abhängigkeiten, Zeitplan, Notizen, Tags, Workflow) teilen jetzt
  denselben seitlichen Innenabstand (`--tonkago-space-3` links +
  rechts an `.document-panel-content > :not(edit/preview)`).
  Vorschau und Bearbeiten bleiben randlos (full-bleed, wie
  gefordert). `ElementExtras` controlled ohne Doppel-Abstand,
  Versionen-Padding auf vertikal reduziert (Inset kommt vom
  Panel). Verifiziert: Typecheck + 133 Tests + Build grün,
  `index-DFa5aUyg.js` live. Commits: Studio `85564b0`, Core
  `cbc415b`.

- **Neues Property-Formular schlank + Kataloge in DB installiert
  (diese Sitzung):** Das Formular hinter „Neue benutzerdefinierte
  Eigenschaft“ zeigt jetzt nur **Schlüssel + Typ** (+ ✓/✕) — Wert
 und Vererbbar werden in der Tabelle gesetzt (wie andere Editoren); neue
  Zeilen entstehen leer (`data: ""`, `inheritable: false`).
 cell-wide Drag&Drop in `ReferenceInput` (Delegation auf die
  Host-Zelle) ist im selben Commit. **Übersetzungen:** Die neuen
  Schlüssel fehlten in `studio_translations` (DB) — die CSVs allein
  genügen nicht. Binary neu gebaut (CSV-Embed) und
  `tonkago translations install --overwrite` im Container
  ausgeführt: 5910 Zeilen, alle 10 neuen Schlüssel in 5 Sprachen
  vorhanden (1174+ je Sprache). Verifiziert: Typecheck + 133
  Tests + Build grün, healthz 200. Commits: Studio `7fd61b4`,
  Core `f37cc3e`.

- **Eigenschaften-Ansicht exakt nach Editor-Bild (diese Sitzung):**
  Toolbar über den Tabellen: Segmentsteuerung **Bearbeitbare
  Eigenschaften | Alle Eigenschaften** (filtert geerbte Zeilen
  aus/ein), Dropdown **Vordefinierte Eigenschaften** (fügt die
  Definition direkt hinzu), Button **Neue benutzerdefinierte
  Eigenschaft**, der sich an gleicher Stelle in ein Formular
  (Schlüssel + Typ + Wert + Vererbbar, ✓/✕) verwandelt. Tabellen-
  Spalten exakt wie im Bild: **Typ (Icon) | Schlüssel | Name |
  Beschreibung | Wert | Vererbbar | Aktionen**; Name/Beschreibung
  kommen aus der Vordefinierten-Definition (`definitionByKey`),
  geerbte Referenzwerte als Pfad-Chips (blau hinterlegt, wie
  `/background/DSC_4349.jpg`), bool als Ja/Nein. Footer-Picker +
  Draft-Zeile entfernt (in der Toolbar aufgegangen). Neue
  Schlüssel `extras.properties_view`/`_editable`/`_all`,
  `extras.predefined_properties`, `extras.new_custom_property`
  in fünf Sprachen (1174 Zeilen). Verifiziert: Typecheck + 133
  Tests + Build grün, `index-Brxs79qU.js` live. Commits: Studio
  `e0d02e6`, Core `74cc8d7`.

- **Eigenschaften: volle Breite + Zellen-Drag&Drop (diese
  Sitzung):** `.extras-properties` hatte `max-width: 60rem` —
  jetzt volle Breite (`max-width: none; width: 100%`). Drag&Drop
  in `document`-Properties (`test_123` auf Dokument 1): Der
  Drop-Handler hing nur am kleinen Feld (`ReferenceInput`-div);
  jetzt wird zusätzlich von der **host-Zelle** (`closest("td")`)
  delegiert — Loslassen irgendwo in der Zelle funktioniert,
  mit `is-drag-over`-Highlight und klarer Ablehnungs-Meldung
  bei falscher Elementart. Ordner-Drops werden weiterhin
  bewusst abgelehnt (`document_folder_unavailable`, wie in
 Editor nur Dokumente als Referenz). Verifiziert: Typecheck +
  133 Tests + Build grün, `index-0uj_IcxC.js` live. Commits:
  Studio `ad99e4b`, Core `ec05d5b`.

- **Property-Vererbung vom Site-Root + Grid-Feinschliff (diese
  Sitzung):** Ursache, warum die Einstellungen von Dokument 1
  (`/`, `test_prop=hallo`, `navigation_home_point`, beide
  vererbbar) auf Unter-Seiten fehlten: Die Ancestors-Kette folgte
  nur `parent_id`; `/produkt` (62) und `/bestellung` (63) sind
  Top-Level ohne Elternkette. Jetzt wird der **Site-Root**
  (`sites.root_document_id`, Site 1 → Dokument 1) als letzter
  Anker angehängt (`Documents.SiteRoot` im Store, `Ancestors` in
  `elements.go`); nähere Vorfahren gewinnen weiterhin. Zudem
  Grid-Feinschliff nach Screenshot: Überschrift „Eigenschaften“
  über der eigenen Tabelle, sichtbarer Typ-Kopf (Icon-Spalte),
  großzügigeres Zeilen-Padding + Hover-Zeilenton. Verifiziert:
  gofmt/vet grün, Service-Tests grün (DB-Tests übersprungen ohne
  Throwaway-DB), Studio-Typecheck/133 Tests/Build grün, Instanz
  neu gestartet (healthz/admin 200), Site-Root per SQL bestätigt
  (Site 1 → `/`). Commits: Core `ac69094`, Studio `8b3606a`.

- **Eigenschaften-Ansicht im Editor-Stil poliert (diese Sitzung):**
  `PropertiesTable` (Element-Modus) trennt jetzt wie im
  Referenz-Screenshot **eigene** und **geerbte** Eigenschaften in
  zwei Tabellen mit Überschriften („Eigenschaften“ /
  „Geerbte Eigenschaften“); die Typ-Spalte zeigt **Icons**
  (`propertyTypeIcon`: Text/Zahl/Ja-Nein/Auswahl/Dokument/Asset/
  Objekt) statt Text-Badges, mit übersetztem Label im Tooltip.
  Inline-Editoren sind im Ruhezustand rahmenlos und bekommen erst
 bei Hover/Fokus einen Rahmen (Editor-Anmutung, ruhigere
  Tabelle); geerbte Zeilen bleiben schreibgeschützt mit
  Herkunfts-Pfad und Häkchen in der Vererbbar-Spalte. Neue
  Schlüssel `extras.inherited_properties`/`extras.properties_own`
  in fünf Sprachen (1169 Zeilen). Verifiziert: Typecheck + 133
  Tests + Build grün, `index-PMcM3XLq.js` live. Commits: Studio
  `acce1c5`, Core `6b33b92`.

- **Seiten-Ordner: Übersicht (Kinder) + Eigenschaften wie andere Editoren
 (diese Sitzung):** Nach Vorbild des Editor-Screenshots
  (Eigenschaften-Tabs mit eigenen/geerbten Properties,
  `hidden_nav`/`background`-Beispiele): Dokument-Ordner zeigen im
  Panel „Bearbeiten“ jetzt die **Kinder-Übersicht**
  (`DocumentFolderView`: direkte Unterdokumente als Tabelle mit
  Icon, Schlüssel+Pfad, Typ, Veröffentlicht, Geändert; Ordner
  zuerst; Klick öffnet das Kind). Die Eigenschaften-Ansicht
  (`ElementExtras`/`PropertiesTable`: eigene + geerbte Zeilen,
  Vordefinierte-Picker, Inline-Bearbeitung, Vererbbar-Schalter)
  war für Ordner bereits verdrahtet und wird unverändert genutzt.
 Neue Katalogschlüssel `documents.folder_children`/\n `documents.type_column`/`documents.folder_empty` in fünf\n Sprachen (1167 Zeilen). Die Referenzinstanz localhost:8081 ist\n aus dem Sandbox-APIsichtbar blockiert; geprüft wurde der\n Screenshot + der lokale Editor-Checkout\n (`/var/www/landscapehunter.ch-2026-studio`). Verifiziert:\n Typecheck + 133 Studio-Tests + Build grün, neuer Build\n (`index-Cdtux6RC.js`) live. Commits: Studio `6b9f2b9`, Core\n `629e1fe`.\n\n- **Objekt-Ordner öffnen als Grid + alle Grid-Spalten sortierbar
  (diese Sitzung):** `/admin/objects/<folderId>` zeigte bisher das
  leere Objekt-Formular (Ordner haben keine Klasse). Jetzt rendert
  der ObjectTab für `type=folder` das **eingebettete,\n  parent-gescopte Grid** (`ObjectGridTab` mit `folderId`-Prop +
  `embedded`, Backend-Filter `parent` → `ParentPath` existierte
  bereits inkl. Test). Panels Eigenschaften/Tags/Notizen/\n  Abhängigkeiten/Zeitplan/Workflow bleiben nutzbar, „Versionen\"\n  zeigt einen Hinweis. Zusätzlich **Sortierung für alle\n  Spalten**: Pfad, Klasse und Veröffentlicht sind jetzt klickbare\n  Header (Backend: `class` → `class_key`, `published` →\n  `o.published`; Template-Listing akzeptiert `created_at`/\n  `updated_at`/`published` paritätisch). Spalte Pfad wurde ins\n  Grid aufgenommen. Zwei neue Katalogschlüssel\n  (`objects.path_column`, `objects.folder_no_versions`) in allen\n  fünf Sprachen (1164 Zeilen). Verifiziert: gofmt/vet grün,\n  Studio-Typecheck + 133 Tests + Build grün, Instanz mit neuem\n  Binary/Build (`index-CNYhUzs6.js`) healthz/admin 200, Grid-\n  Guard 401 ohne Session. Commits: Core `c37b557`, Studio\n  `3549d20`.

- **Video-Poster: Auto-Render im Hintergrund + Studio-Vorschau
  (diese Sitzung):** Ursache, warum
  `/Demo Gallery/test video/16828739_2160_3840_60fps.mp4` (Asset 35)
  kein Vorschau-Bild zeigte: `video_renditions` war leer — das
  Rendern wurde nie angestoßen (nur manueller POST). Jetzt:
  `OpenPoster`/`OpenRendition` lösen bei fehlender/fehlerhafter
  Rendition automatisch das Hintergrund-Rendern aus
  (`ensureQueued`/`enqueueAuto`, Dedup über Queue + DB-Status,
  `done`-Varianten werden nie zurückgesetzt; der öffentliche
  `/video-thumb`-Endpunkt triggert bewusst NICHT). Studio:
  `VideoAssetThumb` pollt den Poster-Endpunkt (404 = rendert noch),
  Asset-Grid + Asset-Tab zeigen Poster für Videos (erste
  Video-Config). Bild-Thumbnails bleiben synchron im Request
  (gecacht, Semaphor-Gate in `asset_thumbnails.go`) — getrennt
  beantwortet: **Bilder = synchron gecacht, Videos = Hintergrund**
  (große Videos blockieren nie einen Request). Verifiziert:
  Service-Tests (Auto-Enqueue, kein Enqueue bei done, done-Schutz)
  + volle `test.sh`-Suite + Studio-Typecheck/133 Tests/Build grün;
  `ffmpeg`/`ffprobe` im Container geprüft (Frame-Extraktion ok).
  Commits: Core `86a168f`, Studio `cd70ab2`. Live-Poster für
  Asset 35 entsteht beim nächsten Studio-Grid-Aufruf automatisch
  (Admin-Login im Terminal nicht verfügbar — kein Passwort-Reset
  durchgeführt).

- **Bundles im Skeleton deaktiviert (diese Sitzung):** Nach dem
  Speichern/Pushen aller Repos die Bundles im Skeleton-Binary
  deaktiviert: keine `WithBundle`-Registrierungen und keine
  Shop-Seiten-Controller mehr in
  [cmd/tonkago/main.go](/var/www/skeleton/cmd/tonkago/main.go),
  `replace`-Direktiven + Bundle-Requirements aus dem Skeleton-`go.mod`
  entfernt (Skeleton `c02adf7`, gepusht). Die Bundle-Repos
  (TonkaGoShop/TonkaGoNewsletter/TonkaGoAI auf GitHub) sind die
  Quelle; die lokalen Ordner `/var/www/TonkaGo*` bleiben vorerst
  als Entwicklungs-Checkouts liegen (nicht mehr verdrahtet).
  Projekt-Binary neu gebaut, Dev-Instanz auf 8080 neu gestartet:
  healthz 200, `/plugins` antwortet 401 ohne Session (Guard aktiv) —
  die Instanz läuft jetzt ohne Shop/Newsletter/AI. **Wichtig:**
  Gebaut wird auf `bin/tonkago` im Core-Repo (Mount auf
  `/app/tonkago`, siehe `docker-compose.local-build.yml`) — ein
  Build nach `skeleton/cmd/tonkago/tonkago` wird von der Instanz
  NICHT verwendet (dort lief weiter das alte Binary mit Bundles,
  bis der Build auf `bin/tonkago` korrigiert + Container
  `--force-recreate` gestartet wurde; verifiziert per
  Strings-Check: keine TonkaGoShop/Newsletter/AI im Binary). Verifiziert:
  Skeleton build/vet/tests grün. Offen (Entscheidung des
  Benutzers): lokale Bundle-Ordner löschen oder behalten.

- **Alles in die korrekten Repos gespeichert + gepusht (diese
  Sitzung):** Uncommittete Arbeiten waren in Core, Studio und
  Newsletter verstreut; dazu lagen in allen sechs TonkaGo-
  Repos lokale Commits ohne Push. Jetzt: Studio `fd7b9b8`
  (SDK Editor-/WYSIWYG-Aktionen + Same-Origin-Modul-Guard),
  `d9d5d04` (geteilter `ElementIdJump` mit Kopier-Menü),
  `c619357` (Admin-Thumbnail-Endpunkt in Grid/Selektor),
  `32dd31b` (Übersetzungs-Grid mit Inline-Bearbeitung); Core
  `fa5db26` (deklarative Bundle-Integration
  `tonkago.Integration` + [docs/bundle-integration.md](docs/bundle-integration.md)),
  `36d12a2` (host.docker.internal für lokales Colibri),
  `7e35ea9` (Studio-Submodul-Bump); Skeleton `d84369f`/`625c116`
  (.gitignore: lokale Binary + reparierte Zeilen). Verifiziert
  vor dem Commit: Core gofmt/vet/Integration-Tests grün, Studio
  Typecheck + 133 Tests grün. Alle Repos synchron zu GitHub
  (Core/Studio/Shop/AI/Bricks/Skeleton/Newsletter), Arbeits-
  bäume sauber. Die 34-MB-Skeleton-Binary `cmd/tonkago/tonkago`
  bleibt als Build-Artefakt lokal und ist jetzt gitignored.
  Hinweis: [TonkaGoStudio](/var/www/TonkaGoStudio) ist ein
  veralteter Klon (86 hinter origin/main) — aktuell ist das
  Submodul [studio/](/var/www/tonkago/studio). Das
  Newsletter-Skript-Exec-Bit wird unter Windows/UNC als
  Modus-Änderung angezeigt (Linux: sauber); `core.fileMode=false`
  lokal gesetzt.

- **Studio-Crash (React #185) behoben + n8n-Automatisierungen
  gehärtet (diese Sitzung):** `ObjectTab`/`DocumentMoreMenu`
  filterten im zustand-Selektor (`state.editorActions.filter(...)`)
  — neues Array bei jedem Zugriff = Endlos-Render, Editoren
  blitzten nur auf. Jetzt stabiles Array selektieren + `useMemo`
  (Studio `a06a509`). Im Browser live verifiziert (Objekt 49 +
  Dokument 62 laden fehlerfrei, auch mit AI-Bundle). Neu: n8n-
  Steps für Objekte/Seiten/HTTP/Webhook im TonkaGoAI-Bundle
  (AI `5756cd8`, Core-Host `84fd9f9`/`150f2b4`) — nur Admin bzw.
  Rolle `ai.manage`; User-/Login-/Passwort-/Rollen-Schritte sind
  strikt verboten (Erstellungs-Blockliste + Laufzeit-Guard,
  Unit-Tests). Webhook ist die einzige öffentliche Route:
  `POST /b/ai/webhook/{token}`, Token ≥32 Zeichen.

  Separate Einstellungsseite für Video-Ausspielungen (Studio,
  weniger Optionen als Bilder: Breite/Höhe, Modus
  fit/focus/stretch, Ausgabeformat MP4/WebM/Auto,
  Vorschaubild-Format + Zeitpunkt, Qualität, High-Res,
  responsive Varianten je Media-Query für
  Mobil/Tablet/Desktop). Das Video wird **im Hintergrund**
  transkodiert (jobs.Manager, lokaler Worker als Fallback —
  große Videos blockieren nie einen Request); je Ausspielung
  liegen transkodiertes Video + Poster-Frame im Storage,
  Status (`queued/rendering/done/error`) in
  `video_renditions` (Migrationen `0053`/`0054`). Auslieferung
  geschützt über die Admin-API und öffentlich über
  `/video-thumb/{config}/{asset}` mit derselben
  Public-Reference-Regel wie Bild-Thumbnails; Template-Helper
  `.Doc.Asset.VideoThumbnail` rendert responsives
  `<video>` mit `<source media=…>` + Poster (Fallback auf das
  Original, solange nicht gerendert). `ffmpeg`/`ffprobe` sind
  Voraussetzung (Runtime-Image enthält ffmpeg). KI bleibt im
  **TonkaGoAI-Bundle** gebündelt: **ein** Eintrag „KI“ unter
  Einstellungen/Erweiterungen; alle Funktionen (Übersicht,
  Anbieter, Übersetzung, Seitenbau, Seitenprüfung,
  Automatisierungen) als Tab-Leiste **innerhalb** der Bundle-
  Seite wie Shop/Newsletter — nicht als einzelne Menüzeilen
  (AI-Commit `35284b3`; live per `/plugins` + generiertem
  Studio-Modul verifiziert).
  Verifiziert: komplette DB-Suite EXIT 0 (inkl. neuem
  Store-Roundtrip + Legacy-Zähler 22), Service-/Render-Tests,
  Lint 0 neue Befunde (1 vorbestehend in
  `field_language.go`), 133 Studio-Tests + Typecheck/Build,
  AI-Bundle-Tests grün. Commits: Core `2bc0aac`, `f227805`,
  `abd8f7b`; Studio `45c2d11`.

- **Shop-Bestellungen als aufklappbare Warenkorb-Gruppen
  (diese Sitzung):** Die Bestellliste im Shop-Admin ist keine
  flache Tabelle mehr, sondern eine Gruppe pro Bestellung
  (aufklappbar, Ein/Aus-Zustand pro Bestellung gemerkt): Kopf
  mit Bestellschlüssel, Kunde, Hauptposition bzw.
  Positionszahl, Status-Badge, Gesamtbetrag und Eingangsdatum;
  aufgeklappt die eingefrorenen `cart_items` als
  Positionen-Tabelle (Titel, Menge, Stückpreis, Betrag,
  Rabatt-Hinweis, Versandzeile, Gesamt). Der Bearbeitungs-
  Dialog zeigt dieselbe Tabelle statt des bisherigen
  Einzeilers `Positionen: a ×2 = …, b ×1 = …` (der lief bei
  Mehrprodukt-Bestellungen unlesbar über). `orderPositions()`
  normalisiert den Snapshot und fällt für Altbestaende ohne
  `cart_items` auf die Einzelprodukt-Felder zurück. Live
  verifiziert: Zwei-Produkt-Checkout (Bohne-250g + E2E-Bohne)
  erzeugt eine Bestellung mit 2 Positionen; die Gruppe rendert
  beide. Suche trifft jetzt auch Positionstitel.

- **Shop-Sichtbarkeit (Stufe 4) fertig + additive Klassenfelder
  bei Vererbung (diese Sitzung):** `shop_product` trägt
  `countries` + `visible_target/customer_email/group`,
  `shop_payment` trägt `countries` (Rechnung nur CH & Co.).
  `productVisibleFor` filtert Katalog, Produktdetail
  (`?country=`), Related (beide Wege), Mietseite und das
  Checkout-Repricing mit Zielland; Zahlungsarten filtern per
  `availableForCountry` gegen das Checkout-Zielland. Live
  verifiziert (CH-only-Probe: Katalog/Detail anonym + DE
  versteckt, CH sichtbar, danach gelöscht). Core-Lockerung
  dazu: rein additive Feld-Änderungen (neue Felder/Layout) sind
  bei Klassen mit vererbenden Objekten erlaubt
  (`fieldsTouchExisting` in `internal/service/classes.go`) —
  Änderungen an bestehenden Feldern und das Abschalten der
  Vererbung bleiben gesperrt. Shop-Admin: Länder-Feld im
  Zahlungsarten-Dialog, Sichtbarkeits-Spalte in der
  Produktliste. Hinweis: parallele AI-Arbeit
  (`TonkaGoAI/actions_api.go` u. a.) bricht weiterhin den
  Skeleton-Build; sie liegt gestasht + in
  `/tmp/ai-quarantine` und wurde für diesen Rollout
  zurückgestellt (Instanz läuft mit dem Build ohne sie).

- **Pflichtfelder erst beim Veröffentlichen + Feldtypen-Template-Check
  + Shop-Warenkorb-Icon (diese Sitzung):** Objekt-Entwürfe dürfen
  unvollständig sein — `required`, Pflichtsprachen und
  Feldsammlungs-Pflichten greifen nur beim Publish (`KindPublish`);
  Form/Typ/Optionen werden auch im Entwurf validiert
  (`ValidateDraftObjectData`/`ValidateDraftInheritedObjectData`,
  ARCHITECTURE §5.2/§7). Live verifiziert am `shop_customer`
  (Anlegen `{}` → 201 unveröffentlicht, Publish → 400
  `address/email/name: required`, ungültiges E-Mail-Format im
  Entwurf weiter 400). Alle 32 Feldtypen + lokale Varianten +
  `tpl_probe_coll` per Template-Probedokument (zwei veröffentlichte
  Objekte) im Render nachgewiesen: Listen loopen (`range`), Maps
  über `.from/.to` bzw. `.value/.unit`, lokalisierte Werte über
  `.Localized` (mit `with`-Guard gegen leere Werte), Sammlungen
  genestet. Null-Werte: `language` normalisiert auf Kleinschreibung
  (`de_CH` → `de_ch`), WYSIWYG wird im Template escaped (bewusst).
  Probe danach vollständig gelöscht (Objekte 1023/1024, Dok. 274,
  Klasse 41, Sammlung, Template-Datei). Studio-Kataloge auf 1134
  Schlüssel/Sprache vereinheitlicht (en/de/fr/it/es vollständig,
  keine leeren Werte; fremdes kaputtes `wysiwyg.bundle_action_failed`
  mit Mojibake entfernt). Shop-Icon auf `shopping_cart`
  (Manifest + Icon-Subset-Skript); live in `/plugins` sichtbar,
  Shop-E2E grün. Commits: Core `930ac7a` (Pflichtlogik + ARCH),
  `ac147f5` (Kataloge), Shop `37b9e44` (Icon). Hinweis: parallele
  Arbeit im Tree (Bundle-Integration/AI/WYSIWYG-Aktionen) ist nicht
  Teil dieser Commits und bricht aktuell den Skeleton-Build
  (`TonkaGoAI/actions_api.go`: `a.bundle.Host`, `documentEditable`)
  — die laufende Instanz nutzt das vorher gebaute Binary.

- **Sicherheitsausbau: Passwort-Policy, OIDC, E-Mail-2FA, Passkeys
  (diese Sitzung):** Audit des Ist-Zustands (Argon2id/Dummy-Hash/
  Rate-Limiter/gehashte Sessions/Password-Stamp/CSRF waren bereits
  stark; Lücken: nur „mind. 8 Zeichen“, kein OIDC/2FA). Neu:
  zentrale `service.DefaultPasswordPolicy` (≥12 Zeichen, ≥3
  Zeichenklassen, Common-Liste inkl. Padding, keine
  Benutzername-/E-Mail-Tokens; an allen Pfaden Create/Reset/
  ChangeOwn/CLI); Migration `0049_security_auth.sql`
  (`auth_identities`, `passkeys`, `login_challenges`,
  `users.twofa_email_enabled`/`password_login_disabled`).
  OIDC (`coreos/go-oidc`, Authorization Code + PKCE, State/Nome im
  HttpOnly-Cookie): Link per Subject, JIT nur über verifizierte
  E-Mail (provisionierte SSO-Konten mit deaktiviertem Passwort-Login),
  `TONKAGO_OIDC_*`; Passwort-Login global per
  `TONKAGO_PASSWORD_LOGIN_DISABLED` abschaltbar. E-Mail-OTP als
  zweiter Faktor (10-stelliger Code, nur SHA-256-Hash gespeichert,
  10 min TTL, 5 Versuche, Single-use; Versand über `SendPlain` mit
  Debug-Redirect + Mail-Log) und WebAuthn-Passkeys (`go-webauthn`:
  Registrierung/Login passwortlos oder als 2. Faktor; RP-ID muss
  Domain sein — IP wird von der Spec abgelehnt und deaktiviert
  Passkeys lokal mit Warnung). Login-State-Machine: verifizierter
  erster Faktor parkt nur `pending_user_id` in der unauthentifizierten
  Session (`apiUser` bleibt geschlossen); Either-Factor-Policy
  (E-Mail-Code ODER Passkey genügt). Studio: LoginView mit
  2FA-Schritt + OIDC-/Passkey-Buttons aus `/auth/login-options`,
  Profil-Sicherheit (Passkey-Verwaltung, E-Mail-2FA-Schalter,
  Policy-Hinweis), 17 neue Katalogschlüssel in fünf Sprachen.
  Bundles geprüft: keine Core-Interna-Imports, Manifest-Rechte
  unverändert, keine neue unauthentifizierte Fläche;
  `go mod tidy` in allen drei Bundle-Modulen für die neuen
  Core-Abhängigkeiten. Verifiziert: Policy-/OTP-Unit-Tests,
  komplette DB-Suite EXIT 0 (inkl. umgestellter Test-Passwörter und
  Legacy-Zähler 17), Lint 0, 93 Studio-Tests + Typecheck/Build
  (`index-x6NJcAHu.js` live); live auf 8080: Migration 49,
  Login-Optionen, E-Mail-2FA-Toggle an/aus, OIDC/Passkey sauber
  deaktiviert ohne Konfiguration. Doku: [docs/deployment.md]
  (Abschnitt „Authentication“ + ENV-Tabelle), ARCHITECTURE.md §13,
  docs/bundles.md (Sicherheitsabsatz).

- **Passwort-Stärke mit Live-Meter (diese Sitzung):** Policy
  geschärft: Sonderzeichen Pflicht, Mustererkennung (Sequenzen
  `123456$abcd`, `abcd…`, Wiederholungen `aaaa`/`abcabc`,
  Tastaturläufe `qwertz`) → `too_patterned`, zentrale
  `AssessPasswordStrength` (Score 0–4, Ablehnung <2) als eine
  Quelle für Server + Studio; Policy-Werte über
  `password_policy` in `/auth/login-options` ans Studio gespiegelt.
  Studio: `PasswordStrengthMeter` (Balken + Checkliste) im Profil-
  Passwortwechsel und bei Create/Reset in der Benutzerverwaltung,
  `assessPassword`-Mirror (identische Regeln, eigener Test),
  11 neue Katalogschlüssel × 5 Sprachen. Verifiziert: Go-Policy-
  Tests (inkl. `123456$abcd!` → patterned), Studio-Tests 97/97,
  DB-Suite EXIT 0 mit geschärfter Policy, Lint 0; live auf 8080
  (`password_policy` in login-options). Homepage-Trennung in der
  Dev-DB: Standard-Site fest auf Dokument 1 (Pfad `/`, eigenständig
  auf oberster Ebene, Display-Key `start`); `/home` (Site 2,
  homedemo.ch) davon getrennt; `/enroot`-Restore (270) unpubliziert.

- **Bundle-Bricks im Binary + Projekt-Override (diese Sitzung):**
  Bundles können ihre Area-Bricks jetzt im kompilierten Binary
  ausliefern (`bundle.BrickProvider` → `Bricks() BrickSource`, FS mit
  `<key>/brick.json` + `render.html` + deklarierte CSS/JS). Der
  Loader (`LoadAreaBricks(dir, sources...)`) lädt zuerst die
  Bundle-Quellen, dann das Projektverzeichnis `TONKAGO_BRICKS_DIR` —
  ein Disk-Ordner mit demselben Schlüssel **überschreibt** den
  Bundle-Brick vollständig (Log: „brick type overridden by a later
  source“); Reload des Studios behält die Quellen. `/brick-assets`
  liefert CSS/JS zuerst von Disk, dann aus der Bundle-Herkunft
  (`Registry.BrickAsset`). Umgezogen: Shop-Bricks
  (`shop-product-list`, `shop-cart`, `shop-add-to-cart`,
  byte-identisch aus dem Bricks-Submodule kopiert; altes Manifest mit
  `product-list/cart/checkout/add-to-cart` korrigiert) nach
  `TonkaGoShop/bricks/`; neuer `newsletter-signup`-Brick im
  Newsletter-Bundle (war nur deklariert, existierte nicht:
  Formular mit E-Mail + Consent, POST auf die Seite, Controller des
  Projekts bleibt zuständig); Demo-Referenz `demo-quote` im
  Skeleton-Demobundle. Die TonkaGoBricks-Starter (image, headline,
  richtext, link, gallery, wysiwyg) bleiben Disk-Erweiterungen;
  ihre Shop-Ordner im Mount sind jetzt nur noch Overrides.
  Verifiziert: Core-Loader-Tests (Bundle-Laden, Disk-Override,
  BrickAsset-Fallback, Reload), Bundle-Tests (Shop/Newsletter/Demo),
  komplette DB-Suite EXIT 0, Lint 0; live auf 8080: ohne die
  Disk-Shop-Ordner bleiben alle 5 Bundle-Bricks in der
  Bricks-API (11 Typen), mit Disk-Ordner gewinnt das
  Disk-Feld (`override_probe_field` erschien und verschwand nach
  Revert). Nebenbefund repariert: `store.NewAssets` bekam den
  Pool nicht (Reorder/MoveAsset panickten mit nil-Pool) — jetzt
  `NewAssets(pool, queries)` wie Documents/Objects, alle 32
  Aufrufer umgestellt; der DB-Test `TestAssetReorderSortsChildren`
  hatte deshalb nie gelaufen. Doku: `docs/bundles.md`
  (Abschnitt „Bundle-Bricks“), `ARCHITECTURE.md`-Matrix.

- **Rail-Anheftung pro Profil (diese Sitzung):** Funktionen der
  Verwaltung und Plugins/Module lassen sich per Rechtsklick im
  Verwaltungs-Menü „An Sidebar anheften“; die linke Icon-Rail zeigt
  dann nur die angehefteten Einträge in der gespeicherten
  Reihenfolge. In der Rail selbst: Ziehen zum Umsortieren,
  Rechtsklick mit Nach oben/Nach unten/„Von Sidebar lösen“. Die
  Liste wird pro Benutzer im Profil gespeichert (`rail_pinned`,
  JSONB, Migration `0047_rail_pinned.sql`, `PUT /auth/me/rail` mit
  Schlüssel-Validierung + Selbstrecht, max. 64 Einträge); sie wird
  über `auth/me`/Login als `rail_pinned` + `permissions` an das
  Studio geliefert. Sichtbarkeit folgt den Rechten doppelt:
  serverseitig filtert `/plugins` bereits nach Manifest-Rechten,
  die Verwaltungs-Einträge nach der Permission des Benutzers
  (`hasPermission` im Auth-Store) – Angepinntes ohne Recht wird
  nicht angezeigt, aber auch nicht gelöscht. Store:
  `studio/railPins.ts`, Rail: `PluginRail.tsx` (+
  `adminRailItems`), Menü: `AdminNavigationMenu.tsx`. Pin-Schlüssel
  sind verwaltungs- und rail-seitig identisch
  (`plugin:<key>:<itemKey>`, Fallback `plugin:<key>`,
  `module:<moduleId>`, `admin:<kind>` – vorher schrieb das Menü
  kürzere Schlüssel, sodass Plugin-Pins nie in der Rail ankamen);
  jeder Navigationseintrag ist pinnbar (das alte
  `sidebar: true`-Manifest-Flag gated die Rail nicht mehr).
  Verifiziert:
  93 Studio-Tests (inkl. `railPins.test.ts`), Typecheck, Build
  (`index-THDjwUe5.js` live auf 8080), komplette DB-Suite inkl.
  Migration.

- **Editables an Editor angeglichen (diese Sitzung):** Feldname-Labels
  und Umrandungen erscheinen im Ruhezustand nur noch bei
  Hover/Fokus (dezent grau statt pink) – im Iframe-Editor wie in der
  Vorschau (`DocumentTab.PreviewFrame`); Inline-Text steht ohne
  Kasten in der Seitentypografie. Der Auge-Schalter („Editables
  anzeigen“, unten in der Dokument-Sidebar) umrandet bei aktivem
  Zustand dagegen alle Editables gestrichelt und zeigt ihre Namen
  (vorher blieb die Outline auch aktiv transparent, das Auge wirkte
  wirkungslos). Das Auswahlfenster (`ElementSelector`) ist das
  globale Suchfenster für Seiten, Assets und Objekte: eine Tabelle
  mit Vorschau-Thumbnails/-Icons, Name, Typ-Badge und Pfad, Suche,
  Typ-Select und Pagination – angetrieben von den Grid-Endpunkten
  (`/assets/grid`, `/objects/grid`, neu `/documents/grid` mit
  sqlc-Queries `SearchDocumentGrid`/`CountDocumentGrid`,
  Service-`Grid` mit Rechtefilter wie beim Asset-Grid); der Baum
  bleibt als Navigation darunter. Die Typ-Filter je Editable sind
  fest gesetzt und werden vom Typ-Select nie aufgeweicht:
  Video-Editable nur `video`, Bild-Editable nur `image`,
  PDF-Editable nur `document`, Snippet-Editable nur `snippet`,
  Link-Ziel (Dokumente) nur `page`/`link` – bei genau einem erlaubten
  Typ ist der Select gesperrt und zeigt nur diese Option
  (`selector.fixed_type_hint`); die Auswahl-Validierung (Typ,
  Ordner, Rechte) greift beim Übernehmen unverändert. Bild/Video/PDF sind helle gestrichelte
  Drop-Zonen mit Icon + Text („Hochladen, hinzufügen oder Bild
  direkt hier ablegen“, „Klicken, um ein Video hinzuzufügen“,
  „Dokument-Asset hier ablegen“) und •••-Menü oben rechts
  (Suche/Upload/Crop/Marker/Öffnen/Im Baum/Leeren wie bisher);
  Klick und Drag-and-Drop aus dem Asset-Baum füllen das Feld. Ein
  leeres Video zeigt keinen leeren Player, erst mit gesetztem Video
  erscheint der Player mit Standbild (`preload="metadata"`).
  Snippet („Snippet hier ablegen“) und Renderlet („Element hier
  ablegen“) nutzen dieselbe Zone und nehmen Elemente per
  Drag-and-Drop aus den Bäumen entgegen (Snippet nur
  Snippet-Dokumente als `document_id`; Renderlet Dokumente und
  Objekte, Ordner abgewiesen – Validierung wie die Auswahl).
  Das Bildmenü bietet Zuschneiden sowie Marker/Hotspots als
  Dialoge mit Vorschau (Ziehen/Zeichnen, Name/Titel/Link,
  Übernehmen speichert `crop`/`hotspots`/`marker`), Öffnen und
  „Im Baum“ (wechselt die Sidebar in den Asset-Baum via
  `tonkago:show-section`, klappt den Pfad auf und hebt das Asset
  hervor – vorher lief das Event ins Leere, weil der Asset-Baum
  verborgen war). Die Dialoge wurden anschließend noch einmal
  gehärtet (Pointer-Capture-Fehler darf die Platzierung nicht
  abbrechen; Menü-Klicks werden vom Outside-Click-Handler nicht
  verschluckt) und um Klick-Assertions im Browser-Harness
  (`editables-browser.html`) ergänzt. Link-Editables nehmen Dokumente/
  Assets per Drag-and-Drop aus den Bäumen entgegen (gleiche interne
  URL + Validierung wie die Auswahl: `/_tonkago/document/<id>` bzw.
  `/asset/<id>`); `https://`-Eingabe im Link-Modal bleibt
  unverändert, übrige Drop-Handler sind unberührt. Backend:
  Bild-Platzhalter auf dieselbe Zonengestalt umgestellt
 (`image_placeholder` mit Icon + Editor-Text). Die `core/*`-Widgets
  (Checkbox/Multiselect/Table/Numeric/Date/PDF/Video/Snippet/
  Renderlet/Relation/Block) werden über Custom-Typen mit
  Slash-Schlüsseln (`core/video` usw.) aktiviert –
  `{{ .Doc.Editable.Custom "core/video" "name" }}`; der Core stellt
  dafür weiterhin keine eigenen Template-Methoden bereit.
  Testseite `/editables-test` (ID 269, Template
  `site/documents/editables-test.html` im Skeleton) trägt alle platzierten
  Typen zum Durchtesten; die Demo-Typen liegen als
  `/data/editables/core_*`-Ordner im lokalen Container-Volume.
  Neuer Katalogschlüssel `documents.link_drop_failed` in allen fünf
  Sprachen. Verifiziert: 90 Studio-Tests, Typecheck, Build
  (`index-VJ0FHkYy.js` mit generischem Selector + festen Typ-Filtern
  + repariertem Auge + Bild-Aktionen/Snippet-Drag), Go-Render-Tests, komplette DB-Suite auf
  Throwaway-Postgres (inkl. neuem
  `TestDocumentGridSearchTypeAndPagination`: Suche, Typfilter,
  Pagination, Rechte); live auf 8080: Bild per Suche gefüllt
  (bohne.png), HTTPS-Link im Modal gespeichert, Seite 269 mit allen
  Feldern angelegt, neuer Bundle-Hash live ausgeliefert. Doku:
  [docs/editables.md](docs/editables.md) (Abschnitt „Darstellung im
 Studio (Editor-Abgleich)“).

- **Baum-Kontextmenüs wie andere Editoren + Copy/Cut/Paste + Anlege-Dialoge
  (diese Sitzung):** Alle drei Bäume haben strukturierte Menüs mit
  Gruppen, Trennlinien, Icons und „Erweitert"-Untermenü
  (`SidebarSection.MenuItem`: icon/disabled/separator). Kopieren/
  Ausschneiden/Einfügen über eine gemeinsame Clipboard-Ablage
  (`tree/clipboardStore.ts` + `clipboardActions.ts`); Cut =_move
  über die bestehenden Move-Endpunkte, Copy über neue rekursive
  `/copy`-Endpunkte (Dokumente/Assets/Objekte, Eltern zuerst,
  eindeutige Schlüssel mit `-2/-3`-Suffix, eigene Teilbäume und
  Site-Roots werden abgewiesen, referenzierte Assets/Objekte
  werden nie mitkopiert oder -gelöscht). Anlege-Dialoge folgen
 Editor: Typ/Klasse wird im Menü gewählt, der Dialog fragt nur
  noch Name — bei Dokumenten zusätzlich Titel (`seo_title`) und
  Navigation (`nav_name`), der Schlüssel ist Pflicht (`*`,
  Create-Button bleibt bis zum Schlüssel gesperrt) und wird live
  als Pfad angezeigt; `core.NewDocument` trägt `SeoTitle`/`NavName`
  bis in den Insert. Dokumentmenü: „Startseite bearbeiten" statt
  „Zur Startseite umwandeln", wenn das Dokument schon eine
  Startseite ist, plus „Startseite entfernen" (Root wird geleert,
  Seite bleibt; die oberste Startseite `/` der effektiven
  Standard-Site ist geschützt). Verifiziert: komplette Go-DB-Suite
  (service/store/admin auf Throwaway-Postgres), 89 Studio-Tests,
  Typecheck/Build (`index-CzYui4bN.js`); Live-Roundtrip auf 8080:
  Ordner kopieren (`-2`/`-3` mit Kind), Seite mit Titel/Navigation
  anlegen, zur Startseite umwandeln und wieder entfernen — alles
  sauber aufgeräumt. Commits: Studio `b0a10e2`, Core `ac308a5`
  (inkl. Submodule-Zeiger), gepusht.

- **Rekursives Löschen (diese Sitzung):** Ordner löschen entfernt
  jetzt den ganzen Teilbaum — bei Dokumenten, Assets und Objekten
  (z. B. `/en` mit `/en/Demo Shop`). Jedes Element bekommt seinen
  eigenen Papierkorb-Snapshot; Versionen, Entwürfe und Extras
  werden je Element bereinigt, die Zeilen gehen in einer
  Transaktion weg (Relations-Spiegel der gelöschten Elemente
  inklusive). Verweise **von außen** in den Teilbaum blockieren
  das Löschen (remark: „force=true“ löscht nur den Teilbaum, nie
  die verweisende Stelle — referenzierte Assets/Objekte/Dokumente
  außerhalb werden nie mitgelöscht); Verweise **innerhalb** des
  Teilbaums sterben mit ihm. Startseiten (Site-Roots) im Teilbaum
  bleiben geschützt (die Site-API kann den Root explizit leeren).
  Studio-Bäume warnen vor dem Löschen mit Ordnerinhalt
  (`tree.delete_confirm_with_children` + Kinderzahl, fünf
  Sprachen). Verifiziert: komplette Go-Suite (20 Pakete),
  89 Studio-Tests, Typecheck/Build; Live-Löschung von `/en`
  (258/259, HTTP 204, beide im Papierkorb) gegen die Instanz auf
  8080. Commits: Studio `60d9d59`, Core `e0ff113` (inkl.
  Submodule-Zeiger), gepusht. Offen bleibt nur der
  Portal-Umbau des „Mehr“-Menüs (bestehender, unveränderter
  Arbeitsstand im Studio-Baum: `DocumentMoreMenu.tsx` +
  `DocumentTab.tsx` + `_action-footer.scss`, noch nicht verifiziert).

- **Asset-Baum: Ordner zuerst + frei sortierbar, Vorschau-Platzhalter
  (diese Sitzung):** Innerhalb der Assets stehen Ordner immer vor
  Dateien (Server `ORDER BY (type='folder') DESC, sort_index,
  filename` + stabile Client-Sortierung in Baum, Asset-Tab und
  Auswahlfenster), sodass Unterordner direkt unter ihren
  Eltern-Ordnern sichtbar/aufklappbar sind. Die Reihenfolge ist
  per Drag-and-Drop **frei** umsortierbar: Ziehen auf eine
  Geschwister-Zeile schreibt die volle Folge als `sort_index`
  (Migration `0048_asset_sort_index.sql`, `POST /assets/reorder`
  wie bei Dokumenten) – die gespeicherte Folge ist damit auch die
  Galerie-Reihenfolge für Template-Listen. Ziehen auf einen Ordner
  verschiebt weiterhin in den Ordner. Nicht erzeugbare
  Thumbnails zeigen einen Platzhalter (Icon + Dateiname,
  `AssetThumb`) statt eines kaputten Bilds; das
  102-MP-Foto `pexels-ali-lim-2165664218-40965669.jpg` scheiterte
  an der 64-MP-Pipelinegrenze – Limit auf 150 MP angehoben
  (Thumbnail jetzt 200), Platzhalter bleibt für echte Fehler.
  Verifiziert: DB-Suite inkl.
  `TestAssetReorderSortsChildren`, 93 Studio-Tests, Typecheck,
  Build (`index-BaxzSrFw.js` live).

- **Ordner-Upload repariert + Schadcode-Sperre gehärtet (diese
  Sitzung):** Das Droppen ganzer Ordner auf den Asset-Baum lieferte
  bisher nur Dateien der obersten Ebene (`dataTransfer.files` ohne
  Unterordner) – jetzt wird der Drop rekursiv über
  `webkitGetAsEntry` ausgewertet (`filesFromDataTransfer` in
  `AssetTree.tsx`), jede Datei bekommt ihren relativen Pfad und die
  bestehende Unterordner-Anlage (`webkitRelativePath`) bildet die
  Struktur wie am PC nach; alle drei Drop-Flächen (Ordnerknoten,
  Baum-Wurzel, virtueller Hauptknoten) nutzen denselben Pfad,
  interne Baum-Drops bleiben Verschieben. Ein bereits
  vorhandener Ordner beim Nachbilden der Struktur ist kein
  Abbruch mehr (`CreateFolder` meldet sauber „existiert bereits“,
  der Client sucht den Ordner erneut statt mit rohem
  `assets_path_key`-Constraint-Fehler abzubrechen – der Fehler
  trat beim Hochladen ganzer Video-Ordner auf). Der
  Upload-Fortschritt zeigt jetzt pro Datei einen echten
  Ladebalken mit Prozentwerten (XHR-Upload-Events in
  `uploadAsset`, Gesamtbalken oben im Dialog, Fehlertext je
  Datei); alle übrigen Aufrufer ohne Fortschritts-Callback
  bleiben auf dem Fetch-Pfad. Serverseitig gilt für
  **alle** Upload-Wege (Einzel, Chunk-Finalize läuft über denselben
  Service-Pfad, Replace) jetzt eine zweistufige Sperre:
  Erweiterungs-Blockliste inkl. Doppel-Endungen (`job.php.txt`) und
  Inhaltsprüfung `validateUploadContent` (MZ/ELF/Mach-O-Magic,
  generische ZIP/JAR/APK-Container – nur echte
  Office-Open-XML-Typen passieren –, Shebang, `<?php`/`<%`/`<script`/
  `javascript:`-Marker im Kopfbereich). Replace prüfte vorher weder
  Endung noch Inhalt und ist jetzt gleichgezogen. Regressionstest
  `TestUploadRejectsExecutableExtensions` um Doppel-Endungen,
  Magic-Bytes- und Marker-Fälle plus Unbedenklichkeits-Gegenprobe
  (normaler Text lädt weiter) erweitert; dazu
  `TestCreateFolderDuplicateIsConflictNotRawDbError`. Verifiziert:
  komplette DB-Suite auf Throwaway-Postgres (EXIT 0), 93
  Studio-Tests,
  Typecheck, Build (`index-zzXCmcWV.js`, live auf 8080).

- **Asset-Upload: ganzer Ordner + Größenprüfung (diese Sitzung):**
  Der Kontextmenüpunkt „Dateien hochladen" im Asset-Baum öffnete
  bisher keinen Dateidialog; jetzt öffnen der Wurzelknoten und die
  Ordner einen nativen Mehrfachauswahl-Dialog, dazu kommt
  „Ganzen Ordner hochladen" (`webkitdirectory`, Dateien werden
  einzeln hochgeladen, Beschriftung mit relativen Pfaden). Die
  Upload-Schleife liegt in einer gemeinsamen `uploadFilesTo`-Funktion;
  der Fortschritts-Dialog matcht Einträge jetzt per Index statt Name
  (doppelte Dateinamen bei Ordner-Uploaden ließ vorher Einträge
  hängen) und Netzwerkfehler werden als lesbare Meldung angezeigt.
  Ordner-Uploads legen die Unterordner-Struktur wie am PC nach:
  `webkitRelativePath` wird ausgewertet und fehlende Unterordner
  werden vor dem Upload angelegt (bestehende Ordner gleichen Namens
  werden wiederverwendet); Drag-and-drop eines Ordners vom Dateisystem
  bleibt eine Browser-Limitation (nur Dateien der obersten Ebene).
  Client-seitige Größenprüfung: `uploadAsset` und die Upload-Schleife
  weisen Dateien über 64 MiB (entspricht dem backend-MaxBytesReader-
  Limit) vor dem Request ab. Backend: die Extensions-Blockliste für
  Uploads wurde erweitert (u. a. .vbs, .jar, .psm1, .cjs, .msi, .scr,
  .phps, .shtml, .jspx, .pyc) und eine doppelte `validateFilename`-
  Prüfung entfernt; neuer Regressionstest
  `TestUploadRejectsExecutableExtensions`. Verifiziert: vollständige
  Go-Suite mit isoliertem PostgreSQL (test-db.sh, 0 Fehler), 89
  Studio-Tests, Typecheck und Build grün; der neue Studio-Build
  (`index-D_uzqQhU.js`) läuft in der Instanz auf Port 8080. Ein
  verwaister `migrations/0002_fix_root_documents.sql` (BOM +
  identische Kopie des Squashes, von einem parallelen Agenten
  erzeugt) wurde entfernt — er ließ alle DB-Tests scheitern.

- **Studio — Eigenschaften wie andere Editoren, Toasts global, SCSS gruppiert:**
  Element-Eigenschaften und Vordefinierte Properties teilen sich die
  `PropertiesTable` (`studio/src/studio/features/elements/`) mit
  Inline-Bearbeitung pro Zelle (Typ, Wert, Vererbung, Beschreibung,
  Elementarten-Badges); der Element-Tab zieht Definitionen über den
  Picker (`GET /elements/{kind}/{id}/predefined`, nur Ansichtsrecht —
  die Verwaltungsliste bleibt `settings.manage`). Erfolgsmeldungen
  laufen über den globalen `ToastStack` (`studio/src/studio/ui/`),
  im Dokumenteditor in der unteren Ecke des Iframe-Bereichs verankert
  (folgt der einklappbaren Sidebar, verdeckt nie den Footer).
  SCSS ist nach Bereichen gruppiert (`styles/components/<bereich>/`,
  z. B. `elements/_properties-table.scss`,
  `documents/_document-versions.scss`); `main.scss` importiert
  bereichsweise — Details in `studio/docs/styles.md`. Live-Bundle
  `index-DE_q9rca.js`; Typecheck, 89 Studio-Tests und Build grün.

- **Sicherheitsaudit — Bundles und Bricks nachgeprüft (3 gepaakte
  Reviewer):** TonkaGoNewsletter, TonkaGoShop und die Brick-Vorlagen
  wurden vollständig gelesen; Newsletter und Bricks ohne
  Sicherheitsbefunde (Newsletter: nur Härtung — `no-cache`/`nosniff`
  auf Bundle-Assets, Loopback-Sperre im E2E-Skript,
  README-Berichtigung; Bricks: die Vorlagen rendern ausschließlich
  über die geschützten Editable-Renderer). Shop-Fixes: der
  Bestätigungsdecoder lehnt leere Signaturen/leeres Secret ab und
  Tokens laufen nach 30 Tagen ab (Ausstellungszeit im Payload), der
  Bestätigungs-POST übernimmt `cart_items` nur aus dem signierten
  Payload (kein Client-Einfluss mehr auf die Positionsliste),
  Bestätigungen verwerfen Operator-Status (nur `open`/`requested`
  werden bestätigt), Direkt-Checkouts von Miet- und unpreisigen
  Produkten werden als Feldfehler abgewiesen (kein Rohpreis-Fallback),
  Versandarten in Fremdwährung werden ignoriert, Reservierungen
  durchblättern alle Seiten vor der Verfügbarkeitsprüfung, Zeiträume
  über 90 Tage werden abgewiesen, Gästekunden-Upserts loggen Fehler,
  das Admin-Badge escaped die Klasse, und die Reservierungen trennen
  jetzt Fenster (veröffentlicht, ohne Kundenwerte) von Kontaktdaten
  (unveröffentlichtes `shop_reservation_contact`; Admin-Seite legt
  Kontaktdaten darüber, E2E/Demo definieren die Klasse, Live-Klassen
  migriert). Bricks/Core: `cart_path` akzeptiert nur relative Ziele
  (Vorlagenwächter), die Brick-Feldtypen werden beim Laden validiert
  (unbekannter Typ überspringt die Erweiterung), und WYSIWYG-Werte
  werden zusätzlich bei der Ausgabe sanitisiert (Renderpfad; der
  `html`-Template-Filter bleibt für diese Werte roh, alles andere
  escape weiter). Shop-E2E (Bestellung, Rabatt, Warenkorb,
  Bestätigung, Miete, Kollision, Versand, Tracking) läuft grün mit
  den neuen Abläufen; vollständige Go-Suite, DB-Suite, Vet und
  gofmt sind grün. Offen (Betriebs-/Produktentscheidungen):
  `TONKAGO_SHOP_CART_SECRET`-Entropy und `TONKAGO_SHOP_SITE_URL` in
  Produktion, Miet-TOCTOU ohne Datenbank-Serialisierung,
  Rabatt-Redemptions-Buchhaltung, PII-Löschfristen.

- **Sicherheitsaudit — offene Punkte geschlossen (Fortsetzung):**
  Auch die übrigen Befunde sind behoben: `/asset/{id}` ist öffentlich
  nur noch, wenn ein veröffentlichtes Dokument das Asset referenziert
  (Relations-Mirror oder veröffentlichtes Asset-Link-Dokument; live
  beidseitig geprüft: 404 ohne Referenz, 200 mit Referenz, 404 nach
  Löschen des Dokuments). Das Asset-Grid filtert Zeilen je
  Ansichtsrecht und paginiert danach (Parität zum Objekt-Grid).
  Verschieben verlangt jetzt das Erstellungsrecht am Zielordner
  (Objekte/Assets/Dokumente), Konflikttexte nennen keinen Pfad mehr,
  und „Ziel ist kein Ordner" ist generisch. Jobs tragen einen
  Besitzer (`StartOwned`), Liste/Löschung filtern je Benutzer
  (Admins sehen alle); der SSE-Event-Stream filtert Ereignisse je
  Ansichtsrecht des Abonnenten (Pfad wird einmal je Ereignis
  aufgelöst, gelöschte Elemente bleiben id-basiert sichtbar) und
  `data` wird für Nicht-Admins geleert. Öffentliche Thumbnails
  laufen durch ein Semaphor (4) mit Cache-Recheck (Singleflight-
  Wirkung), die Dokumentvorschau sendet `Cache-Control: no-store`.
  Passwort-Stempel in der Session: Admin-Resets und eigener
  Passwortwechsel beenden sofort alle anderen Sessions des
  Benutzers (bisherige Entscheidung „andere Sessions bleiben
  gültig" ist damit ersetzt; die eigene Session erneuert sich
  weiter). Vollständige Go-Suite, DB-Suite, 89 Studio-Tests,
  Typecheck/Build, Vet und gofmt sind grün; Health/Ready/Admin
  liefern 200.
  Katalogabdeckung abgeschlossen: alle 925 Schlüssel haben Texte in
  allen fünf Sprachen; die 41 Brick-Manifesttexte liegen als
  Studio-Katalogzeilen (de/fr/it/es) in der Datenbank. Der
  Arbeitsstand ist committet und gepusht (Core, Studio, Bricks-Snapshot).

- **Sicherheitsaudit (Cloudflare security-audit-skill, 6 gepaakte
  Reviewer) mit Fixes:** Befunde aus sechs Quellcode-Reviews
  (Auth/Sessions, Admin-API, öffentliche Website, Objekte/Store,
  Assets/Bilder, Studio/Plugins) wurden verifiziert und teils direkt
  behoben: Zip-Download nutzt jetzt die Aufrufer-Rechte statt
  Admin-Zugriffs (`zip_api.go`), Uploads mit HTML-Inhalt werden
  abgelehnt und text/html-Zeilen werden als Download ausgeliefert
  (`assets.go`, `assets_api.go`, `router.go`), Chunk-Uploads haben
  pro Chunk ein Body-Limit, einen 256-MiB-Gesamtcap und numerische
  Sortierung (`chunk_api.go`), Teilbaum-Umschreibungen (Move/Rename
  aller drei Elementarten) nutzen ESCAPE-gesicherte LIKE-Muster,
  damit %- und _-Schlüssel keine fremden Teilbäume umschreiben;
  Rename schreibt Kinderpfade jetzt transaktional mit um
  (`RenameObjectSubtree`), der Grid-Ordnerfilter nutzt das
  gesicherte Muster. Sessions werden gehasht im Store abgelegt
  (`HashTokenInStore`; einmalige Abmeldung aller Sessions),
  deaktivierte/gelöschte Benutzer verlieren sofort den API-Zugriff
  (`access.sql` prüft `active`, apiUser antwortet 401), der
  Login-Rate-Limiter zählt das Fehlerfenster jetzt zurück
  (kein Dauer-Lockout), scheitert bei Speicherfehlern
  geschlossen, und inaktive Konten verbrauchen dieselbe
  Prüfzeit (Dummy-Hash); Logout erfordert CSRF, der
  Login-Body ist begrenzt, veraltete `login_attempts`-Zeilen
  räumt ein Stundencleanup ab. Rechte-Filter ergänzt:
  `/search/index` und die Schnellsuche filtern Treffer je
  Ansichtsrecht, Workflow-Übergänge verlangen das Element-
  Ansichtsrecht, der Abhängigkeitsgraph läuft mit
  Aufrufer-Rechten, der E-Mail-Testversand verlangt das
  Publish-Recht am Dokumentpfad und validiert Test-Empfänger
  (max. 5), Empfänger werden auf beiden Versandpfaden über
  `validMailbox` geprüft, die Sitemap nutzt die Hauptdomain
  statt des Host-Headers, Wiederherstellen sanitisiert
  Editables erneut, die Brick-Vorschau sanitisiert
  wysiwyg-förmige Werte, und der Admin-Bereich sendet
  `X-Frame-Options: DENY`/`Referrer-Policy` (Vorschau- und
  Plugin-HTML nur `frame-ancestors 'self'`). Studio:
  `plugin-view`-Tabs akzeptieren nur registrierte
  `/admin/plugins/…`-Routen (kein `javascript:`-Iframe). Offen
  (Entscheidung/Bau): öffentliche `/asset/{id}`-Freigabe
  (Kommentar/Wirklichkeit widersprechen sich), Asset-Grid
  ohne Ansichtsrechte pro Pfad, Suchindex- und Ereignis-
  Metadaten für eingeschränkte Benutzer, Singleflight/
  Semaphore für öffentliche Thumbnails, Move ohne
  Zielordner-Recht und Konflikttexte mit Pfadangabe,
  Jobs/Ereignisse ohne Besitzerfilter.

- **In Arbeit — Studio-Bäume, Objekt-Grid, Editor-Feinschliff (diese
  Sitzung):** Die Navigationsbäume (Dokumente, Assets, Objekte) haben
  Suche und Pagination zurück: die oberen Suchfelder treffen jetzt
  alle drei Bereiche (Dokumente/Assets über /search/quick
  eingeschränkt, Objekte über den bestehenden Endpunkt), die
  Seitenlänge folgt der Systemeinstellung `tree.page_size` (Standard
  10, Bereich 10-100). Die Wurzelliste bleibt unpaginiert; pro
  aufklappbarem Knoten erscheinen ein Suchfeld („Suchen in …") und
  ein Pager (‹ 1 / 3 ›) erst, wenn die Kindliste tatsächlich seitelt.
  Neue Datei `studio/src/studio/tree/treePager.tsx`; die fünf
  Kataloge tragen die neuen Schlüssel (`tree.search_in`,
  `objects.grid_in_folder`, `objects.grid_folder_clear`).
  Kontextmenüs klemmen im Viewport ein (rechts/unten) und das
  „Objekt anlegen"-Submenü kippt am rechten Rand nach links, vertikal
  wird es angehoben. Das Objekt-Grid ist über den
  Baum-Kontextmenüpunkt „Objekt-Übersicht öffnen" auf einen Ordner
  beschränkbar (`/objects/grid?parent=<id>` — Backend `ParentID`/
  `ParentPath` mit Pfad-Präfixfilter, URL `/admin/objects-grid/<id>`
  mit Ordner-Zeile und Zurücksetzen; Test
  `TestGridForStudioListsSubtreeBelowParent`). Objekt-Editor: keine
  Löschaktion mehr in der Fußleiste (Löschen nur über den
  Rechtsklick), die Herkunftszeilen „Geerbt von …"/„Eigener Wert"
  entfallen zugunsten der Schrift-Stilisierung, und das Feldlayout
  (half/third-Spalten) ist wieder funktionsfähig — die Sperre der
  Vererbung nutzt `display: contents` statt eines Blockumschlags und
  die Selektoren matchen Nachfahren. WYSIWYG-Felder im Objekt-Editor
  nutzen jetzt den gemeinsamen Rich-Text-Editor (nicht-inline Modus
  des `buildWysiwygEditor`, mit `destroy` für den
  selectionchange-Listener). Migrationskette auf eine Datei
  zusammengezogen: `migrations/0001_init.sql` (Squash von 0001-0046,
  Schema aus dem Live-Dump plus Install-Defaults; die historischen
  Dateien sind entfernt). Frische Datenbanken wenden nur diese eine
  Datei an, bestehende (Registrierung ≥ 46) überspringen sie;
  `TestMigrationsAreApplied` zählt die eingebetteten Dateien,
  `TestSQLxHistoryIsImported` erwartet die importierte Historie ohne
  ausstehende Dateien (Legacy-sqlx-Datenbanken müssen über die letzte
  Veröffentlichung mit der historischen Dateiliste migrieren; Doku in
  docs/deployment.md). Verifiziert: Schema-Diff Live ↔ Squash auf
  frischer Datenbank identisch, vollständige Go-Suite, DB-Suite
  (isolierter PostgreSQL, mit der Squash), 89 Studio-Tests, Typecheck
  und Build grün; live geprüft im Browser: Baum-Pager/Suche
  (pag-test mit 250 Kindern: 25 Seiten, Filter, kleiner Ordner ohne
  Suchfeld), Ordner-Grid (250 Objekte des Teilbaums), Feldlayout
  `calc(50% - 8px)`, Fußleiste ohne Löschen, WYSIWYG-Editor gerendert.

- **In Arbeit — Objektvererbung wie andere Editoren (Baumautomatik):** Auf
  Rückfrage ist die Vererbung nun rein baumbasiert und ohne jeden
  Verknüpfungsschritt: Das Anlegen eines Objekts einer Klasse mit
  `allow_inheritance` unter einem Objekt-Elternknoten derselben Klasse
  erbt automatisch (Servicepfad des regulären Create, nur Overrides
  werden gespeichert; die explizite `inherit_parent`-API-Option und der
  Kontextmenüpunkt „Vererbendes Objekt anlegen" bleiben bestehen). Ohne
  Freigabe-Schalter (`EnableInheritanceWrites`) verhält sich das Anlegen
  unverändert. Im Objekteditor sind geerbte Werte ausgegraut-kursiv
  dargestellt, eigene Werte tragen ein X in der Feldzeile, das die
  Vererbung wiederherstellt; Leerlassen bleibt eigener leerer Wert. Im
  Objektbaum zeigt ein ↳-Pfeil (`subdirectory_arrow_left`, Subset-Schrift
  erweitert) vor vererbenden Kindern; der Anlagedialog weist auf die
  Automatik hin, wenn die gewählte Klasse der Elternklasse entspricht.
  Verifiziert: vollständige Go-Suite mit isoliertem PostgreSQL
  (neue Tests `TestCreateObjectInheritsFromTreeParent`,
  `TestAPIObjectInheritsAutomatically`), 89 Studio-Tests, Typecheck und
  Studio-Build sind grün; der isolierte Browserlauf
  (`studio/tests/object-inheritance-ui-browser.html`, synthetische API)
  prüft Ausgrauen, X-Rückweg, Baum-Icon und Glyphendarstellung. Der
  Objektbaum-Endpunkt `GET /objects` liefert jetzt `class_id` und
  `inherit_parent` mit (davor fehlten beide — Icon und Menüpunkt blieben
  im echten Baum unsichtbar). Angemeldete Live-Prüfung auf Port 8080:
  ↳-Icon am Kind, Menüpunkt „Vererbendes Objekt anlegen" vorhanden,
  normales „Objekt anlegen" mit Elternklasse erbt automatisch
  (Anlagedialog-Hinweis sichtbar), Editor zeigt geerbte Werte
  grau-kursiv mit Herkunft, X-Zyklus (Eingabe → eigener Wert → X →
  geerbt) funktioniert; Testobjekte wurden wieder gelöscht. Die
  Übersetzungskataloge enthalten die neuen Schlüssel (`objects.inherits_hint`,
  `assets.path_not_folder`, `assets.folder_unresolved`) in allen fünf
  Sprachen; alle Katalog-CSVs wurden auf gültiges CSV normalisiert
  (Semikolon-Zeilen, Fragmentzeilen repariert, Texte zusammengeführt)
  und mit dem strengen Go-CSV-Parser geprüft.
  Der Arbeitsstand ist gesichert: Core `e3ffafb` + Nachcommit `0ecf793`, Studio `d1db189` und der Bricks-Snapshot `83ff0ac` sind committet und gepusht; die drei neuen Schlüssel sind per `tonkago translations install` in der Datenbank (15 Zeilen je Sprache, EN-Textkorrektur als Nachcommit).
- **In Arbeit — Dokument-AutoSave:** Der standardmäßig aktive
  Systemeinstellungsschalter ist ausgerollt; die benutzerbezogene
  Entwurfsspeicherung ist implementiert, getestet und im zusammengeführten
  Stand ausgerollt: AutoSave schreibt für Seiten und Snippets periodisch
  in `PUT /documents/{id}/draft` nach `version_drafts` (ein Entwurf je
  Dokument und Benutzer, validiert und sanitisiert wie ein Save, ohne
  Version und ohne Save-Hooks). Explizites Speichern, Veröffentlichen und
  Wiederherstellen verwerfen den eigenen, nicht neueren Entwurf
  bedingungsweise anhand der Versionszeit; ein paralleler neuerer
  Entwurf und Entwürfe anderer Benutzer bleiben erhalten.
  Dokumentdetail und Editmode-Vorschau überlagern den eigenen Entwurf
  name-basiert; ein abweichender Entwurf wird beim Öffnen im Dialog zum
  Fortsetzen oder Verwerfen angeboten. Bei fehlgeschlagener
  Einstellungsabfrage wird AutoSave gestoppt. Tests: 5 Service-Tests,
  Store-Guard-Test und Admin-API-Test mit isoliertem PostgreSQL,
  vollständige Store-/Service-/Admin-Pakete, Vet und gofmt grün;
  89 Studio-Tests, Typecheck, Build und synthetische Browserprüfung
  (Schalter, Entwurfsschreibvorgänge, Dialog-Roundtrip) grün. Der
  Rollout lief gemeinsam mit Migration 0046 und der Katalog-Installation;
  vorherige Datenbankbackups liegen in `backups/`, der zuletzt gültige
  Studio-Build in `/tmp/tonkago-dist-backup`.
- **In Arbeit — CMS-Übersetzungskataloge (saubere Schlüssel):** Die
  Studio-Oberfläche verwendet englische Dot-Case-Schlüssel; der Re-Key
  von 59 Quelldateien (1174 t()-Stellen) und 27 Testdateien ist
  abgeschlossen, Typecheck und alle 89 Studio-Tests sind grün. Die fünf
  Kataloge in `translations/studio-*.csv` (EN/DE/FR/IT/ES) sind
  vollständig: 880 Schlüssel je Sprache, strenge CSV-Prüfung ohne
  Defekte. Englisch ist Fallback über den generierten `catalog.ts`
 (Build-Schritt). Übersetzungsgrid im Editor-Stil: Zeilenbearbeitung
  mit Speichern/Verwerfen unter der Zeile, Hervorhebung der aktiven
  Spalte, Katalog-Badge und Katalogtext als Backup für leere Zellen;
  Löschschutz für Katalogschlüssel (API 409). Mitgelieferte Kataloge
  (Core-CSVs, Brick-Manifesttexte unter `brick.<key>…`,
  Bundle-Kataloge über `bundle.TranslationProvider` und
  `tonkago.ParseCatalogCSV`) werden über `tonkago translations install`
  beziehungsweise den Studio-Button „Kataloge aktualisieren“
  installiert; Überschreiben nur ausdrücklich (`--overwrite`,
  `POST /translations/catalogs?overwrite=true`, `settings.manage`).
  Migration 0046 trennt die Studio-Übersetzungen von den Seitensprachen;
  neue Benutzer erhalten Englisch, bestehende Profilsprachen bleiben.
  Ausgerollt: Projekt-Binary und Studio-Build auf Port 8080, Migration
  46/46, Datenbank geprüft (880 Zeilen je Sprache, Brick-Keys als
  englische Zeilen, keine verwaisten Schlüssel), angemeldete
  Browserprüfung zeigt eine durchgängig deutsche Oberfläche ohne rohe
  Schlüssel. Datenbankbackup in `var/backups/pre-rollout-catalogs.sql`;
  ein Backup vor den 0046er Rollout liegt in
  `var/backups/pre-rollout-ns.sql`. defekte Katalogzeilen überspringt
  der Lax-Parser; `tmp_renderprobe/studio-key-map.csv` (Quelle des
  Re-Keys) wurde nach Abschluss entfernt, die Katalog-CSVs sind die
  Quelle der Wahrheit.

- **Studio-Dialoge vereinheitlicht:** Die Studio-Modale einschließlich
  Block-Einstellungen, Auswahl, Suche, Bild/Link, Anlage, Profil, Upload
  und Alert/Confirm/Prompt verwenden einen gemeinsamen React-Rahmen mit
  Titel, Schließen, Inhalt und optionalem Aktionsfooter. Verschachtelte
  Dialoge, Escape, Tab-Fokus, Fokusrückgabe und Auswahl-Roundtrip wurden
  isoliert im Browser geprüft. Alle 88 Studio-Tests, Typecheck und Build
  sind grün. Das Studio-Bundle ist ohne Serverneustart lokal ausgerollt;
  die angemeldete globale Suche und Fokusrückgabe sowie Health und Ready
  wurden geprüft. Iframe-Plugins behalten ihre eigene UI.

- **Template-Übersetzungen:** Seiten und Bricks verwenden
  `.Doc.Translation.Translate` beziehungsweise `.Doc.Translation.T`;
  die bisherigen flachen Aufrufe entfallen ohne Alias. Bestehende externe
  Templates müssen umgestellt werden. Render- und Admin-Tests ohne Datenbank,
  Vet sowie der echte Galerie-Template-Test sind grün. Der Skeleton-Build
  verwendet den lokalen Core-Stand samt Bundles; Health, Ready und Admin
  liefern 200, die aktive Galerie-Vorlage verwendet den neuen Aufruf.
  Migration 0045 ist in der laufenden Datenbank angewendet. Die veralteten
  Editable-Mocks der Kontakt- und Newsletter-Skeleton-Tests sind auf die
  verschachtelte API aktualisiert; alle Skeleton-Tests bestehen. Eine
  angemeldete Galerieprüfung steht aus.

- **Migrationsprobe auf Datenbankkopie:** Eine aktuelle lokale Sicherung
  der laufenden Datenbank wurde erstellt, in einem isolierten PostgreSQL
  wiederhergestellt und dort mit dem Skeleton-Projekt-Binary auf 0045
  migriert. Der Migrationsstatus zeigt 45/45; sämtliche bestehenden
  Übersetzungen sind in `messages` und `studio` vorhanden. Auch die laufende
  Datenbank ist inzwischen auf 45/45; die vorhandene Sicherung bleibt als
  Rollback erhalten. Store-, Service- und Admin-Tests mit isoliertem
  PostgreSQL, vollständige Core-Tests/Vet und Studio-Typecheck/Build sind
  grün.

- **Vererbte Klassenfeldtypen:** Ein isolierter PostgreSQL-Service-Test
  legt eine Testklasse mit allen 21 eingebauten Feldtypen und zugehörigen
  synthetischen Zielen an. Er prüft Vererbung, eigene Werte, Zurücksetzen,
  Veröffentlichung und Draft-Isolation; lokalisierte Texte, Assets und
  Feldsammlungen sind enthalten. Zusätzlich liegt in der lokalen Instanz
  die Klasse `inheritancefieldtypestest20261210` mit Elternobjekt 68,
  Kindobjekt 69 und Zielobjekten 66/67. Sie enthält alle Feldtypen,
  lokalisierte Varianten, echte Bild-Assets und eine Feldsammlung; das
  Kind ist veröffentlicht und hat zusätzlich einen unveröffentlichten
  Override-Draft. Im Studio speichern Mehrfachauswahlen
  nun Listen auch bei Kommas in Optionen; lokalisierte Feldsammlungen
  und Mehrfachauswahlen bleiben strukturiert. Datum mit Zeit und Uhrzeit
  verwenden die passenden Eingaben. Die angemeldete Live-Browserprüfung
  zeigte alle Feldtypen am Eltern- und Kindobjekt, Herkunftsmarkierungen,
  eigene Overrides, den explizit leeren deutschen Wert und den geerbten
  englischen Wert. Dabei wurde behoben, dass `assets` und `relations`
  fälschlich als Feldsammlungen gerendert wurden: ihre Registry-Metadaten
  wählen nun den Referenz-Editor. PostgreSQL-Tests, 88 Studio-Tests,
  Typecheck/Build, vollständige Go-Tests und Vet sind grün. Der neue
  Skeleton-Projektstand samt Studio-Build ist ausgerollt; Health, Ready und
  Admin liefern 200.

- **Rollout Objektvererbung:** Migrationen stehen live auf 45/45; die
  Schreibpfade sind im Anwendungsaufbau aktiviert. Das Skeleton-Projekt-
  Binary mit Bundles und der Studio-Build laufen im lokalen Container.
  Vollständige Go-Tests und Vet, Store-/Service-/Admin-DB-Tests mit
  isoliertem PostgreSQL, alle 88 Studio-Tests, Typecheck/Build sowie
  Skeleton-Tests und Projekt-Build sind grün. Health, Ready und Admin
  liefern 200. Die angemeldete Sichtprüfung von Eltern-/Kindobjekt,
  Relationsfeldern und Sprach-Overrides ist abgeschlossen. Ein
  Datenbankbackup und die vorherigen Binaries liegen als Rollback bereit.

- **Baumregel für Vererbungsobjekte:** Vererbende Kinder sind im Studio-
  Baum nicht mehr ziehbar. Die Sortierung erfolgt über „In der Sortierung
  nach oben/unten“ und schreibt nur eine vollständige Geschwisterliste
  unter demselben Elternobjekt; Service und Store verifizieren diese
  Elternzugehörigkeit, gesperrte Knoten und Zugriffsrechte. Verschieben
  bleibt serverseitig abgewiesen. API-/PostgreSQL-Regressionstests,
  Studio-Typecheck und Build sind zu prüfen; der Stand ist noch nicht
  ausgerollt.

- **In Arbeit — Brick-Vorschau, Galerie und Übersetzungen:** Für neu
  eingefügte und eingefügte kopierte Bricks ist eine servergerenderte
  Vorschau vorbereitet; Session, CSRF sowie WYSIWYG-, Bild- und Linkmarker
  wurden gezielt geprüft. Ein Custom-Textarea-Patch bewahrt weitere
  gespeicherte Eigenschaften. Die Galerie verwendet Template-Helfer
  für direkte und rekursive Asset-Kinder mit optionalem Typfilter und rendert
  Bilder ausdrücklich über Thumbnails, einschließlich E-Mail-Renderpfad.
  Berechtigungen der rekursiven Suche und die echte Galerievorlage wurden
  gezielt mit PostgreSQL beziehungsweise Go-Tests geprüft. Studio-Tests,
  Typecheck und isolierter Build sowie synthetische Browserprüfungen sind
  grün. Eine echte Galerie-Browserprüfung steht noch aus.
  `.Doc.Translation.Translate` erfasst ausdrücklich übergebene Texte beim Rendern,
  einschließlich öffentlich; `messages`, `studio` und Bundle-Bereiche sind
  getrennt. Bestehende Werte bleiben durch Migration 0045 in beiden
  bisherigen Verwendungen erhalten. Studio-Verwaltung und CSV-/XLIFF-
  Rundlauf sind bereichsbezogen. Migration, HTTP-Render, Cache-Invalidierung,
  Datenbankpakete und synthetischer Studio-Browserlauf sind geprüft.
  Dynamische Besucherdaten dürfen nicht als Übersetzungsschlüssel dienen.
  Lint meldet weiterhin S1017 in `internal/render/image_features.go`.
  Migration 0044 ist inzwischen in der lokalen Datenbank angewendet;
  Migration 0045 und dieser neue Stand sind nicht ausgerollt. Die
  Vererbungsintegration bleibt weiterhin nicht freigegeben. Der vollständige
  Roundtrip aller Custom-Widgets bleibt offen.

- **In Arbeit — einheitliche Brick-Editables und Auswahlfilter:** Auf Wunsch
  wird die bisherige implizite Brick-Sonderlogik vollständig entfernt;
  externe Brick-Templates müssen für diese Beta-Umstellung angepasst werden.
  Text-, Bild-, Link- und Galerie-Bricks rufen ihre Renderer ausdrücklich
  auf; bestehende flache Bild- und Linkdaten bleiben mit `flat` lesbar.
  Die Elementauswahl unterstützt mehrere Arten, Untertypen und Klassen;
  Navigationsordner bleiben sichtbar. Ein `element`-Setting speichert
  typisierte Referenzen und prüft Ziel und Rechte beim Speichern,
  Veröffentlichen und Wiederherstellen. Der Löschschutz berücksichtigt
  diese Referenzen sowie Bildfelder in Draft und Live. Gezielte PostgreSQL-
  und Browserprüfungen, Go-Tests und Vet ohne Datenbank, Studio-Tests,
  Typecheck und isolierter Build sind grün. Lint meldet weiterhin den
  bestehenden S1017-Befund in `internal/render/image_features.go`.
  **Offen:** Der vollständige Roundtrip aller Custom-Widgets ist noch nicht
  geprüft; neu eingefügte Bricks werden inzwischen serverseitig gerendert.
  Nicht ausgerollt; insbesondere keinen Server mit der noch nicht
  freigegebenen Migration 0044 neu starten. Brick-Dokumentation liegt im
  Brick-Repository.

- **Image-Editable im Brick:** Der Bild-Brick ruft `.Doc.Editable.Image` mit den
  Optionen aus seinem Manifest auf; `upload_folder_id` wird ausdrücklich
  als `uploadFolderID` übergeben. Gespeicherte Daten allein legen das
  Upload-Ziel nicht mehr fest. Go-Tests und Vet sowie 81 Studio-Tests,
  Build und isolierte Browserprüfungen für Upload-Ziele und Bildfelder sind
  grün. Der Studio-Build ist verfügbar; das Core-Binary ist noch nicht
  ausgerollt, da der parallele Arbeitsstand die neue Migration 0044 enthält.
  Gezielt gemeldetes Lint: bestehendes S1017 in `image_features.go`.

- **Editable-Dokumentation:** Die Core-Referenz `docs/editables.md` beschreibt
  die tatsächlich vorhandenen Template-Methoden und ihre Optionen. Die
  Brick-Dokumentation liegt ausschließlich im separaten Brick-Repository;
  beide Referenzen sind bei Änderungen ihrer Funktionen aktuell zu halten.
  Studio-Dokumentation kennzeichnet nur vorbereitete Widgets als solche.

- **WYSIWYG-Toolbar pro Editable:** Seiten-Templates können `toolbar` an
  `.Doc.Editable.Wysiwyg` übergeben; Brick-Feldmanifeste verwenden dieselbe Liste.
  Ohne Option bleibt die Leiste vollständig, eine leere Liste blendet sie
  aus. Ungültige Konfiguration zeigt einen Fehler im Editmode. Die Option
  steuert nur Bedienelemente, nicht die serverseitige HTML-Allowlist.
  Go-Tests und Vet, 81 Studio-Tests, Typecheck/Build sowie isolierte
  Browserprüfungen für Seiten und vorhandene/neue Bricks sind grün.
  Studio und das Projekt-Binary einschließlich der parallelen Änderungen
  sind auf Port 8080 ausgerollt; Health, Ready, Admin und Startseite liefern
  200. Der Container wurde für den neuen Datei-Bind-Mount neu erstellt.
  Eine angemeldete Prüfung des Dokuments steht aus. Lint für
  die Go-Pakete meldet den bestehenden Befund S1017 in
  `internal/render/image_features.go`.

- **In Arbeit — Objektvererbung:** Noch nicht benutzbar. Die reine
  Core-Funktion `fields.ResolveInheritedData` führt Elternwerte und
  ausdrückliche Überschreibungen zusammen, lokalisierte Felder je
  Sprache. Migration 0043 ergänzt das standardmäßig deaktivierte
  `objects.inherit_parent`; die Store-Schicht speichert und liest es.
  Gezielt mit isoliertem PostgreSQL getestet; Migration 0043 ist in der
  lokalen Datenbank angewendet. Eine weitere Service-Grundlage löst mehrstufige
  Ketten auf und prüft Zyklen, Klassen und Veröffentlichungsstatus;
  öffentliche Daten stammen ausschließlich aus Live-Snapshots,
  redaktionelle Daten aus den übergebenen Arbeitsständen. Zugriffsprüfung
  erfolgt durch den aufzurufenden Eltern-Loader. Für redaktionelle
  Einzelwerte liest der Store Elternkette, neueste gespeicherte Stände
  und Klassendefinition nun gemeinsam in einer Datenbankabfrage; der
  Service prüft das Leserecht für jeden Vorfahren. Mehrstufigkeit,
  Entwürfe, Rechte und Zyklen wurden mit isoliertem PostgreSQL geprüft.
  Die Objekt-Detail-API gibt für vererbende Objekte eigene und effektive
  Arbeitswerte, die Herkunft je Feld beziehungsweise Sprache und den
  zugehörigen Basisversionsstand getrennt zurück. Die Herkunft wurde
  für mehrstufige Ketten und explizite null-Werte über die API getestet.
  Noch nicht unterstützte Inhaltsänderungen und Verschieben solcher
  Objekte werden ausdrücklich mit Konflikt abgewiesen, damit bestehende
  Editoren keine Überschreibungen verlieren. Für spätere Schreibpfade
  sperrt und vergleicht der Store die zuvor geprüfte Elternkette und
  Klassendefinition transaktional; Änderungen am Eltern-Arbeitsstand
  führen zu einem Konflikt. Das wurde einschließlich konkurrierender
  Elternänderung mit isoliertem PostgreSQL geprüft. Interne,
  durch eine standardmäßig geschlossene API-Sperre geschützte Servicepfade können vererbende
  Kinder anlegen, eigene Überschreibungen speichern oder patchen sowie
  veröffentlichen, zurückziehen und wiederherstellen. Die Anlage prüft Klassen-Opt-in
  und Rechte; bei konkurrierenden Eltern- oder Klassenänderungen schlägt
  sie transaktional fehl. Beim Veröffentlichen werden ausschließlich
  veröffentlichte Elternwerte validiert. Lifecycle und Draft-Isolation
  wurden mit isoliertem PostgreSQL getestet. Die vollständigen betroffenen
  Go-Datenbankpakete sind mit isoliertem PostgreSQL ebenfalls grün.
  Der begonnene Löschschutz trennt mit Migration 0044 Arbeits- und
  Live-Beziehungen; eigene Überschreibungen werden getrennt gespiegelt,
  geerbte Werte weiterhin validiert. Ein gezielter PostgreSQL-Test prüft
  die Initialisierung eines vor der Migration veröffentlichten Elternteils
  mit abweichendem Entwurf, eigene und geleerte Kind-Overrides sowie das
  spätere Veröffentlichen des Elternteils. Gezielt sind Tests, Vet und Lint
  grün. Migration 0044 ist noch nicht ausgerollt; insbesondere
  Löschkonkurrenz, Schemaänderungen und die Abhängigkeitsanzeige geerbter
  Werte sind vor der Freigabe weiterhin zu klären und zu testen.
  Beim Zurückziehen vererbender Objekte oder ihrer Eltern wird der
  Arbeits-Beziehungsspiegel nun transaktional an den zurückgesetzten
  Live-Snapshot angepasst. Bei der späteren Anlage eines Kindes werden
  zusätzlich die Arbeitsreferenzen aller Vorfahren unter denselben
  Kettensperren neu aufgebaut; das deckt auch bereits vor Migration 0044
  zurückgezogene Eltern mit abweichendem früherem Entwurf ab. Die
  betroffenen Core-, Service-, Store- und Admin-Tests liefen mit isoliertem
  PostgreSQL, Vet und gezieltes Lint sind grün. Die Freigabe bleibt
  bis zur Integration und Prüfung der übrigen Fälle gesperrt.
  Ergänzend sind lokalisierte Asset-Überschreibungen einschließlich
  explizitem `null` und einer fehlenden geerbten Referenz gezielt getestet.
  Ein experimenteller, standardmäßig gesperrter Schreibpfad verbindet nun
  die interne Anlage und explizite Overrides mit der Admin-API;
  Veröffentlichung und Wiederherstellung sind dort ebenfalls vorbereitet.
  Der reguläre Objekt-PATCH verwendet bei aktivierter Freigabe denselben
  Servicepfad für explizite Overrides; lokalisierte Feldmaps werden dabei
  wie beim bisherigen PATCH vollständig ersetzt, `null` leert ausdrücklich.
  API-Tests prüfen Speicherung, CSRF und Versionskonflikte; OpenAPI und
  generierte Studio-Typen sind aktualisiert.
  Alte vollständige Save-Payloads bleiben für vererbende Objekte gesperrt.
  Studio enthält im Arbeitsverzeichnis den Klassenschalter und einen ersten
  Baum-/Editorpfad mit Herkunft und sprachweisen Overrides. Gezielte API-
  und Studio-Tests sowie Typecheck, Vet und gezieltes Lint sind grün.
  Ein isolierter Browserlauf mit synthetischer API prüft leere lokalisierte
  Overrides und das Wiederherstellen der Vererbung. Während Schreibvorgängen
  und anschließendem Neuladen sperrt der Editor bei vererbenden Objekten
  die Standard-Feldeingaben gegen Verlust späterer Eingaben; dies wurde
  mit einer verzögerten synthetischen Speicherantwort im Browser geprüft.
  Die vorwärtsgerichtete Abhängigkeitsanzeige löst effektive Arbeitswerte
  vererbender Objekte einschließlich Vorfahrenrechten auf; ein Datenbanktest
  deckt die Anzeige und fehlendes Eltern-Leserecht ab.
  Klassenänderungen sperren die Klasse nun transaktional gegen die Anlage
  vererbender Kinder, prüfen den ursprünglichen Definitionsstand und führen
  Definition und Datenmigration gemeinsam aus. Solange vererbende Objekte
  existieren, werden Feldänderungen und das Abschalten der Vererbung
  ausdrücklich abgewiesen; reine Layoutänderungen bleiben möglich. Beide
  Sperrrichtungen und ein Rollback bei Migrationsfehlern werden mit
  isoliertem PostgreSQL geprüft; die vollständigen Service-, Store- und
  Admin-Tests mit isolierter Datenbank sowie gezieltes Vet und Lint sind
  grün. Die vollständige Migration bestehender
  Overrides und Versionen bei Feldänderungen fehlt weiterhin.
  Für gespiegelte Objektbeziehungen serialisiert der reguläre Admin-
  Löschschutz die Prüfung und Löschung von Objekten, Assets und Dokumenten
  mit konkurrierenden Objekt-Schreibvorgängen. Auch Objektlöschungen über
  Bundle- und Systempfade verwenden den Schutz, sofern der
  Abhängigkeitsservice verdrahtet ist; `force=true` bleibt ein ausdrücklicher
  Bypass. Bei zeitgleicher Löschung meldet ein Objekt-Schreibvorgang
  Konflikt statt zu warten. Isolierte PostgreSQL-Tests decken beide
  Reihenfolgen, alle drei Zielarten, Eltern-Snapshots, den API-/Systempfad
  sowie einen Anwendungspool mit nur einer Verbindung ab. Die vollständigen
  Service-, Store- und Admin-Tests mit isoliertem PostgreSQL sowie gezieltes
  Vet und Lint sind erneut grün. Andere Referenzschreibpfade, insbesondere
  Dokument-Editables, sind durch diese Sperre noch nicht abgesichert.
  Das Ersetzen der Live- und Draft-Editables erfolgt nun jeweils in einer
  Transaktion: Bei einem Fehler bleiben die bisherigen Werte erhalten und
  andere Transaktionen sehen keinen zwischenzeitlich geleerten Satz. Ein
  PostgreSQL-Test prüft den Rollback beider Varianten. Dies ersetzt noch
  nicht die fehlende Zielsperre für neu hinzukommende Dokumentreferenzen.
  Parallele Ersetzungen und das Leeren eines Drafts werden zusätzlich je
  Dokument serialisiert, damit gleichzeitig gestartete Schreibvorgänge
  keine gemischten Feldsätze hinterlassen. Ein gezielter PostgreSQL-Test
  prüft konkurrierende Live- und Draft-Ersetzungen; Vet und gezieltes Lint
  sind grün. Nach Abschluss paralleler Settings-/Migrationsänderungen sind
  die vollständigen Service-, Store- und Admin-Datenbanktests wieder grün.
  Beim Zurückziehen vererbender Objekte oder ihrer Eltern werden nach dem
  Zurücksetzen der Arbeitsbeziehungen nun auch die nicht mehr gültigen
  Live-Beziehungen entfernt. Die Kindanlage bereinigt entsprechende
  veraltete Live-Beziehungen unveröffentlichter Vorfahren. Ein gezielter
  PostgreSQL-Test prüft diese Fälle und den unveränderten Löschschutz der
  weiterhin vorhandenen Arbeitsreferenzen.
  Diese Integration ist nicht freigegeben: Schema-Migrationen, Löschrennen,
  rückwärtige Herkunftsanzeige und ein vollständiger Browserlauf fehlen. Die laufende
  Instanz hat lediglich den Klassenschalter mit Vorbereitungshinweis aus
  einem früheren Studio-Build; der weitere Stand ist nicht ausgerollt.
  Das Klassenschema akzeptiert das optionale, standardmäßig deaktivierte
  `allow_inheritance`; ältere Klassen-Updates ohne dieses Feld erhalten
  ein bereits gesetztes Opt-in. Studio bewahrt den Wert beim Bearbeiten
  der Definition und bietet dafür einen vorbereiteten Schalter an. Dies
  aktiviert noch keine Objektvererbung in der laufenden Anwendung.
  Gezielt sind Tests, Vet und Lint grün; vollständige Go-Tests und Vet
  sind ebenfalls grün. Das vollständige Lint meldet bestehende
  Zeichenkodierungsprobleme in `app.go` und eine Vereinfachung im
  parallel bearbeiteten `internal/render/image_features.go`.
  Die vorbereitete
  Schreibvalidierung prüft effektive Werte einschließlich Pflichtsprachen
  und Beziehungen, hält aber nur normalisierte eigene Überschreibungen
  (auch explizites null und leere Sprachwerte) im Versionssnapshot.
  Änderungen ausschließlich am Elternwert verändern den Hash des
  Kind-Snapshots nicht.
  Öffentliche Template-Listen und Einzelabrufe lösen veröffentlichte
  Elternwerte nun in einem konsistenten Datenbank-Snapshot vor Filterung,
  Sortierung und Pagination auf. Nicht veröffentlichte Eltern machen
  ihre vererbenden Nachfahren öffentlich unsichtbar; ungültige Ketten
  und Daten liefern einen Fehler. Filter, Pagination, Einzelabrufe,
  Sprachwerte, Draft-Isolation und Zyklen wurden mit isoliertem
  PostgreSQL geprüft. Die schreibende Objektverwaltung und der Studio-Editor
  sind nur experimentell angebunden. Das Objekt-Grid löst gespeicherte
  Arbeitsstände und mehrstufige Vererbung in einem konsistenten Snapshot
  vor Suche, Sortierung und Pagination auf; nur Objekte mit Leserecht auf
  die gesamte Elternkette erscheinen. PostgreSQL- und API-Tests prüfen
  Entwürfe, sprachweise Leerwerte, Rechte, Pagination und Zyklen.
  Es fehlen insbesondere die sichere Behandlung vererbter Beziehungen
  und die vollständige transaktionale Integration der Schreibpfade. Die
  Versionshistorie bleibt unabhängig: Sie dient dem Wiederherstellen
  älterer Stände, Vererbung dagegen untergeordneten Objekten mit
  einzelnen eigenen Feldwerten. Öffentliche Aufrufe dürfen nur
  veröffentlichte Elternwerte übernehmen; ein Kind darf einen Wert
  ausdrücklich leer überschreiben und die Vererbung wiederherstellen.
  Zu prüfen sind insbesondere lokalisierte Felder, Pflichtfelder,
  Beziehungen und deren Löschschutz, Filter und Listen, Rechte,
  Verschieben sowie Draft/Publish/Restore. Die Klassengruppe ist
  bereits vorhanden; ein Klassenicon und weitere sinnvolle
 Grundeinstellungen nach Editor-Vorlage sind ebenfalls gewünscht.
  `ARCHITECTURE.md` §7 beschreibt die vereinbarten Anforderungen;
  die bisherigen Nicht-Ziele schließen allgemeine Objektvererbung
  nicht mehr aus.

- **Newsletter-Plugin funktionsfähig (erste lokale Tests grün):** Der
  Core verdrahtet die Newsletter-Pipeline vollständig: Empfängerauswahl,
  Kampagnenservice, Warteschlange, Verwaltung und ein Worker laufen im
  `serve`-Prozess; ein neuer Dispatcher leert die Queue alle 10 Sekunden
  (Runden bis 50 Sends, das globale Throttle erzwingt den Abstand).
  `TONKAGO_NEWSLETTER_HOURLY_LIMIT` (Standard 60/h, 0 = Dispatcher aus)
  steuert die Drosselung; die vorbereitete Admin-API liefert keine
  „nicht verfügbar"-Antworten mehr. Das TonkaGoNewsletter-Bundle
  (Bundle-Commits ba0e150, f4f765b, 8fd7844) hat statt Statusseiten echte
  Iframe-Arbeitsseiten: Übersicht (Ablauf, Voraussetzungen), Empfänger
  (Klassen-/E-Mail-Feldauswahl, Vorschau mit Dubletten- und
  Ausschluss-Report, Kampagnenstart an den Vorschau-Fingerabdruck
  gebunden, bei Selektionsänderung ungültig), Kampagnen (Liste je
  E-Mail-Dokument mit Pause/Fortsetzen) und Warteschlange (Versand-
  historie, Retry nur mit bestätigtem Duplikatrisiko); die Seiten rufen
  die Core-Admin-API same-origin auf, CSRF kommt aus `/auth/me`.
  Konfliktfehler (z. B. „Audience changed") zeigen ihre Detailnachricht
  statt nur „Konflikt." (mapServiceError, Admin-Tests grün).
  `TonkaGoNewsletter/scripts/e2e-newsletter.sh` deckt gegen die lokale
  Instanz mit Mailpit den kompletten Lauf ab (synthetische `e2e-*`-Daten,
  Cleanup der eigenen Rows): Anmeldung, Klasse mit E-Mail-Feld,
  Empfängerobjekte mit bestätigten Einwilligungen, E-Mail-Dokument,
  Vorschau (2 Empfänger, 1 Dublette), veralteter Fingerabdruck → 409,
  Start → sofort Pause → Resume → Dispatcher sendet beide Mails über
  Mailpit inklusive Abmelde-Link, Endstatus „completed" mit 2× sent.
  Der Lauf ist grün; die Plugin-Seiten wurden zusätzlich im Browser
  geprüft (Preview-Tabellen, Kampagnenkarte, Warteschlangen-Historie).
  Die Instanz auf 8080 läuft mit dem neuen Skeleton-Binary
  (`bin/tonkago`-ro-Mount) und Mailpit (`docker-compose.mailpit.yml` +
  `docker-compose.local-build.yml`).

- **Brick-Editables über Editmode-Marker — fertig:** Alle Starter-Bricks
  (image, headline, richtext, link, gallery) rendern im Editmode
  `data-tonkago-editable`-Marker (`Registry.RenderEditable`, `editmode`
  im Template-Data; `asset_ids_csv` als abgeleiteter Schlüssel für die
  Galerie). Der Iframe-Editor leitet Editable-Änderungen über
  `patchEditable` in die Brick-Daten (Bild-/Link-Patch = voller Payload,
  Input/WYSIWYG/Select-Patch = Feldwert über den Editable-Namen,
  assetlist wird kommasepariert zum Array); der Link-Brick verwendet
  denselben Link-Renderer und dasselbe Bearbeitungsmodal wie normale
  Editables. Richtext-Bricks starten direkt mit dem gemeinsamen WYSIWYG-
  Editor. Bild-Editables beziehen Alt-Text und Titel aus den Asset-Metadaten;
  ein expliziter Editable-Alt-Text bleibt vorrangig. Marker außerhalb von
  Bricks bleiben Flat-Editables. Der alte Studio-Inline-Brick-Feldeditor
  (`input[data-field]`-Widgets, `dropAssetOnBrick`, Brick-Level-Asset-Drop)
  ist entfernt; Asset-Drops handhaben die Marker selbst. Stray-Dateien
  (200, build-studio.sh, test-brick.sh, commit-msg.txt) aus dem
  Core-Repo entfernt. Die laufende Instanz liefert das neue
  Skeleton-Binary über den ro-Mount `./bin/tonkago -> /app/tonkago` und
  den Studio-Build über `./studio/dist -> /app/admin-dist`
  (`docker-compose.local-build.yml`); die Bricks kommen wie bisher
  live aus dem rw-Mount. Browser-Harness für Bild-, Link- und
  Richtext-Bricks sowie die Asset-Metadatenauflösung sind ergänzt. Das
  Bildmenü bietet Bildsuche, Zuschneiden, Marker/Hotspots, Asset öffnen,
  „Im Baum“, Hochladen und Leeren. Page-Images und Image-Bricks verwenden
  denselben Studio-Handler; Crop und sichere klickbare Overlays rendert der
  gemeinsame Core-Bildpfad. Upload nutzt den konfigurierten Ordner bzw. Pfad,
  sonst wird root/uploads idempotent angelegt. Der Bild-Brick hat dafür einen
  asset_folder-Uploadordner. Leere Bild-Editables zeigen im Editmode eine
  mindestens 240×160 große Drop-Fläche; im öffentlichen Render bleibt sie
  verborgen. Bei Auswahl/Drop ersetzt die Bildvorschau den Platzhalter
  unmittelbar und das Menü erhält die zum aktuellen Asset passenden Aktionen;
  Leeren stellt den Platzhalter wieder her. Der Browser-Harness prüft den
  Ablauf für Seiten- und Brick-Bilder einschließlich Asset-Wechsel.
  Der Asset-Baum expandiert den Pfad und hebt das Ziel hervor.
  Ein separater `wysiwyg`-Brick im TonkaGoBricks-Repo demonstriert den
  gemeinsamen Inline-WYSIWYG-Marker. Die Full-Go-Suite inklusive Vet ist
  grün. Neu eingefügte WYSIWYG-Bricks erhielten bisher nur den generischen
  Platzhalter und erst nach dem Speichern den servergerenderten Marker;
  Studio erstellt den Marker jetzt sofort aus dem Feldmanifest und bindet
  denselben Inline-Editor an. Der Browser-Harness bestätigt Einfügen,
  Bearbeitung und Daten-Roundtrip. Die gemeinsame WYSIWYG-Leiste wird
  abhängig vom Platz direkt ober- oder unterhalb des aktiven Textfelds
  positioniert, passt sich dessen Breite an und folgt dem Scrollen im
  Vorschau-Iframe. Das
  Skeleton-Projekt-Binary wurde neu
  gebaut und auf Port 8080 gestartet; der `wysiwyg`-Brick ist im laufenden
  Container gemountet. Studio-Tests (80) und Build sind grün; das neue
  Bundle wird über den Dist-Mount ausgeliefert.
  Health/Ready/Admin liefern 200. Die angemeldete Dokumentvorschau konnte
  nicht geprüft werden, da der Browser zur Anmeldung führt.
  Migration 0043 bleibt angewendet (Status 43/43); diese Arbeit ergänzt keine
  Migration.

- **Plugin-Instanz erneut wiederhergestellt:** Nach einem weiteren Start
  des Core-Binarys ohne Bundles läuft auf Port 8080 wieder ein aktuelles
  Skeleton-Projekt-Binary (`tonkago:project-restore-73ff`), mit dem
  bestehenden Studio-Dist-Mount. Health, Ready, Admin und Startseite sind
  erreichbar; die angemeldete Plugin-API und beide Studio-Module wurden
  geprüft. Der vorherige Container bleibt als Rollback erhalten. Ein
  Core-only-Rebuild kann die Plugins weiterhin erneut entfernen.

- **Plugin-Untertabs:** Shop und Newsletter verwenden für ihre Bereiche
  weiterhin dieselbe `SectionSubnav` wie Dokumente, nun mit Symbolen und
  Beschriftung nur beim aktiven Tab. Bundle-Tests und ein Wechseltest
  aller zugehörigen Iframe-Routen sind grün. Das Projekt-Image
  `tonkago:plugin-tabs-73ff` läuft auf Port 8080 mit dem bestehenden
  Studio-Build; Shop und Newsletter sowie der Tabwechsel wurden angemeldet
  im Browser geprüft. Health, Ready, Admin und Startseite liefern 200.

- **Plugin-Navigation, lokale Instanz:** Auf Port 8080 lief versehentlich
  das Core-Binary ohne Projekt-Bundles. Die Instanz verwendet wieder ein
  aus dem Skeleton gebautes Projekt-Binary mit Shop, Newsletter und Demo
  (`tonkago:project-plugins-73ff`); der bestehende Studio-Dist-Mount bleibt.
  `BundleNavigationItem.Sidebar` wird nun bis zur Plugin-API durchgereicht,
  damit Bundle-Einträge und deren Iframe-Fallback in der Symbolleiste
  erscheinen. Projekt-Build, gezielte Tests, `go vet` und `golangci-lint`
  sind grün; Health, Ready, Admin und Startseite liefern 200. Die Anzeige
  nach Anmeldung wurde noch nicht im Browser geprüft. Ein regulärer
  Core-Build via `scripts/dev.sh` baut weiterhin kein Projekt-Binary und
  kann die Bundles erneut entfernen.

- **Wiederherstellung abgeschlossen:** Bei der Icon-Umstellung wurden
  zwischenzeitlich Arbeitsverzeichnis-Änderungen zurückgesetzt und die
  nicht versionierten Verzeichnisse `internal/admin/data` und
  `static/admin` gelöscht. Verifiziert: Die substantive Core-Arbeit
  (Bundle-Navigation/Sidebar in `app.go`, `bundle.go`, `bundle_test.go`,
  `docs/bundles.md`, `internal/admin/router.go`) ist committet (9fc2812)
  und im Arbeitsverzeichnis; der Studio-Stand ist committet (e5d8b33).
  Endgültig verloren sind nur die beiden unversionierten Verzeichnisse
  (Inhalte unbekannt, nicht in Git). Der alternlose Commit 7eeada2
  (verworfene Bundle-Import-Entfernung) ist durch die committete
  Docker-Kontext-Lösung obsolet. Der ältere Stash wurde nicht angefasst.
  Link-Editables laden die Icon-Schrift nun über die von Vite aufgelöste
  URL und übernehmen die Textfarbe der Vorschau. Studio-Build und Icon-Test
  sind grün; Schriftladung, Ligaturen und Link-Dialog wurden im Browser
  geprüft. Der Studio-Build ist in der laufenden Instanz ausgerollt.

- **Studio-Bedienicons:** Zeichen und Emojis der Bedienelemente in
  Dokumentvorschau, Bäumen, Tabellen und Verwaltung auf die lokal
  gebündelte Icon-Schrift umgestellt. Textwerte und Projektinhalte bleiben
  unverändert. Die Iframe-Schrift wird über die gebündelte URL geladen.
  Studio-Build, Tests (57 pass), Schrift-Ligaturen, Bildmenü und
  Baumwechsel wurden geprüft; der aktualisierte Studio-Build läuft in der
  lokalen Instanz. Im Studio-Repo committet: Plugin-Rail/native Module
  (04556bb) und Icon-Umstellung (e5d8b33).

- **Bild-Editables/Area-Bricks vereinheitlicht (Arbeitsstand):** Image-
  Editable und Bild-Brick behalten im Editmode dasselbe servergerenderte
  Bild-Markup wie auf der Seite; die separate Einstellungsbox und
  bildspezifische Link-/Titel-Eingaben entfallen. Asset-Metadaten liefern
  Alt-Text und Titel; ein nichtleerer Editable-Alt-Text überschreibt den
  Asset-Alt-Text. Beschriftungen bleiben Bildinhalt. Das gemeinsame Menü
  bietet Suche, Crop, Marker/Hotspots, Asset-Tab, Baumposition, Upload und
  Leeren. Crops und klickbare Hotspots werden serverseitig validiert und
  gerendert; unsichere Linkziele werden abgewiesen. Der explizite Uploadordner
  wird verwendet, andernfalls wird root/uploads erstellt. Go-Suite/Vet,
  Studio-Tests, Typecheck und Build sind grün. Der Skeleton-Projekt-Build
  wurde gegen den lokalen Core-Checkout und die registrierten Bundles
  gebaut; Core-Build und Studio-Bundle laufen auf Port 8080 über
  `docker-compose.local-build.yml`. Migration 0043 ist angewendet,
  Migrationsstatus 43/43; Health, Ready und `/admin` liefern 200. Eine
  visuelle Prüfung nach Anmeldung steht aus, da der Browser zur Login-Seite
  umgeleitet wurde.

- **Studio-SDK:** Native Plugin-Module können mit `sdk.SectionSubnav` und
  `sdk.useState` eigene Untertabs in der gemeinsamen Studio-Optik aufbauen.
  Iframe-Plugins behalten ihre eigene Oberfläche; bestehende Plugin-Menüs
  werden nicht automatisch umgebaut. SDK-Tests, Typecheck und Build sowie
  Klick- und Tastaturwechsel im isolierten Browser wurden geprüft; die
  laufende Instanz liefert den neuen Studio-Build aus.
  Shop und Newsletter definieren je einen nativen Arbeitsbereich mit
  Studio-Untertabs und behalten ihre bisherigen Iframe-Seiten. Ein
  `replacesPlugin`-Menüeintrag ersetzt die alte Plugin-Navigation nur,
  wenn das native Modul erfolgreich registriert wurde. Plugins mit
  `sidebar`-Einträgen und native Module erscheinen zusätzlich als
  Buttons in der linken Icon-Leiste (PluginRail) und öffnen dort direkt
  ihren Arbeitsbereich.

- **In Arbeit — Systemeinstellungen nach Editor-Vorlage:** Die
  Systemeinstellungen sind als einheitlicher Tab mit aufklappbaren
  Abschnitten umgesetzt (Lokalisierung, Debug, Website, Dokumente,
  Navigation). Migration 0042 ergänzt die Sprachspalten
  `fallbacks` (geordnete Kette, statt der einzelnen `fallback`-Spalte)
  und `is_mandatory` sowie `sites.redirect_unknown_domains`.
  Fallback-Ketten dienen nur der Anzeige (lokalisierte Objektfelder via
  `ObjectEntry.Localized`, Übersetzungstexte via neuem `\.T` am
  Dokument-View; Texte werden pro Request-Kette vorgeladen); Selbst-
  bezüge, fremde Codes und Zyklen lehnt der Sprachservice ab.
  Pflichtsprachen verlangen lokalisierte Pflichtfelder beim Speichern,
  Wiederherstellen und Veröffentlichen in jeder Pflichtsprache
  (Fehler mit Feld und Sprache; die Prüfung läuft über
  `prepareCommand`, ohne Pflichtsprachen bleibt das Verhalten
  unverändert). Debug: Schalter `translations.debug` markiert
  Site-Übersetzungen mit `[schlüssel]`; die Debug-Mail-Umleitung
  (`mail.debug_to`, mehrere Adressen) gilt für alle Versandwege
  inkl. BCC und Newsletter, eine gesetzte ENV `TONKAGO_MAIL_DEBUG_TO`
  hat stets Vorrang, die wirksame Quelle zeigt das UI (Newsletter-
  Double-Opt-in-Ablehnung bei Umleitung auf fremde Adressen bleibt).
  Website: die Standard-Site ist in den Einstellungen bearbeitbar
  (Hauptdomain, Fehlerseite, neuer optionaler Schalter „Unbekannte
  Domains umleiten" — nur GET/HEAD, 302 zur Hauptdomain, POST bleibt
  404, Standard aus, keine Schleifen, Site-APIfeld
  `redirect_unknown_domains`). Dokumente: Aufbewahrung (Steps/Tage je
  Elementart) im Studio bearbeitbar, explizite
  `TONKAGO_VERSIONS_*`-ENVs haben Vorrang; der automatische
  Bereinigungsjob (Stunde-Takt, PostgreSQL-Advisory-Lock, Standard
  aktiviert mit Studio-Schalter) läuft im ersten Durchlauf nur als
  Report und löscht danach; bestehende Schutzregeln bleiben. Settings
  erweitern den Katalog (checkbox/number mit Min/Max, mail_list mit
  Mailbox-Validierung; `tree.page_size` 10–100 als Grundlage für die
  Pagination des parallelen Branches). Tests: Go-Suite mit DB grün
  (Fallback-Regeln, Pflichtprüfung, Mail-Präzedenz, Redirect-Fälle,
  Retention), E2E-Skript um Settings-Checks erweitert (18 Checks
  grün), Studio 51 Tests + Build grün. Offen: die Pagination selbst
  (paralleler Branch) liest `tree.page_size`; Studio-i18n bleibt
  außen vor.

- **In Arbeit — Erweiterbarkeit (Branches `feature/extensibility`):**
  Lifecycle-Hooks, Bundle-SDK und Deskriptoren sind umgesetzt und im
  Skeleton per Demo-Bundle end-to-end nachgewiesen
  (`skeleton/scripts/ext-demo-e2e.sh`, grün): Admin-Bereich mit
  Nav-Gruppe und Rechten, eigener Objekt-Feldtyp
  (`demo_color`, Deskriptor über `/fieldtypes` mit
  `label/group/editor_kind`), Custom-Editable
  (`.Doc.Editable.Custom "typ" "name"`, Ordner via
  `scripts/ext-demo-setup.sh`), Brick mit eigenem CSS
  (Manifest `css`/`scripts`, Auslieferung `GET /brick-assets/<key>/<file>`
  mit Whitelist, Sammlung `.Doc.BrickCSS`/`.Doc.BrickScripts`
  bereits im View-Konstruktor wegen Theme-Head-Order),
  BeforePublish-Veto (`HookVetoError` → 409 mit Hook-Nachricht),
  Worker und öffentliche Route. Weitere Bausteine: `internal/hooks`
  (Before synchron mit Abbruch in Registrierungsreihenfolge, After
  best-effort; Wiederherstellen zählt als save, Papierkorb-Restore als
  create, Systemaktionen UserID 0), öffentliches Paket `bundle`
  (Host: rechte-gescopede Objekt-Verwaltung, `Can`, Klassen, Mails —
  kein *AppState; `Access.UserID == 0` = Systemaktion), optionale
  Bundle-Interfaces (HookProvider, FieldTypeProvider,
  WorkerProvider, PublicRouteProvider, MigrationProvider, HostAware),
  `tonkago.RegisterFieldType` öffentlich, Plugin-Routen-Prechecks
  (Session, CSRF ab POST, Manifest-Permissions), Rechteprüfung
  dokumentiert in `docs/bundles.md`. ARCHITECTURE.md hat einen
  verbindlichen Abschnitt §Erweiterbarkeit (Erweiterungspunkte-Matrix,
  Deskriptoren statt 4 Registrierungsschichten, D4 nativer
  Studio-Module bewusst zurückgestellt); Doc-Drift behoben
  (studio/, embed-Claims, doppelte Roadmap, Newsletter-Prosa →
  AGENTS.md). Gefixt unterwegs: Plugin-Routen und der
  `/plugins`-Endpunkt lasen die User-ID als String statt int64 und
  hielten gültige Sessions für leer (Plugin-Bereich war faktisch
  unbetretbar); Klassen-Keys werden lowercased (Adapter-Test nutzt
  `demoitem`). Die Studio-UI-Grundlage (Feature-Ordner, Workspace-
  Tabs, Plugin-Iframe-Layout, Dialog-Fokus) aus dem separaten
  Worktree `feature/studio-ui-foundation` ist in den
  Studio-Branch gemerged (d1d9bda; 41 Tests + Build grün),
  der Core-Gitlink aktualisiert; Ausrollen des Studio-Builds in der
  Dev-Instanz über den neuen ro-Mount
  `docker-compose.studio-dist.yml` (`/admin` liefert den neuen
  Bundle-Hash; healthz/admin/Startseite 200). Offen: Studio-seitige
  generische Widgets nach `editor_kind`, iframe-Bridge (D3), native
  Studio-Module (D4, zurückgestellt); Merge in `main` nach Prüfung.
  Achtung: Das Skeleton-Demo läuft nur mit dem Core-Stand des
  Branches (Bundle-SDK); das alte Projekt-Image (Checkpoint) hat den
  Stand noch nicht.
  Weiterer Stand: Studio-seitige generische Widgets nach
  `editor_kind` sind umgesetzt (ObjectTab löst den Widget-Typ über den
  Deskriptor auf, Special-Widgets für E-Mail/Anrede/Multiselect
  bleiben; unbekannte Typen fallen auf Text zurück) und der
  Iframe-Editor liest `data-tonkago-editor-kind` aus dem
  Editmode-Marker (Renderer setzt das Attribut aus dem
  Editable-Manifest `editor_kind`). Die iframe-Bridge (D3) läuft:
  `pluginBridge.ts` + `PluginBridgeHost` in der Studio-Shell,
  same-origin postMessage mit Umschlag
  (`tonkago-bridge`), Aktionen ping/session (ohne CSRF-Token)/toast/
  refresh/open/selector; Toast-Stack und Selector-Mount im Layout,
  Tests (5) und Build grün, Protokoll in `docs/bundles.md`
  dokumentiert. Das Projekt-Image wurde erneuert
  (`tonkago:test` auf Basis des vorherigen Images neu gebaut, vorheriger
  Stand als `tonkago:pre-extensibility-checkpoint` gesichert): Die
  Dev-Instanz läuft nun mit dem Core-Stand des Branches
  (healthz/admin/Startseite 200, Plugin-Guard aktiv, neues
  Studio-Bundle `index-x8_aV2G7.js` live); das Skeleton-Demo läuft
  damit auch in der echten Instanz. D4 (native Studio-Module) bleibt
  zurückgestellt. Die Änderungen sind in `main` (Core/Studio) und
  `master` (Skeleton) gemerged.
  D4 ist inzwischen umgesetzt: `BundleManifest.StudioModule` zeigt auf
  ein vom Bundle bedientes ES-Modul (z. B.
  `/admin/plugins/<key>/studio-module.js`), das die Studio-Shell nach
  `/plugins` dynamisch importiert und `init(sdk)` ausführt
  (`sdk/studioSdk.ts`, `sdk/sdkStore.ts`, Loader in der Layout-Shell;
  kaputte Module werden mit Warnung übersprungen). Registries:
  eigene Workspace-Tabs (`registerTab`, URL `/admin/module/<kind>`,
  `ModuleTab`-Renderer), Nav-Einträge im Erweiterungsmenü,
  Kontextmenü-Einträge in den drei Bäumen und native Feld-Widgets, die
  die generischen `editor_kind`-Widgets im ObjectTab schlagen. Das SDK
  bindet die Host-React-Instanz (`sdk.h`/`render`) — Bundles bündeln
  kein zweites React; Toasts laufen über einen gemeinsamen Store mit der
  iframe-Bridge. Studio-Tests (50, inkl. SDK-Registries, Loader und
  Tab-Roundtrip) und Build grün; Protokoll in `docs/bundles.md`
  dokumentiert; das Skeleton-Demo liefert ein Beispielmodul (E2E prüft
  Manifest-Pointer und Modul-Auslieferung).
- **Thumbnail-Pipeline:** Die vorhandenen Modi `focus`, `fit`
  und `stretch` werden nun unterschiedlich verarbeitet; der Thumbnail-Cache
  berücksichtigt Konfiguration und Asset-Metadaten. Das Aktualisieren
  bestehender Konfigurationen verlangt keinen nicht übergebenen Namen mehr.
  Fehlende Fokuskoordinaten verwenden die Bildmitte, explizite Nullwerte
  bleiben gültig.
  Eine geordnete Transformationskette mit zehn Schritten wird gespeichert
  und im Studio bearbeitet. GIF-, TIFF- und AVIF-Ausgabe sowie die
  Originalformat-Auswahl sind ergänzt; GIF-Animation ist konfigurierbar.
  Responsive Media-Query-Varianten werden in `<picture>` ausgegeben und
  pro Variante gecacht. Transformationsketten können je Variante
  abweichen; Qualität, Format, Pixeldichte und erweiterte Bildoptionen
  sowie Gruppe und Beschreibung liegen in den allgemeinen Einstellungen.
  Bestehende Größen-/Moduseinstellungen werden beim Laden im Editor für die
  Bearbeitung in Transformationen überführt; variantenbezogene Overrides
  globaler Optionen entfallen dabei im Editor. Erst Speichern schreibt die
  Umstellung, die Größe oder Ausschnitt verändern kann. Es gibt keine
  zusätzlichen Umstellungsdialoge oder Datenbankmigration. Neue
  Konfigurationen behalten ohne Transformationen bei 1× die Originalgröße.
  Die eigene Verarbeitung pro Variante ist direkt auswählbar und die
  Checkbox im Studio-Layout korrigiert. Tests und synthetische
  Browserprüfungen liefen erfolgreich; der Studio-Build ist lokal ausgerollt.
  Breakpoints sind im Studio als Media-Query-Tabs mit Presets bearbeitbar
  und sortierbar; doppelte Media Queries werden abgewiesen. Dafür wird die
  gemeinsame `SectionSubnav`-Komponente verwendet, die auch Dokumente,
  Assets und Objekte für ihre Abschnitts-Tabs nutzen.
  Farbprofil-Erhalt, ICC-Umwandlung, Metadaten, Cropbox, SVG-Rasterung und
  Download-Verhalten sind global konfigurierbar.
  SVG-Uploads werden vor Speicherung sanitisiert; Rasterung läuft begrenzt
  über librsvg. AVIF benötigt `avifenc`, ICC-Umwandlung ImageMagick und
  Metadaten-Erhalt `exiftool`; AVIF-Eingabe wird noch nicht unterstützt.
  Bildgrößen und GIF-Frames sind begrenzt. Go-Tests, `go vet`, gezieltes
  `golangci-lint`, Studio-Typecheck/Build und isolierte PostgreSQL-Tests
  liefen erfolgreich. Template-Helper und Bild-/Galerie-Bricks unterstützen
  Presets und responsive HTML mit 1x-/2x-Ausgabe; die bisherige URL behält
  ihre konfigurierte Pixeldichte. Bei Transformationsketten wird die
  Pixeldichte nachträglich skaliert; 2x gewinnt nach einer Verkleinerung
  keine zusätzlichen Bilddetails. Die Änderungen sind im lokalen
  Skeleton-Projekt-Image `tonkago:thumbnail-editor-project-checkpoint`
  ausgerollt; Migration 0041 ist angewendet. `tonkago:test` zeigt ebenfalls
  auf dieses Image; das vorherige Projekt-Image bleibt als
  `tonkago:pipeline-project-checkpoint` verfügbar.
  Vorher wurde ein lokales Datenbank-Backup erstellt. `/healthz`, `/admin`
  und die Startseite liefern HTTP 200; das ausgelieferte Studio-Bundle
  entspricht dem Build.   AVIF-Eingabe wird weiterhin nicht unterstützt.
  Die Auswahl der Übersetzungsbereiche
  bleibt offen; vorhandene Übersetzungen sollen Studio zugeordnet werden.
- **Stand:** 2026-12-10, 08:35 UTC (Bild-Editables mit Crop/Hotspots aktualisiert und ausgerollt)
- **In Arbeit — editor-typisches Form-SDK (getestet, im
  Core/Skeleton committet):** Das `site`-Contract gibt geschützten
  Formularen die volle Objektverwaltung mit Systemidentität:
 `EnsureFolder` (Ordnerpfad inkl. Anlage, Editor-
  createFolderByPath), `UniqueKey` (Bereinigung + -2/-3-Suffixe gegen
  alle Geschwister-Keys), `Publish`/`Unpublish`, `Update`
  (validierte neue Version; veröffentliche Objekte bleiben live
  unverändert bis zum nächsten Publish) und `Delete` (nur Papierkorb,
  nie Hard-Delete). `NewObject.Published` legt Objekte direkt
  veröffentlicht an. E-Mail-Contract um BCC erweitert (nur Envelope,
  kein Bcc-Header; Debug-Umleitung gilt auch für BCC). Flash-Meldungen
  als signiertes, einmal lesbares Cookie (`FormResult.Flash` →
  `{{ .Form.Flash }}`, TTL 30 min). Template-Funcs (`dict`, `slice`,
  `contains`) sind über `tonkago.TemplateFuncs()` exportiert. Tests
  mit isoliertem PostgreSQL und ohne DB sind grün. Das Skeleton hat
  die Formular-Bibliothek `forms/` (Feldtypen in Go, Parse/Bind,
 editor-typisches Save, Aktions-Dispatcher für Buttons), das
  Umfrage-Demo (Anlegen/Bearbeiten/Löschen/Publish + Bestätigungsmail
  mit BCC) und das Kontakt-Demo auf die Bibliothek umgestellt; die
  Demo-Klassen kommen aus `scripts/demo-setup.sh`.
- **Entscheidung Skeleton-Rolle:** Das Skeleton ist eine einmalige
  Installations-/Strukturvorlage für das Startprojekt: Templates,
  Controller und `demo-setup.sh` (Demo-/Formularseiten, Shop-Produkte,
  Bestätigungsdokumente in einer laufenden Instanz) gehören zur
  einmaligen Anfangsaufsetzung. Laufende Projekte entwickeln sich danach
  eigenständig; wiederverwendbare Funktionalität gehört in Bundles
  (TonkaGoShop, TonkaGoNewsletter), nicht ins Skeleton. Core und Studio
  liefern keine Projekt-Demos.
- **Bundles:** TonkaGoShop (`/var/www/TonkaGoShop`),
  TonkaGoNewsletter (`/var/www/TonkaGoNewsletter`) und das neue
  TonkaGoAI (`/var/www/TonkaGoAI`, GitHub `TonkaGo/TonkaGoAI`,
  privat) sind separate Git-Repos als kompilierte Bundles (Shop-Muster:
  Manifest + `/admin/plugins/{key}`-Handler) und im Skeleton via
  `WithBundle` registriert. Der AI-Bundle ist Grundgerüst-Stand
  (Manifest `ai`, Admin-Sektionen Übersetzung/Seitenbau/Seitenprüfung/
  Automatisierungen unter `/admin/plugins/ai`, natives Studio-Modul,
  Recht `ai.manage`; alle Sektionen Platzhalter, Tests grün):
  geplant sind Auto-Übersetzung ganzer Seiten, KI-Seitenbau/Templates
  (nur über Editables/Bricks, nie direkte Core-/Studio-/Plugin-
  Eingriffe), Website-Fehlerprüfung, n8n-artige Automatisierungen und
  eine WYSIWYG-Erweiterung zum Text-Umschreiben. Bestehende
  Core-Funktionen (Dokument-/Draft-API, Übersetzungsverlinkung,
  Jobs/Worker, Bundle-SDK) sollen bevorzugt wiederverwendet werden;
  neue Schnittstellen erfordern Rückfrage. Der Shop-Bundle baut den kleinen öffentlichen
  Shop (Katalog, Produktdetail, Direkt-Bestellung über die
  Formular-Pipeline, Bestellungen als `shop_order`-Objekte,
  Bestätigungsmail mit BCC); `demo-setup.sh` legt Shop-Klassen,
  Beispielp produkte, Seiten und Bestätigungsdokument an.
  **Shop-Admin-Einstellungen (diese Sitzung):** Das native
  Studio-Modul hat fünf neue Tabs — Versand (`shop_shipping`, CRUD
  mit lokalisiertem Titel, Gewichte-Staffel, Abholung), Rabatte
  (`shop_discount`, CRUD), Kunden (`shop_customer`, Bearbeiten),
  Zahlungen (`shop_payment`, CRUD) und Einlösungen
  (`shopredemption`-Ledger, lesend). Alle Schreibpfade laufen über
  die Core-Objekt-API; lokalisierte Felder werden als Sprach-Map
  gesendet (Core-Validierung sonst `type`-Fehler). Bricks
  (`shop-product-list`, `shop-cart`, `shop-add-to-cart`) liegen jetzt
  im Bundle (`bricks/`, BrickProvider, Projekt-Override möglich).
  Agent-Übersicht aller Funktionen und offenen Wünsche:
  `TonkaGoShop/docs/FUNKTIONEN.md`. Verifiziert: Go-Tests,
  `bun build`-Syntaxcheck, Live-Roundtrip auf 8080 (Seiten 200,
  Objekt-API Anlegen/Validieren/Löschen). **Zielgerichtete Regeln
  + Studio-Modal (Folgesitzung):** Rabatte und Zahlungsarten
  (`shop_discount`/`shop_payment` mit `target`/`customer_email`/
  `group`; `shop_customer.group`) gelten für alle / einen Kunden /
  eine Kundengruppe — Checkout-Identität ist die eingegebene
  E-Mail, die Gruppe kommt vom gespeicherten Kundenobjekt.
  Zahlungsanbieter eingebaut: Rechnung, Vorauskasse, Ratenzahlung
  (Registry in `shop/payments.go`); ohne `shop_payment`-Objekte
  Fallback Rechnung für alle. Checkout mit Zahlungsart-Auswahl
  (Skeleton-Template). Alle Shop-Dialoge sind als Studio-Modal
  nachgebaut (Header mit Schließen, Footer-Leiste, ESC/Backdrop);
  jede Listen-Zeile hat ein `↗`-Icon „Objekt im Studio öffnen"
  (`/admin/objects/<id>`, neuer Tab). Live-Klassen migriert
  (`shop_payment` neu, Ziel-/Gruppen-Felder ergänzt), Shop-Commit
  `740f7fd`, Skeleton `673ed68`. **Länder-Selector + Versandpreise
  pro Land (Folgesitzung):** Core-Feldtypen `country`/`countries`
  (ISO-3166-1-alpha-2-Registry + Validierung,
  `internal/core/fields/countries.go`) mit Studio-**CountryPicker**
  (durchsuchbares Modal, Flaggen-Chips, lokalisierte Namen via
  `Intl.DisplayNames`; als Formularelement wiederverwendbar).
  Shop: `shop_shipping.countries` + `country_prices` (Länderpreis
  gewinnt gegen Grundpreis/Staffel), Checkout-Zielland (`country`
  an `shop_order` eingefroren), Shop-Admin mit Länder-Preiszeilen.
  **Strukturierte Adressen + globale Picker (Folgesitzung):**
  Adressen an `shop_order`/`shop_customer` als
  `<prefix>_street/_house_number/_postal_box/_zip/_city/_country`
  (Prefixe `address`/`billing`, Live migriert, Legacy-Freitext
  bleibt formatiert); Backend `shop/address.go` (Validierung,
  `country` aus Lieferadresse, signierter Payload trägt die Teile).
  Studio: `AddressFields` (Strasse/Hausnummer/Postfach/PLZ/Ort +
  globaler `CountryPicker`), Picker öffnen nach oben wenn unten
  kein Platz ist (`PickerPopover.opensUp`, Listen mit max-height),
  echte Flaggen-SVGs (lipis/flag-icons, 278 Assets in
  `public/flags/` + `ui/flags/`, `scripts/fetch-flags.sh` auf die
  volle `country.json`-Liste umgestellt; `en` → GB; Sprach-Anlage
  mit allen 190 ISO-639-1-Sprachen + Flaggen; Sprachen-Sidebar mit
  Flagge statt Erdkugel). Shop-Admin: gleiche Combobox
  (`buildCountryPicker` mit Suchliste + Flip) in Adressgruppen und
  Länderpreis-Zeilen; alle Dialoge im Studio-Modal- +
  `modal-form`-Layout mit Studio-Tokens. Verifiziert: Shop-E2E
  komplett grün (strukturierte Adresse eingefroren, Katalog/
  Varianten/Rabattcode/Warenkorb/Bestätigung/Vermietung/Versand/
  Tracking), Studio-Tests 124/124.
 **Editor-Feldtypen + Bricks aus Referenzprojekt (Folgesitzung):**
 Abgleich gegen landscapehunter.ch-2026-studio:
  Referenz-Klassen nutzen nur Standardtypen (bereits vorhanden);
 die echten Lücken waren Editor-Datentypen ohne TonkaGo-Äquivalent.
  Neu im Core (je eigene Datei + Validierung + Unit-Tests):
  `password`, `slider` (Optionen min/max/step), `color` (RGBA),
  `urlslug`, `language`/`languages`, `daterange`, `quantityvalue`,
  `link` — Deskriptoren bei `/fieldtypes`; Live-Roundtrip
  (Klasse+Objekt anlegen, ungültige Werte je Feld abgewiesen).
  Studio: ObjectTab-Widgets für alle neuen Typen (Slider+Zahl,
  Farb-Picker, URL+interner Hinweis, globaler LanguagePicker,
  Von-Bis, Wert+Einheit; `LanguagePicker` mit `multiple`),
  Serialisierung + 10 neue Katalogschlüssel × 5 Sprachen.
  Bricks (TonkaGoBricks): `grid` (1-2/1-3-Layout, nach dem
 Editor-Grid-Areabrick), `slider`, `button`, `video` — live in
  der Bricks-API. Core `bf8fd86`, Studio `795122e`.
 **Select Options (Editor-Abgleich, Folgesitzung):** Zentrale
  Wert/Label-Listen (`select_options`, Migration `0050`, API
  `/select-options`, Recht `classes.manage`); `select`/
  `multiselect`-Felder referenzieren sie per `options_provider`
  (Parser exklusiv zu statischen Optionen, nur diese zwei Typen),
  der Object-Service löst die Werte vor jeder Validierung auf
  (fail-closed), der Klassen-Editor bietet die Liste als Select,
  der Objekt-Editor zeigt die Label. Shop: `shop_payment.provider`
  → Liste `shop_providers` (Live migriert), E2E grün. Offen aus
 dem Editor-Menü: Object Bricks, Classification Store,
  Bulk-Import/-Export (als nächste Slices geplant).
 **Select-Options-Seite + Mengenwerte nach Editor-Vorlage
  (Folgesitzung):** Auswahllisten-Editor als Master/Detail wie
 Editor (Allgemein mit Gruppe/`admin_only`-Migration `0051`,
  Optionen-Tabelle inline editierbar, Verwendungen via
  `/select-options/{key}/usage` — Klassen/Felder, Klick öffnet
  die Klasse); neue Grid-Seite **Mengenwerte** (Migration
  `0052_quantity_values`, API CRUD + CSV-Export/Import,
  Umrechnung `ConvertToBase`, Grid mit Suche/Sortierung/
  Pagination/20er-Seiten + Edit-Modal). Nur vorhandene
  Studio-Bausteine verwendet/erweitert (`Modal`, `grid-table`,
  `ActionFooter`, settings-check). 25 neue Schlüssel × 5
  Sprachen (1134 gesamt), live installiert. Offen: Object
  Bricks, Classification Store, Bulk-Import/-Export (Objekte).
  **Ausbau-Leiter klein→gross** (in `FUNKTIONEN.md`): 1 Länder/
  Versand (gebaut), 2 Währungen **(gebaut: `shop_currency`-Kurse
  + Produktpreise je Währung + Auto-Umrechnung, Fallback
  Feld→Kurs→Fehler; nur veröffentlichte Kurse wirken; Checkout-
  Auswahl `currency`, eingefroren auf der Bestellung)**,
  3 MwSt je Land mit B2B-Befreiung (Firma/Gruppe 0 %), 4 Sichtbarkeit/
  Filter pro Land/Gruppe/Kunde, 5 Versand-Kategorien
  (Brief/Post/Spedition/Abholung), 6 Feature-Schalter (Module
  an/aus). Empfehlung: 2 → 4 → 5 → 3 → 6. Newsletter
  behält die Mechanik vorerst im Core (Consent, Empfänger, Queue);
  die Übersiedlung in das Bundle folgt mit dem Bundle-SDK
  (Host-Injection, Worker-Lebenszyklus, eigene Migrationen,
  öffentliche Routen). Achtung: Ein Hintergrund-Agent (Copilot)
  committet regelmäßig Snapshots und hat zwischenzeitlich
  Arbeitsdateien geleert/verworfen; der Zustand vor dem Reapply liegt
  im Stash `agent-state-backup-before-forms-reapply`.
- **Studio-Zwischenstand:** Die rechte Dokument-Sidebar hat eine links
  angeordnete Symbolleiste und eine Block-Palette mit Klick und Drag-and-drop.
  Build, Tests und isolierte Vorschau sind geprüft; die laufende Instanz
  verwendet den neuen Studio-Build. Controller-Schnittstelle und
  Newsletter-Massenversand stehen weiterhin aus.
  Die Vereinheitlichung von Formularen, Tabellen und globalen Styles ist
  umgesetzt: kein rohes `fetch` mehr außerhalb von `api/client.ts`
  (Bäume, Übersetzungen, Modals und Upload laufen über den Client; der
  Client setzt bei `FormData` keinen JSON-Content-Type), Bestätigungen
  laufen über `uiConfirm` statt `window.confirm`, hartcodierte Farben in
  den Komponenten-Styles sind durch `--tonkago-*`-Tokens ersetzt (neue
  Tokens: surface-inverse, text-inverse, warning-surface/-border).
  Tabellen nutzen die gemeinsamen Grid-Klassen, Aktionsleisten
  `ActionFooter`. Tests (46) und Build sind grün; der neue
  Studio-Bundle-Hash ist in der Dev-Instanz live.
- **Architektur:** Go-Core (`internal/`) + React-Studio (`studio/`) +
  Kundenprojekte als Skeleton (`/var/www/skeleton`). Datenhaltung
  PostgreSQL mit JSONB-Datenmodell (`objects.data`, GIN-Index,
  Relations-Mirror) — kein dynamisches DDL-Tabellenmodell.
- **Feature-Stand (alles live verifiziert + Tests):**
  - Studio: Dokument-/Asset-/Objekt-Bäume mit Drag&Drop und
    Kontextmenüs, Dokument-Editor mit Iframe-Vorschau und
    Geräte-Simulation, Asset-Tab mit Bildbearbeitung und Thumbnails
    (webp/auto + high_resolution), Objekt-Editor mit
    Sprachumschalter, Grid-Übersichten mit Zeilauswahl,
    Batch-Löschen, CSV-Export und Spaltenwahl
  - Verwaltung: Rollen mit Workspace-Grants und Klassen-Whitelist
    (`allowed_classes`), Benutzer, Sprachen, Übersetzungen,
    Thumbnails, Feldsammlungen, Tags, Vordefinierte Properties,
    E-Mail-Log, Papierkorb, Cache-Aktion
  - Element-Funktionen: Extras (Properties/Tags/Notizen),
    Abhängigkeiten (inkl. Editables→Assets), Zeitpläne (Dispatcher),
    Edit-Lock, Workflow-Status, Notifications, Quick-Search (Ctrl+K),
    Element-Selector-Modal
  - Dokumente: Draft/AutoSave, Publish/Unpublish, Versionen mit
    Restore, Convert-API (Control aus der Seiten-UI entfernt),
    Übersetzungs-
    Verlinkung, Sites (Domains, Redirect-to-Main, Sprach-ErrorDocs),
    E-Mail-Dokumente mit SMTP-Versand + Log
  - Klassen: Formular-Editor + Layout-Designer, Import/Export (JSON),
    Feldsammlungen, Style-Elemente (Label/Hinweis/Breite), erste
    zusätzliche CRM-/Datum-/E-Mail-Feldtypen; Grundeinstellungen über
    den Wurzelknoten, Feldtyp-Umwandlung über das Feld-Kontextmenü
  - Studio-Navigation: Dokumente, Assets und Objekte nutzen die
    gemeinsame Abschnittsnavigation für ihre Bereiche; Objekt-Klassentabs
    liegen im Bearbeitungsbereich und spiegeln die Klassenvorgaben.
    Bestehende Objekte werden über den Baum umbenannt; ihr Schlüssel
    erscheint nicht im Bearbeitungsformular; die Klassenauswahl im
    Anlege-Kontextmenü wird an den Dialog übernommen
  - Sicherheit: Argon2id, CSRF, Login-Rate-Limiter, WYSIWYG-
    Allowlist-Sanitizer (`internal/core/htmlsan`), Session-Rotation
- **Dev-Runtime:** Docker-Compose (Postgres, Redis, OpenSearch),
  Theme-/Bricks-Mounts env-basiert (`TONKAGO_THEMES_HOST_DIR`/
  `TONKAGO_BRICKS_HOST_DIR` — aktuell auf das Skeleton-Theme
  „Tonka-Rösterei" umgestellt), Demo-Seite via
  `skeleton/scripts/demo-setup.sh` reproduzierbar anlegbar.
  In der aktuellen Dev-Instanz liegt die Testklasse
  `testklasse_alle_feldtypen` mit der Feldsammlung `test_merkmale`.
  Die laufende Instanz verwendet `tonkago:project-checkpoint` mit dem
  Skeleton-Projekt-Binary und dem aktuellen Studio-Build. Migrationen bis
  0036 sind angewendet; vor dem Rollout wurde ein lokales Datenbank-Backup
  erstellt. Mailpit ist aktiv und fängt den SMTP-Verkehr lokal ab. Das Image
  wurde aus dem vorhandenen Runtime-Image sowie lokal gebauten Projekt- und
  Studio-Artefakten erstellt, nicht über das Core-Dockerfile. Ein normaler
  Aufruf von `scripts/dev.sh` baut weiterhin das Core-Binary und stellt das
  Projekt-Image nicht automatisch wieder her.
- **Docker-Start-Falle (behoben 2026-12-12):** Ein nacktes
  `docker compose up -d` startet `tonkago:test` (2 Tage altes Image mit
  Einzel-Migrationen 0001–0042, ohne Shop-Bundles). Gegen die auf
  Version 49 migrierte DB (Squash `0001_init.sql` + 47/48/49, Registry
  mit Lücke bei Version 3 aus dem Legacy-Import) scheitert goose mit
  „detected 1 missing (out-of-order) migration … version 3" und der
  Container läuft in einer Restart-Schleife — der klassische
  „jeden Morgen kaputt"-Fall. Fix: Dev-Instanz immer über
  `scripts/dev.sh` (neu verdrahtet auf
  `docker-compose.yml` + `docker-compose.local-build.yml`, Host-Binary
  aus `/var/www/skeleton` + `studio/dist`) starten; `Migrate` nutzt
  `goose.WithAllowOutofOrder(true)`, damit squashed Registry-Zeilen
  den Start nie blockieren. Zusätzlich fehlte das `Document`-Schema
  in `openapi/admin-v1.yaml` (`/documents/grid`) — damit brach der
  Studio-Codegen im Docker-Build ab; Schema ergänzt, Codegen lokal
  verifiziert. Offener Rest: `docker compose build` braucht Netz
  (`proxy.golang.org` EOF am 2026-12-12) — das Image ist deshalb
  noch das alte; für die Dev-Instanz irrelevant, solange sie über
  `local-build` läuft.

- **In Arbeit — Profil und Studio-Layout:** Profilmenü mit Abmelden und
  Self-Service für Name, E-Mail, Sprache und Passwort, kompaktere Tabs und
  Blockleiste sind im Arbeitsverzeichnis umgesetzt. Passwortwechsel prüft
  das bisherige Passwort und erneuert die aktuelle Session und deren
  CSRF-Token; andere bereits bestehende Sessions bleiben gültig. Profil-API
  und isolierte Browserprüfungen sind getestet; der Zwischenstand ist im
  lokalen Projekt-Image ausgerollt.
- **In Arbeit — einheitliche Referenzauswahl:** Die Objekt-Relationsprüfung
  lehnt beim Anlegen, Speichern und Wiederherstellen fehlende Ziele,
  Ordner und nicht erlaubte Klassen ab; lokalisierte Felder und
  Feldsammlungen werden berücksichtigt. Die globale Auswahl inklusive
  gemischter Referenzen, Migration, Berechtigungsprüfung, konfigurierbarer
  Filter und Editables ist noch offen. Der aktuelle Zwischenstand ist auf
  ausdrücklichen Wunsch lokal im Projekt-Image
  ausgerollt. Der Klassen- und Feldsammlungseditor bietet Auswahl für
  Elementarten, Objektklassen und Asset-/Dokumenttypen; typisierte
  Relationen und Asset-Felder nutzen eine erste Auswahl im Objekteditor.
  Die Prüfung bestehender Werte bei
  Änderungen der Definition, vollständige Migration und die systemweite
  Integration fehlen noch; dieser Stand ist nicht produktionsreif.
  Asset-/Relations-Konvertierungen warnen nun vor Datenverlust, statt
  vorhandene IDs als Ziele einer anderen Elementart fehlzuinterpretieren.
  Die Anzeige der Elementarten und Untertypen für `relation` und `relations`
  ist durch Studio-Tests und im lokalen Browser geprüft.
  Der Feldinspektor gruppiert die Untertypfilter nun aufklappbar nach
  Elementart; ohne Elementart-Einschränkung sind alle Arten angehakt.
  Ungültige Feldsammlungsdaten werden im Objekteditor nicht mehr still
  durch eine leere Sammlung ersetzt; der Fehler blockiert das Speichern.
- Die Seiten-, Asset- und Objektbäume zeigen Verbindungslinien mittig
  unter den Ausklapppfeilen; die erste Eintragsebene hat keine Linie
  und keinen zusätzlichen Einzug. Blätter und Ordner sind unabhängig
  von der Ausklappbarkeit ausgerichtet. E-Mail-Dokumente tragen ein
  Briefumschlag-Symbol. Die Baumabschnitte bleiben geöffnet; die
  Wurzelknoten sind ohne Ausklapppfeil und Einzug dargestellt.
- **Geplant — Newsletter:** E-Mail-Templates als Skeleton-Dateien mit
  Editables; personalisierte Empfänger aus einer gefilterten Objektklasse,
  nur mit aktiver und bestätigter Einwilligung und Abmeldemöglichkeit.
  Dauerhafte Warteschlange mit globaler ENV-konfigurierbarer Drosselung
  (Standard 60 E-Mails/Stunde) und Pause bei SMTP-Fehlern. Fortsetzen
  überspringt bestätigte und unklare Sendungen; unklare bzw. fehlgeschlagene
  Empfänger werden anschließend mit optionalem erneutem Versuch angezeigt.
  Bei unklarer SMTP-Übergabe kann ein erneuter Versuch ein Duplikat erzeugen.
  Als vorbereitender Baustein unterscheidet der SMTP-Sender im
  Arbeitsverzeichnis eine fehlende DATA-Bestätigung von einer expliziten
  Ablehnung; ein fehlgeschlagenes QUIT nach bestätigter Annahme gilt nicht
  als fehlgeschlagener Versand. Das E-Mail-Log unterscheidet unklare
  Zustellungen und das Studio warnt beim manuellen Versand vor möglichen
  Duplikaten; dieser Zwischenstand ist lokal ausgerollt.
  Getrennte E-Mail-Templates mit Editables,
  Draft und Vorschau sowie ein Skeleton-Beispiel sind im Arbeitsverzeichnis
  ergänzt. Beim Versand dieser Templates müssen Links und Bildquellen
  derzeit absolut sein; relative Ziele werden mit Fehler abgewiesen.
  Mit lokalem Fake-SMTP getestet und im lokalen Projekt-Image ausgerollt.
  Der personalisierte Massenversand ist noch nicht implementiert.
  Kontaktformular- und Newsletter-Versand sollen denselben E-Mail-Dokumenttyp
  und dieselben Templates verwenden, ohne Unterteilung nach Verwendungszweck.
  „Newsletter“ ist lediglich der Name eines Beispiel-Templates; die
  Kontaktformulare werden im Skeleton-Template erstellt. Projektseitige
  MVC-Controller sollen die Verarbeitung, Objektfeldwerte und E-Mail-
  Empfänger selbst definieren und dabei Core-Hilfsfunktionen verwenden.
  Einwilligungen verwaltet TonkaGo nun im Arbeitsverzeichnis pro Site und
  Adresse mit 48 Stunden gültigem Double-Opt-in, Zustimmungstext und
  Historie. Formular-Controller können Bestätigungsmails mit demselben
  E-Mail-Dokumenttyp versenden. Bestätigung und Abmeldung erfordern nach
  GET jeweils einen POST; Tokens werden nur als Hash gespeichert. Eine
  Debug-Umleitung auf andere Empfänger wird für Anmeldungen abgewiesen.
  Der Ablauf ist mit isoliertem PostgreSQL und Mailpit getestet und lokal
  ausgerollt. Das Newsletter-Beispiel benötigt weiterhin ein separat
  konfiguriertes Bestätigungsdokument. Eine persistente Queue-Grundlage mit eingefrorenen
  Nachrichten, globaler Drosselung, Zustellhistorie und explizitem Retry
  für fehlgeschlagene oder unklare Versuche ist im Arbeitsverzeichnis
  ergänzt und mit isoliertem PostgreSQL getestet. Wiederaufnahmen überspringen
  diese Versuche; abgelaufene Claims werden als unklar markiert. Frische
  Abmeldetokens werden erst beim Versand erzeugt, die Queue speichert nur
  einen Platzhalter. Die Queue prüft einen tatsächlichen absoluten
  Abmeldelink und gleicht die eingefrorene Empfängeradresse mit der
  bestätigten Einwilligung ab; die Snapshot-Erstellung prüft die Zuordnung
  des Links zur richtigen Site. Der Worker-Versand
  und der erzeugte Abmeldelink sind zusätzlich mit isoliertem PostgreSQL
  und Mailpit getestet.
  Für die spätere Empfängerauswahl soll der Veröffentlichungsstatus pro
  Kampagne wählbar sein. Mehrfach vorkommende E-Mail-Adressen sollen vor
  dem Versand geprüft bzw. übersprungen und zur anschließenden Bereinigung
  sichtbar gemacht werden; Versandversuche werden je Empfänger protokolliert.
  Eine noch nicht angeschlossene Auswahlgrundlage liest Objekte und
  bestätigte Site-Einwilligungen konsistent, berücksichtigt Klassen- und
  Pfadrechte, Veröffentlichungsstatus und JSON-Filter und meldet Dubletten
  sowie ausgeschlossene Objekte. Vorerst werden nicht lokalisierte
  E-Mail-Felder unterstützt. Ein ebenfalls noch nicht angeschlossener
  Kampagnenservice rendert personalisierte Snapshots mit einem
  Site-Abmeldelink und verlangt den Fingerabdruck der bestätigten Vorschau;
  bei Änderungen der Auswahl muss sie erneut geprüft werden. Der Ablauf
  bis zur Queue und zum Versand eines eingefrorenen Snapshots ist mit
  isoliertem PostgreSQL getestet. Die vorbereitete Admin-API und Kampagnen-
  verwaltung prüfen das Rollenrecht `newsletters.manage` sowie Dokument-,
  Klassen- und Objektzugriff. Protokolle enthalten Versandversuche; bei
  gelöschten Dokumenten oder Empfängern ist nur Administratorzugriff erlaubt.
  Pause, Fortsetzen und Retry sind abgesichert, Retry verlangt eine
  Bestätigung des Duplikatrisikos. Die API ist noch nicht mit der Anwendung
  verdrahtet; Dispatcher, Studio-Bedienung und vollständiger Massenversand
  fehlen weiterhin. Dieser Zwischenstand ist nicht ausgerollt.
  Das Skeleton enthält ein Formular- und Bestätigungstemplate als Beispiel;
  die ID des veröffentlichten Bestätigungsdokuments wird projektseitig
  konfiguriert. Das Core-Dockerfile kopiert für den Build nun auch das
  Controller-Paket `site`.
  Formularaktionen werden einer Systemidentität zugeordnet, keinem
  technischen Benutzerkonto. GET-Controller und geschützte Formular-POSTs
  mit CSRF, datenbankgestützter Rate-Begrenzung und optional vertrauenswürdigen
  Proxys sind im Arbeitsverzeichnis implementiert. Formular-Controller können
  veröffentlichte Objekte lesen, validierte unveröffentlichte Objekte anlegen
  und veröffentlichte E-Mail-Dokumente mit `.Data` und expliziten Empfängern
  als System versenden. Debug-Umleitung, System-Log und HTML-Escaping wurden
  mit isoliertem PostgreSQL und Mailpit getestet. Bei unklarer Zustellung oder
  Logfehler nach SMTP-Annahme kann ein erneuter Versuch Duplikate erzeugen;
  Objekt- und Mailaktionen sind nicht transaktional. SMTP-Verbindungen sind
  zeitlich begrenzt und reagieren auf Kontextabbruch; beim erneuten Laden
  eines Formulars wird die Laufzeit des CSRF-Cookies aufgefrischt.
  Weitere Objektänderungen
  und Newsletter-Versand stehen noch aus. Der Zwischenstand ist nicht ausgerollt.
  Das Skeleton enthält eine lesende Objektliste und ein Kontaktformular-
  Beispiel, das die Klasse `demo_contact` voraussetzt und keine E-Mail sendet.
- **Lokaler E-Mail-Test:** Das optionale Compose-Override
  `docker-compose.mailpit.yml` konfiguriert Mailpit statt eines externen
  SMTP-Servers. Die Oberfläche bindet nur an Loopback, die Inbox ist
  flüchtig; ausschließlich synthetische Testdaten verwenden. Die Basis-
  Compose-Konfiguration reicht SMTP-Einstellungen nun durch; bei gesetztem
  SMTP-Host kann nach einem Neustart real versendet werden. Das Mailpit-
  Override löscht auch eine eventuell gesetzte Debug-Umleitung.
- **In Arbeit — Brick-Einstellungen:** Manifest-gesteuertes Modal für Select
  und Asset-Ordner ist im Arbeitsverzeichnis ergänzt; die Beispielgalerie
  nutzt wahlweise direkt im Ordner liegende Bilder oder die bisherige manuelle
  Liste. Rechte und Werte werden serverseitig geprüft; Speichern,
  Veröffentlichen und Wiederherstellen wurden mit isoliertem PostgreSQL
  inklusive verweigerter Bildrechte getestet. Vorschau aktualisiert sich
  nach manuellem Speichern. Ordnerreferenzen registrierter Brick-Typen
  erscheinen in der Abhängigkeitsanzeige; der Löschschutz berücksichtigt
  Entwürfe und veröffentlichte Inhalte. Bei Fehlern der Abhängigkeitsprüfung
  wird das Löschen verweigert. Erzwungenes Löschen und entfernte
  Brick-Erweiterungen bleiben Sonderfälle. Dieser Zwischenstand ist nicht
  ausgerollt.
- **Shop-Varianten über Klassen-Zusammenführung:** shop_product und
  shop_variant sind zu einer Klasse zusammengeführt: `shop_product`
  trägt `sku`/`ean` und `allow_inheritance: true`; Varianten sind
  Kind-Objekte derselben Klasse, die die Baumautomatik anlegt
  (Titel/Preis/Stock geerbt, Overrides nur für die Abweichung). Der
  Katalog blendet geerbte Kinder aus (`site.Object.InheritParent`),
  die Produktseite listet Varianten über ParentID; öffentliche
  Objekt-Ausgaben lösen lokalisierte Felder sprachaufgelöst auf
  (`NewPageObjectReader(objects, language)`). Die alten
  shop_variant-Objekte und die Klasse sind migriert; Beispieldaten
  liegen unter Produkt `bohne-250g`. Tests: Shop-Suite, Site-/
  Store-/Service-/Admin-/Web-Pakete mit isoliertem PostgreSQL, Vet und
  gofmt grün; ausgerollt und live geprüft (Katalog ohne Varianten,
  `e2e-shop.sh` angepasst). 2026-12-10 20:40 zusammengeführter Stand
  (parallele Shop-Arbeit Redemption-Ledger/Race-Guard/PII-Split
  eingearbeitet, Shop-E2E komplett grün inkl. Variantenfluss,
  PII-Split-Reservierungen und Collision-422) ausgerollt: Katalog
  ohne Varianten-Leak, Produktdetail mit Variantenliste.
  Produktdetail mit Variantenliste). Das e2e-shop-Skript ist auf die
  zusammengeführte Klasse umgestellt und grün gelaufen: Variante über
  die Vererbungs-Automatik (inherit_parent), Produktseite listet die
  Variante, der Katalog blendet sie aus; Bestellung, Rabatt, Warenkorb,
  Bestätigungsmail und Vermietung bis zum Kollisionscheck grün. Offen:
  der neue PII-Check des Skripts (Reservierung ohne Kundendaten,
  Kontakt als eigenes Objekt) wartet auf die laufende Shop-Erweiterung.


- **Lokale Git-Sicherung:** Der getestete Arbeitszwischenstand von Core,
  Studio, Bricks und Skeleton wird auf den bestehenden `snapshot/`-Branches
  lokal gesichert. Er ist nicht mit einem produktionsreifen Release oder
  einem Remote-Push gleichzusetzen.
- **Link-Editables im Editmode:** Der gerenderte Link bleibt sichtbar;
  daneben stehen zwei Icon-Buttons — Bleistift (Modal „Link bearbeiten“
  mit Text und Pfad inkl. Auswahl interner Ziele) und Ordner (öffnet ein
  internes Dokument/Asset als Tab, nur bei internem Ziel). Das Modal hat
  die Tabs „Basis“ (Text, Pfad, Ziel, Parameter, Anker, Titel) und
  „Erweitert“ (Zugriffstaste, Relation, Tabindex, Klasse). Backend:
  `render.Link` validiert (Ziel nur `_blank/_self/_parent/_top`,
  numerischer Tabindex, einzelne Zugriffstaste), baut `href` aus
  Pfad/Parameter/Anker und setzt bei `_blank` ohne Relation
  `rel="noopener"`; Go-Tests grün. Studio-Build wird über
  `docker-compose.studio-dist.yml` live ausgeliefert; das Go-Backend
  ist wegen des bestehenden Build-Fehlers (`HookRegistration`) noch
  nicht im Image ausgerollt.
- **In Arbeit — Inline-Editables:** Input und Textarea werden in der
  Vorschau mit nativen Textfeldern an der Layoutposition bearbeitet.
  Eingabe, mehrzeilige Enden und Einfügen von reinem Text wurden in einem
  isolierten Iframe-Browser-Harness geprüft. Der Zwischenstand ist nicht
  ausgerollt; Tests mit echter Instanz und weitere Editable-Typen sind offen.
  AutoSave, Speichern, Veröffentlichen und Wiederherstellen sind pro
  Dokument serialisiert; Tabwechsel erhalten den Editorzustand. Verzögerte
  Schreibvorgänge, parallele Eingaben, Wiederherstellen und Tabwechsel wurden
  mit synthetischen Browserdaten sowie Warteschlangen-Tests geprüft.
  Der sichtbare Dokument-Tab füllt den verfügbaren Bereich wieder; die
  Fußleiste wurde bei zwei Fenstergrößen und nach Tabwechsel im isolierten
  Browser geprüft.
  Die Änderungen nach dem Git-Snapshot sind noch nicht committet.
- **Danach prüfen und umsetzen:** weitere seitenlayoutgetreue Editables
  sowie eine Demo-Seite mit allen
  unterstützten Editables im Demo-Layout. Die Sprachauswahl der Dokument-
  Sidebar bietet installierte Sprachen an (getestet und lokal ausgerollt);
  Übersetzungs- und Benutzerverwaltung sollen sich an den gezeigten
  Vorlagen orientieren. Nach diesen Optimierungen den Klasseneditor anhand
 der Editor-Vorlagen prüfen und testen: allgemeine Klasseneinstellungen,
  Feldoptionen einschließlich Select, Panel-Layout und Darstellung der
  definierten Felder im Objekteditor.
  Im Studio-Arbeitsverzeichnis hat der Dokumenteditor eine einklappbare
  Einstellungsleiste mit Abschnittssymbolen und eine randbündige Fußleiste;
  Tabs, Profil und Benachrichtigung wurden kompakter ausgerichtet. Die
  Tab-Leiste ist nun auch bei Dashboard und Assets randbündig; Dokument-,
  Asset-, Objekt-, Klassen- und Feldsammlungsaktionen liegen unten.
- **Mehrere Home-Seiten:** Der Startseiten-Dialog legt für weitere Seiten
  eigene Sites an. Domains sind eindeutig; eine Standard-Home-Seite kann
  gewählt werden, sonst gilt die oberste Home-Seite im Dokumentbaum.
  Nicht zugeordnete Domains zeigen unabhängig vom Pfad die Standardseite.
  Hauptdomain und zusätzliche Domains sind getrennte Felder; Fehlerseiten
  können aus dem Seitenbaum gezogen oder per Dokumentauswahl gesetzt werden.
  Links innerhalb derselben Site bleiben relativ.
- **Interne Links, Zwischenstand:** ID-basierte Link-Dokumente in
  Navigation und Weiterleitung lösen Ziele anderer Sites über deren
  Hauptdomain auf. Bei fehlender Hauptdomain wird der site-relative Pfad
  verwendet, der nur auf dem passenden Host funktioniert. Text-, Link- und
  Bild-Editables sowie Link-Felder von Bricks bieten im Arbeitsverzeichnis
  eine Dokument-/Asset-Auswahl. Dokumentziele verwenden
  `/_tonkago/document/{id}` und leiten auf den aktuellen siteabhängigen
  Pfad um; unveröffentlichte Ziele liefern 404. Der Zwischenstand ist im
  lokalen Projekt-Image ausgerollt.
  Benutzerdefinierte Routen und die Migration vorhandener URLs sind noch
  nicht umgesetzt.

## Project status until 2026-12-31

Moved from `AGENTS.md`.

- **Skeleton emails** Only Inky sources and styles belong in Git. Docker compiles a private theme tree. Contact and Dispatch stay editable at runtime. See `docs/emails.md`.
- **Core 2026.12.1** `cli/tonkago` is the project tool for developers (`docs/project-tool.md`). It runs outside the server, uses only the standard library and knows bundles by name, never by import.
- **Core 2026.12.0** First stable version. All repositories use calendar versions (`docs/versions.md`); tag `2026.12.0`, the workflow adds the Go tag `v1.202612.0`. `releaseVersion` in `version.go` converts it.
- **Core v1.0.0-rc.16** `internal/render/brick_errors.go` keeps errors and panics of a brick away from the rest of the page. Mails use `render.FailOnBrickError` and are not sent with a part missing.
- **Core v1.0.0-rc.15** `.github/workflows/publish.yml` publishes the Docker stage `runtime` as `ghcr.io/tonkago/core` on each tag, without Studio and bricks; projects build on it. `version.go` compares Core, Studio, its texts and bundles (`tonkago version --check`).
- **Core v1.0.0-rc.14** Every form submission is claimed by token and content before processing (`internal/web/forms_once.go`), a repeated one gets the result of the first. Studio v1.0.0-rc.4 (d36a102).
- **Core v1.0.0-rc.13** `app_disk_bytes` in the server load of the dashboard. `.Doc.Translation.T` is the same as `.Doc.T`. `service.ClientGone` keeps requests of clients that left out of the error log. Studio v1.0.0-rc.3 (ffb2b3d).
- **Core v1.0.0-rc.12** Table, multiselect and numeric editables work as documented, `.Doc.Editable.Value` reads checkbox, date, numeric and multiselect. `.Doc.T`/`c.T` are the short translation functions. Dashboard with database size and server load (`GET /admin/api/v1/dashboard/server`, admins only). `docs/function-reference.md` lists every template and controller function; a test fails when one is missing. Studio 4b18d23.
- **Core v1.0.0-rc.11** `SchemaHost.InstallSchema` also extends classes with their own layout. Studio 6a77529 keeps dialogs with input open.
- **Core v1.0.0-rc.10** Text fields of e-mail templates fill placeholders. A cleared optional email, date or select field of an object counts as empty. Studio 46adf83.
- **Core v1.0.0-rc.9** `ffprobe`/`ffmpeg` are limited to the file/pipe protocols and real container formats. Bundles declare `min_core`/`min_studio` in the manifest; the core warns at startup and on the plugin page when the installed core or studio is older (never blocks). `bundle.ClientAddressHost` gives bundles the visitor address behind a trusted proxy.

- **Document snippets** Render fixed and inherited snippets with .Doc.Document.Snippet. Edit-mode markers open the source in Studio 89bd369. See docs/template-helpers.md.
- **Editable blocks** Items carry their own `.Editable` with plain field names; optional label and bounds; blocks can be nested. Studio 7546e97. See docs/editables.md.
- **Thumbnail watermarks** Text or asset watermark as final step. Studio 6412fc0. See docs/assets.md.
- **Core v1.0.0-rc.8** Forms can have their own translation domain (`TranslationDomain`), bundles register editor texts there (`bundle.TranslationHost`). Forms v1.0.0-rc.2 needs it, together with a Studio that offers `data-studio-reference` and `data-studio-language` (`docs/sdk-ui.md` in the Studio).
- **Core v1.0.0-rc.7** Pages release only the thumbnails of their images; an original needs a signed address or a link in the content. The page at `/` stays above all others: it cannot be moved or deleted, with or without a lock, and pages without a parent go below it.
- **Core v1.0.0-rc.3** Folders need no publishing: they appear in the menu and lead to their first page (migration 0092 hides folders that were left out before). The Studio sidebar of a folder has the navigation settings. The preview follows `extends`. Open: the key of a website cannot be chosen (`CreateSite`).
- **Core v1.0.0-rc.2** Visitors see files of asset properties and selected folders through links signed by the page (`service/asset_links.go`, `docs/assets.md`). Changes reach `main` through pull requests in all repositories (`docs/git.md`). Skeleton, Demo and bundles still pin rc.1.
- **RC error log** Exact bundle or system filtering before pagination. Event bundle selection uses visible events only. Email is unchanged.
- **Headless reads (rc.9)** The optional `PublishedContentHost` reads rights-checked live documents by ID or path. TonkaGoHeadless needs it.
- **v1.0.0-rc.1** Core, Studio, Bricks, Skeleton, Demo and all bundles share this version. `app.go`, Helm chart and changelog are compared by a test. The history was rewritten on 2026-12-24 without AI attribution (`docs/git.md`); commit IDs named in older notes are the former ones. tonkago.com is not on the release candidate yet.
- **Security regression tests** Studio 8db94bc audits the locked dependencies in CI. Core verifies independent user sessions and the persisted draft after concurrent edits. The Dev permissions test uses all six bundles.
- **Core beta.25** Native time fields, tasks and review notes. Studio 417b099 includes content checks and scheduled publication of selected versions.
- **QA 2026-12-23** The isolated regression suite and container checks are documented in `docs/concurrency.md`. Use dedicated test instances and generated credentials.
- **Website** Uses Core beta.29 and Studio 663cceb. A push to `main` deploys it. `scripts/update.sh` always takes a verified dump and compares counts. Interface labels in `translations.csv` ship with the binary (`tonkago.WithTranslations`), texts edited in Studio stay. The Studio redirect sends / to /en. Both homepages use a dedicated landing template independent of the document key. Both languages describe product imports, asset reuse and draft sharing without a roadmap. The linked /de homepage shares the interactive CMS, PIM and DAM example, vector logo, Studio previews, compact list benchmark and messages catalog. The private tonkago.com checkout uses 127.0.0.1 port 8080 and Mailpit on 18025. Keep the demo on localhost port 8081. Local Compose overrides stay off the server.
- **Maintenance mode** Core beta.30 and Studio 6e32a97: websites can be locked in the system settings or with `tonkago maintenance` (`docs/maintenance.md`, `THREAT-MODEL.md` I51). `scripts/update.sh` of Skeleton beta.32 and Demo beta.38 shows the same page while the application is stopped. tonkago.com does not have it yet and has its own update script.
- **Lists** Core beta.31 and Studio b361c69: document folders have the same saved filters as objects and assets (migration 0091). All open lists reload after changes (`useGridRefresh`). Skeleton beta.33 and Demo beta.39; tonkago.com does not have it yet.
- **Studio bar for bundles** All bundle pages use the slim `page-bar` of the editors (Studio 12eaf1c, `docs/bundles.md`). Section names appear on hover. Every section of documents, objects, assets and bundles has its own URL (`workspace/panelRoutes.ts`, `useTabPanel`). Bundle versions are listed only under System health. Skeleton beta.31 and Demo beta.37; tonkago.com does not have it yet.
- **Demo and screenshots** Always use light mode for the demo and all documentation captures. Keep the Studio interface in English for screenshots. Dark mode uses slate blue and is optional per user and browser. Studio cad47ee and Shop beta.7 share single-row navigation with touch and wheel scrolling. Open the object footer status icon for saved completeness by language.
- **SMTP documentation** Named transports and single-server mode are documented separately. The example for shop and magazine passed six routing and permission checks.
- **Demo and public manual** The manual uses the original color Studio favicon and has 80 English screenshots with fictional data and Shop pages up to a complete own shop. Every guide lives only in its own repository (`README.md` and `docs/`, pictures in `docs/images/`); the manual assembles them and holds only `intro.md`. Never write a guide in TonkaGoDocs. All examples were tested with orders. See `TonkaGoDocs/figures.json` and `screens.json`. The private demo builds against the public Shop release without a personal token. Local PostgreSQL 16 end-to-end tests passed. No campaigns or AI provider calls were started.

Stand 2026-12-23. Ältere Einträge stehen in `STATUS-HISTORY.md`. Dort nur
nachlesen, wenn eine frühere Entscheidung gebraucht wird.

- **Repos:** Core, Studio, Bricks, die Bundles (AI, Newsletter, PIM, SEO, Shop),
  Skeleton, Docs und die private Demo sind eigenständig. `TonkaGoDev` pinnt
  sie gemeinsam. Der Release-Ablauf steht in `docs/git.md`.
- **Migrationen:** Ausgangspunkt ist `0081_initial`, neue ab 0092.
- **v0.2.0-beta.5, Sicherheitsrunde:** Rollen werden in einer Transaktion
  gespeichert (`store.Roles.Save`). Konto- und Rollenänderungen erzeugen
  `security.*`-Ereignisse (`docs/events.md`). `THREAT-MODEL.md` enthält die
  KI-Funktionen (S10). CI-Actions sind auf Commits festgelegt, alle Repos
  mit Code haben einen CI-Workflow.
- **AI v0.2.0-beta.3:** `mail.send` verlangt Veröffentlichungsrecht und
  SMTP-Profilrecht. Nach einem KI-Schritt braucht jede Aktion mit
  Aussenwirkung die Freigabe `allow_ai` im Knoten. Das gilt auch für
  Abläufe, die eine solche Änderung auslöst. Webhooks sind begrenzt. Texte
  im Code sind Englisch, die Kataloge liegen in `translations/*.json`.
- **Core v0.2.0-beta.6, Meldungen:** Texte der Admin-API stehen englisch
  im Code, Übersetzungen in `internal/messages/messages.json` (nicht in den
  Studio-Katalogen). Ein Test verlangt für jede Meldung alle Sprachen
  (`docs/error-handling.md`). Ordner im Studio nutzen für Kacheln und Liste
  denselben Rahmen (`ElementGrid`).
- **Core v0.2.0-beta.7:** `ApplyProjectFiles` stellt bei einem Fehler alle
  Dateien wieder her. Asset-Übersicht und Ordner nutzen dieselbe Kachel-
  und Listenansicht (`AssetGridTab`, `useGridView`, `FolderTiles`).
- **Core v0.2.0-beta.8:** Fehlerprotokoll im Studio (`internal/errorlog`,
  Tabelle `error_log`, nur Administratoren, nur bereinigte Angaben).
  Navigationsgruppe „Protokolle“ mit Ereignissen, Fehlern und E-Mails.
  Farbstile im Profil, Firmenfarben in `config/studio.yaml`. Bundles
  liefern Templates, Seiten-Controller und Klassen selbst mit.
- **Core v0.2.0-beta.9:** Profilbild beim Benutzer in der Datenbank
  (`service/avatar.go`, Migration 0084), Zuschnitt im Studio über
  `ui/ImageCropDialog` (für alle Bilduploads nutzbar). Formular-Controller
  dürfen gelesene Objekte mit Zahlen zurückschreiben.
- **Core v0.2.0-beta.11:** Standard-Farbstil in den Systemeinstellungen oder
  über `TONKAGO_STUDIO_STYLE`. Hooks nennen bei jedem Speichern eines Objekts
  die geänderten Felder. Ausnahme: vererbte Objekte (Varianten).
- **Core v0.2.0-beta.12:** Filter in Objekt- und Assetliste, je Benutzer
  speicherbar (Migration 0086), und Bearbeiten mehrerer Einträge über
  `/objects/bulk` und `/assets/bulk`. Bedingungen prüft
  `service/grid_conditions.go` für Liste und Export, Passwortfelder sind
  ausgeschlossen (`docs/data-objects.md`).
- **Core v0.2.0-beta.13:** Feldregeln (`min`, `max`, `min_length`,
  `max_length`, `pattern` in `core/fields/rules.go`) gelten wie Pflichtfelder
  erst beim Veröffentlichen. Vollständigkeit je Sprache in
  `core/fields/completeness.go`, Anzeige im Objekteditor und in der Liste.
- **Core v0.2.0-beta.14:** Assets haben eine Lizenz mit Ablaufdatum
  (Migration 0087, Stundenjob `core:license-notices`), Dateien bleiben
  online. Dubletten nach Prüfsumme meldet das Studio beim Hochladen, am
  Asset und als Filter (`docs/assets.md`).
- **Core v0.2.0-beta.15:** `bundle.ObjectImportHost` prüft jede Zeile
  vollständig vor dem Schreiben, mit Probelauf (`docs/bundles.md`).
- **Core v0.2.0-beta.17:** Befristete Links für Seiten, E-Mails und Dateien
  (Migration 0088, `service/share_links.go`), Enddatum per Kalender, optional mit Passwort. Der Link
  hat nie mehr Rechte als sein Ersteller, gespeichert wird nur ein Hash
  (`docs/documents.md`, `THREAT-MODEL.md` I45).
- **Core v0.2.0-beta.18:** `bundle.ObjectStateHost` liefert Bundles den gespeicherten
  Stand mit geerbten Werten. Der Probelauf prüft auch veröffentlichte Eltern.
- **Core v0.2.0-beta.19:** `ObjectQuery.Inherited` liefert Bundles die veröffentlichten
  Werte samt geerbten. Ohne den Schalter enthält eine Variante nur ihre eigenen Werte.
- **Core v0.2.0-beta.20:** Übersetzungsstatus (Migration 0089,
  `service/translation_status.go`): veraltet ist eine Übersetzung, wenn die
  Ausgangsseite nach der Bestätigung mit anderem Inhalt veröffentlicht wurde.
  `translations install` aktualisiert Texte, die niemand bearbeitet hat
  (Migration 0090, Spalte `delivered`). `GET /objects/{id}` liefert den neuesten
  Entwurf als `working_data`; Editoren nehmen nie `object.data`.
- **Core v0.2.0-beta.21, AI v0.2.0-beta.8:** Texte und vorhandene Tags für Bilder
  vorschlagen (`Integration.AssetTextTools`, `assets_api.go` im AI-Bundle). Der
  Anbieter braucht die Aufgabe `describe`, gespeichert wird nur, was der Benutzer
  auswählt. Fehler eines Anbieters nennen die Ursache über `provider.ReasonOf`,
  nie seinen Wortlaut.
- **Core v0.2.0-beta.22, PIM v0.2.0-beta.5, Sicherheitsrunde 2:** Befristete Links
  zeigen keine Autosave-Entwürfe eingebetteter Snippets, Listen darauf nur
  Veröffentlichtes. CSV-Exporte nutzen immer `core.CSVText`, Importe `core.CSVValue`
  (Bundles: `bundle.CSVText`). PIM begrenzt Excel-Dateien vor dem Entpacken
  (`importer/workbook.go`). `THREAT-MODEL.md` I45 bis I49.
- **AI v0.2.0-beta.5:** Objekte übersetzen füllt nur leere Sprachen und geht vom
  gespeicherten Entwurf aus (`object_state.go`). **Shop v0.2.0-beta.8:** Bestandsliste
  mit geerbtem Bestand, Abfragen je Klasse.
- **PIM v0.2.0-beta.4** (neues öffentliches Repo TonkaGoPIM): Import aus CSV,
  Excel und JSON mit Zuordnung und Vorschau, im Menü unter Struktur. Variantenmatrix (`variants.go`), löscht nie Varianten.
  Ausgabekanäle (`channels.go`, Tabelle `pim_channels`, Migrationen ab 940001) mit
  Vollständigkeit und Export als CSV oder JSON, ohne öffentliche Adresse. Excel
  liest `excelize`, vom Benutzer freigegeben, nur in diesem Bundle.
- **Shop v0.2.0-beta.5** (Repo ist öffentlich): Kundenkonto per Mail-Link,
  Gutscheine, Retouren, Bewertungen, Rechnung als PDF mit QR-Zahlteil.
  Für Karte und TWINT gibt es nur die Schnittstelle (`docs/payment-gateway.md` im
  Shop-Repo). **Entscheidung:** Objekte, Klassen und Bricks löscht nur der
  Betreiber selbst, nie das Bundle. Shop-Sperren nie verschachteln, keine
  Mail und kein Zahlungsdienst unter einer Sperre (`docs/architecture.md`).
- **Demo v0.2.0-beta.22:** Das Hauptmenü folgt dem Dokumentenbaum
  (`.Navigation`). `scripts/shop.py` füllt den Demo-Shop und braucht einmalig
  das Administrator-Passwort.
- **Shop v0.2.0-beta.13:** Scheitert die Bestellmail, sieht der Kunde trotzdem seine
  Bestellseite mit Hinweis (`.Controller.MailFailed`). Nach dem Speichern der Bestellung
  darf kein Fehler mehr zu einer Fehlerseite führen.
- **Shop v0.2.0-beta.14:** Andere Länder: Ein Zahlungsdienst bringt eigene Zahlungsarten mit
  (`GatewayLabels`), registriert im Projekt vor `tonkago.Run`. Preise, Steuer und Versand
  folgen `TONKAGO_SHOP_COUNTRY` und `TONKAGO_SHOP_CURRENCY` (vor dem Setup setzen).
- **Core v0.2.0-beta.26, Shop v0.2.0-beta.15 und beta.16:** Unter „Funktionen“ schaltet der
  Betreiber Teile des Shops ab. Core blendet die Einträge über `bundle.NavigationFilter` aus, der
  Server sperrt Seiten und Formulare (`shop/features.go`). Mehrere Standorte mit eigenem Bestand,
  Liefergebiet, Abholung und Firma (`shop/locations.go`): Eine Bestellung geht an genau einen
  Standort, Auswahl und Buchung unter einer Sperre. Das Studio zeigt Bundle-Seiten ohne
  Browserdialoge, deshalb nie `window.confirm` oder `window.prompt`, sondern die Brücke (`confirm`).
- **Core v0.2.0-beta.27 und beta.28, Forms v0.1.0-beta.4:** Der Baukasten speichert Formulare als
  Objekte unter `/forms`, Einsendungen auf Wunsch unter `/form-entries` (nie öffentlich, das Bundle
  löscht nichts). Schritte nach dem Absenden wählt der Editor (`delivery.go`), eigene Schritte,
  Prüfungen und Feldtypen registriert das Projekt. Der Brick ist nur eine Vorlage
  (`examples/form-brick`). Spalten: `form.Width` und `StackBelow`, es zählt die Breite des Formulars.
  CAPTCHA im Studio (`service.CaptchaService`, Schlüssel verschlüsselt), `TONKAGO_CAPTCHA_*` hat
  Vorrang. Ein leerer Wert muss als 0 oder "" gespeichert werden, `nil` lässt den alten stehen.
- **Core v0.2.0-beta.29:** Unbekannte Sprache oder Website beim Speichern ergibt 400 mit Meldung statt 500
  (`mapError` in `internal/store/errors.go`). Kleine Core-Fehler immer gleich beheben.
- **Shop, noch nicht enthalten:** Anbindung eines Zahlungsdienstes,
  Gutschriften, Retourenetiketten, QR-IBAN.
- **PIM/DAM/CMS-Ausbau:** vom Benutzer freigegeben, nur die acht empfohlenen
  Schritte, jeder einzeln getestet und veröffentlicht. Erledigt: 1 Filter
  und Massenbearbeitung, 2 Feldregeln und Vollständigkeit je Sprache,
  3 Asset-Dubletten und Lizenzablauf, 4 Import mit Vorschau (Bundle PIM),
  5 befristete Links, 6 Variantenmatrix und Ausgabekanäle,
  7 Übersetzungsstatus und Versionsvergleich,
  8 KI-Vorschläge für Bilder. Alle acht Schritte sind umgesetzt. Nicht bauen: eigene
  Suchmaschine, XML-Import, eigenes DAM-Bundle, Rechte je Feld.
- **Shop v0.2.0-beta.11, AI beta.9, Newsletter beta.6:** Die Produktliste
  als Brick zählt nur gezeigte Produkte und schliesst Unterkategorien ein. Datumsfelder
  im Studio lesen den Tag zuerst (vorher wurden Tag und Monat vertauscht). Newsletter-Texte
  stehen in den Katalogen.
- **Weiter offen:** echte E-Mail-Programme und CAPTCHA-Dienste prüfen,
  Dokumentations-Screenshots nach Freigabe der englischen Demo.
