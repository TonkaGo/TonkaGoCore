#!/usr/bin/env bash
# Run formatting, vet and tests for the Go codebase (ARCHITECTURE.md §16).
# DB tests skip themselves unless TEST_DATABASE_URL points at a PostgreSQL;
# scripts/test-db.sh starts a throwaway one (added together with the store).
set -euo pipefail
cd "$(dirname "$0")/.."

export PATH="$HOME/.local/go/bin:$HOME/go/bin:$PATH"

unformatted=$(gofmt -l .)
if [ -n "$unformatted" ]; then
  echo "gofmt needed on:" >&2
  echo "$unformatted" >&2
  exit 1
fi

go vet ./...

# -race needs cgo and therefore a C compiler; CI (ubuntu-latest) always has one.
race_args=()
if command -v "${CC:-cc}" >/dev/null 2>&1 && [ "$(go env CGO_ENABLED)" = "1" ]; then
  race_args=(-race)
else
  echo "note: no C compiler/CGO, running go test without -race" >&2
fi
go test "${race_args[@]}" ./...
