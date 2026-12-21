# Concurrent editing and recovery checks

## Reproduce the workload

Use a disposable PostgreSQL instance with database creation rights. The
fixture creates a private database and uses in-process HTTP handlers.
It takes no external target. The larger run is opt-in.

```sh
go test -race ./internal/admin -run 'TestSameAccountDocumentTabs|TestConcurrentEditors|TestAPIEditLocks' -count=2
TONKAGO_TEST_LOAD=1 go test ./internal/admin -run '^TestConcurrentEditors$' -count=1 -timeout 6m -v
go test ./internal/storage -run TestInterruptedWritesKeepPreviousFile
```

Set `TEST_DATABASE_URL` before running these commands. Check the output
for skipped tests. The full suite can additionally use `TEST_REDIS_URL`
for a disposable Redis and `TONKAGO_TEST_BRICKS_DIR` for a Bricks checkout.

## Local results

WSL, PostgreSQL 16, four database connections in the fixture. The test
creates 50 separate authenticated admin sessions. A separate role test
uses a restricted editor. Each row below represents one synchronized
burst. p95 is the time by which 95% of calls completed.

| Operation | Concurrent calls | Median | p95 |
| --- | ---: | ---: | ---: |
| Studio document read | 5 | 11.8 ms | 13.5 ms |
| Studio document read | 20 | 30.2 ms | 37.3 ms |
| Studio document read | 50 | 70.7 ms | 88.8 ms |
| Cached page | 10 | 10.8 ms | 13.3 ms |
| Cached page | 50 | 49.9 ms | 87.2 ms |
| Cached page | 100 | 117.8 ms | 197.5 ms |
| Cached page | 250 | 294.0 ms | 492.3 ms |
| Cached page | 500 | 601.7 ms | 1,012.7 ms |
| Uncached page | 20 | 34.1 ms | 48.5 ms |
| Different JPEG sizes from one 1200 × 800 PNG | 20 | 68.0 ms | 119.6 ms |

The read workload includes 10,000 added documents, 20,000 image metadata
rows, 50,000 objects and 100,000 Studio translations. It uses a minimal
template with an in-memory HTML cache. It does not traverse every record
or transfer image files over a network. The test process peaked at
140,760 KiB RSS and averaged 33% CPU according to GNU time. PostgreSQL
and container resources are separate. There were 6,827 cumulative pool
waits across setup and all bursts. These results do not establish a
production throughput or a safe user limit.

## Integrity checks

Before seeding the larger dataset, 50 sessions contend for one lock,
then save and publish different values. Each operation has one winner and
49 HTTP 409 responses. The test verifies the winning published value.
After expiry and reacquisition the previous editor cannot overwrite it.
Fifty object saves with the same base version also have one winner.
Two same-name folder moves into one destination leave one success, one
conflict and two consistent paths.

Additional checks cover role removal during a session, explicit takeover,
restoring a version under a foreign lock, system writes via the bundle
host, deletion during object editing and a locked asset below a folder.
The automation check uses the host API without an external AI provider.
The Go race detector was run on the selected concurrency and storage tests.

## Recovery observations

A separate local process used Redis 7 and a restored PostgreSQL database.
Pausing Redis after startup still produced HTTP 200 in 314 ms. Public HTML
cache operations use a 300 ms deadline and a failed cache read skips the
write. Startup still requires Redis if configured. With PostgreSQL paused,
`/readyz` returned 503 in 2.002 s and returned 200 after resuming. A clean
application restart served the page again.

A PostgreSQL custom-format dump restored into a separate database matched
all 101 document rows, 1,000 translations and 37 migration records in the
fixture. Binary asset backups require a separate restore test. Storage
tests inject an interrupted stream with an ENOSPC error and cancellation.
They verify that the old file survives and temporary files are removed.
No real disk was filled.

## Limits

A lock belongs to an account. Two Studio tabs saving the same document
version compete under a PostgreSQL advisory lock. The second receives
HTTP 409 and retains its local edits. The same-account test also checks
stale publishing, restore, settings and autosave requests and a successful
publish after reloading. The lock serializes Studio API writes across
instances. Direct service calls and clients omitting the base version
need separate coordination. A subtree deletion checks
current locks before starting and can race a new acquisition. See
[document editing](documents.md#edit-lock). The tests do not cover a
multi-hour soak, real browser sessions, a process killed mid-write,
a full asset restore or an independent security assessment.
