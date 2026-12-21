# Measuring read performance

The PostgreSQL integration test uses an isolated database with 500 direct
child pages, 1,000 assets and 1,000 objects. It counts connection acquisitions
from the application's pool. One transaction can run several statements on
one connection. These numbers do not measure total page load time.

| Operation | Before | After |
| --- | ---: | ---: |
| Public navigation with 500 direct leaf pages | 1,003 | 2 |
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
No catalog is shared across requests.
