# Maintenance mode

Lock a website while you work on it. Visitors see a maintenance page, the
Studio stays open. The same page appears while an update has stopped the
application.

## Lock a website in the Studio

1. Open **System settings** and find **Maintenance mode**.
2. Choose one website or **All websites**. The field appears when you have
   more than one entry to choose from.
3. Turn on **Lock the website for visitors**.
4. Add an expected end, a title and a text if you like. Texts belong to a
   language. Empty fields show a standard text.
5. Save. The lock takes effect within two seconds.

A bar at the top of the Studio reminds everyone until you open the website
again. The expected end informs visitors. It does not open the website.

You need the permission `settings.manage`. If it is limited to single
websites, you can lock only those and not all websites at once. The setting
of a single website wins over the one for all websites.

## What visitors get

| Address | While locked |
|---|---|
| Pages, forms, cart and orders, `/search`, `/sitemap.xml` | status 503 with the maintenance page (JSON for `/search`) |
| Files, preview images, `/robots.txt`, `/healthz`, `/readyz` | as usual |
| Studio and [time-limited links](documents.md#time-limited-links) | as usual |
| Public addresses of bundles, such as payment notifications and unsubscribing from a newsletter | as usual |

The answer has `Retry-After` and `Cache-Control: no-store`, so search engines
come back later and nothing is cached. The page loads again every 30 seconds.

Users who are signed in to the Studio still see the website when they manage
its settings or may view its pages. Use a private window to see what visitors
see. The lock is no protection for secrets: files with a known address stay
reachable.

## Languages

The page uses the first of these languages that has a text of yours or a
standard text (German, English, French, Italian, Spanish):

1. the first part of the address, for example `/de/contact`
2. the languages of the browser
3. the default language of the website
4. English

## Design your own page

Create `templates/site/maintenance.html`, or
`templates/sites/<site-key>/site/maintenance.html` for one website. The
Skeleton contains an example. Without the file, or when it fails, a plain page
appears.

| Value | Content |
|---|---|
| `.Title`, `.Text` | your text or the standard text. Use `white-space: pre-line` to keep line breaks. |
| `.Language` | language of the page |
| `.SiteName` | name of the website, can be empty |
| `.End` | expected end as a `<time>` element in the time zone of the visitor, empty without one |
| `.EndText` | "Expected end:" in the language of the page |
| `.Until` | expected end as a Go time in UTC |
| `.Refresh` | seconds until the page should load again |

The template is a complete HTML document. It has no `.Doc` and no `.Document`,
because there may be no database during an update. Put styles into the page and
link images from `/static/`.

## Command line

```bash
tonkago maintenance on                                   # all websites
tonkago maintenance on --site shop --until 2026-12-31T18:00:00Z
tonkago maintenance off --site shop
tonkago maintenance status
```

The texts from the Studio stay. A running application follows within two
seconds. `off` without `--site` opens the entry for all websites only. A
website that has its own lock stays locked, `status` lists it.

## During updates

`scripts/update.sh` of the Skeleton starts a small container with
`tonkago maintenance serve` after it has stopped the application. The
container answers on the same port and in the same Docker network. Each of the
two switches interrupts the website for about a second. While the container
runs, the Studio shows the maintenance page too.

It reads your websites once at the start. Your own texts appear if the website
was locked before the update, otherwise the standard text.

If an update fails after the backup, the page stays. The script prints the
command that removes it before you start the application again. A lock set in
the Studio is not affected by an update.

## For developers

The setting has one row per scope: `maintenance.0` for all websites,
`maintenance.<site id>` for one. The API is `GET` and `PUT
/admin/api/v1/maintenance`. Each change writes a `security.maintenance` event.
