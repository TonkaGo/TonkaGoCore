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
for a disposable Redis and `TONKAGO_TEST_BRICKS` for a Bricks checkout.
The legacy variable `TONKAGO_TEST_BRICKS_DIR` is also accepted.

## Integration checklist

- Use a fresh PostgreSQL instance. The DB script chooses a loopback port,
  uses a random password and cleans up only its own container.
- Set `TEST_MAILPIT_API` to the loopback HTTP URL of an empty Mailpit instance
  and `TEST_MAILPIT_SMTP` to its loopback host and port. The form test checks
  the recipient, HTML escaping, and duplicate-delivery warnings in English and German.
- Set `TONKAGO_SCAN_BENCH=1`, `TONKAGO_ASSET_BENCH=1` and
  `TONKAGO_EDITABLE_BENCH=1` to include the larger data sets.
- Run the imaging tests in the application image when the host lacks the media
  tools. Check the test output for skips.
- Run `python3 scripts/e2e-regression.py` only on a disposable Demo installation
  with a dedicated test admin. Set `TONKAGO_BASE` to its HTTP URL on 127.0.0.1
  with a dedicated port, and pass `TONKAGO_USER` and `TONKAGO_PASSWORD` through
  the environment. The script changes the test user's tab preferences, creates
  and publishes test content, then checks deletion of its own IDs and logout.
  The optional legacy page fixture requires `TONKAGO_TEST_SSR_FIXTURE=1`.
- For browser checks use an isolated mail sink and a virtual WebAuthn authenticator.
  Verify that authentication is incomplete before the second factor, register
  and name a passkey, sign in with and without a password, remove the passkey
  and verify password sign-in and logout again.

## Local verification on 2026-12-23

The Core run passed 836 top-level tests. The remaining eight passed separately
in the media image (five) and with the larger data sets (three). The five bundle
suites passed 310 top-level tests. Six opt-in AI tests require external services
and were skipped. The simulated provider returned the expected response for
each of 50 simultaneous callers in ten runs. This checks request isolation,
not the quality of a model. Studio passed 298 tests and its production build.

Three runs with the Go race detector exercised 50 authenticated editors.
For each contested write one request succeeded and 49 reported conflicts.
The 500-request in-process frontend bursts had p95 durations of 845–865 ms.
A separate local HTTP check read one published page 6,250 times with 10, 40,
80 and 120 concurrent workers. Each response contained the expected marker.
At 120 workers the p95 duration was 84 ms. These short runs cannot predict
production capacity or sustained load.

The disposable Demo passed 34 API and rendering checks. Its CMS process ran
as UID 10001 with zero effective and bounding capabilities, no privilege gain
on execution and no Docker socket. The five runtime database roles lacked
superuser, role creation, database creation and row security bypass privileges.
These results apply to the local setup. They do not assess the host kernel,
live reverse proxy, server credentials or other production services.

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
