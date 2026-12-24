# Measuring read performance

The PostgreSQL integration test uses an isolated database with 500 direct
child pages, 1,000 assets and 1,000 objects. It counts connection acquisitions
from the application's pool. One transaction can run several statements on
one connection. These numbers do not measure total page load time.

| Operation | Before | After |
| --- | ---: | ---: |
| Public navigation from the loaded root with 500 direct leaf pages | 1,003 | 1 |
| Controller listing with 100 localized objects | 201 | 3 |
| Loading the root level of all three trees | 6 | 3 |

Each tree query now includes the child count. Navigation skips branches
known to have no children. Nested branches and internal links can still
require extra lookups. Each controller listing resolves the class fields
and fallback language once. Ordinary workspace and publication checks
still apply.

Indexed quick search checks the current paths of non-admin results in one
query before applying path and site permissions. Missing targets are omitted.
The SQL search fallback reads only the columns displayed in results.
The permissions regression test supplies synthetic index hits and checks
current paths against PostgreSQL.

## Reproducing the checks

Use a dedicated test database with `TEST_DATABASE_URL` configured for the
repository's database tests. Run from the Core checkout.

```sh
go test ./internal/service -run TestLargeReadBudget -count=1 -v
go test ./internal/render -run '^$' -bench BenchmarkLanguageCatalog -benchmem
```

The benchmark builds one language from 12,000 in-memory rows, including
200 in the `messages` domain. In the local WSL run, allocated bytes per
build fell from about 1.98 MB to 0.67 MB. This measures allocations during
catalog construction, excluding database reads. Repeat on your own system
to compare timing. Same-language snippets share their parent render's
read-only translation data. Other languages load their own fallback chain.
The public renderer can reuse a read-only language catalog across requests.
See [translation caching](translations.md#public-catalog-cache) for sizing
and invalidation. The benchmark above measures a cold build.

Migration `0081` adds indexes starting with the language column. In a
PostgreSQL 16 check with 20,000 Studio rows in five languages, the planner
switched from a sequential scan to a bitmap index scan for one language.
The planner can still prefer a sequential scan on a small table. To inspect
a local plan, use the following read-only query.

```sql
EXPLAIN SELECT key, text FROM studio_translations
WHERE language = 'de' ORDER BY key;
```

Run `go test ./internal/web -run TestCatalog -count=1` with the disposable
test database to check catalog reuse, retention limits and refresh across
two renderers. A warm catalog lookup needs one pool acquisition for its
change check. This count excludes routing and other page data.

## Repeated reads within one public page

A public page and its snippets reuse document, asset ID and individual
template object lookups during rendering. The page also reuses its property
list and image presets. The current site name and canonical address use
already loaded records when available. Cross-site URLs still resolve the
owning site. Each public tree binding keeps its own visible nodes and child
lists. Sorting and filtering run on each call. Studio preview trees continue
to evaluate the caller's permissions directly.

Each lookup retains up to 128 keys for the lifetime of that render.
Additional keys still work. Failed loads can be retried. A new request
starts with empty lookups, including after an unpublish. This also helps
dynamic pages without sharing form data, controller output or HTML across
visitors. The rules for storing complete pages remain unchanged.

Run these checks with a disposable PostgreSQL database.

```sh
go test ./internal/web -run 'TestPageReads|TestPageLookupRetries' -count=1 -v
go test ./internal/service -run 'TestRenderTrees|TestLargeReadBudget' -count=1 -v
```

The six sample lookups in `TestPageReads` used six pool acquisitions on
the first pass and zero on the second. The tree test renders the same menu
in different orders without additional reads. Loading a root navigation
with 500 direct leaves previously needed two acquisitions, now one.
Rendering a different page may still require loading its site root.

## HTML cache dependencies

Migration `0080_page_cache.sql` installs transactional change markers.
Each eligible render records a PostgreSQL snapshot and the scopes it
read. Both memory/Redis entries and static files carry this metadata
internally. It is removed before sending HTML. The server checks the
recorded scopes with one indexed query per candidate hit. Capturing the
snapshot adds a query on a miss and may happen earlier when brick submit
handlers require form discovery. Existing routing, publication and form
checks still run. This trades a small database check for fewer full renders
and covers multiple application instances sharing the same database.

| Dependency | What can cause a refresh |
| --- | --- |
| Document and snippet IDs | Content, published editables, settings or explicit invalidation |
| Site navigation | Structural changes, publication, labels, ordering and links within the site |
| Properties | Changes to properties on the selected element or a checked ancestor, including a previously absent value |
| Direct asset or object ID | Changes to that element |
| Lists, path searches, inherited objects | Collection changes, including new matches and removals |
| Public file visibility | Live references and document changes that can affect access |
| Shared configuration | Changes to sites, languages, translations, settings, thumbnail configuration or object classes |

Shared dependencies can invalidate several sites. Direct ID reads offer
finer granularity than paths and lists. A page using several readers is
refreshed if any scope changes. Bricks use the surrounding render context.
Dynamic brick actions and controllers still bypass shared output caching.

A transaction that commits during rendering is absent from the original
snapshot. Its marker prevents the late result from being reused on the
next request. Failed checks, legacy entries or invalid metadata trigger
a fresh render. The server skips storing entries with more than 64 KiB
of metadata. Markers persist after deletion so removed targets invalidate
old HTML. Shared markers use up to 64 writer slots to reduce contention.

After restoring or replacing the database, clear shared caches and
regenerate static files before resuming traffic. Snapshots belong to the
originating database history. After changing templates or on-disk brick
files, clear the output cache and republish affected static pages.
Changes outside tracked CMS tables require [explicit invalidation](bundles.md#refreshing-public-pages-after-a-bundle-write).
Avoid using bulk TRUNCATE or disabling triggers on a live system.

Run `TestStaticPageGeneration`, `TestTranslationPublicRenderAndCacheInvalidation`
and `TestPageCacheInFlight` with a disposable PostgreSQL test database to
check cache reuse, site boundaries and changes committed during rendering.

## Studio object grid

The grid counts and selects a page in the same PostgreSQL snapshot used
to read its working versions. For a class without inherited objects, the
server evaluates the effective view grant at each distinct workspace
boundary. SQL matches the longest segment prefix, applies the search,
publication and folder filters, then sorts by the selected field and ID.
Only the selected IDs travel back to Go for the existing visibility check
and data loading. Literal percent and underscore characters in workspace
paths have no wildcard meaning. Password fields stay excluded from search
and ordering.

For inherited data, metadata sorting by administrators can select a page
before loading its ancestor chains. Other inherited queries retain the
existing resolution of ancestor permissions, working versions and localized
values before pagination. A mixed listing can therefore require more work.
Text search and field ordering still need the matching data in PostgreSQL.

Run `go test ./internal/service -run TestStudioGridLargePage -count=1 -v`
with a disposable PostgreSQL test database. The fixture contains 10,000
objects and requests page two with 25 rows. The search matches 111 rows.
One local run measured these mean service times in milliseconds.

| Request | Previous | Current |
| --- | ---: | ---: |
| Administrator, ID descending | 11.4 | 10.1 |
| Editor with root view access, ID descending | 16.4 | 9.4 |
| Administrator, text search and title ordering | 56.8 | 41.2 |
| Editor with root view access, text search and title ordering | 54.7 | 38.1 |

These measurements exclude browser and network time. They vary with the
machine, data, permissions and database cache. `TestStudioGridWorkspaceBoundaries`
checks overrides and combined roles. `TestInheritedStudioGridUsesWorkingValuesAndAncestorRights`
covers inherited data.

## Image processing and upload memory

Named thumbnails use the existing storage cache. Concurrent requests for
the same missing rendition wait for the first render within one process.
The service uses 128 bounded synchronization slots and a separate limit of
four simultaneous image processing operations. Unrelated keys can share
a slot. Separate server instances can still render the same miss.
`TestThumbnailCacheIsReadable` checks that twelve concurrent requests
read the original once. `TestPublicThumbnailResponsiveVariantAndDownloadHeader`
checks changed dimensions, conditional requests, HTML invalidation and
removal of public access. See [thumbnail settings](assets.md#thumbnails).

The upload inspector buffers up to 32 KiB initially and extends to the same
1 MiB inspection window for larger inputs. SVG sanitization keeps its
separate 64 MiB guard. Processing an original image reserves its recorded
size and still enforces the 256 MiB read limit.

Run `go test ./internal/service -run TestUploadStreamBoundaries -bench BenchmarkUploadHead -benchtime=20x -benchmem`.
For an 8 MiB binary input the local comparison measured 3,293,115 B/op
before and 1,114,317 B/op after the change. The metric counts allocated
bytes during inspection only. It excludes storage, network and decoding.

## Studio tree and grid measurements

Object root and child queries join the class name and key once. Folder
rows without a class retain null labels. Opening a level with 1,000
objects previously triggered 1,000 additional class lookups in the HTTP
handler. That loop is gone. In `TestLargeReadBudget` loading all three
root levels including object class labels takes three pool acquisitions.

For unrestricted administrators, filename, path, modification time and
incoming-link sorts now fetch one asset page from PostgreSQL. The fixture
with 1,000 assets uses four pool acquisitions for page 40 of 25 rows for
both filename and link sorting. These cover storage statistics, incoming
links, count and page. Only 25 full asset records are fetched. Computing
storage and link metadata still depends on the size of the installation.
The measurements count pool acquisitions, not elapsed time or index hits.

Restricted listings filter by workspace before pagination. Folder totals,
version counts and storage sorts still require a global comparison.
Object link detection limits its scan of document editables to brick areas.
The parent and relation target indexes already cover the tree and reverse
lookup keys. No new index or migration is needed for these changes.

## HTML delivery profile with 40 bricks

Measurements on 2026-12-24 used Core eeab204, Headless v0.1.0-beta.3,
Go 1.27.5 and disposable PostgreSQL 16 instances. The published page
contained 40 text bricks. Its layout rendered the headline and the main
area. The test also saved a different draft. The client verified the
published headline and text from the last brick. The API fixture used
the same article and checked the projected fields and order.

Each row represents 14,400 local HTTP reads on eight persistent connections
after 32 warm-up reads. The HTML runs used an explicit matching site domain,
plain GET, no authorization header, no query string and no form. The first
request populated the cache. Each subsequent response was checked for
X-Tonkago-Cache hit, or its absence with TONKAGO_SSR_CACHE_TTL=0.
Redis 7 counted 14,432 hits including warm-up. The JSON request used a
scoped bearer key and a raised test quota. It does not use the HTML cache.

| Delivery | Bytes | Reads/s | Median ms | p95 ms | Approx. KiB allocated/read | SQL calls/read |
| --- | ---: | ---: | ---: | ---: | ---: | ---: |
| HTML, page cache off | 59,559 | 707 | 11.23 | 13.42 | 3,670 | 13 |
| HTML, process memory hit | 59,559 | 2,773 | 2.76 | 3.60 | 87 | 6 |
| HTML, Redis hit | 59,559 | 2,430 | 3.17 | 4.06 | 150 | 6 |
| Headless JSON | 52,590 | 1,315 | 5.94 | 7.21 | 383 | 12 |

These are individual observations on one machine with profiling enabled.
Network latency, TLS, image delivery and browser work are excluded. Redis
supports sharing across replicas. This single-process test does not measure
that benefit. Allocation estimates use the change in Go pprof alloc_space
over 14,432 requests, not retained memory. SQL counts use pg_stat_statements
after setup, counting statements executed more than 20 times.

On the uncached path, html/template execution accounted for 29% of sampled
server CPU including nested work and runtime.gcDrain for 20%. Editable
JSON decoding and reference rewriting each accounted for about 16% of
allocation volume including callees. ListDocumentEditablesLive consumed
3.68 seconds of aggregate SQL execution across all connections. The six
remaining statements per cache hit covered domain lookup twice, redirects,
path resolution, document lookup and dependency validation. No live
editable query appeared on the hit path in this fixture.

Investigate duplicate domain resolution within a request first. Keep
publication, access and dependency checks intact. A separate temporary
build removed some byte and string copies during editable JSON processing.
Across two alternating pairs on an unmatched host it reduced allocation
volume by about 12%, while throughput improved only about 2%. The unmatched
host and Authorization header bypassed the HTML cache in that experiment.
No production behavior changed. Keep the host, headers and cache state
constant when comparing future changes.
